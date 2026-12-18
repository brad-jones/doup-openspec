package tests

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
	"github.com/brad-jones/doup-openspec/projects/doup_proxy/tests/internal/world"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	tokenA = "ghp_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tokenB = "ghp_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func body(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()
	return string(world.Must(io.ReadAll(resp.Body)))
}

// ADR-0006's Confirmation: each connection is attributed to the session of its network, & one with a peer from
// another network is refused.
func TestConnectionsAreAttributedToTheirNetworksSession(t *testing.T) {
	w := world.NewWorld(t, nil)
	port := w.Destination(
		http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(rw, "ok") }),
	)
	w.Open("a", world.Networks[0], nil)
	w.Open("b", world.Networks[1], nil)
	url := fmt.Sprintf("https://api.example.com:%d/", port)

	assert.Equal(t, "ok", body(t, world.Must(w.ClientIn(world.Networks[0]).Get(url))))
	assert.Equal(t, doupproxy.SessionID("a"), w.Host.ReportAfter(t, 0).SessionID)
	assert.Equal(t, "ok", body(t, world.Must(w.ClientIn(world.Networks[1]).Get(url))))
	assert.Equal(t, doupproxy.SessionID("b"), w.Host.ReportAfter(t, 1).SessionID)

	// A peer on a's network connecting to b's address is closed, never served.
	seen := w.Host.Count()
	foreign := w.ClientVia("127.0.1.5", "127.0.2.1:"+strconv.Itoa(int(w.Port)))
	_, err := foreign.Get(url)
	assert.Error(t, err)
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, seen, w.Host.Count())
}

// ADR-0006's Confirmation: a plugin sending another plugin's placeholder sends it as is, never its secret.
func TestAnotherPluginsPlaceholderIsSentAsIs(t *testing.T) {
	w := world.NewWorld(t, nil)
	port := w.Destination(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(rw, r.Header.Get("Authorization"))
	}))
	w.Open("a", world.Networks[0], nil, world.Secret("token", tokenA))
	other := w.Open("b", world.Networks[1], nil, world.Secret("token", tokenB))["token"]

	req := world.Must(http.NewRequest(http.MethodGet, fmt.Sprintf("https://api.example.com:%d/", port), nil))
	req.Header.Set("Authorization", "Bearer "+other)
	assert.Equal(t, "Bearer "+other, body(t, world.Must(w.ClientIn(world.Networks[0]).Do(req))))
}

// ADR-0006's Confirmation: a response to a request carrying session b's secret is only ever served to a session
// holding the same secret.
func TestAnAuthenticatedResponseIsOnlyServedToTheSameSecret(t *testing.T) {
	w := world.NewWorld(t, &doupproxy.CacheLimits{MaxSize: 1 << 30, MaxEntrySize: 1 << 20})
	var calls atomic.Int32
	port := w.Destination(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		rw.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = io.WriteString(rw, "b's repo")
	}))
	placeholders := map[string]string{
		"b": w.Open("b", world.Networks[1], nil, world.Secret("token", tokenB))["token"],
		"a": w.Open("a", world.Networks[0], nil, world.Secret("token", tokenA))["token"],
		"c": w.Open("c", world.Networks[2], nil, world.Secret("token", tokenB))["token"],
	}
	url := fmt.Sprintf("https://api.example.com:%d/repos/o/r", port)
	get := func(network, placeholder string) doupproxy.RequestReportCache {
		seen := w.Host.Count()
		req := world.Must(http.NewRequest(http.MethodGet, url, nil))
		if placeholder != "" {
			req.Header.Set("Authorization", "Bearer "+placeholder)
		}
		assert.Equal(t, "b's repo", body(t, world.Must(w.ClientIn(network).Do(req))))
		return w.Host.ReportAfter(t, seen).Cache
	}

	assert.Equal(t, doupproxy.RequestReportCacheMiss, get(world.Networks[1], placeholders["b"]))
	assert.Equal(t, doupproxy.RequestReportCacheMiss, get(world.Networks[0], ""), "a without the secret")
	assert.Equal(t, doupproxy.RequestReportCacheMiss, get(world.Networks[0], placeholders["a"]), "a with another secret")
	assert.Equal(t, doupproxy.RequestReportCacheHit, get(world.Networks[2], placeholders["c"]), "c with the same secret")
	assert.Equal(t, int32(3), calls.Load())
}

