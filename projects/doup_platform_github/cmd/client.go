package main

import (
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/go-github/v93/github"
)

// maxInFlight is the most requests to GitHub the plugin has in flight at once, across every call it handles. GitHub's
// ceiling is 100, but it advises against concurrency, & 4 already hides most of the latency.
const maxInFlight = 4

// newGitHub returns the client every request to GitHub goes through, sending its requests through next, eg:
// http.DefaultTransport, which honours the standard proxy env vars.
func newGitHub(cfg config, version string, logger *slog.Logger, next http.RoundTripper) (*github.Client, error) {
	base := cfg.apiURL
	return github.NewClient(
		github.WithURLs(&base, &base),
		github.WithAuthToken(cfg.token),
		github.WithUserAgent("doup-platform-github/"+version),
		github.WithTransport(newTransport(next, logger)),
	)
}

// transport limits the requests in flight, asks caches to revalidate reads & logs each request.
type transport struct {
	next   http.RoundTripper
	slots  chan struct{}
	logger *slog.Logger
}

func newTransport(next http.RoundTripper, logger *slog.Logger) *transport {
	return &transport{next: next, slots: make(chan struct{}, maxInFlight), logger: logger}
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	select {
	case t.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	release := sync.OnceFunc(func() { <-t.slots })

	// A cache between, eg: the proxy's, must check with GitHub before answering from a stored response. An unchanged
	// answer then comes back as a 304, which GitHub doesn't count against the rate limit.
	if req.Method == http.MethodGet {
		req = req.Clone(ctx)
		req.Header.Set("Cache-Control", "no-cache")
	}

	start := time.Now()
	resp, err := t.next.RoundTrip(req)
	attrs := []any{"method", req.Method, "path", req.URL.Path, "duration", time.Since(start).String()}
	if err != nil {
		release()
		t.logger.DebugContext(ctx, "GitHub request failed", append(attrs, "err", err.Error())...)
		return nil, err
	}
	t.logger.DebugContext(ctx, "GitHub request", append(attrs,
		"status", resp.StatusCode, "rate_limit_remaining", resp.Header.Get("X-RateLimit-Remaining"))...)
	resp.Body = &releasingBody{ReadCloser: resp.Body, release: release}
	return resp, nil
}

// releasingBody frees its request's slot once it is closed.
type releasingBody struct {
	io.ReadCloser
	release func()
}

func (b *releasingBody) Close() error {
	defer b.release()
	return b.ReadCloser.Close()
}
