package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const crates = "registry+https://github.com/rust-lang/crates.io-index"

func put(t *testing.T, root, name, body string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, []byte(body), 0o644))
}

// newPlugin is a plugin over a temporary workspace, with the given settings.
func newPlugin(t *testing.T, env map[string]string) (*plugin, string) {
	t.Helper()
	dir := t.TempDir()
	old := workspace
	workspace = dir
	t.Cleanup(func() { workspace = old })
	cfg, err := settings(env)
	require.NoError(t, err)
	return &plugin{config: cfg, log: slog.New(slog.DiscardHandler)}, dir
}

func discover(t *testing.T, p *plugin) []sdk.Dependency {
	t.Helper()
	s, err := p.scan(context.Background())
	require.NoError(t, err)
	var deps []sdk.Dependency
	for _, g := range s.groups {
		deps = append(deps, g.dependency())
	}
	return deps
}

func TestManifestDeclarations(t *testing.T) {
	src := `[package]
name = "x"
version = "0.1.0"

[dependencies]
serde = "1.0" # keep
json = { package = "serde_json", version = '1', features = ["a"] }
dotted.version = "2"
local = { path = "../local", version = "0.1" }
inherited = { workspace = true }
forked = { git = "https://example.com/forked" }
unversioned = { features = ["x"] }

[dependencies.tabled]
version = "3"
registry = "corp"

[dev-dependencies]
rand = "0.8"

[target.'cfg(unix)'.build-dependencies]
libc = "0.2"

[workspace.dependencies]
shared = "4"

[patch.crates-io]
serde = { version = "9" }
`
	doc, err := parseManifest([]byte(src))
	require.NoError(t, err)
	decls, err := doc.declarations()
	require.NoError(t, err)
	got := map[string]string{}
	for _, d := range decls {
		got[d.name] = d.requires + "|" + d.registry
		assert.Contains(t, src[d.start:d.end], d.requires)
	}
	assert.Equal(t, map[string]string{
		"serde":      "1.0|",
		"serde_json": "1|",
		"dotted":     "2|",
		"tabled":     "3|corp",
		"rand":       "0.8|",
		"libc":       "0.2|",
		"shared":     "4|",
	}, got)
	assert.True(t, doc.hasWorkspace())
}

func TestEditsKeepEveryOtherByte(t *testing.T) {
	src := "[dependencies]\r\nserde = { version = \"^1.0\", features = [\"derive\"] } # keep\r\njson = { version = '1' }\r\n"
	doc, err := parseManifest([]byte(src))
	require.NoError(t, err)
	decls, err := doc.declarations()
	require.NoError(t, err)
	var edits []edit
	for _, d := range decls {
		edits = append(edits, edit{d.start, d.end, quoted([]byte(src[d.start:d.end]), "9.9")})
	}
	assert.Equal(t,
		"[dependencies]\r\nserde = { version = \"9.9\", features = [\"derive\"] } # keep\r\njson = { version = '9.9' }\r\n",
		string(applyEdits([]byte(src), edits)))
}

func TestMalformedManifest(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "tools/Cargo.toml", "[dependencies\nserde = \"1\"")
	_, err := p.scan(context.Background())
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
	assert.Contains(t, err.Error(), "tools/Cargo.toml")
}

func TestDiscoverySkipsDirectories(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", "[workspace]\nexclude = [\"tools/x\"]\n[dependencies]\nserde = \"1\"\n")
	put(t, dir, "tools/x/Cargo.toml", "[dependencies]\nrand = \"0.8\"\n")
	put(t, dir, "vendor/serde/Cargo.toml", "[dependencies]\nvendored = \"1\"\n")
	put(t, dir, "node_modules/a/Cargo.toml", "[dependencies]\nnode = \"1\"\n")
	put(t, dir, "target/package/a/Cargo.toml", "[dependencies]\npackaged = \"1\"\n")
	var names []string
	for _, d := range discover(t, p) {
		names = append(names, d.Name)
	}
	assert.Equal(t, []string{"rand", "serde"}, names)
}

func TestDiscoveryEmpty(t *testing.T) {
	p, _ := newPlugin(t, nil)
	assert.Empty(t, discover(t, p))
}

