package tests

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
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
	return string(must(io.ReadAll(resp.Body)))
}

// ADR-0006's Confirmation: each connection is attributed to the session of its network, & one with a peer from
// another network is refused.
func TestConnectionsAreAttributedToTheirNetworksSession(t *testing.T) {
	w := newWorld(t, nil)
	port := w.destination(
		http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(rw, "ok") }),
	)
	w.open("a", networks[0], nil)
	w.open("b", networks[1], nil)
	url := fmt.Sprintf("https://api.example.com:%d/", port)

	assert.Equal(t, "ok", body(t, must(w.clientIn(networks[0]).Get(url))))
	assert.Equal(t, doupproxy.SessionID("a"), w.host.reportAfter(t, 0).SessionID)
	assert.Equal(t, "ok", body(t, must(w.clientIn(networks[1]).Get(url))))
	assert.Equal(t, doupproxy.SessionID("b"), w.host.reportAfter(t, 1).SessionID)

	// A peer on a's network connecting to b's address is closed, never served.
	seen := w.host.count()
	foreign := w.clientVia("127.0.1.5", "127.0.2.1:"+strconv.Itoa(int(w.port)))
	_, err := foreign.Get(url)
	assert.Error(t, err)
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, seen, w.host.count())
}

// ADR-0006's Confirmation: a plugin sending another plugin's placeholder sends it as is, never its secret.
func TestAnotherPluginsPlaceholderIsSentAsIs(t *testing.T) {
	w := newWorld(t, nil)
	port := w.destination(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(rw, r.Header.Get("Authorization"))
	}))
	w.open("a", networks[0], nil, secret("token", tokenA))
	other := w.open("b", networks[1], nil, secret("token", tokenB))["token"]

	req := must(http.NewRequest(http.MethodGet, fmt.Sprintf("https://api.example.com:%d/", port), nil))
	req.Header.Set("Authorization", "Bearer "+other)
	assert.Equal(t, "Bearer "+other, body(t, must(w.clientIn(networks[0]).Do(req))))
}

// ADR-0006's Confirmation: a response to a request carrying session b's secret is only ever served to a session
// holding the same secret.
func TestAnAuthenticatedResponseIsOnlyServedToTheSameSecret(t *testing.T) {
	w := newWorld(t, &doupproxy.CacheLimits{MaxSize: 1 << 30, MaxEntrySize: 1 << 20})
	var calls atomic.Int32
	port := w.destination(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		rw.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = io.WriteString(rw, "b's repo")
	}))
	placeholders := map[string]string{
		"b": w.open("b", networks[1], nil, secret("token", tokenB))["token"],
		"a": w.open("a", networks[0], nil, secret("token", tokenA))["token"],
		"c": w.open("c", networks[2], nil, secret("token", tokenB))["token"],
	}
	url := fmt.Sprintf("https://api.example.com:%d/repos/o/r", port)
	get := func(network, placeholder string) doupproxy.RequestReportCache {
		seen := w.host.count()
		req := must(http.NewRequest(http.MethodGet, url, nil))
		if placeholder != "" {
			req.Header.Set("Authorization", "Bearer "+placeholder)
		}
		assert.Equal(t, "b's repo", body(t, must(w.clientIn(network).Do(req))))
		return w.host.reportAfter(t, seen).Cache
	}

	assert.Equal(t, doupproxy.RequestReportCacheMiss, get(networks[1], placeholders["b"]))
	assert.Equal(t, doupproxy.RequestReportCacheMiss, get(networks[0], ""), "a without the secret")
	assert.Equal(t, doupproxy.RequestReportCacheMiss, get(networks[0], placeholders["a"]), "a with another secret")
	assert.Equal(t, doupproxy.RequestReportCacheHit, get(networks[2], placeholders["c"]), "c with the same secret")
	assert.Equal(t, int32(3), calls.Load())
}

// Scenario: Cleared under a running proxy
func TestAProxyKeepsWorkingWhenItsCacheIsCleared(t *testing.T) {
	w := newWorld(t, &doupproxy.CacheLimits{MaxSize: 1 << 30, MaxEntrySize: 1 << 20})
	var calls atomic.Int32
	port := w.destination(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		rw.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = io.WriteString(rw, "left-pad")
	}))
	w.open("a", networks[0], nil)
	url := fmt.Sprintf("https://api.example.com:%d/left-pad", port)
	get := func() doupproxy.RequestReportCache {
		seen := w.host.count()
		assert.Equal(t, "left-pad", body(t, must(w.clientIn(networks[0]).Get(url))))
		return w.host.reportAfter(t, seen).Cache
	}

	require.Equal(t, doupproxy.RequestReportCacheMiss, get())
	require.Equal(t, doupproxy.RequestReportCacheHit, get())
	require.NoError(t, doupproxy.ClearCache(w.cacheDir))
	assert.Equal(t, doupproxy.RequestReportCacheMiss, get(), "the first repeat is sent upstream")
	assert.Equal(t, doupproxy.RequestReportCacheHit, get(), "the second is answered from the cache")
	assert.Equal(t, int32(2), calls.Load())
}

