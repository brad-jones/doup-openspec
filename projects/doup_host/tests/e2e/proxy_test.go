package e2e

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func countImage(images []string, image string) int {
	n := 0
	for _, i := range images {
		if i == image {
			n++
		}
	}
	return n
}

// Scenarios: Started once, & Default image (of version 0.0.0-dev, the locally built one).
func TestProxyStartedOnce(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, &doupconfig.DoupBotConfigFile{Network: doupconfig.BotNetwork{Deny: []string{u.ip}}})
	var containers []*douphost.EcosystemContainer
	for _, name := range []string{"a", "b"} {
		e := w.ecosystem(t, douphost.PluginSpec{Name: name, Network: u.allowing()})
		containers = append(containers, startEco(t, e, douphost.Workspace{Dir: workspace(t), ReadOnly: true}))
	}
	assert.Equal(t, 1, countImage(running(t, w.rt), proxyImage), "one proxy, of the default image")

	// Initialized with the bot-wide rules, which deny the upstream whatever the plugin allows.
	reply := mustDo(t, containers[0], cmd{"cmd": "fetch", "url": u.url("/denied")})
	assert.True(t, strings.HasPrefix(reply, "403\n"), reply)
	assert.Empty(t, u.requests("/denied"))
}

// Scenario: Not needed.
func TestProxyNotNeeded(t *testing.T) {
	w := newWorld(t, nil)
	for _, name := range []string{"a", "b"} {
		e := w.ecosystem(t, douphost.PluginSpec{Name: name, Network: offline})
		startEco(t, e, douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	}
	images := running(t, w.rt)
	assert.Len(t, images, 2)
	assert.Zero(t, countImage(images, proxyImage))
}

// Scenario: Configured image.
func TestProxyConfiguredImage(t *testing.T) {
	requireProxyImage(t)
	const configured = "doup-host-test/proxy:configured"
	require.NoError(t, exec.Command("docker", "tag", proxyImage, configured).Run())
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", configured).Run() })

	w := newWorld(t, &doupconfig.DoupBotConfigFile{Proxy: doupconfig.ProxyConfig{Image: configured}})
	w.ecosystem(t, douphost.PluginSpec{Name: "p"})
	images := running(t, w.rt)
	assert.Equal(t, 1, countImage(images, configured))
	assert.Zero(t, countImage(images, proxyImage))
}

// Scenarios: Locked image & Another image pinned.
func TestProxyImageOfAPluginSpec(t *testing.T) {
	requireProxyImage(t)
	const first, second = "doup-host-test/proxy:first", "doup-host-test/proxy:second"
	for _, tag := range []string{first, second} {
		require.NoError(t, exec.Command("docker", "tag", proxyImage, tag).Run())
		t.Cleanup(func() { _ = exec.Command("docker", "rmi", tag).Run() })
	}

	w := newWorld(t, &doupconfig.DoupBotConfigFile{Proxy: doupconfig.ProxyConfig{Image: "doup-host-test/proxy:unused"}})
	w.ecosystem(t, douphost.PluginSpec{Name: "a", ProxyImage: first})
	w.ecosystem(t, douphost.PluginSpec{Name: "b", ProxyImage: second})
	images := running(t, w.rt)
	assert.Equal(t, 1, countImage(images, first), "the first plugin's image runs")
	assert.Zero(t, countImage(images, second), "there is only one proxy")
}

// Scenario: Reused.
func TestProxyCacheReused(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	cacheDir := t.TempDir()
	for run := range 2 {
		w := newWorld(t, nil, func(o *douphost.Options) { o.CacheDir = cacheDir })
		c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: u.allowing()}),
			douphost.Workspace{Dir: workspace(t), ReadOnly: true})
		reply := mustDo(t, c, cmd{"cmd": "fetch", "url": u.url("/cached")})
		assert.Equal(t, "200\nhello from /cached", reply, "run %d", run)
		require.NoError(t, w.host.Close(context.Background()))
	}
	assert.Len(t, u.requests("/cached"), 1, "the second run was answered from the cache")
}

// Scenario: Proxy gone.
func TestProxyGone(t *testing.T) {
	requireProxyImage(t)
	w := newWorld(t, nil)
	w.ecosystem(t, douphost.PluginSpec{Name: "a"})
	gateway := docker(t, "ps", "-q", "--filter", "label="+doupsandbox.SessionLabel+"="+w.rt.Session(),
		"--filter", "ancestor="+proxyImage)
	require.Len(t, gateway, 1)
	docker(t, "kill", gateway[0])

	_, err := w.host.LoadEcosystem(timeout(t, time.Minute), douphost.PluginSpec{Name: "b", Image: ecosystemImage})
	var proxyErr *douphost.ProxyError
	require.ErrorAs(t, err, &proxyErr)
	assert.NotZero(t, proxyErr.ExitCode)

	// Remembered, so a broken proxy is only tried once.
	_, err = w.host.LoadEcosystem(timeout(t, time.Minute), douphost.PluginSpec{Name: "c", Image: ecosystemImage})
	require.ErrorAs(t, err, &proxyErr)
	w.logs.wait(t, func(r record) bool { return r.Message == "the proxy exited" })
}