func TestDiscoveryGroupsAndLocks(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", "[workspace]\nmembers = [\"a\", \"b\"]\n")
	put(
		t,
		dir,
		"a/Cargo.toml",
		"[dependencies]\nserde = \"^1.0.100\"\nserde_json = \"1\"\n[dev-dependencies]\nserde = \"^1.0.100\"\n",
	)
	put(t, dir, "b/Cargo.toml", "[dependencies]\nserde = \"1.0.99\"\nserde-json = \"1\"\n")
	put(t, dir, "Cargo.lock", `version = 3

[[package]]
name = "serde"
version = "1.0.100"
source = "`+crates+`"

[[package]]
name = "serde"
version = "1.0.150"
source = "git+https://example.com/serde"

[[package]]
name = "serde_json"
version = "1.0.5"
source = "sparse+https://index.crates.io/"
`)
	deps := discover(t, p)
	require.Len(t, deps, 2)
	serde := deps[0]
	assert.Equal(t, "serde", serde.Name)
	assert.Nil(t, serde.Registry)
	assert.Equal(t, "1.0.100", serde.CurrentVersion)
	require.Len(t, serde.Occurrences, 2, "one occurrence per manifest & requirement")
	for _, o := range serde.Occurrences {
		require.NotNil(t, o.LockPath)
		assert.Equal(t, "Cargo.lock", *o.LockPath)
		require.NotNil(t, o.LockedVersion)
		assert.Equal(t, "1.0.100", *o.LockedVersion)
	}
	assert.Equal(t, "serde_json", deps[1].Name, "reported under the first spelling")
	require.Len(t, deps[1].Occurrences, 2, "serde-json is serde_json")
	assert.Equal(t, "1.0.5", *deps[1].Occurrences[0].LockedVersion)
	assert.Equal(
		t,
		[]string{"a/Cargo.toml", "b/Cargo.toml"},
		[]string{serde.Occurrences[0].ManifestPath, serde.Occurrences[1].ManifestPath},
	)
}

func TestDiscoveryLockPaths(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", "[workspace]\nexclude = [\"tools/x\"]\n")
	put(t, dir, "Cargo.lock", "version = 3\n")
	put(t, dir, "crates/a/Cargo.toml", "[dependencies]\nserde = \"1\"\n")
	put(t, dir, "tools/x/Cargo.toml", "[dependencies]\nrand = \"0.8\"\n")
	put(t, dir, "tools/x/Cargo.lock", "version = 3\n")
	put(t, dir, "lib/Cargo.toml", "[workspace]\n[dependencies]\nlibc = \"0.2\"\n")
	put(t, dir, "lib/nolock/Cargo.toml", "[dependencies]\nnolock = \"1\"\n")
	got := map[string]*string{}
	for _, d := range discover(t, p) {
		got[d.Name] = d.Occurrences[0].LockPath
	}
	assert.Equal(t, "Cargo.lock", *got["serde"])
	assert.Equal(t, "tools/x/Cargo.lock", *got["rand"])
	assert.Nil(t, got["libc"], "its own workspace has no lock file")
	assert.Nil(t, got["nolock"])
}

func TestDiscoveryTwoMajorsLocked(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", "[dependencies]\nsyn = \"^2\"\n")
	put(
		t,
		dir,
		"Cargo.lock",
		"[[package]]\nname = \"syn\"\nversion = \"1.0.109\"\nsource = \""+crates+"\"\n\n[[package]]\nname = \"syn\"\nversion = \"2.0.50\"\nsource = \""+crates+"\"\n",
	)
	deps := discover(t, p)
	require.Len(t, deps, 1)
	assert.Equal(t, "2.0.50", *deps[0].Occurrences[0].LockedVersion)
}

func TestDiscoveryRegistries(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(
		t,
		dir,
		".cargo/config.toml",
		"[registries.corp]\nindex = \"sparse+https://root.example/index\"\n[registries.git]\nindex = \"https://git.example/index.git\"\n",
	)
	put(t, dir, "tool/.cargo/config", "[registries.corp]\nindex = \"sparse+https://tool.example/index/\"\n")
	put(
		t,
		dir,
		"Cargo.toml",
		"[dependencies]\nint = { version = \"1\", registry = \"corp\" }\ngit = { version = \"1\", registry = \"git\" }\nmissing = { version = \"1\", registry = \"nope\" }\n",
	)
	put(t, dir, "tool/Cargo.toml", "[dependencies]\nint = { version = \"1\", registry = \"corp\" }\n")
	deps := discover(t, p)
	require.Len(t, deps, 2, "unusable registries are skipped")
	assert.Equal(t, "https://root.example/index/", *deps[0].Registry)
	assert.Equal(t, "https://tool.example/index/", *deps[1].Registry)
}