// Scenario: Same secret after a clear
func TestAResponseStoredAfterAClearIsServedToTheSameSecretByALaterProxy(t *testing.T) {
	limits := &doupproxy.CacheLimits{MaxSize: 1 << 30, MaxEntrySize: 1 << 20}
	w := newWorld(t, limits)
	var calls atomic.Int32
	port := w.destination(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		rw.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = io.WriteString(rw, "b's repo")
	}))
	url := fmt.Sprintf("https://api.example.com:%d/repos/o/r", port)
	get := func(w *world, placeholder string) doupproxy.RequestReportCache {
		seen := w.host.count()
		req := must(http.NewRequest(http.MethodGet, url, nil))
		req.Header.Set("Authorization", "Bearer "+placeholder)
		assert.Equal(t, "b's repo", body(t, must(w.clientIn(networks[0]).Do(req))))
		return w.host.reportAfter(t, seen).Cache
	}

	placeholder := w.open("a", networks[0], nil, secret("token", tokenB))["token"]
	require.Equal(t, doupproxy.RequestReportCacheMiss, get(w, placeholder))
	require.NoError(t, doupproxy.ClearCache(w.cacheDir))
	require.Equal(t, doupproxy.RequestReportCacheMiss, get(w, placeholder), "stored again after the clear")

	// The later proxy can't reach the destination, which only trusts the first world's certificate, so only a hit
	// answers it.
	later := newWorldIn(t, w.cacheDir, limits)
	assert.Equal(t, doupproxy.RequestReportCacheHit,
		get(later, later.open("c", networks[0], nil, secret("token", tokenB))["token"]))
	assert.Equal(t, int32(2), calls.Load())
}

// ADR-0006's Confirmation: the proxy refuses to forward to any of its own addresses.
func TestTheProxyRefusesItsOwnOtherAddress(t *testing.T) {
	w := newWorld(t, nil)
	w.open("a", networks[0], []string{"127.0.2.0/24"})
	w.open("b", networks[1], nil)
	resp := must(w.clientIn(networks[0]).Get("http://127.0.2.1:" + strconv.Itoa(int(w.port)) + "/"))
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("X-Doup-Reason"), "own addresses")
	report := w.host.reportAfter(t, 0)
	assert.Equal(t, doupproxy.RequestReportDecisionDenied, report.Decision)
}

// An HTTPS request with a secret in a header, a query string & a body, its echo scrubbed, reported with the URL as
// the plugin sent it.
func TestSecretsEndToEnd(t *testing.T) {
	w := newWorld(t, nil)
	var got struct {
		header, uri, body string
	}
	port := w.destination(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		got.header, got.uri = r.Header.Get("Authorization"), r.RequestURI
		got.body = string(must(io.ReadAll(r.Body)))
		_, _ = io.WriteString(rw, "you sent "+got.body)
	}))
	placeholder := w.open("a", networks[0], nil, secret("token", tokenA))["token"]
	url := fmt.Sprintf("https://api.example.com:%d/x?token=%s", port, placeholder)
	req := must(http.NewRequest(http.MethodPost, url, strings.NewReader(`{"token":"`+placeholder+`"}`)))
	req.Header.Set("Authorization", "Bearer "+placeholder)

	echo := body(t, must(w.clientIn(networks[0]).Do(req)))
	assert.Equal(t, "Bearer "+tokenA, got.header)
	assert.Equal(t, "/x?token="+tokenA, got.uri)
	assert.Equal(t, `{"token":"`+tokenA+`"}`, got.body)
	assert.Equal(t, `you sent {"token":"`+placeholder+`"}`, echo)
	report := w.host.reportAfter(t, 0)
	assert.Equal(t, url, report.URL)
	assert.Equal(t, []string{"token"}, report.SecretsUsed)
}

// ADR-0013's Confirmation: a 1 GiB gzip encoded body, with secrets in it, is decoded & scrubbed in bounded memory.
// Scenario: Large body
func TestALargeBodyIsScrubbedInBoundedMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("streams 1 GiB")
	}
	w := newWorld(t, nil)
	// 1 MiB of text holding the secret, gzipped once & sent 1,024 times as one multi-member gzip stream.
	chunk := bytes.Repeat([]byte("lorem ipsum "+tokenA+" dolor sit amet\n"), (1<<20)/(len(tokenA)+29))
	var member bytes.Buffer
	writer := gzip.NewWriter(&member)
	_, _ = writer.Write(chunk)
	_ = writer.Close()
	const members = 1024
	port := w.destination(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Encoding", "gzip")
		for range members {
			if _, err := rw.Write(member.Bytes()); err != nil {
				return
			}
		}
	}))
	placeholder := w.open("a", networks[0], nil, secret("token", tokenA))["token"]

	var peak atomic.Uint64
	stop := make(chan struct{})
	var sampled sync.WaitGroup
	sampled.Go(func() {
		var stats runtime.MemStats
		for {
			runtime.ReadMemStats(&stats)
			peak.Store(max(peak.Load(), stats.HeapAlloc))
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	})

	resp := must(w.clientIn(networks[0]).Get(fmt.Sprintf("https://api.example.com:%d/big", port)))
	reader := bufio.NewReaderSize(resp.Body, 64*1024)
	var total int64
	var placeholders, secrets int
	for {
		line, err := reader.ReadSlice('\n')
		total += int64(len(line))
		placeholders += bytes.Count(line, []byte(placeholder))
		secrets += bytes.Count(line, []byte(tokenA))
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
	}
	_ = resp.Body.Close()
	close(stop)
	sampled.Wait()

	assert.Equal(t, int64(len(chunk)*members), total)
	assert.Zero(t, secrets)
	assert.Equal(t, bytes.Count(chunk, []byte(tokenA))*members, placeholders)
	t.Logf("peak heap: %d MiB", peak.Load()>>20)
	assert.Less(t, peak.Load(), uint64(64<<20))
}
