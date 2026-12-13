package tests

import (
	"path/filepath"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const e2eBot = `
repo_env: [GITHUB_API_URL]
secrets:
  github_token:
    value: ${env:GITHUB_TOKEN}
    hosts: [api.github.com]
  npm_token:
    value: ${env:NPM_TOKEN}
    hosts: [registry.npmjs.org]
network:
  deny: [169.254.169.254]
repos:
  - origin: https://github.com/acme/app.git
    auth: { user: x-access-token, pass: '${env:GITHUB_TOKEN}' }
`

const e2eRepo = `
with:
  api_url: ${env:GITHUB_API_URL:-https://api.github.com}
  token: ${secret:github_token}
platform:
  use: github@^1
ecosystems:
  - use: bun
    with:
      registry_token: Bearer ${secret:npm_token}
  - id: frontend
    use: ghcr.io/acme/doup-npm:2.0.1
    network:
      allow: ['*.npmjs.org']
  - use: ./.doup/ecosystems/apm.ts
`

func TestEndToEnd(t *testing.T) {
	root := repoDir(t)
	botFile := write(t, root, "bot/doupbot.yaml", e2eBot)
	write(t, root, "app/.doup/ecosystems/apm.ts", "")
	repoFile := write(t, root, "app/doup.yaml", e2eRepo)
	vars := env("GITHUB_TOKEN", "ghp_x", "NPM_TOKEN", "npm_x", "GITHUB_API_URL", "https://ghe.acme.test/api",
		"DOUP_BOT_CONCURRENCY__REPOS", "2", "DOUP_REPO_0_ECOSYSTEMS__0__WITH__flavour", "${secret:github_token}")

	// The bot config is loaded first, then the repo's config is checked against it.
	botLoaded, err := doupconfig.Load[bot](
		doupconfig.WithStartDir(filepath.Join(root, "bot")),
		doupconfig.WithEnviron(vars),
	)
	require.NoError(t, err)
	assert.Equal(t, botFile, botLoaded.File.Source())
	botConfig := botLoaded.Merged
	assert.Equal(t, 2, botConfig.Concurrency.Repos)
	assert.Equal(t, doupconfig.SecretValue("ghp_x"), botConfig.Secrets["github_token"].Value)
	assert.Equal(t, "${env:GITHUB_TOKEN}", string(botLoaded.File.Secrets["github_token"].Value))

	opts := func() []doupconfig.Option {
		return []doupconfig.Option{
			doupconfig.WithStartDir(filepath.Join(root, "app")),
			doupconfig.WithEnvScope(doupconfig.RepoEnvPrefix(0)),
			doupconfig.WithEnvAllow(botConfig.RepoEnv.Allows),
			doupconfig.WithBotConfig(botConfig),
			doupconfig.WithEnviron(vars),
		}
	}
	loaded, err := doupconfig.Load[repo](opts()...)
	require.NoError(t, err, "GITHUB_API_URL is allowed, & the env scope's secret reference is escaped")
	assert.Equal(t, repoFile, loaded.File.Source())

	merged := loaded.Merged
	assert.Equal(t, "https://ghe.acme.test/api", merged.Platform.With["api_url"])
	assert.Equal(t, "${secret:github_token}", merged.Platform.With["token"], "references are kept for the plugin host")
	assert.Equal(t, "Bearer ${secret:npm_token}", merged.Ecosystems[0].With["registry_token"])
	assert.Equal(t, "$${secret:github_token}", merged.Ecosystems[0].With["flavour"], "an env var is never a reference")
	assert.Equal(t, "${env:GITHUB_API_URL:-https://api.github.com}", loaded.File.With["api_url"],
		"the literal view keeps env references")

	// Every plugin is one of the three kinds & is named.
	plugins := merged.Plugins()
	require.Len(t, plugins, 4)
	assert.Equal(t, []string{"github", "bun", "frontend", "apm"}, []string{
		plugins[0].Name(), plugins[1].Name(), plugins[2].Name(), plugins[3].Name(),
	})
	assert.NotNil(t, plugins[3].Reference().Script)
	assert.Nil(t, plugins[3].Network)

	// Lock every image plugin, then find each in the lock.
	lock := &doupconfig.DoupLockFile{}
	for i, plugin := range plugins {
		ref := plugin.Reference()
		if !ref.Lockable() {
			continue
		}
		tag := ref.Image.Tag
		if ref.Image.Range != nil {
			tag = "1.4.2"
		}
		require.NoError(t, lock.Insert(ref, doupconfig.LockedVersion{Tag: tag, Digest: digest(string(rune('a' + i)))}))
	}
	require.NoError(t, lock.Write(loaded.File.LockPath()))

	lock, err = doupconfig.LoadLock(loaded.File.LockPath())
	require.NoError(t, err)
	require.NotNil(t, lock)
	for _, plugin := range plugins {
		ref := plugin.Reference()
		found, ok := lock.Find(ref)
		assert.Equal(t, ref.Lockable(), ok, plugin.Name())
		if ok {
			assert.NotEmpty(t, found.Digest, plugin.Name())
		}
	}
	platform, _ := lock.Find(plugins[0].Reference())
	assert.Equal(t, "1.4.2", platform.Tag)
	assert.Equal(t, "^1", platform.Requirement)

	// Another run of the same config only works if its secrets exist.
	allSecrets := botConfig.Secrets
	botConfig.Secrets = doupconfig.BotSecrets{"github_token": allSecrets["github_token"]}
	_, err = doupconfig.Load[repo](opts()...)
	var unknown *doupconfig.UnknownSecretError
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, "npm_token", unknown.Name)
	assert.Equal(t, "bun", unknown.Plugin)

	// A var that is not allowed is never read, its default is used instead.
	botConfig.Secrets, botConfig.RepoEnv = allSecrets, doupconfig.RepoEnv{}
	loaded, err = doupconfig.Load[repo](opts()...)
	require.NoError(t, err)
	assert.Equal(t, "https://api.github.com", loaded.Merged.Platform.With["api_url"])
}
