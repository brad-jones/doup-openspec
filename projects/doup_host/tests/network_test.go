package tests

import (
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const realToken = "ghp_0123456789abcdefghijklmnopqrstuvwxyz"

// botWithToken is a bot config with the secret github_token, sent only to the upstream.
func botWithToken(u *upstream) *doupconfig.DoupBotConfigFile {
	return &doupconfig.DoupBotConfigFile{Secrets: doupconfig.BotSecrets{
		"github_token": {Value: realToken, Hosts: []string{u.ip}},
		"npm_token":    {Value: "npm_unreferenced", Hosts: []string{u.ip}},
	}}
}

// Scenario: Plugin rules enforced.
func TestPluginRulesEnforced(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "npm", Network: &doupconfig.PluginNetwork{
		Allow: []string{"registry.npmjs.org"},
	}}), douphost.Workspace{Dir: workspace(t), ReadOnly: true})

	reply := mustDo(t, c, cmd{"cmd": "fetch", "url": u.url("/x")})
	assert.True(t, strings.HasPrefix(reply, "403\n"), reply)
	assert.Greater(t, len(reply), len("403\n"), "the response gives the reason")
	assert.Empty(t, u.requests("/x"))
	denied := w.logs.wait(t, func(r record) bool { return r.Message == "plugin request" && r.Attrs["plugin"] == "npm" })
	assert.Equal(t, "denied", denied.Attrs["decision"])
	assert.NotEmpty(t, denied.Attrs["reason"])
}

// Scenario: Plugin opts out of the cache.
func TestPluginOptsOutOfTheCache(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, nil)
	off := false
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: &doupconfig.PluginNetwork{
		Allow: []string{u.ip}, Cache: &off,
	}}), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	for range 2 {
		assert.Equal(t, "200\nhello from /nocache", mustDo(t, c, cmd{"cmd": "fetch", "url": u.url("/nocache")}))
	}
	assert.Len(t, u.requests("/nocache"), 2, "both went upstream")
}

// Scenario: Placeholder swapped on the way out, & Unreferenced secret.
func TestPlaceholderSwappedOnTheWayOut(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, botWithToken(u))
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: u.allowing(), With: map[string]any{
		"token": "${secret:github_token}",
	}}), douphost.Workspace{Dir: workspace(t), ReadOnly: true})

	placeholder := mustDo(t, c, cmd{"cmd": "env", "name": "TOKEN"})
	assert.NotEqual(t, realToken, placeholder)
	assert.NotEmpty(t, placeholder)
	assert.Equal(t, "200\nhello from /auth",
		mustDo(t, c, cmd{"cmd": "fetch", "url": u.url("/auth"), "header": "Authorization", "name": "TOKEN"}))
	require.Len(t, u.requests("/auth"), 1)
	assert.Equal(t, realToken, u.requests("/auth")[0].Get("Authorization"))
	assert.NotContains(t, mustDo(t, c, cmd{"cmd": "environ"}), "npm_unreferenced")
}

// Scenario: HTTPS through the proxy. The upstream can't be verified by the proxy, which answers for it: that the
// plugin gets an HTTP answer at all shows its standard client trusted the proxy's certificate.
func TestHTTPSThroughTheProxy(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: u.allowing()}),
		douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	reply, err := do(t, c, cmd{"cmd": "fetch", "url": "https://" + u.addr + "/tls"})
	require.NoError(t, err, "the plugin trusted the proxy's certificate")
	assert.Regexp(t, `^5\d\d\n`, reply)
	report := w.logs.wait(t, func(r record) bool { return r.Message == "plugin request" })
	assert.Equal(t, "https://"+u.addr+"/tls", report.Attrs["url"], "the request went through the proxy")
}

// Scenario: Offline plugin.
func TestOfflinePlugin(t *testing.T) {
	u := newUpstream(t)
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}),
		douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	assert.NotEqual(t, "ok", mustDo(t, c, cmd{"cmd": "connect", "url": u.addr}))
	assert.NotEqual(t, "ok", mustDo(t, c, cmd{"cmd": "connect", "url": "1.1.1.1:443"}))
	env := mustDo(t, c, cmd{"cmd": "environ"})
	assert.NotContains(t, env, "HTTPS_PROXY")
	assert.NotContains(t, env, "SSL_CERT_FILE")
	assert.Zero(t, countImage(running(t, w.rt), proxyImage))
}

