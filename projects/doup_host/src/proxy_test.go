package src

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var proxyNetwork = netip.MustParsePrefix("10.99.0.1/24")

// inProcessProxy serves a real proxy over net.Pipe & connects h to it, as the gateway's stdio would.
func inProcessProxy(t *testing.T, h *Host) (*doupproxy.ExportsClient, []byte) {
	t.Helper()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := uint16(free.Addr().(*net.TCPAddr).Port) //nolint:gosec
	require.NoError(t, free.Close())

	proxy, err := doupproxy.New(doupproxy.Options{
		CacheDir: t.TempDir(), Port: port, Stderr: io.Discard,
		Interfaces: func() ([]netip.Prefix, error) { return []netip.Prefix{proxyNetwork}, nil },
	})
	require.NoError(t, err)
	hostEnd, proxyEnd := net.Pipe()
	served := make(chan error, 1)
	go func() { served <- proxy.Serve(proxyEnd) }()

	conn, client, caPEM, err := h.connectProxy(t.Context(), hostEnd)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = conn.Close()
		assert.NoError(t, <-served)
	})
	return client, caPEM
}

func TestInitializeParams(t *testing.T) {
	cases := map[string]struct {
		proxy doupconfig.ProxyConfig
		want  *doupproxy.CacheLimits
	}{
		"cache on by default": {want: &doupproxy.CacheLimits{
			MaxSize: int64(doupconfig.DefaultCacheMaxSize), MaxEntrySize: int64(doupconfig.DefaultCacheMaxEntrySize),
		}},
		"cache limits": {
			proxy: doupconfig.ProxyConfig{Cache: doupconfig.ProxyCache{MaxSize: 10, MaxEntrySize: 5}},
			want:  &doupproxy.CacheLimits{MaxSize: 10, MaxEntrySize: 5},
		},
		"cache off": {proxy: doupconfig.ProxyConfig{Cache: doupconfig.ProxyCache{Off: true}}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := testHost(t, &doupconfig.DoupBotConfigFile{
				Proxy: tc.proxy, Network: doupconfig.BotNetwork{Deny: []string{"evil.example"}},
			}, nil)
			params := h.initializeParams()
			assert.Equal(t, tc.want, params.Cache)
			assert.Equal(t, doupproxy.Rules{}, params.Network.Allow, "never null")
			assert.Equal(t, doupproxy.Rules{"evil.example"}, params.Network.Deny)

			client, caPEM := inProcessProxy(t, h)
			assert.Contains(t, string(caPEM), "BEGIN CERTIFICATE")
			stats, err := client.CacheStats(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tc.want != nil, stats.Enabled)
		})
	}
}

// A session made by sessionFor is accepted by the real proxy, with a placeholder per secret.
func TestSessionOpensOnTheProxy(t *testing.T) {
	bot := &doupconfig.DoupBotConfigFile{Secrets: doupconfig.BotSecrets{
		"github_token": {Value: "ghp_secret", Hosts: []string{"api.github.com"}},
		"npm_token":    {Value: "npm_secret", Hosts: []string{"registry.npmjs.org"}},
	}}
	h := testHost(t, bot, nil)
	client, _ := inProcessProxy(t, h)
	spec := PluginSpec{Name: "p", With: map[string]any{"token": "${secret:github_token}"}}

	opened, err := client.SessionsOpen(t.Context(), doupproxy.SessionsOpenParams{
		Session: sessionFor("p-1", proxyNetwork, spec, bot, []string{"github_token"}),
	})
	require.NoError(t, err)
	assert.Len(t, opened.Placeholders, 1)
	assert.NotEqual(t, "ghp_secret", opened.Placeholders["github_token"])
	require.NoError(t, client.SessionsClose(t.Context(), doupproxy.SessionsCloseParams{ID: "p-1"}))
}

func TestRequestReportLevels(t *testing.T) {
	logger, records := newCapture()
	h := testHost(t, nil, logger)
	h.sessions.Store("npm-1", "npm")
	imports := &proxyImports{h: h}
	reason := "not allowed"
	for _, decision := range []doupproxy.RequestReportDecision{
		doupproxy.RequestReportDecisionAllowed, doupproxy.RequestReportDecisionDenied, doupproxy.RequestReportDecisionError,
	} {
		require.NoError(t, imports.HostRequest(t.Context(), doupproxy.HostRequestParams{Report: doupproxy.RequestReport{
			SessionID: "npm-1", Method: "GET", URL: "https://example.com/", Decision: decision, Reason: &reason,
		}}))
	}
	got := records.all()
	require.Len(t, got, 3)
	assert.Equal(t, []slog.Level{slog.LevelDebug, slog.LevelWarn, slog.LevelWarn},
		[]slog.Level{got[0].level, got[1].level, got[2].level})
	assert.Equal(t, "npm", got[1].attrs["plugin"])
	assert.Equal(t, "GET", got[1].attrs["method"])
	assert.Equal(t, "https://example.com/", got[1].attrs["url"])
	assert.Equal(t, "not allowed", got[1].attrs["reason"])
}

