package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-github/v94/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// records is a slog.Handler keeping every record, for tests.
type records struct {
	mu   sync.Mutex
	list []slog.Record
}

func (r *records) Enabled(context.Context, slog.Level) bool { return true }
func (r *records) Handle(_ context.Context, record slog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = append(r.list, record.Clone())
	return nil
}
func (r *records) WithAttrs([]slog.Attr) slog.Handler { return r }
func (r *records) WithGroup(string) slog.Handler      { return r }

func (r *records) all() []slog.Record {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]slog.Record(nil), r.list...)
}

func attrs(record slog.Record) map[string]any {
	out := map[string]any{}
	record.Attrs(func(a slog.Attr) bool {
		out[a.Key] = a.Value.Any()
		return true
	})
	return out
}

// testPlugin is a plugin whose GitHub is handler, with its logs kept in the returned records.
func testPlugin(t *testing.T, handler http.Handler, vars map[string]string) (*plugin, *records) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	all := map[string]string{"GITHUB_REPOSITORY": "acme/app", "GITHUB_TOKEN": "tok3n", "GITHUB_API_URL": server.URL}
	for k, v := range vars {
		all[k] = v
	}
	cfg, problems := loadConfig(env(all))
	logs := &records{}
	p := newPlugin(cfg, problems, slog.New(logs), http.DefaultTransport)
	p.retrier.sleep = func(context.Context, time.Duration) error { return nil }
	return p, logs
}

func TestClientBaseURL(t *testing.T) {
	for _, suffix := range []string{"/api/v3", "/api/v3/"} {
		var path atomic.Value
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path.Store(r.URL.Path)
			_, _ = w.Write([]byte(`{"default_branch":"main"}`))
		}))
		cfg, problems := loadConfig(env(map[string]string{
			"GITHUB_REPOSITORY": "acme/app", "GITHUB_TOKEN": "abc", "GITHUB_API_URL": server.URL + suffix,
		}))
		require.Empty(t, problems)
		p := newPlugin(cfg, nil, slog.New(&records{}), http.DefaultTransport)
		_, _, err := p.gh.Repositories.Get(t.Context(), "acme", "app")
		require.NoError(t, err)
		assert.Equal(t, "/api/v3/repos/acme/app", path.Load(), suffix)
		server.Close()
	}
}

func TestClientHeaders(t *testing.T) {
	type seen struct{ method, cacheControl, userAgent, auth, query string }
	var mu sync.Mutex
	var requests []seen
	p, _ := testPlugin(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, seen{
			r.Method, r.Header.Get("Cache-Control"), r.Header.Get("User-Agent"), r.Header.Get("Authorization"),
			r.URL.RawQuery,
		})
		mu.Unlock()
		_, _ = w.Write([]byte(`{}`))
	}), nil)

	_, _, err := p.gh.Repositories.Get(t.Context(), "acme", "app")
	require.NoError(t, err)
	closed := "closed"
	_, _, err = p.gh.PullRequests.Edit(t.Context(), "acme", "app", 1, &github.PullRequest{State: &closed})
	require.NoError(t, err)

	require.Len(t, requests, 2)
	assert.Equal(t, seen{"GET", "", "doup-platform-github/0.0.0-dev", "Bearer tok3n", ""}, requests[0])
	assert.Equal(t, seen{"PATCH", "", "doup-platform-github/0.0.0-dev", "Bearer tok3n", ""}, requests[1])
}

func TestTransportPreservesCacheControl(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "max-age=42", r.Header.Get("Cache-Control"))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := &http.Client{Transport: newTransport(http.DefaultTransport, slog.New(&records{}))}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	req.Header.Set("Cache-Control", "max-age=42")
	resp, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
}

func TestClientLimitsRequestsInFlight(t *testing.T) {
	var inFlight, peak atomic.Int32
	p, _ := testPlugin(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		now := inFlight.Add(1)
		for {
			old := peak.Load()
			if now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		inFlight.Add(-1)
		_, _ = w.Write([]byte(`{}`))
	}), nil)

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			_, _, err := p.gh.Repositories.Get(t.Context(), "acme", "app")
			assert.NoError(t, err)
		})
	}
	wg.Wait()
	assert.Equal(t, int32(maxInFlight), peak.Load())
}

func TestClientLogsEachRequest(t *testing.T) {
	p, logs := testPlugin(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "4999")
		_, _ = w.Write([]byte(`{}`))
	}), nil)
	_, _, err := p.gh.Repositories.Get(t.Context(), "acme", "app")
	require.NoError(t, err)

	all := logs.all()
	require.Len(t, all, 1)
	assert.Equal(t, slog.LevelDebug, all[0].Level)
	got := attrs(all[0])
	assert.Equal(t, "GET", got["method"])
	assert.Equal(t, "/repos/acme/app", got["path"])
	assert.EqualValues(t, 200, got["status"])
	assert.Equal(t, "4999", got["rate_limit_remaining"])
	assert.NotEmpty(t, got["duration"])
	assert.Len(t, got, 5)
	for _, value := range got {
		assert.NotContains(t, fmt.Sprint(value), "tok3n")
	}
}
