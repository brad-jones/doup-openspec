package src

import (
	"context"
	"errors"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnlyLockedPluginsResolveWithoutTheOptIn(t *testing.T) {
	called := false
	unlocked := func(context.Context, *doupconfig.DoupRepoPlugin, *doupconfig.DoupLockFile,
	) (douphost.PluginSpec, error) {
		called = true
		return douphost.PluginSpec{Digest: "local"}, nil
	}
	plugin := &doupconfig.DoupRepoPlugin{Use: "ghcr.io/acme/doup-npm:1"}
	var lock doupconfig.DoupLockFile
	require.NoError(t, lock.Insert(plugin.Reference(), doupconfig.LockedVersion{Tag: "1", Digest: digestA}))

	resolve := chooseResolve(false, unlocked)
	spec, err := resolve(t.Context(), plugin, &lock)
	require.NoError(t, err)
	assert.Equal(t, digestA, spec.Digest)
	assert.Equal(t, "ghcr.io/acme/doup-npm@"+digestA, spec.Image)
	_, err = resolve(t.Context(), plugin, nil)
	var notLocked *douphost.NotLockedError
	require.ErrorAs(t, err, &notLocked)
	assert.False(t, called)

	spec, err = chooseResolve(true, unlocked)(t.Context(), plugin, nil)
	require.NoError(t, err)
	assert.True(t, called)
	assert.Equal(t, "local", spec.Digest)
}

func TestIsUnsupported(t *testing.T) {
	assert.True(t, isUnsupported(doupplugin.NewError(doupplugin.ErrUnsupported, "nope", nil)))
	assert.True(t, isUnsupported(&douphost.PluginError{Kind: douphost.KindUnsupported}))
	assert.False(t, isUnsupported(doupplugin.NewError(doupplugin.ErrHTTP, "nope", nil)))
	assert.False(t, isUnsupported(errors.New("nope")))
}

func TestOnlyALockedProxyResolvesWithoutTheOptIn(t *testing.T) {
	called := false
	unlocked := func(context.Context, string, *doupconfig.DoupLockFile) (string, error) {
		called = true
		return "local", nil
	}
	ref, err := doupconfig.ParseProxyRef("ghcr.io/acme/proxy:1")
	require.NoError(t, err)
	var lock doupconfig.DoupLockFile
	require.NoError(t, lock.SetProxy(ref, doupconfig.LockedVersion{Tag: "1", Digest: digestA}))

	resolve := chooseResolveProxy(false, unlocked)
	image, err := resolve(t.Context(), "ghcr.io/acme/proxy:1", &lock)
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io/acme/proxy@"+digestA, image)
	_, err = resolve(t.Context(), "ghcr.io/acme/proxy:1", nil)
	var notLocked *douphost.ProxyNotLockedError
	require.ErrorAs(t, err, &notLocked)
	assert.False(t, called)

	image, err = chooseResolveProxy(true, unlocked)(t.Context(), "ghcr.io/acme/proxy:1", nil)
	require.NoError(t, err)
	assert.True(t, called)
	assert.Equal(t, "local", image)
}

func TestAPluginThatNeverReachesTheProxyNeedsNoLockedProxy(t *testing.T) {
	resolveProxy := func(context.Context, string, *doupconfig.DoupLockFile) (string, error) {
		return "proxy@" + digestA, nil
	}
	loader := &hostLoader{
		bot: &doupconfig.DoupBotConfigFile{},
		resolve: func(_ context.Context, plugin *doupconfig.DoupRepoPlugin, _ *doupconfig.DoupLockFile,
		) (douphost.PluginSpec, error) {
			return douphost.PluginSpec{Name: plugin.Name(), Network: plugin.Network}, nil
		},
		resolveProxy: resolveProxy,
	}

	spec, err := loader.resolveSpec(t.Context(), &doupconfig.DoupRepoPlugin{Use: "go"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "proxy@"+digestA, spec.ProxyImage)

	spec, err = loader.resolveSpec(t.Context(),
		&doupconfig.DoupRepoPlugin{Use: "go", Network: &doupconfig.PluginNetwork{Disabled: true}}, nil)
	require.NoError(t, err)
	assert.Empty(t, spec.ProxyImage)

	loader.bot = &doupconfig.DoupBotConfigFile{Proxy: doupconfig.ProxyConfig{Disabled: true}}
	spec, err = loader.resolveSpec(t.Context(), &doupconfig.DoupRepoPlugin{Use: "go"}, nil)
	require.NoError(t, err)
	assert.Empty(t, spec.ProxyImage)
}
