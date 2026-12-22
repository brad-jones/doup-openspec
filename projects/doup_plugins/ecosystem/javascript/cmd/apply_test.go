package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

const npmLockAt = `{"packages":{"node_modules/x":{"version":"%s"}}}`

func lockWith(v string) string { return strings.Replace(npmLockAt, "%s", v, 1) }

func TestApplyKeepsLockedRangeAndMovesLockFile(t *testing.T) {
	root := writeTree(t, map[string]string{
		"package.json":      "{\n\t\"dependencies\": {\n\t\t\"x\": \"^1.2.3\"\n\t}\n}\n",
		"package-lock.json": lockWith("1.2.5"),
	})
	host := &fakeHost{}
	host.do = func(r sdk.RunRequest) error {
		if r.Command[1] == "update" {
			require.NoError(t, os.WriteFile(filepath.Join(root, "package-lock.json"), []byte(lockWith("1.4.0")), 0o644))
			require.NoError(
				t,
				os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"dependencies":{"x":"^1.4.0"}}`), 0o644),
			)
		}
		return nil
	}
	p := newPlugin(t, root, host, nil)
	d := dep("x", nil, "1.2.5", occ("package.json", "^1.2.3", ptr("package-lock.json")))
	require.NoError(t, p.apply(t.Context(), d, "1.4.0"))
	require.Equal(t, "{\n\t\"dependencies\": {\n\t\t\"x\": \"^1.2.3\"\n\t}\n}\n", readFile(t, root, "package.json"))
	require.Equal(t, lockWith("1.4.0"), readFile(t, root, "package-lock.json"))
	require.Equal(t, [][]string{
		{"npm", "install", "--package-lock-only", "--ignore-scripts", "--no-audit", "--no-fund"},
		{"npm", "update", "x", "--package-lock-only", "--ignore-scripts", "--no-audit", "--no-fund"},
		{"npm", "install", "--package-lock-only", "--ignore-scripts", "--no-audit", "--no-fund"},
	}, host.commands())
	require.Equal(t, defaultNodeImage, host.runs[0].Image)
	require.Equal(t, "/workspace", *host.runs[0].WorkingDir)
}

func TestApplyBumpsOutOfRangeAndRefreshesOnce(t *testing.T) {
	root := writeTree(t, map[string]string{
		"apps/web/package.json":   "{\n  \"dependencies\": {\"x\": \"^1.2.3\"},\n  \"peerDependencies\": {\"x\": \"^1.0.0\"}\n}\n",
		"apps/web/pnpm-lock.yaml": "lockfileVersion: '9.0'\n",
	})
	host := &fakeHost{}
	p := newPlugin(t, root, host, nil)
	d := dep("x", nil, "1.2.3", occ("apps/web/package.json", "^1.2.3", ptr("apps/web/pnpm-lock.yaml")))
	require.NoError(t, p.apply(t.Context(), d, "2.0.0"))
	require.Equal(
		t,
		"{\n  \"dependencies\": {\"x\": \"^2.0.0\"},\n  \"peerDependencies\": {\"x\": \"^1.0.0 || ^2.0.0\"}\n}\n",
		readFile(t, root, "apps/web/package.json"),
	)
	require.Equal(
		t,
		[][]string{{"corepack", "pnpm", "install", "--lockfile-only", "--no-frozen-lockfile", "--ignore-scripts"}},
		host.commands(),
	)
	require.Equal(t, "/workspace/apps/web", *host.runs[0].WorkingDir)
}

func TestApplyWithoutLockOnlyEditsManifest(t *testing.T) {
	root := writeTree(t, map[string]string{"package.json": `{"dependencies":{"x":"^1.2.3"}}`})
	host := &fakeHost{}
	require.NoError(
		t,
		newPlugin(
			t,
			root,
			host,
			nil,
		).apply(t.Context(), dep("x", nil, "1.2.3", occ("package.json", "^1.2.3", nil)), "1.4.0"),
	)
	require.Equal(t, `{"dependencies":{"x":"^1.4.0"}}`, readFile(t, root, "package.json"))
	require.Empty(t, host.runs)
}

func TestApplyAliasAndCatalogKeepStyle(t *testing.T) {
	root := writeTree(t, map[string]string{
		"package.json":        `{"dependencies":{"foo":"npm:x@^1.0.0"}}`,
		"pnpm-workspace.yaml": "packages: []\ncatalog:\n  x: ^1.0.0 # keep\n",
	})
	d := dep("x", nil, "1.0.0", occ("package.json", "^1.0.0", nil), occ("pnpm-workspace.yaml", "^1.0.0", nil))
	require.NoError(t, newPlugin(t, root, nil, nil).apply(t.Context(), d, "2.0.0"))
	require.Equal(t, `{"dependencies":{"foo":"npm:x@^2.0.0"}}`, readFile(t, root, "package.json"))
	require.Equal(t, "packages: []\ncatalog:\n  x: ^2.0.0 # keep\n", readFile(t, root, "pnpm-workspace.yaml"))
}

func TestApplyStaleDeclarationChangesNothing(t *testing.T) {
	root := writeTree(t, map[string]string{"package.json": `{"dependencies":{"y":"^1.0.0"}}`})
	err := newPlugin(
		t,
		root,
		nil,
		nil,
	).apply(t.Context(), dep("x", nil, "1.0.0", occ("package.json", "^1.0.0", nil)), "2.0.0")
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
	require.Equal(t, `{"dependencies":{"y":"^1.0.0"}}`, readFile(t, root, "package.json"))
	err = newPlugin(
		t,
		root,
		nil,
		nil,
	).apply(t.Context(), dep("y", nil, "1.0.0", occ("package.json", "^1.0.0", nil)), "latest")
	require.ErrorIs(t, err, sdk.ErrInvalidInput)
}

func TestApplyYarnClassicRemovesNewNodeModules(t *testing.T) {
	root := writeTree(t, map[string]string{
		"package.json": `{"dependencies":{"x":"^1.0.0"}}`, "yarn.lock": "# yarn lockfile v1\n",
	})
	host := &fakeHost{do: func(r sdk.RunRequest) error {
		return os.MkdirAll(filepath.Join(root, "node_modules", "x"), 0o755)
	}}
	require.NoError(
		t,
		newPlugin(
			t,
			root,
			host,
			nil,
		).apply(t.Context(), dep("x", nil, "1.0.0", occ("package.json", "^1.0.0", ptr("yarn.lock"))), "2.0.0"),
	)
	_, err := os.Stat(filepath.Join(root, "node_modules"))
	require.True(t, os.IsNotExist(err))
	require.Equal(
		t,
		[]string{"corepack", "yarn", "install", "--ignore-scripts", "--ignore-engines", "--non-interactive"},
		host.commands()[0],
	)
}

func TestApplyMigratesBinaryBunLock(t *testing.T) {
	root := writeTree(t, map[string]string{
		"package.json": `{"packageManager":"bun@1.2.3","dependencies":{"x":"^1.0.0"}}`, "bun.lockb": "binary",
	})
	host := &fakeHost{do: func(r sdk.RunRequest) error {
		return os.WriteFile(filepath.Join(root, "bun.lock"), []byte(`{"packages":{}}`), 0o644)
	}}
	require.NoError(
		t,
		newPlugin(
			t,
			root,
			host,
			nil,
		).apply(t.Context(), dep("x", nil, "1.0.0", occ("package.json", "^1.0.0", ptr("bun.lockb"))), "2.0.0"),
	)
	require.Equal(
		t,
		[]string{"bun", "install", "--lockfile-only", "--ignore-scripts", "--save-text-lockfile"},
		host.commands()[0],
	)
	require.Equal(t, "docker.io/oven/bun:1.2.3", host.runs[0].Image)
	_, err := os.Stat(filepath.Join(root, "bun.lockb"))
	require.True(t, os.IsNotExist(err))
}

func TestApplyToolFailures(t *testing.T) {
	root := writeTree(t, map[string]string{"package.json": `{"dependencies":{"x":"^1.0.0"}}`, "package-lock.json": `{}`})
	code := int64(1)
	d := dep("x", nil, "1.0.0", occ("package.json", "^1.0.0", ptr("package-lock.json")))
	fail := func(stderr string) *fakeHost {
		return &fakeHost{do: func(sdk.RunRequest) error {
			return sdk.ErrRunExited.WithData(sdk.RunExitedData{Code: &code, Stderr: stderr})
		}}
	}
	err := newPlugin(t, root, fail("boom"), nil).apply(t.Context(), d, "2.0.0")
	require.ErrorIs(t, err, sdk.ErrContainer)
	require.ErrorContains(t, err, "npm install --package-lock-only")
	err = newPlugin(t, root, fail("npm error code ETARGET"), nil).apply(t.Context(), d, "2.0.0")
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
}

func TestApplyForwardsRegistryEnvAndCache(t *testing.T) {
	root := writeTree(t, map[string]string{
		".npmrc":       "//npm.example/:_authToken=${NPM_TOKEN}\n",
		"package.json": `{"dependencies":{"x":"^1.0.0"}}`, "package-lock.json": `{}`,
	})
	host := &fakeHost{}
	p := newPlugin(
		t,
		root,
		host,
		map[string]string{"NPM_TOKEN": "abc", "SECRET": "no", "NODE_IMAGE": "registry.example/node:custom"},
	)
	require.NoError(
		t,
		p.apply(t.Context(), dep("x", nil, "1.0.0", occ("package.json", "^1.0.0", ptr("package-lock.json"))), "2.0.0"),
	)
	env := host.runs[0].Env
	require.Equal(t, "abc", env["NPM_TOKEN"])
	require.NotContains(t, env, "SECRET")
	require.Equal(t, "/container-cache/npm", env["npm_config_cache"])
	require.Equal(t, "registry.example/node:custom", host.runs[0].Image)
}

func TestToolEnvIgnoresAPinForAnotherTool(t *testing.T) {
	require.Equal(t, "0", toolEnv(kindPNPM)["COREPACK_ENABLE_STRICT"])
}

func TestToolPlans(t *testing.T) {
	require.Equal(
		t,
		[]string{
			"npx",
			"--yes",
			"npm@10.9.0",
			"install",
			"--package-lock-only",
			"--ignore-scripts",
			"--no-audit",
			"--no-fund",
		},
		refreshStep(kindNPM, "npm@10.9.0+sha512.abc", false).command,
	)
	require.Equal(
		t,
		[]string{"corepack", "yarn@stable", "install", "--mode=update-lockfile"},
		refreshStep(kindYarn2, "", false).command,
	)
	require.Equal(
		t,
		[]string{"corepack", "yarn", "install", "--mode=update-lockfile"},
		refreshStep(kindYarn2, "yarn@4.5.0", false).command,
	)
	require.Equal(
		t,
		[]string{"corepack", "pnpm", "update", "a", "b", "--lockfile-only", "--ignore-scripts", "--recursive"},
		updateStep(kindPNPM, "", []string{"a", "b"}, true).command,
	)
	require.Equal(
		t,
		[]string{"corepack", "yarn", "up", "-R", "a", "--mode=update-lockfile"},
		updateStep(kindYarn2, "yarn@4.5.0", []string{"a"}, false).command,
	)
	require.Equal(
		t,
		[]string{"bun", "update", "a", "--lockfile-only", "--ignore-scripts"},
		updateStep(kindBun, "", []string{"a"}, false).command,
	)
	require.Equal(t, "", pinnedVersion("pnpm@9.15.0", kindNPM))
}

func TestBunImageVersion(t *testing.T) {
	root := writeTree(
		t,
		map[string]string{".bun-version": "v1.2.3\n", "old/.bun-version": "1.0.0", "old/package.json": `{}`},
	)
	c := config{}
	require.Equal(t, "docker.io/oven/bun:1.2.3", c.imageFor(root, &project{kind: kindBun}))
	require.Equal(t, "docker.io/oven/bun:"+minBun, c.imageFor(root, &project{kind: kindBun, dir: "old"}))
	require.Equal(t, "docker.io/oven/bun:"+defaultBunTag, c.imageFor(t.TempDir(), &project{kind: kindBun}))
	require.Equal(t, "docker.io/oven/bun:1.3.0", c.imageFor(root, &project{kind: kindBun, pin: "bun@1.3.0"}))
	require.Equal(t, "my/bun", config{bunImage: "my/bun"}.imageFor(root, &project{kind: kindBun}))
}

func TestApplyDetectsARemovedDuplicateDeclaration(t *testing.T) {
	root := writeTree(t, map[string]string{"package.json": `{"dependencies":{"x":"^1.0.0"}}`})
	d := dep("x", nil, "1.0.0", occ("package.json", "^1.0.0", nil), occ("package.json", "^1.0.0", nil))
	err := newPlugin(t, root, nil, nil).apply(t.Context(), d, "2.0.0")
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
	require.Equal(t, `{"dependencies":{"x":"^1.0.0"}}`, readFile(t, root, "package.json"))
}

func TestApplyFailsWhenTheLockFileStaysBelowTheTarget(t *testing.T) {
	root := writeTree(
		t,
		map[string]string{"package.json": `{"dependencies":{"x":"^1.2.3"}}`, "package-lock.json": lockWith("1.2.5")},
	)
	d := dep("x", nil, "1.2.5", occ("package.json", "^1.2.3", ptr("package-lock.json")))
	err := newPlugin(t, root, &fakeHost{}, nil).apply(t.Context(), d, "1.4.0")
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
	require.ErrorContains(t, err, "still locks x below 1.4.0")
}

func TestApplyRestoresWorkspaceYAMLTheToolRewrote(t *testing.T) {
	root := writeTree(t, map[string]string{
		"package.json":        `{"name":"root"}`,
		"pnpm-workspace.yaml": "packages: []\ncatalog:\n  x: ^1.2.3\n",
		"pnpm-lock.yaml":      "lockfileVersion: '9.0'\ncatalogs:\n  default:\n    x:\n      specifier: ^1.2.3\n      version: 1.2.5\n",
	})
	host := &fakeHost{do: func(r sdk.RunRequest) error {
		if r.Command[2] == "update" {
			require.NoError(
				t,
				os.WriteFile(
					filepath.Join(root, "pnpm-workspace.yaml"),
					[]byte("packages: []\ncatalog:\n  x: ^1.4.0\n"),
					0o644,
				),
			)
			require.NoError(
				t,
				os.WriteFile(
					filepath.Join(root, "pnpm-lock.yaml"),
					[]byte(
						"lockfileVersion: '9.0'\ncatalogs:\n  default:\n    x:\n      specifier: ^1.2.3\n      version: 1.4.0\n",
					),
					0o644,
				),
			)
		}
		return nil
	}}
	d := dep("x", nil, "1.2.5", occ("pnpm-workspace.yaml", "^1.2.3", ptr("pnpm-lock.yaml")))
	require.NoError(t, newPlugin(t, root, host, nil).apply(t.Context(), d, "1.4.0"))
	require.Equal(t, "packages: []\ncatalog:\n  x: ^1.2.3\n", readFile(t, root, "pnpm-workspace.yaml"))
}

func TestApplyMovesATransitiveOverride(t *testing.T) {
	root := writeTree(t, map[string]string{
		"package.json":   `{"name":"root","pnpm":{"overrides":{"x":"^1.2.3"}}}`,
		"pnpm-lock.yaml": "lockfileVersion: '9.0'\nimporters:\n  .: {}\n",
	})
	host := &fakeHost{}
	d := dep("x", nil, "1.2.3", occ("package.json", "^1.2.3", ptr("pnpm-lock.yaml")))
	require.NoError(t, newPlugin(t, root, host, nil).apply(t.Context(), d, "1.4.0"))
	require.Equal(t, `{"name":"root","pnpm":{"overrides":{"x":"^1.2.3"}}}`, readFile(t, root, "package.json"))
	require.Equal(
		t,
		[]string{"corepack", "pnpm", "update", "x", "--lockfile-only", "--ignore-scripts"},
		host.commands()[1],
	)
}

func TestApplyUpdatesARootlessWorkspaceRecursively(t *testing.T) {
	root := writeTree(t, map[string]string{
		"pnpm-workspace.yaml":     "packages: [packages/*]\n",
		"pnpm-lock.yaml":          "lockfileVersion: '9.0'\nimporters:\n  packages/a:\n    dependencies:\n      x:\n        specifier: ^1.2.3\n        version: 1.2.5\n",
		"packages/a/package.json": `{"dependencies":{"x":"^1.2.3"}}`,
	})
	host := &fakeHost{}
	d := dep("x", nil, "1.2.5", occ("packages/a/package.json", "^1.2.3", ptr("pnpm-lock.yaml")))
	_ = newPlugin(t, root, host, nil).apply(t.Context(), d, "1.4.0")
	require.Equal(
		t,
		[]string{"corepack", "pnpm", "update", "x", "--lockfile-only", "--ignore-scripts", "--recursive"},
		host.commands()[1],
	)
}

func TestApplyKeepsTheNameOfAnAliasedOverride(t *testing.T) {
	root := writeTree(t, map[string]string{
		"package.json":      `{"name":"root","overrides":{"foo":"npm:bar@^1.2.3"}}`,
		"package-lock.json": `{"packages":{}}`,
	})
	host := &fakeHost{}
	d := dep("bar", nil, "1.2.3", occ("package.json", "^1.2.3", ptr("package-lock.json")))
	_ = newPlugin(t, root, host, nil).apply(t.Context(), d, "1.4.0")
	require.Equal(t, "foo", host.commands()[1][2])
}

func TestApplyNamesAnOverrideSelectorsPackage(t *testing.T) {
	root := writeTree(t, map[string]string{
		"package.json":      `{"name":"root","overrides":{"x@^1":"^1.2.3"}}`,
		"package-lock.json": `{"packages":{}}`,
	})
	host := &fakeHost{}
	d := dep("x", nil, "1.2.3", occ("package.json", "^1.2.3", ptr("package-lock.json")))
	_ = newPlugin(t, root, host, nil).apply(t.Context(), d, "1.4.0")
	require.Equal(t, "x", host.commands()[1][2])
}
