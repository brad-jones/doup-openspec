package src

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const repoYAML = `
$schema: ./path/to/repo.schema.json
platform:
  use: github@^1
  with:
    optional: values
ecosystems:
  - use: bun
  - id: npm-frontend
    use: ghcr.io/acme/doup-npm:1.2.3
    with:
      optional: values
    network:
      allow: [registry.npmjs.org]
`

func validRepo(value any) bool {
	return validateSchema(repoKind.schema, value) == nil
}

func repoFromYAML(t *testing.T, text string) *DoupRepoConfigFile {
	t.Helper()
	config, err := FromYAML[DoupRepoConfigFile]([]byte(text))
	require.NoError(t, err, text)
	return config
}

// resolvedRepo loads a repo config's merged view, with options.
func resolvedRepo(text string, env []string, opts ...Option) (*DoupRepoConfigFile, error) {
	value, err := parseYAML([]byte(text))
	if err != nil {
		return nil, err
	}
	o := newOptions(append([]Option{WithEnviron(env)}, opts...))
	return resolved[DoupRepoConfigFile](value, "", o)
}

func testBot(t *testing.T, secrets ...string) *DoupBotConfigFile {
	t.Helper()
	bot := &DoupBotConfigFile{Secrets: BotSecrets{}}
	for _, name := range secrets {
		bot.Secrets[name] = BotSecret{Value: "x", Hosts: []string{"a.com"}}
	}
	return bot
}

func TestRepoParsesAndRoundTrips(t *testing.T) {
	config := repoFromYAML(t, repoYAML)
	assert.Equal(t, "./path/to/repo.schema.json", config.SchemaURI)
	assert.Equal(t, "github@^1", config.Platform.Use)
	assert.Equal(t, map[string]any{"optional": "values"}, config.Platform.With)
	require.Len(t, config.Ecosystems, 2)
	assert.Equal(t, "npm-frontend", config.Ecosystems[1].ID)
	assert.Equal(t, &PluginNetwork{Allow: []string{"registry.npmjs.org"}}, config.Ecosystems[1].Network)
	assert.Equal(t, []*DoupRepoPlugin{&config.Platform, &config.Ecosystems[0], &config.Ecosystems[1]}, config.Plugins(),
		"the platform comes first, then the ecosystems in order")
	assert.Empty(t, config.LockPath(), "not loaded from a file")
	assert.Equal(t, []string{"github", "bun", "npm-frontend"}, pluginNames(config))
	roundTrips(t, config)
}

func pluginNames(config *DoupRepoConfigFile) []string {
	var names []string
	for _, plugin := range config.Plugins() {
		names = append(names, plugin.Name())
	}
	return names
}

func TestRepoPluginsAreReferencedByRole(t *testing.T) {
	config := repoFromYAML(t, "platform: { use: github }\necosystems: [{ use: bun }, { use: ghcr.io/acme/x@^1 }]\n")
	platform, bun, acme := config.Platform.Reference(), config.Ecosystems[0].Reference(), config.Ecosystems[1].Reference()
	assert.Equal(t, "ghcr.io/brad-jones/doup-openspec/platform-github", platform.Image.Repository)
	assert.Equal(t, bunImage, bun.Image.Repository)
	assert.True(t, bun.Image.Official)
	assert.Equal(t, "^1", acme.Image.Range.String())
}

func TestRepoUsesAreParsedOnLoadInBothViews(t *testing.T) {
	text := "platform: { use: github }\necosystems: [{ use: 'Not An Image!' }]\n"
	_, err := FromYAML[DoupRepoConfigFile]([]byte(text))
	var refErr *InvalidPluginRefError
	require.ErrorAs(t, err, &refErr)
	assert.Equal(t, "Not An Image!", refErr.Use)

	_, err = resolvedRepo(text, nil)
	require.ErrorAs(t, err, &refErr)

	_, err = FromYAML[DoupRepoConfigFile]([]byte("platform: { use: 'github:^1' }\necosystems: [{ use: bun }]\n"))
	require.ErrorAs(t, err, &refErr)
	assert.Contains(t, refErr.Reason, "`@`")
}

