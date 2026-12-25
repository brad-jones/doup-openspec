package main

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/google/go-github/v94/github"
)

// maxRedirects is how many redirects of the API's own a request follows, as GitHub answers for a renamed repository.
const maxRedirects = 5

// newGitHub returns the client every request to GitHub goes through, sending its requests through next, eg:
// http.DefaultTransport, which honours the standard proxy env vars.
func newGitHub(
	cfg config,
	version string,
	logger *slog.Logger,
	mask func(string) string,
	next http.RoundTripper,
) (*github.Client, error) {
	api, err := url.Parse(cfg.apiURL)
	if err != nil {
		return nil, err
	}
	hc := &http.Client{
		Timeout:   45 * time.Second,
		Transport: &logging{next: next, logger: logger, mask: mask},
		// A redirect is only followed within the API's own origin, so that the token never leaves it.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != api.Scheme || req.URL.Host != api.Host {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	base := cfg.apiURL + "/"
	opts := []github.ClientOptionsFunc{
		github.WithHTTPClient(hc),
		github.WithURLs(&base, &base),
		github.WithUserAgent("doup-notes-github/" + version),
	}
	if cfg.token != "" {
		opts = append(opts, github.WithAuthToken(cfg.token))
	}
	return github.NewClient(opts...)
}

// logging logs each request, with the token masked wherever an error echoes it.
type logging struct {
	next   http.RoundTripper
	logger *slog.Logger
	mask   func(string) string
}

func (t *logging) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	start := time.Now()
	resp, err := t.next.RoundTrip(req)
	attrs := []any{"method", req.Method, "path", req.URL.Path, "duration", time.Since(start).String()}
	if err != nil {
		t.logger.DebugContext(ctx, "GitHub request failed", append(attrs, "err", t.mask(err.Error()))...)
		return nil, err
	}
	t.logger.DebugContext(ctx, "GitHub request", append(attrs,
		"status", resp.StatusCode, "rate_limit_remaining", resp.Header.Get("X-RateLimit-Remaining"))...)
	return resp, nil
}
