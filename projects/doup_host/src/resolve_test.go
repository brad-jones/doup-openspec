package src

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// Scenario: Locked range.
func TestResolveLockedRange(t *testing.T) {
	plugin := &doupconfig.DoupRepoPlugin{Use: "bun@^0.1", With: map[string]any{"a": "b"}}
	var lock doupconfig.DoupLockFile
	require.NoError(t, lock.Insert(plugin.Reference(), doupconfig.LockedVersion{
		Requirement: "^0.1", Tag: "0.1.3", Digest: digest,
	}))

	spec, err := Resolve(plugin, &lock)
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io/brad-jones/doup-openspec/ecosystem-bun@"+digest, spec.Image)
	assert.Equal(t, "bun", spec.Name)
	assert.Equal(t, map[string]any{"a": "b"}, spec.With)
}

// Scenario: Pinned digest.
func TestResolvePinnedDigest(t *testing.T) {
	spec, err := Resolve(&doupconfig.DoupRepoPlugin{Use: "ghcr.io/acme/doup-npm@" + digest}, nil)
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io/acme/doup-npm@"+digest, spec.Image)
}

// Scenario: Not locked.
func TestResolveNotLocked(t *testing.T) {
	plugin := &doupconfig.DoupRepoPlugin{Use: "ghcr.io/acme/doup-npm:1.2.3"}
	for name, lock := range map[string]*doupconfig.DoupLockFile{"no lock file": nil, "no entry": {}} {
		t.Run(name, func(t *testing.T) {
			_, err := Resolve(plugin, lock)
			var notLocked *NotLockedError
			require.ErrorAs(t, err, &notLocked)
			assert.Equal(t, "acme-doup-npm", notLocked.Plugin)
			assert.Contains(t, err.Error(), "acme-doup-npm")
			assert.Contains(t, err.Error(), "doup lock")
		})
	}
}

// scriptPlugin loads a repo config in a temp repo whose only ecosystem is the script use, with files written beside it,
// so the plugin's script path is resolved as loading a config resolves it.
func scriptPlugin(t *testing.T, use string, files map[string]string) *doupconfig.DoupRepoPlugin {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	files["doup.yaml"] = "platform: { use: github@^0.1 }\necosystems:\n  - use: " + use + "\n"
	for name, content := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	loaded, err := doupconfig.Load[doupconfig.DoupRepoConfigFile](
		doupconfig.WithStartDir(dir),
		doupconfig.WithEnviron(nil),
	)
	require.NoError(t, err)
	return &loaded.Merged.Ecosystems[0]
}

// Scenario: Ecosystem script, & a script is identified by its content.
func TestResolveTypeScriptScript(t *testing.T) {
	source := "console.log('hi');\n"
	plugin := scriptPlugin(t, "./.doup/ecosystems/tools.ts", map[string]string{".doup/ecosystems/tools.ts": source})
	spec, err := Resolve(plugin, nil)
	require.NoError(t, err, "a script is never locked")
	sum := sha256.Sum256([]byte(source))
	assert.Equal(t, "sha256:"+hex.EncodeToString(sum[:]), spec.Digest)
	assert.Equal(t, "tools", spec.Name)
	assert.Empty(t, spec.Image, "the runtime image is picked as the plugin is loaded")
	require.NotNil(t, spec.Script)
	assert.Equal(t, "tools.ts", spec.Script.File)
	assert.Equal(t, []byte(source), spec.Script.Source)
	assert.Equal(t, doupconfig.LanguageTypeScript, spec.Script.Language)

	// Moved but unchanged, the digest is the same.
	moved := scriptPlugin(t, "./elsewhere/tools.mjs", map[string]string{"elsewhere/tools.mjs": source})
	movedSpec, err := Resolve(moved, nil)
	require.NoError(t, err)
	assert.Equal(t, spec.Digest, movedSpec.Digest)
}

// A symlinked script keeps the name `use` gives it, whose extension says how it is loaded.
func TestResolveSymlinkedScriptKeepsItsName(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "real"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "real", "plugin.js"), []byte("const a: number = 1;\n"), 0o644))
	require.NoError(t, os.Symlink(filepath.Join("real", "plugin.js"), filepath.Join(dir, "plugin.ts")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"),
		[]byte("platform: { use: github@^0.1 }\necosystems:\n  - use: ./plugin.ts\n"), 0o644))
	loaded, err := doupconfig.Load[doupconfig.DoupRepoConfigFile](doupconfig.WithStartDir(dir),
		doupconfig.WithEnviron(nil))
	require.NoError(t, err)

	spec, err := Resolve(&loaded.Merged.Ecosystems[0], nil)
	require.NoError(t, err)
	assert.Equal(t, "plugin.ts", spec.Script.File)
	assert.Equal(t, []byte("const a: number = 1;\n"), spec.Script.Source, "the symlink's target is read")
}

// Scenario: Edited script.
func TestResolveScriptDigestFollowsContent(t *testing.T) {
	a, err := Resolve(scriptPlugin(t, "./a.ts", map[string]string{"a.ts": "a"}), nil)
	require.NoError(t, err)
	b, err := Resolve(scriptPlugin(t, "./a.ts", map[string]string{"a.ts": "b"}), nil)
	require.NoError(t, err)
	assert.NotEqual(t, a.Digest, b.Digest)
}

// Scenario: Python script.
func TestResolvePythonScript(t *testing.T) {
	plugin := scriptPlugin(t, "./.doup/ecosystems/custom.py", map[string]string{".doup/ecosystems/custom.py": "x"})
	_, err := Resolve(plugin, nil)
	var unsupported *UnsupportedPluginError
	require.ErrorAs(t, err, &unsupported)
	assert.Equal(t, "custom", unsupported.Plugin)
	assert.Contains(t, err.Error(), "Python script plugins are not supported yet")
}

