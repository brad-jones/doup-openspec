package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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

// Scenario: Script plugin.
func TestResolveScriptPlugin(t *testing.T) {
	_, err := Resolve(&doupconfig.DoupRepoPlugin{Use: "./.doup/ecosystems/apm.ts"}, nil)
	var unsupported *UnsupportedPluginError
	require.ErrorAs(t, err, &unsupported)
	assert.Equal(t, "apm", unsupported.Plugin)
	assert.Contains(t, err.Error(), "apm")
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
	_, err := resolveUnlocked(t.Context(), &doupconfig.DoupRepoPlugin{Use: "./.doup/ecosystems/apm.ts"}, nil,
		images.lookup)
	var unsupported *UnsupportedPluginError
	require.ErrorAs(t, err, &unsupported)
	assert.Empty(t, images.lookups)
}

// Scenario: Locked proxy image.
func TestResolveProxyLocked(t *testing.T) {
	ref, err := doupconfig.ParseProxyRef("ghcr.io/acme/proxy@^1")
	require.NoError(t, err)
	var lock doupconfig.DoupLockFile
	require.NoError(t, lock.SetProxy(ref, doupconfig.LockedVersion{Tag: "1.2.3", Digest: digest}))

	image, err := ResolveProxy("ghcr.io/acme/proxy@^1", &lock)
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io/acme/proxy@"+digest, image)

	_, err = ResolveProxy("ghcr.io/acme/proxy@^2", &lock)
	var notLocked *ProxyNotLockedError
	require.ErrorAs(t, err, &notLocked)
	assert.Contains(t, err.Error(), "doup lock")
}

// Scenario: Default proxy image.
func TestResolveProxyDefaultsToTheOfficialImage(t *testing.T) {
	ref, err := doupconfig.ParseProxyRef("")
	require.NoError(t, err)
	var lock doupconfig.DoupLockFile
	require.NoError(t, lock.SetProxy(ref, doupconfig.LockedVersion{Digest: digest}))

	image, err := ResolveProxy("", &lock)
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io/brad-jones/doup-openspec/proxy@"+digest, image)

	_, err = ResolveProxy("", nil)
	var notLocked *ProxyNotLockedError
	require.ErrorAs(t, err, &notLocked)
	assert.Contains(t, err.Error(), "ghcr.io/brad-jones/doup-openspec/proxy:latest")
}

// Scenario: Pinned proxy image.
func TestResolveProxyPinnedDigest(t *testing.T) {
	image, err := ResolveProxy("ghcr.io/acme/proxy@"+digest, nil)
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io/acme/proxy@"+digest, image)
}

func TestResolveProxyRefusesAnInvalidImage(t *testing.T) {
	_, err := ResolveProxy("proxy", nil)
	var invalid *doupconfig.InvalidPluginRefError
	require.ErrorAs(t, err, &invalid)
}

// Scenario: Locally built proxy image.
func TestResolveProxyUnlocked(t *testing.T) {
	images := &fakeLocalImages{images: map[string]string{"ghcr.io/acme/proxy:dev": localID}}

	image, err := resolveProxyUnlocked(t.Context(), "ghcr.io/acme/proxy:dev", nil, images.lookup)
	require.NoError(t, err)
	assert.Equal(t, localID, image)

	_, err = resolveProxyUnlocked(t.Context(), "ghcr.io/acme/proxy:other", nil, images.lookup)
	var notLocked *ProxyNotLockedError
	require.ErrorAs(t, err, &notLocked)

	images.lookups = nil
	_, err = resolveProxyUnlocked(t.Context(), "ghcr.io/acme/proxy@^1", nil, images.lookup)
	require.ErrorAs(t, err, &notLocked)
	assert.Empty(t, images.lookups, "a range is never a local image")
}