func TestRegistrySettingWins(t *testing.T) {
	p, dir := newPlugin(t, map[string]string{"CARGO_REGISTRIES_MY_REG_INDEX": "sparse+https://setting.example/i"})
	put(t, dir, ".cargo/config.toml", "[registries.my-reg]\nindex = \"sparse+https://config.example/index/\"\n")
	put(t, dir, "Cargo.toml", "[dependencies]\nint = { version = \"1\", registry = \"my-reg\" }\n")
	deps := discover(t, p)
	require.Len(t, deps, 1)
	assert.Equal(t, "https://setting.example/i/", *deps[0].Registry)
}

func TestSourceReplacement(t *testing.T) {
	p, _ := newPlugin(t, nil)
	configs := []cargoConfigFile{}
	index, ok := p.defaultIndex(configs)
	assert.True(t, ok)
	assert.Equal(t, "https://index.crates.io/", index)

	var cfg cargoConfigFile
	cfg.Source = map[string]struct {
		ReplaceWith string `toml:"replace-with"`
		Registry    string `toml:"registry"`
	}{"crates-io": {ReplaceWith: "mirror"}, "mirror": {Registry: "sparse+https://m.example/index"}}
	index, ok = p.defaultIndex([]cargoConfigFile{cfg})
	assert.True(t, ok)
	assert.Equal(t, "https://m.example/index/", index)

	cfg.Source["mirror"] = struct {
		ReplaceWith string `toml:"replace-with"`
		Registry    string `toml:"registry"`
	}{Registry: "https://git.example/index"}
	_, ok = p.defaultIndex([]cargoConfigFile{cfg})
	assert.False(t, ok)
}

func TestInvalidRequirementFailsDiscovery(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", "[dependencies]\nserde = \"latest\"\n")
	_, err := p.scan(context.Background())
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
	assert.Contains(t, err.Error(), "Cargo.toml")
}

func TestSymlinksAreSkipped(t *testing.T) {
	p, dir := newPlugin(t, nil)
	other := t.TempDir()
	put(t, other, "Cargo.toml", "[dependencies]\nserde = \"1\"\n")
	require.NoError(t, os.Symlink(filepath.Join(other, "Cargo.toml"), filepath.Join(dir, "Cargo.toml")))
	require.NoError(t, os.Symlink(other, filepath.Join(dir, "linked")))
	assert.Empty(t, discover(t, p))
}

func TestExtensionlessCargoConfigWins(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, ".cargo/config.toml", "[registries.corp]\nindex = \"sparse+https://toml.example/index/\"\n")
	put(t, dir, ".cargo/config", "[registries.corp]\nindex = \"sparse+https://plain.example/index/\"\n")
	put(t, dir, "Cargo.toml", "[dependencies]\nint = { version = \"1\", registry = \"corp\" }\n")
	deps := discover(t, p)
	require.Len(t, deps, 1)
	assert.Equal(t, "https://plain.example/index/", *deps[0].Registry)
}

func TestCargoConfigIsReadFromTheWorkspaceRootNotAMember(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", "[workspace]\nmembers = [\"crates/a\"]\n")
	put(t, dir, "crates/a/.cargo/config.toml", "[registries.corp]\nindex = \"sparse+https://member.example/index/\"\n")
	put(t, dir, "crates/a/Cargo.toml", "[dependencies]\nint = { version = \"1\", registry = \"corp\" }\n")
	assert.Empty(
		t,
		discover(t, p),
		"Cargo run from the root never reads a member's config, so the registry is unknown to it",
	)

	put(t, dir, ".cargo/config.toml", "[registries.corp]\nindex = \"sparse+https://root.example/index/\"\n")
	deps := discover(t, p)
	require.Len(t, deps, 1)
	assert.Equal(t, "https://root.example/index/", *deps[0].Registry)
}

func TestBuiltInCratesIoRegistryIsTheDefault(t *testing.T) {
	p, dir := newPlugin(t, nil)
	put(t, dir, "Cargo.toml", "[dependencies]\nserde = { version = \"1\", registry = \"crates-io\" }\n")
	deps := discover(t, p)
	require.Len(t, deps, 1)
	assert.Nil(t, deps[0].Registry)
}