func TestResolveRefusesUnresolvedScripts(t *testing.T) {
	_, err := Resolve(&doupconfig.DoupRepoPlugin{Use: "./.doup/ecosystems/apm.ts"}, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"./.doup/ecosystems/apm.ts"`)
	assert.Contains(t, err.Error(), `"apm"`)
	assert.Contains(t, err.Error(), "isn't resolved")
}

func TestResolveRefusesUnreadableScripts(t *testing.T) {
	plugin := scriptPlugin(t, "./gone.ts", map[string]string{"gone.ts": "x"})
	require.NoError(t, os.Remove(plugin.Reference().Script.Path))
	_, err := Resolve(plugin, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"gone"`)
	assert.Contains(t, err.Error(), "gone.ts")
}

func TestResolveUnlockedPassesScriptsThrough(t *testing.T) {
	plugin := scriptPlugin(t, "./a.ts", map[string]string{"a.ts": "a"})
	spec, err := resolveUnlocked(context.Background(), plugin, nil,
		func(context.Context, string) (string, bool, error) { panic("a script has no image to look up") })
	require.NoError(t, err)
	assert.NotNil(t, spec.Script)
}

func TestPluginSpecLogValueRedactsWith(t *testing.T) {
	var out strings.Builder
	logger := slog.New(slog.NewTextHandler(&out, nil))
	logger.Info("loading", "spec", PluginSpec{Name: "npm", Image: "x", With: map[string]any{"token": "s3cret"}})
	assert.NotContains(t, out.String(), "s3cret")
	assert.Contains(t, out.String(), "spec.name=npm")
}

func TestPluginErrorIs(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", &PluginError{Kind: KindNotFound, Code: -32023})
	assert.ErrorIs(t, err, doupplugin.ErrNotFound)
	assert.False(t, errors.Is(err, doupplugin.ErrIo))
	assert.False(t, IsUnsupported(err))
	assert.True(t, IsUnsupported(fmt.Errorf("x: %w", &PluginError{Kind: KindUnsupported})))
}

func TestResolveGivesTheDigest(t *testing.T) {
	spec, err := Resolve(&doupconfig.DoupRepoPlugin{Use: "ghcr.io/acme/doup-npm@" + digest}, nil)
	require.NoError(t, err)
	assert.Equal(t, digest, spec.Digest)
}

// fakeLocalImages is a localImageFunc over the images a runtime has, recording every lookup.
type fakeLocalImages struct {
	images  map[string]string
	lookups []string
}

func (f *fakeLocalImages) lookup(_ context.Context, ref string) (string, bool, error) {
	f.lookups = append(f.lookups, ref)
	id, ok := f.images[ref]
	return id, ok, nil
}

const localID = "sha256:abababababababababababababababababababababababababababababababab"

// Scenario: Locally built image.
func TestResolveUnlockedRunsALocalImage(t *testing.T) {
	images := &fakeLocalImages{images: map[string]string{"ghcr.io/acme/doup-npm:dev": localID}}
	plugin := &doupconfig.DoupRepoPlugin{Use: "ghcr.io/acme/doup-npm:dev", With: map[string]any{"a": "b"}}

	spec, err := resolveUnlocked(t.Context(), plugin, nil, images.lookup)
	require.NoError(t, err)
	assert.Equal(t, localID, spec.Image)
	assert.Equal(t, localID, spec.Digest)
	assert.Equal(t, "acme-doup-npm", spec.Name)
	assert.Equal(t, map[string]any{"a": "b"}, spec.With)
}

// Scenario: Tag not present.
func TestResolveUnlockedWithoutTheImage(t *testing.T) {
	images := &fakeLocalImages{}
	_, err := resolveUnlocked(t.Context(), &doupconfig.DoupRepoPlugin{Use: "ghcr.io/acme/doup-npm:dev"}, nil,
		images.lookup)
	var notLocked *NotLockedError
	require.ErrorAs(t, err, &notLocked)
	assert.Equal(t, []string{"ghcr.io/acme/doup-npm:dev"}, images.lookups)
}

// Scenario: Range without a lock.
func TestResolveUnlockedRefusesARange(t *testing.T) {
	images := &fakeLocalImages{}
	_, err := resolveUnlocked(t.Context(), &doupconfig.DoupRepoPlugin{Use: "ghcr.io/acme/doup-npm@^1"}, nil,
		images.lookup)
	var notLocked *NotLockedError
	require.ErrorAs(t, err, &notLocked)
	assert.Empty(t, images.lookups)
}

// Scenario: Locked plugin with the opt-in.
func TestResolveUnlockedPrefersTheLock(t *testing.T) {
	plugin := &doupconfig.DoupRepoPlugin{Use: "ghcr.io/acme/doup-npm:dev"}
	var lock doupconfig.DoupLockFile
	require.NoError(t, lock.Insert(plugin.Reference(), doupconfig.LockedVersion{Tag: "dev", Digest: digest}))
	images := &fakeLocalImages{images: map[string]string{"ghcr.io/acme/doup-npm:dev": localID}}

	spec, err := resolveUnlocked(t.Context(), plugin, &lock, images.lookup)
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io/acme/doup-npm@"+digest, spec.Image)
	assert.Empty(t, images.lookups)
}

func TestResolveUnlockedKeepsOtherErrors(t *testing.T) {
	images := &fakeLocalImages{}
	_, err := resolveUnlocked(t.Context(), &doupconfig.DoupRepoPlugin{Use: "./.doup/ecosystems/apm.py"}, nil,
		images.lookup)
	var unsupported *UnsupportedPluginError
	require.ErrorAs(t, err, &unsupported)
	assert.Empty(t, images.lookups)
}
