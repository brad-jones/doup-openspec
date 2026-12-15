package src

import (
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