func TestRepoSchemaRules(t *testing.T) {
	plugin := `{"use": "github"}`
	for _, tc := range []struct {
		name, config string
		valid        bool
	}{
		{"minimal", `{"platform": ` + plugin + `, "ecosystems": [` + plugin + `]}`, true},
		{"no platform", `{"ecosystems": [` + plugin + `]}`, false},
		{"no ecosystems", `{"platform": ` + plugin + `}`, false},
		{"empty ecosystems", `{"platform": ` + plugin + `, "ecosystems": []}`, false},
		{"unknown key", `{"platform": ` + plugin + `, "ecosystems": [` + plugin + `], "nope": 1}`, false},
		{"registry is gone", `{"platform": {"use": "github", "registry": "ghcr.io"}, "ecosystems": [` + plugin + `]}`, false},
		{"env reference in use", `{"platform": {"use": "${env:PLATFORM}"}, "ecosystems": [` + plugin + `]}`, false},
		{"env reference in id", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "id": "a-${env:X}"}]}`, false},
		{"valid id", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "id": "npm-2"}]}`, true},
		{"id with upper case", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "id": "My_Plugin"}]}`, false},
		{"id with a digit first", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "id": "2npm"}]}`, false},
		{"empty use", `{"platform": {"use": ""}, "ecosystems": [` + plugin + `]}`, false},
		{"scalar with", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "with": {"s": "x", "n": 1.5, "b": false}}]}`, true},
		{"empty with", `{"platform": {"use": "github", "with": {}}, "ecosystems": [` + plugin + `]}`, true},
		{"nested with", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "with": {"x": {"y": 1}}}]}`, false},
		{"array in with", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "with": {"x": [1]}}]}`, false},
		{"null in with", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "with": {"x": null}}]}`, false},
		{"with key not snake_case", `{"platform": {"use": "github", "with": {"a-b": "x"}}, "ecosystems": [` + plugin + `]}`, false},
		{"with key starts with a digit", `{"platform": {"use": "github", "with": {"1a": "x"}}, "ecosystems": [` + plugin + `]}`, false},
		{"with must be an object", `{"platform": {"use": "github", "with": "x"}, "ecosystems": [` + plugin + `]}`, false},
		{"network false", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "network": false}]}`, true},
		{"network rules", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "network": {"allow": ["a.com"], "deny": ["b.com"], "cache": false}}]}`, true},
		{"network typo", `{"platform": ` + plugin + `, "ecosystems": [{"use": "bun", "network": {"alow": ["a.com"]}}]}`, false},
		{"top level with", `{"with": {"a": 1}, "platform": ` + plugin + `, "ecosystems": [` + plugin + `]}`, true},
		{"nested top level with", `{"with": {"a": {"b": 1}}, "platform": ` + plugin + `, "ecosystems": [` + plugin + `]}`, false},
		{"top level with key not snake_case", `{"with": {"A": 1}, "platform": ` + plugin + `, "ecosystems": [` + plugin + `]}`, false},
		{"pull request limits", `{"pull_requests": {"max_open": 0, "max_new_per_hour": 2}, "platform": ` + plugin + `, "ecosystems": [` + plugin + `]}`, true},
		{"pull request limit as digits", `{"pull_requests": {"max_open": "5"}, "platform": ` + plugin + `, "ecosystems": [` + plugin + `]}`, true},
		{"negative pull request limit", `{"pull_requests": {"max_open": -1}, "platform": ` + plugin + `, "ecosystems": [` + plugin + `]}`, false},
		{"pull request limit not digits", `{"pull_requests": {"max_open": "-1"}, "platform": ` + plugin + `, "ecosystems": [` + plugin + `]}`, false},
		{"fractional pull request limit", `{"pull_requests": {"max_open": 1.5}, "platform": ` + plugin + `, "ecosystems": [` + plugin + `]}`, false},
		{"unknown pull request limit", `{"pull_requests": {"max_hourly": 2}, "platform": ` + plugin + `, "ecosystems": [` + plugin + `]}`, false},
	} {
		assert.Equal(t, tc.valid, validRepo(jsonValue(t, tc.config)), tc.name)
	}

	_, err := FromJSON[DoupRepoConfigFile]([]byte(`{"platform": {"use": "github"}, "ecosystems": []}`))
	var schemaErr *SchemaError
	require.ErrorAs(t, err, &schemaErr)
	assert.Equal(t, "/ecosystems", schemaErr.Pointer)
}