func TestProxyLog(t *testing.T) {
	logger, records := newCapture()
	imports := &proxyImports{h: testHost(t, nil, logger)}
	require.NoError(t, imports.HostLog(t.Context(), doupproxy.HostLogParams{
		Level: "warn", Message: "cache full", Attributes: map[string]any{"size": 3.0},
	}))
	r := records.all()[0]
	assert.Equal(t, slog.LevelWarn, r.level)
	assert.Equal(t, map[string]any{"size": 3.0, "component": "proxy"}, r.attrs)
}

// Every error returned to the proxy is a *doupjsonrpc.Error with a safe message.
func TestIDTokenErrorsAreSafe(t *testing.T) {
	for name, source := range map[string]func(context.Context, string) (string, error){
		"no source": func(context.Context, string) (string, error) { return "", ErrNoIDTokenSource },
		"failure": func(context.Context, string) (string, error) {
			return "", errors.New("token eyJ.leaked.sig was rejected")
		},
		"empty": func(context.Context, string) (string, error) { return "", nil },
	} {
		t.Run(name, func(t *testing.T) {
			logger, records := newCapture()
			h := testHost(t, nil, logger)
			h.opts.IDToken = source
			_, err := (&proxyImports{h: h}).HostIDToken(t.Context(), doupproxy.HostIDTokenParams{Audience: "aud"})
			var rpcErr *doupjsonrpc.Error
			require.ErrorAs(t, err, &rpcErr)
			assert.NotContains(t, rpcErr.Message, "eyJ")
			if name == "no source" {
				assert.Equal(t, "no ID token source is available", rpcErr.Message)
			}
			for _, r := range records.all() {
				assert.NotContains(t, r.message, "eyJ")
				for _, v := range r.attrs {
					assert.NotContains(t, fmt.Sprint(v), "eyJ", "a caller's source's error isn't logged")
				}
			}
		})
	}

	// The built-in source's errors never hold a token, so they are logged.
	logger, records := newCapture()
	h := testHost(t, nil, logger)
	h.builtinIDToken = true
	h.opts.IDToken = func(context.Context, string) (string, error) {
		return "", errors.New("GitHub Actions' ID token endpoint answered 403 Forbidden")
	}
	_, err := (&proxyImports{h: h}).HostIDToken(t.Context(), doupproxy.HostIDTokenParams{Audience: "aud"})
	require.Error(t, err)
	assert.Equal(t, "GitHub Actions' ID token endpoint answered 403 Forbidden", records.all()[0].attrs["error"])

	h = testHost(t, nil, nil)
	h.opts.IDToken = func(_ context.Context, audience string) (string, error) { return "token-for-" + audience, nil }
	token, err := (&proxyImports{h: h}).HostIDToken(t.Context(), doupproxy.HostIDTokenParams{Audience: "aud"})
	require.NoError(t, err)
	assert.Equal(t, "token-for-aud", token)
}

func TestProxyImage(t *testing.T) {
	h := testHost(t, nil, nil)
	assert.Equal(t, "ghcr.io/brad-jones/doup-openspec/proxy:1.2.3", h.proxyImage())
	h.bot.Proxy.Image = "ghcr.io/acme/doup-proxy:9"
	assert.Equal(t, "ghcr.io/acme/doup-proxy:9", h.proxyImage())
}

func TestProxyImagePinnedByDigest(t *testing.T) {
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	old := proxyDigest
	t.Cleanup(func() { proxyDigest = old })
	proxyDigest = digest

	h := testHost(t, nil, nil)
	assert.Equal(t, "ghcr.io/brad-jones/doup-openspec/proxy@"+digest, h.proxyImage())
	h.bot.Proxy.Image = "ghcr.io/acme/doup-proxy:9"
	assert.Equal(t, "ghcr.io/acme/doup-proxy:9", h.proxyImage())
}