// Scenario: Direct plugin.
func TestDirectPlugin(t *testing.T) {
	u := newUpstream(t)
	bot := botWithToken(u)
	bot.Proxy.Disabled = true
	w := newWorld(t, bot)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", With: map[string]any{
		"token": "${secret:github_token}",
	}}), douphost.Workspace{Dir: workspace(t), ReadOnly: true})

	assert.Equal(t, realToken, mustDo(t, c, cmd{"cmd": "env", "name": "TOKEN"}))
	assert.Equal(t, "200\nhello from /direct",
		mustDo(t, c, cmd{"cmd": "fetch", "url": u.url("/direct"), "header": "Authorization", "name": "TOKEN"}))
	assert.Equal(t, realToken, u.requests("/direct")[0].Get("Authorization"))
	assert.NotContains(t, mustDo(t, c, cmd{"cmd": "environ"}), "HTTPS_PROXY")
	assert.Zero(t, countImage(running(t, w.rt), proxyImage), "no proxy is started")
}

// Scenario: OIDC without the proxy.
func TestOIDCWithoutTheProxy(t *testing.T) {
	bot := &doupconfig.DoupBotConfigFile{Secrets: doupconfig.BotSecrets{"jfrog": {
		OIDC:  &doupconfig.OIDCCredential{Jfrog: &doupconfig.OIDCJfrog{URL: "https://acme.jfrog.io", ProviderName: "gh"}},
		Hosts: []string{"acme.jfrog.io"},
	}}}
	bot.Proxy.Disabled = true
	w := newWorld(t, bot)
	_, err := w.host.LoadEcosystem(t.Context(), douphost.PluginSpec{
		Name: "p", Image: ecosystemImage, With: map[string]any{"token": "${secret:jfrog}"},
	})
	var oidc *douphost.OIDCNeedsProxyError
	require.ErrorAs(t, err, &oidc)
	assert.Contains(t, err.Error(), `"p"`)
	assert.Contains(t, err.Error(), "jfrog")
	assertNothingLeft(t, w.rt.Session())
}

// Scenario: Same config loaded twice.
func TestSameConfigLoadedTwice(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, botWithToken(u))
	spec := douphost.PluginSpec{Name: "p", Image: ecosystemImage, Network: u.allowing(), With: map[string]any{
		"token": "${secret:github_token}",
	}}

	placeholders := make([]string, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Go(func() {
			e := w.ecosystem(t, spec)
			c := startEco(t, e, douphost.Workspace{Dir: workspace(t), ReadOnly: true})
			placeholders[i] = mustDo(t, c, cmd{"cmd": "env", "name": "TOKEN"})
			// A path per load, as the proxy's shared cache would answer the second request otherwise.
			path := "/twice-" + strconv.Itoa(i)
			mustDo(t, c, cmd{"cmd": "fetch", "url": u.url(path), "header": "Authorization", "name": "TOKEN"})
		})
	}
	wg.Wait()
	assert.NotEqual(t, placeholders[0], placeholders[1], "each session has its own placeholder")
	for i := range 2 {
		requests := u.requests("/twice-" + strconv.Itoa(i))
		require.Len(t, requests, 1)
		assert.Equal(t, realToken, requests[0].Get("Authorization"), "each session holds github_token")
	}
	assert.Equal(t, "${secret:github_token}", spec.With["token"], "the repo config is unchanged")
}

// Scenario: Two plugins.
func TestTwoPlugins(t *testing.T) {
	requireProxyImage(t)
	w := newWorld(t, nil)
	a := startEco(
		t,
		w.ecosystem(t, douphost.PluginSpec{Name: "a"}),
		douphost.Workspace{Dir: workspace(t), ReadOnly: true},
	)
	b := startEco(
		t,
		w.ecosystem(t, douphost.PluginSpec{Name: "b"}),
		douphost.Workspace{Dir: workspace(t), ReadOnly: true},
	)

	addresses := strings.Split(mustDo(t, a, cmd{"cmd": "listen"}), "\n")
	require.NotEmpty(t, addresses)
	for _, ip := range addresses {
		target := net.JoinHostPort(ip, "8080")
		require.Eventually(t, func() bool { return mustDo(t, a, cmd{"cmd": "connect", "url": target}) == "ok" },
			5*time.Second, 100*time.Millisecond, "a reaches itself at %s", target)
		assert.NotEqual(t, "ok", mustDo(t, b, cmd{"cmd": "connect", "url": target}), "b can't reach a at %s", target)
	}
}
