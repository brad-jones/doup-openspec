package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
	}
	return root
}

func noEnv(string) (string, bool) { return "", false }

func discover(t *testing.T, files map[string]string) *index {
	t.Helper()
	ix, err := scan(tree(t, files), noEnv)
	require.NoError(t, err)
	return ix
}

func TestScanSkipsIgnoredAndNodeModules(t *testing.T) {
	ix := discover(t, map[string]string{
		".gitignore":                         "dist/\n",
		"apps/web/package.json":              `{"dependencies":{"a":"^1.0.0"}}`,
		"node_modules/left-pad/package.json": `{}`,
		"dist/package.json":                  `{"dependencies":{"b":"^1.0.0"}}`,
	})
	require.Len(t, ix.projects, 1)
	require.Equal(t, []string{"apps/web/package.json"}, ix.projects[0].manifests)
}

func TestScanHonorsNestedGitignoreExceptions(t *testing.T) {
	ix := discover(t, map[string]string{
		".gitignore":              "*.json\n",
		"apps/web/.gitignore":     "!package.json\n",
		"apps/web/package.json":   `{"dependencies":{"a":"^1.0.0"}}`,
		"apps/other/package.json": `{"dependencies":{"b":"^1.0.0"}}`,
		"apps/other/.gitignore":   "",
	})
	require.Len(t, ix.projects, 1)
	require.Equal(t, []string{"apps/web/package.json"}, ix.projects[0].manifests)
}

func TestScanBrokenManifest(t *testing.T) {
	_, err := scan(tree(t, map[string]string{"apps/web/package.json": "{"}), noEnv)
	require.ErrorContains(t, err, "apps/web/package.json")
}

func TestPackageManagerDetection(t *testing.T) {
	ix := discover(t, map[string]string{
		"a/package.json":      `{}`,
		"a/pnpm-lock.yaml":    "lockfileVersion: '9.0'\n",
		"b/package.json":      `{"packageManager":"yarn@1.22.22"}`,
		"b/package-lock.json": `{}`,
		"b/yarn.lock":         "# yarn lockfile v1\n",
		"c/package.json":      `{}`,
		"c/yarn.lock":         "__metadata:\n  version: 8\n",
		"d/package.json":      `{}`,
		"d/bun.lockb":         "x",
		"d/bun.lock":          "{}",
		"e/package.json":      `{}`,
	})
	got := map[string]string{}
	for _, p := range ix.projects {
		got[p.dir] = string(p.kind) + "|" + p.lock
	}
	require.Equal(t, map[string]string{
		"a": "pnpm|a/pnpm-lock.yaml", "b": "yarn1|b/yarn.lock", "c": "yarn|c/yarn.lock", "d": "bun|d/bun.lock", "e": "|",
	}, got)
}

func TestConflictingLockFiles(t *testing.T) {
	_, err := scan(tree(t, map[string]string{"package.json": `{}`, "package-lock.json": `{}`, "yarn.lock": ""}), noEnv)
	require.ErrorContains(t, err, "package-lock.json, yarn.lock")
}

func TestWorkspaces(t *testing.T) {
	ix := discover(t, map[string]string{
		"package.json": `{"workspaces":["packages/*","!packages/legacy"]}`, "pnpm-lock.yaml": "lockfileVersion: '9.0'\n",
		"packages/a/package.json":      `{"name":"a","dependencies":{"x":"^1.0.0"}}`,
		"packages/legacy/package.json": `{"dependencies":{"x":"^1.0.0"}}`,
		"tools/b/package.json":         `{"dependencies":{"x":"^1.0.0"}}`,
	})
	locks := map[string]string{}
	ls, err := ix.decls()
	require.NoError(t, err)
	for _, l := range ls {
		locks[l.d.file] = l.p.lock
	}
	require.Equal(t, map[string]string{
		"packages/a/package.json": "pnpm-lock.yaml", "packages/legacy/package.json": "", "tools/b/package.json": "",
	}, locks)
}

