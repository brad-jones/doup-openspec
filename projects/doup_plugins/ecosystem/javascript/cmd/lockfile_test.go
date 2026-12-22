package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBunLock(t *testing.T) {
	l, err := parseBunLock([]byte(`{
  // comment
  "lockfileVersion": 1,
  "workspaces": { "": { "name": "root", }, "packages/a": { "name": "a" }, },
  "packages": {
    "ms": ["ms@2.1.3", "", {}, "sha"],
    "a/ms": ["ms@2.0.0", "", {}, "sha"],
    "foo": ["bar@1.0.0", "", {}, "sha"],
  }
}`))
	require.NoError(t, err)
	v, ok := l.locked("", "ms", "ms", "")
	require.True(t, ok)
	require.Equal(t, "2.1.3", v)
	v, _ = l.locked("packages/a", "ms", "ms", "")
	require.Equal(t, "2.0.0", v)
	v, _ = l.locked("", "foo", "bar", "")
	require.Equal(t, "1.0.0", v)
	_, ok = l.locked("", "foo", "other", "")
	require.False(t, ok)
}

func TestNpmLockNestedCopy(t *testing.T) {
	l, err := parseNpmLock([]byte(`{"packages":{
		"node_modules/ms":{"version":"2.1.3"},
		"packages/a/node_modules/ms":{"version":"2.0.0"},
		"node_modules/foo":{"name":"bar","version":"1.0.0"}}}`))
	require.NoError(t, err)
	v, _ := l.locked("packages/a", "ms", "ms", "")
	require.Equal(t, "2.0.0", v)
	v, _ = l.locked("packages/b", "ms", "ms", "")
	require.Equal(t, "2.1.3", v)
	v, _ = l.locked("", "foo", "bar", "")
	require.Equal(t, "1.0.0", v)
	_, ok := l.locked("", "nope", "nope", "")
	require.False(t, ok)
}

func TestPnpmLock(t *testing.T) {
	l, err := parsePnpmLock([]byte(`lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      react:
        specifier: ^18.2.0
        version: 18.2.0(peer@1.0.0)
      foo:
        specifier: npm:bar@^1
        version: bar@1.0.0
  packages/a:
    devDependencies:
      ms:
        specifier: ^2
        version: 2.1.3
`))
	require.NoError(t, err)
	v, _ := l.locked("", "react", "react", "")
	require.Equal(t, "18.2.0", v)
	v, _ = l.locked("", "foo", "bar", "")
	require.Equal(t, "1.0.0", v)
	v, _ = l.locked("packages/a", "ms", "ms", "")
	require.Equal(t, "2.1.3", v)
	old, err := parsePnpmLock([]byte("lockfileVersion: 5.4\ndependencies:\n  ms: 2.1.3\n"))
	require.NoError(t, err)
	v, _ = old.locked("", "ms", "ms", "")
	require.Equal(t, "2.1.3", v)
}

func TestYarnLocks(t *testing.T) {
	classic := "# yarn lockfile v1\n\n\"@a/b@^1.0.0\", \"@a/b@^1.1.0\":\n  version \"1.1.5\"\n  resolved \"x\"\n\nfoo@npm:bar@^1.0.0:\n  version \"1.0.2\"\n"
	require.False(t, isBerryLock([]byte(classic)))
	l, err := parseYarn1Lock([]byte(classic))
	require.NoError(t, err)
	v, _ := l.locked("", "@a/b", "@a/b", "^1.1.0")
	require.Equal(t, "1.1.5", v)
	v, _ = l.locked("", "foo", "bar", "npm:bar@^1.0.0")
	require.Equal(t, "1.0.2", v)
	berry := "__metadata:\n  version: 8\n\n\"ms@npm:^2.0.0, ms@npm:^2.1.0\":\n  version: 2.1.3\n  resolution: \"ms@npm:2.1.3\"\n"
	require.True(t, isBerryLock([]byte(berry)))
	b, err := parseYarnBerryLock([]byte(berry))
	require.NoError(t, err)
	v, _ = b.locked("", "ms", "ms", "^2.1.0")
	require.Equal(t, "2.1.3", v)
}

func TestPnpmCatalogsAndOlderFormats(t *testing.T) {
	l, err := parsePnpmLock(
		[]byte(
			"lockfileVersion: '9.0'\ncatalogs:\n  default:\n    react:\n      specifier: ^18.2.0\n      version: 18.2.0\n  legacy:\n    vue:\n      specifier: ^2\n      version: 2.7.1\n",
		),
	)
	require.NoError(t, err)
	v, ok := l.(pnpmLock).catalogLocked("default", "react")
	require.True(t, ok)
	require.Equal(t, "18.2.0", v)
	v, _ = l.(pnpmLock).catalogLocked("legacy", "vue")
	require.Equal(t, "2.7.1", v)
	_, ok = l.(pnpmLock).catalogLocked("default", "vue")
	require.False(t, ok)
	for raw, want := range map[string]string{"/bar/1.0.0": "1.0.0", "/bar/1.0.0_peer@1.0.0": "1.0.0", "bar@1.0.0(a@1)": "1.0.0", "/other/1.0.0": ""} {
		require.Equal(t, want, cleanPnpmVersion(raw, "foo", "bar"), raw)
	}
}

func TestPnpmLegacyPeerSuffixOfAPlainVersion(t *testing.T) {
	require.Equal(t, "1.0.0", cleanPnpmVersion("1.0.0_react@18.0.0", "bar", "bar"))
	require.Equal(t, "", cleanPnpmVersion("1.0.0_react@18.0.0", "foo", "bar"))
	require.Equal(t, "1.0.0", cleanPnpmVersion("bar@1.0.0_react@18.0.0", "foo", "bar"))
	require.Equal(t, "1.0.0", cleanPnpmVersion("@s/b@1.0.0_react@18.0.0", "foo", "@s/b"))
}

func TestPnpmCatalogDefinitionIsLockedThroughItsMembers(t *testing.T) {
	ix := discover(t, map[string]string{
		"package.json":              `{"name":"root"}`,
		"pnpm-workspace.yaml":       "packages: [packages/*]\ncatalog:\n  react: ^18.2.0\n",
		"pnpm-lock.yaml":            "lockfileVersion: '9.0'\ncatalogs:\n  default:\n    react:\n      specifier: ^18.2.0\n      version: 18.2.0\n",
		"packages/app/package.json": `{"dependencies":{"react":"catalog:"}}`,
	})
	deps, err := ix.dependencies()
	require.NoError(t, err)
	require.Equal(t, "18.2.0", deps[0].CurrentVersion)
}