// The scenarios of the "Plugin config" requirement: a `with` holds snake_case keys & scalar values only.
func TestRepoPluginWith(t *testing.T) {
	t.Run("Scalar plugin config", func(t *testing.T) {
		config := repoFromYAML(t, "platform: { use: github }\n"+
			"ecosystems: [{ use: bun, with: { repository: acme/app, retries: 3, draft: true } }]\n")
		assert.Equal(t, map[string]any{"repository": "acme/app", "retries": float64(3), "draft": true},
			config.Ecosystems[0].With, "handed over unchanged")
	})

	for name, tc := range map[string]struct{ with, pointer, message string }{
		"Nested plugin config": {
			"{ registries: [{ url: 'https://x' }] }", "/platform/with/registries", "must be of type boolean or number or string",
		},
		"Nested object":      {"{ opts: { a: x } }", "/platform/with/opts", "must be of type boolean or number or string"},
		"Null value":         {"{ token: null }", "/platform/with/token", "must be of type boolean or number or string"},
		"Value left empty":   {"{ token: }", "/platform/with/token", "must be of type boolean or number or string"},
		"Key not snake_case": {"{ gitHubToken: a }", "/platform/with/gitHubToken", "key does not match the pattern"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := FromYAML[DoupRepoConfigFile]([]byte("platform: { use: github, with: " + tc.with + " }\n" +
				"ecosystems: [{ use: bun }, { use: cargo }]\n"))
			var schemaErr *SchemaError
			require.ErrorAs(t, err, &schemaErr)
			assert.Equal(t, tc.pointer, schemaErr.Pointer)
			assert.Contains(t, schemaErr.Message, tc.message)

			_, err = FromYAML[DoupRepoConfigFile]([]byte("with: " + tc.with + "\nplatform: { use: github }\n" +
				"ecosystems: [{ use: bun }]\n"))
			require.ErrorAs(t, err, &schemaErr, "the shared with is held to the same rules")
			assert.Equal(t, strings.TrimPrefix(tc.pointer, "/platform"), schemaErr.Pointer)

			_, err = FromYAML[DoupRepoConfigFile]([]byte("platform: { use: github }\n" +
				"ecosystems: [{ use: bun }, { use: cargo, with: " + tc.with + " }]\n"))
			require.ErrorAs(t, err, &schemaErr, "an ecosystem's with is reported at its own pointer")
			assert.Equal(t, strings.Replace(tc.pointer, "/platform", "/ecosystems/1", 1), schemaErr.Pointer)
		})
	}
}

// The scenarios of the "Shared plugin config" requirement: the top-level `with` is merged key by key.
func TestRepoSharedWith(t *testing.T) {
	text := `
with:
  github_token: a
  retries: 1
  draft: true
platform: { use: github }
ecosystems:
  - use: bun
    with: { retries: 3 }
`
	literal := repoFromYAML(t, text)
	assert.Nil(t, literal.Platform.With, "the literal view is left as written")
	assert.Equal(t, map[string]any{"retries": float64(3)}, literal.Ecosystems[0].With)

	merged, err := resolvedRepo(text, nil)
	require.NoError(t, err)

	t.Run("Shared key applied", func(t *testing.T) {
		assert.Equal(t, map[string]any{"github_token": "a", "retries": float64(1), "draft": true}, merged.Platform.With)
	})

	t.Run("Shallow merge", func(t *testing.T) {
		assert.Equal(t, map[string]any{"github_token": "a", "retries": float64(3), "draft": true},
			merged.Ecosystems[0].With, "a plugin's own key wins")
		assert.Equal(t, map[string]any{"github_token": "a", "retries": float64(1), "draft": true}, merged.With,
			"the shared with is not changed by the merge")
	})
}