func TestDependenciesMergeAcrossManifests(t *testing.T) {
	ix := discover(t, map[string]string{
		"package.json":      `{"workspaces":["a","b"]}`,
		"a/package.json":    `{"name":"a","dependencies":{"ms":"^2.0.0","b":"^1.0.0","d":"npm:real@^1.0.0","w":"workspace:*"}}`,
		"b/package.json":    `{"name":"b","dependencies":{"ms":"^2.1.0"}}`,
		"package-lock.json": `{"packages":{"node_modules/ms":{"version":"2.1.1"},"node_modules/d":{"name":"real","version":"1.0.4"}}}`,
	})
	deps, err := ix.dependencies()
	require.NoError(t, err)
	require.Len(t, deps, 2)
	require.Equal(t, "ms", deps[0].Name)
	require.Nil(t, deps[0].Registry)
	require.Len(t, deps[0].Occurrences, 2)
	require.Equal(t, "2.1.1", deps[0].CurrentVersion)
	require.Equal(t, "package-lock.json", *deps[0].Occurrences[0].LockPath)
	require.Equal(t, "real", deps[1].Name)
	require.Equal(t, "1.0.4", deps[1].CurrentVersion)
}

func TestDependenciesWithoutLock(t *testing.T) {
	ix := discover(t, map[string]string{"package.json": `{"dependencies":{"ms":"~2.1.3"}}`})
	deps, err := ix.dependencies()
	require.NoError(t, err)
	require.Equal(t, "2.1.3", deps[0].CurrentVersion)
	require.Nil(t, deps[0].Occurrences[0].LockPath)
	require.Nil(t, deps[0].Occurrences[0].LockedVersion)
}

func TestCatalogDefinitionsOnly(t *testing.T) {
	ix := discover(t, map[string]string{
		"package.json":        `{"workspaces":["a"],"dependencies":{"react":"catalog:"}}`,
		"pnpm-workspace.yaml": "packages: [a]\ncatalog:\n  react: ^18.2.0\n",
		"a/package.json":      `{"dependencies":{"react":"catalog:"}}`,
	})
	deps, err := ix.dependencies()
	require.NoError(t, err)
	require.Len(t, deps, 1)
	require.Len(t, deps[0].Occurrences, 1)
	require.Equal(t, "pnpm-workspace.yaml", deps[0].Occurrences[0].ManifestPath)
}

func TestRegistryIdentifiesDependency(t *testing.T) {
	ix := discover(t, map[string]string{
		".npmrc":       "@acme:registry=https://npm.acme.example/\n",
		"package.json": `{"dependencies":{"@acme/ui":"^1.0.0","ms":"^2.0.0"}}`,
	})
	deps, err := ix.dependencies()
	require.NoError(t, err)
	require.Equal(t, "@acme/ui", deps[0].Name)
	require.Equal(t, "https://npm.acme.example", *deps[0].Registry)
	require.Nil(t, deps[1].Registry)
}

func TestPnpmWorkspaceRootWithoutManifest(t *testing.T) {
	ix := discover(t, map[string]string{
		"pnpm-workspace.yaml":       "packages: [packages/*]\ncatalog:\n  react: ^18.2.0\n",
		"pnpm-lock.yaml":            "lockfileVersion: '9.0'\ncatalogs:\n  default:\n    react:\n      specifier: ^18.2.0\n      version: 18.2.0\n",
		"packages/app/package.json": `{"dependencies":{"ms":"^2.0.0"}}`,
	})
	ls, err := ix.decls()
	require.NoError(t, err)
	locks := map[string]string{}
	for _, l := range ls {
		locks[l.d.file] = l.p.lock
	}
	require.Equal(
		t,
		map[string]string{"pnpm-workspace.yaml": "pnpm-lock.yaml", "packages/app/package.json": "pnpm-lock.yaml"},
		locks,
	)
}

func TestNestedProjectRootHasAnEmptyMemberPath(t *testing.T) {
	ix := discover(t, map[string]string{
		"apps/web/package.json":   `{"dependencies":{"ms":"^2.0.0"}}`,
		"apps/web/pnpm-lock.yaml": "lockfileVersion: '9.0'\nimporters:\n  .:\n    dependencies:\n      ms:\n        specifier: ^2.0.0\n        version: 2.1.3\n",
	})
	deps, err := ix.dependencies()
	require.NoError(t, err)
	require.Equal(t, "2.1.3", *deps[0].Occurrences[0].LockedVersion)
}