// Scenario: Cleared under a running proxy
func TestAProxyKeepsWorkingWhenItsCacheIsCleared(t *testing.T) {
	w := world.NewWorld(t, &doupproxy.CacheLimits{MaxSize: 1 << 30, MaxEntrySize: 1 << 20})
	var calls atomic.Int32
	port := w.Destination(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		rw.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = io.WriteString(rw, "left-pad")
	}))
	w.Open("a", world.Networks[0], nil)
	url := fmt.Sprintf("https://api.example.com:%d/left-pad", port)
	get := func() doupproxy.RequestReportCache {
		seen := w.Host.Count()
		assert.Equal(t, "left-pad", body(t, world.Must(w.ClientIn(world.Networks[0]).Get(url))))
		return w.Host.ReportAfter(t, seen).Cache
	}

	require.Equal(t, doupproxy.RequestReportCacheMiss, get())
	require.Equal(t, doupproxy.RequestReportCacheHit, get())
	require.NoError(t, doupproxy.ClearCache(w.CacheDir))
	assert.Equal(t, doupproxy.RequestReportCacheMiss, get(), "the first repeat is sent upstream")
	assert.Equal(t, doupproxy.RequestReportCacheHit, get(), "the second is answered from the cache")
	assert.Equal(t, int32(2), calls.Load())
}

// Scenario: Same secret after a clear
func TestAResponseStoredAfterAClearIsServedToTheSameSecretByALaterProxy(t *testing.T) {
	limits := &doupproxy.CacheLimits{MaxSize: 1 << 30, MaxEntrySize: 1 << 20}
	w := world.NewWorld(t, limits)
	var calls atomic.Int32
	port := w.Destination(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		rw.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = io.WriteString(rw, "b's repo")
	}))
	url := fmt.Sprintf("https://api.example.com:%d/repos/o/r", port)
	get := func(w *world.World, placeholder string) doupproxy.RequestReportCache {
		seen := w.Host.Count()
		req := world.Must(http.NewRequest(http.MethodGet, url, nil))
		req.Header.Set("Authorization", "Bearer "+placeholder)
		assert.Equal(t, "b's repo", body(t, world.Must(w.ClientIn(world.Networks[0]).Do(req))))
		return w.Host.ReportAfter(t, seen).Cache
	}

	placeholder := w.Open("a", world.Networks[0], nil, world.Secret("token", tokenB))["token"]
	require.Equal(t, doupproxy.RequestReportCacheMiss, get(w, placeholder))
	require.NoError(t, doupproxy.ClearCache(w.CacheDir))
	require.Equal(t, doupproxy.RequestReportCacheMiss, get(w, placeholder), "stored again after the clear")

	// The later proxy can't reach the destination, which only trusts the first world's certificate, so only a hit
	// answers it.
	later := world.NewWorldIn(t, w.CacheDir, limits)
	assert.Equal(t, doupproxy.RequestReportCacheHit,
		get(later, later.Open("c", world.Networks[0], nil, world.Secret("token", tokenB))["token"]))
	assert.Equal(t, int32(2), calls.Load())
}

// ADR-0006's Confirmation: the proxy refuses to forward to any of its own addresses.
func TestTheProxyRefusesItsOwnOtherAddress(t *testing.T) {
	w := world.NewWorld(t, nil)
	w.Open("a", world.Networks[0], []string{"127.0.2.0/24"})
	w.Open("b", world.Networks[1], nil)
	resp := world.Must(w.ClientIn(world.Networks[0]).Get("http://127.0.2.1:" + strconv.Itoa(int(w.Port)) + "/"))
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("X-Doup-Reason"), "own addresses")
	report := w.Host.ReportAfter(t, 0)
	assert.Equal(t, doupproxy.RequestReportDecisionDenied, report.Decision)
}

// An HTTPS request with a secret in a header, a query string & a body, its echo scrubbed, reported with the URL as
// the plugin sent it.
func TestSecretsEndToEnd(t *testing.T) {
	w := world.NewWorld(t, nil)
	var got struct {
		header, uri, body string
	}
	port := w.Destination(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		got.header, got.uri = r.Header.Get("Authorization"), r.RequestURI
		got.body = string(world.Must(io.ReadAll(r.Body)))
		_, _ = io.WriteString(rw, "you sent "+got.body)
	}))
	placeholder := w.Open("a", world.Networks[0], nil, world.Secret("token", tokenA))["token"]
	url := fmt.Sprintf("https://api.example.com:%d/x?token=%s", port, placeholder)
	req := world.Must(http.NewRequest(http.MethodPost, url, strings.NewReader(`{"token":"`+placeholder+`"}`)))
	req.Header.Set("Authorization", "Bearer "+placeholder)

	echo := body(t, world.Must(w.ClientIn(world.Networks[0]).Do(req)))
	assert.Equal(t, "Bearer "+tokenA, got.header)
	assert.Equal(t, "/x?token="+tokenA, got.uri)
	assert.Equal(t, `{"token":"`+tokenA+`"}`, got.body)
	assert.Equal(t, `you sent {"token":"`+placeholder+`"}`, echo)
	report := w.Host.ReportAfter(t, 0)
	assert.Equal(t, url, report.URL)
	assert.Equal(t, []string{"token"}, report.SecretsUsed)
}