func TestRepoWithFromEnv(t *testing.T) {
	env := []string{
		"DOUP_REPO_PLATFORM__USE=github", "DOUP_REPO_ECOSYSTEMS__0__USE=bun",
		"DOUP_REPO_WITH__GITHUB_TOKEN=a", "DOUP_REPO_WITH__RETRIES=1",
		"DOUP_REPO_PLATFORM__WITH__RETRIES=3", "DOUP_REPO_PLATFORM__WITH__DRAFT=false",
	}
	merged, err := FromEnv[DoupRepoConfigFile](WithEnviron(env))
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"github_token": "a", "retries": "3", "draft": "false"}, merged.Platform.With,
		"env values are strings, which a with allows")
	assert.Equal(t, map[string]any{"github_token": "a", "retries": "1"}, merged.Ecosystems[0].With)

	_, err = FromEnv[DoupRepoConfigFile](WithEnviron(append(env, "DOUP_REPO_PLATFORM__WITH__OPTS__A=x")))
	var schemaErr *SchemaError
	require.ErrorAs(t, err, &schemaErr, "a nested value can't be set from the env either")
	assert.Equal(t, "/platform/with/opts", schemaErr.Pointer)
}

func TestRepoSecretReferencesAreKeptAndChecked(t *testing.T) {
	text := "platform: { use: github, with: { auth: 'Bearer ${secret:github_token}', n: '$${secret:Not-Checked' } }\n" +
		"ecosystems: [{ use: bun }]\n"
	literal := repoFromYAML(t, text)
	assert.Equal(t, "Bearer ${secret:github_token}", literal.Platform.With["auth"])
	merged, err := resolvedRepo(text, nil)
	require.NoError(t, err)
	assert.Equal(t, "Bearer ${secret:github_token}", merged.Platform.With["auth"])

	for _, bad := range []string{"${secret:Bad-Name}", "${secret:}", "${secret:unterminated", "${secret:1x}"} {
		_, err := FromYAML[DoupRepoConfigFile]([]byte(
			"platform: { use: github, with: { x: 'a', y: '" + bad + "' } }\necosystems: [{ use: bun }]\n"))
		var invalid *InvalidInterpolationError
		require.ErrorAs(t, err, &invalid, bad)
		assert.Equal(t, "/platform/with/y", invalid.Pointer)
	}

	_, err = FromYAML[DoupRepoConfigFile]([]byte("with: { t: '${secret:Bad}' }\nplatform: { use: github }\n" +
		"ecosystems: [{ use: bun }]\n"))
	assert.Error(t, err, "also in the shared with")
}

func TestSecretReferencesAreNotSpecialInABotConfig(t *testing.T) {
	config, err := FromJSON[DoupBotConfigFile]([]byte(
		`{"secrets": {"s": {"value": "${secret:x}", "hosts": ["a.com"]}}, "repos": [{"origin": "https://a/b.git"}]}`))
	require.NoError(t, err)
	assert.Equal(t, SecretValue("${secret:x}"), config.Secrets["s"].Value)
}

func TestEnvValuesCannotSmuggleInSecretReferences(t *testing.T) {
	text := "platform: { use: github, with: { t: '${env:X}' } }\necosystems: [{ use: bun }]\n"
	merged, err := resolvedRepo(text, []string{"X=${secret:github_token}"})
	require.NoError(t, err)
	assert.Equal(t, "$${secret:github_token}", merged.Platform.With["t"])

	env := []string{
		"DOUP_REPO_PLATFORM__USE=github", "DOUP_REPO_ECOSYSTEMS__0__USE=bun",
		"DOUP_REPO_PLATFORM__WITH__T=${secret:github_token}",
	}
	merged, err = FromEnv[DoupRepoConfigFile](WithEnviron(env))
	require.NoError(t, err)
	assert.Equal(t, "$${secret:github_token}", merged.Platform.With["t"], "env vars that set values are escaped too")

	// An escaped reference is not a reference, so it needs no secret to exist.
	_, err = FromEnv[DoupRepoConfigFile](WithEnviron(env), WithBotConfig(testBot(t)))
	assert.NoError(t, err)
}

func TestRepoSecretsMustExistWhenCheckedAgainstTheBotConfig(t *testing.T) {
	text := "platform: { use: github, with: { a: '${secret:github_token}' } }\n" +
		"ecosystems: [{ use: bun, with: { b: 'x ${secret:npm_token}' } }]\n"

	_, err := resolvedRepo(text, nil)
	assert.NoError(t, err, "without the bot config only the syntax is checked")

	_, err = resolvedRepo(text, nil, WithBotConfig(testBot(t, "github_token", "npm_token")))
	assert.NoError(t, err)

	_, err = resolvedRepo(text, nil, WithBotConfig(testBot(t, "github_token")))
	var unknown *UnknownSecretError
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, UnknownSecretError{Name: "npm_token", Plugin: "bun", Pointer: "/ecosystems/0/with/b"}, *unknown)

	text = "with: { t: '${secret:nope}' }\nplatform: { use: github }\necosystems: [{ use: bun, id: npm }]\n"
	_, err = resolvedRepo(text, nil, WithBotConfig(testBot(t)))
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, "github", unknown.Plugin, "the shared with is checked for every plugin")
	assert.Equal(t, "/platform/with/t", unknown.Pointer)
}

func TestSecretsNeedNetwork(t *testing.T) {
	text := "platform: { use: github }\n" +
		"ecosystems: [{ use: bun, id: offline, network: false, with: { a: x, b: '${secret:github_token}' } }]\n"
	_, err := resolvedRepo(text, nil, WithBotConfig(testBot(t, "github_token")))
	var needsNetwork *SecretsNeedNetworkError
	require.ErrorAs(t, err, &needsNetwork)
	assert.Equal(t, SecretsNeedNetworkError{Plugin: "offline", Pointer: "/ecosystems/0/with/b"}, *needsNetwork)
	assert.Contains(t, err.Error(), "needs network access")

	text = "platform: { use: github }\necosystems: [{ use: bun, network: false, with: { a: 'no secrets' } }]\n"
	_, err = resolvedRepo(text, nil, WithBotConfig(testBot(t, "github_token")))
	assert.NoError(t, err)
}

func TestRepoEnvReferencesAreLimitedByRepoEnv(t *testing.T) {
	text := "platform: { use: github, with: { a: '${env:GITHUB_API_URL}', b: '${env:FOO:-x}' } }\necosystems: [{ use: bun }]\n"
	env := []string{"GITHUB_API_URL=https://ghe", "FOO=bar", "AWS_SECRET_ACCESS_KEY=hunter2"}
	bot := &DoupBotConfigFile{RepoEnv: RepoEnv{Names: []string{"GITHUB_API_URL"}}}

	merged, err := resolvedRepo(text, env, WithEnvAllow(bot.RepoEnv.Allows))
	require.NoError(t, err)
	assert.Equal(t, "https://ghe", merged.Platform.With["a"])
	assert.Equal(t, "x", merged.Platform.With["b"], "FOO is not allowed so its default is used, though it is set")

	_, err = resolvedRepo("platform: { use: github, with: { a: '${env:AWS_SECRET_ACCESS_KEY}' } }\n"+
		"ecosystems: [{ use: bun }]\n", env, WithEnvAllow(bot.RepoEnv.Allows))
	var notAllowed *EnvVarNotAllowedError
	require.ErrorAs(t, err, &notAllowed)
	assert.Equal(t, "AWS_SECRET_ACCESS_KEY", notAllowed.Name)
	assert.NotContains(t, err.Error(), "hunter2")

	merged, err = resolvedRepo("platform: { use: github, with: { b: '${env:FOO:-x}' } }\necosystems: [{ use: bun }]\n",
		env, WithEnvAllow(RepoEnv{}.Allows))
	require.NoError(t, err, "with no vars allowed, a default is still used")
	assert.Equal(t, "x", merged.Platform.With["b"])

	merged, err = resolvedRepo(text, env)
	require.NoError(t, err, "in local mode any var may be referenced")
	assert.Equal(t, "bar", merged.Platform.With["b"])
}

func TestPluginNetworkAccess(t *testing.T) {
	config := repoFromYAML(t, `
platform: { use: github, network: false }
ecosystems:
  - use: bun
  - use: npm
    network: { allow: [registry.npmjs.org], deny: ['10.0.0.0/8'] }
  - use: cargo
    network: { cache: false }
  - use: deno
    network: true
`)
	platform, bun, npm, cargo, deno := config.Platform, config.Ecosystems[0], config.Ecosystems[1], config.Ecosystems[2],
		config.Ecosystems[3]
	assert.True(t, platform.Network.Disabled)
	assert.Nil(t, bun.Network)
	assert.True(t, bun.Network.CacheEnabled(), "the default is every public destination with the cache on")
	assert.Equal(t, []string{"registry.npmjs.org"}, npm.Network.Allow)
	assert.True(t, npm.Network.CacheEnabled())
	assert.False(t, cargo.Network.CacheEnabled())
	assert.Equal(t, &PluginNetwork{}, deno.Network, "`true` is the default")
	assert.True(t, deno.Network.CacheEnabled())
	roundTrips(t, config)

	_, err := FromYAML[DoupRepoConfigFile]([]byte(
		"platform: { use: github }\necosystems: [{ use: bun, network: { deny: ['exa mple.com'] } }]\n"))
	var invalid *InvalidNetworkRuleError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "/ecosystems/0/network/deny/0", invalid.Pointer)
	assert.Contains(t, err.Error(), "exa mple.com")
}

func TestPluginNamesAreDerivedFromUseUnlessThereIsAnID(t *testing.T) {
	for _, tc := range []struct {
		plugin DoupRepoPlugin
		name   string
	}{
		{DoupRepoPlugin{ID: "npm-frontend", Use: "npm"}, "npm-frontend"},
		{DoupRepoPlugin{Use: "bun@^1"}, "bun"},
		{DoupRepoPlugin{Use: bunImage + ":1.2.3"}, "bun"},
		{DoupRepoPlugin{Use: "ghcr.io/acme/doup-npm:1.0.0"}, "acme-doup-npm"},
		{DoupRepoPlugin{Use: "./.doup/ecosystems/apm.ts"}, "apm"},
	} {
		assert.Equal(t, tc.name, tc.plugin.Name(), tc.plugin.Use)
	}
}

func TestPluginIDs(t *testing.T) {
	load := func(ecosystems string) (*DoupRepoConfigFile, error) {
		return FromYAML[DoupRepoConfigFile]([]byte("platform: { use: github }\necosystems: " + ecosystems + "\n"))
	}

	t.Run("two ids for the same plugin", func(t *testing.T) {
		config, err := load(
			"[{ id: plugin1, use: regex-replace, with: { a: 1 } }, { id: plugin2, use: regex-replace, with: { a: 2 } }]",
		)
		require.NoError(t, err)
		assert.Equal(t, []string{"github", "plugin1", "plugin2"}, pluginNames(config))
	})

	t.Run("only one repeated plugin has an id", func(t *testing.T) {
		config, err := load(
			"[{ id: regex-docs, use: regex-replace, with: { a: 1 } }, { use: regex-replace, with: { a: 2 } }]",
		)
		require.NoError(t, err)
		assert.Equal(t, []string{"github", "regex-docs", "regex-replace"}, pluginNames(config))
	})

	t.Run("an id that is a plugin's own name", func(t *testing.T) {
		config, err := load("[{ id: bun, use: bun }]")
		require.NoError(t, err)
		assert.Equal(t, []string{"github", "bun"}, pluginNames(config))
	})

	for name, tc := range map[string]struct {
		ecosystems, first, second string
		needsIDs                  bool
	}{
		"repeated use without ids": {
			"[{ use: regex-replace, with: { a: 1 } }, { use: regex-replace, with: { a: 2 } }]",
			"/ecosystems/0", "/ecosystems/1", true,
		},
		"different uses with the same derived name": {
			"[{ use: bun@^1 }, { use: ghcr.io/brad-jones/doup-openspec/ecosystem-bun:1.2.3 }]",
			"/ecosystems/0", "/ecosystems/1", true,
		},
		"duplicate id":        {"[{ id: npm, use: a/b }, { id: npm, use: c/d }]", "/ecosystems/0", "/ecosystems/1", false},
		"clash with a name":   {"[{ use: bun }, { id: bun, use: npm }]", "/ecosystems/0", "/ecosystems/1", true},
		"clash with platform": {"[{ id: github, use: bun }]", "/platform", "/ecosystems/0", true},
		"clash with an image": {
			"[{ id: acme-doup-npm, use: bun }, { use: ghcr.io/acme/doup-npm }]", "/ecosystems/0", "/ecosystems/1", true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := load(tc.ecosystems)
			var clash *DuplicatePluginNameError
			require.ErrorAs(t, err, &clash)
			assert.Equal(t, tc.first, clash.First)
			assert.Equal(t, tc.second, clash.Second)
			assert.Contains(t, err.Error(), tc.first)
			assert.Contains(t, err.Error(), tc.second)
			if tc.needsIDs {
				assert.Contains(t, err.Error(), "give each repeated plugin a distinct `id`")
			} else {
				assert.NotContains(t, err.Error(), "`id`")
			}
		})
	}
}

func TestRepoLockPathIsNextToTheConfigFile(t *testing.T) {
	config := &DoupRepoConfigFile{}
	assert.Empty(t, config.LockPath())
	config.setSource("/repo/doup.yaml")
	assert.Equal(t, "/repo/doup.lock", config.LockPath())
}

// scriptRepo is a temp repository (a dir with a `.git`), its path with symlinks resolved, with a doup.yaml in sub/.
func scriptRepo(t *testing.T) (root, configDir string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	configDir = filepath.Join(root, "sub")
	for _, dir := range []string{filepath.Join(root, ".git"), filepath.Join(root, "tools"), configDir} {
		require.NoError(t, os.MkdirAll(dir, 0o755))
	}
	return root, configDir
}

func TestResolveScriptFindsAScriptInsideTheRepoFromTheConfigsDir(t *testing.T) {
	root, configDir := scriptRepo(t)
	script := filepath.Join(root, "tools", "apm.ts")
	require.NoError(t, os.WriteFile(script, nil, 0o644))

	path, err := ResolveScript(configDir, "../tools/apm.ts")
	require.NoError(t, err)
	assert.Equal(t, script, path)

	// A symlink inside the repo is followed to its target.
	require.NoError(t, os.Symlink(script, filepath.Join(configDir, "alias.ts")))
	path, err = ResolveScript(configDir, "./alias.ts")
	require.NoError(t, err)
	assert.Equal(t, script, path)

	// The extension isn't checked, ParsePluginRef does that.
	other := filepath.Join(configDir, "plugin.txt")
	require.NoError(t, os.WriteFile(other, nil, 0o644))
	path, err = ResolveScript(configDir, "./plugin.txt")
	require.NoError(t, err)
	assert.Equal(t, other, path)
}

func TestResolveScriptRejectsAScriptOutsideTheRepo(t *testing.T) {
	_, configDir := scriptRepo(t)
	outside := t.TempDir()
	evil := filepath.Join(outside, "evil.ts")
	require.NoError(t, os.WriteFile(evil, nil, 0o644))

	var escaped *ScriptOutsideRepoError
	_, err := ResolveScript(configDir, "../../evil.ts")
	require.ErrorAs(t, err, &escaped)
	assert.Equal(t, "../../evil.ts", escaped.Use)

	// A symlink in the repo that points out of it.
	require.NoError(t, os.Symlink(evil, filepath.Join(configDir, "link.ts")))
	_, err = ResolveScript(configDir, "./link.ts")
	require.ErrorAs(t, err, &escaped)
	assert.Contains(t, err.Error(), "must be inside the repository")
}

func TestResolveScriptRejectsAMissingScriptOrADir(t *testing.T) {
	root, configDir := scriptRepo(t)

	var missing *ScriptNotFoundError
	_, err := ResolveScript(configDir, "./missing.ts")
	require.ErrorAs(t, err, &missing)
	assert.Equal(t, "./missing.ts", missing.Use)
	assert.Equal(t, filepath.Join(configDir, "missing.ts"), missing.Path)

	require.NoError(t, os.MkdirAll(filepath.Join(root, "tools", "dir.ts"), 0o755))
	_, err = ResolveScript(configDir, "../tools/dir.ts")
	assert.ErrorAs(t, err, &missing, "a dir is not a regular file")
}
