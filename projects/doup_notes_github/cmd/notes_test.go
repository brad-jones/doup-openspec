package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

type release struct {
	Tag   string `json:"tag_name"`
	URL   string `json:"html_url"`
	Body  string `json:"body"`
	Draft bool   `json:"draft"`
}

// fakeGitHub serves releases & files of one repository, acme/foo, as GitHub's API does.
type fakeGitHub struct {
	t        *testing.T
	releases []release
	files    map[string]string
	mu       sync.Mutex
	requests []string
	auth     []string
	// custom answers a request before the defaults, reporting whether it did.
	custom func(w http.ResponseWriter, r *http.Request) bool
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r.URL.RequestURI())
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	f.mu.Unlock()
	if f.custom != nil && f.custom(w, r) {
		return
	}
	switch {
	case r.URL.Path == "/repos/acme/foo/releases":
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		page, per = max(page, 1), max(per, 1)
		lo, hi := min((page-1)*per, len(f.releases)), min(page*per, len(f.releases))
		if hi < len(f.releases) {
			w.Header().
				Set("Link", fmt.Sprintf(`<http://%s/repos/acme/foo/releases?page=%d&per_page=%d>; rel="next"`, r.Host, page+1, per))
		}
		_ = json.NewEncoder(w).Encode(f.releases[lo:hi])
	case strings.HasPrefix(r.URL.Path, "/repos/acme/foo/contents/"):
		file := strings.TrimPrefix(r.URL.Path, "/repos/acme/foo/contents/")
		if r.Header.Get("Accept") != "application/vnd.github.raw+json" {
			f.t.Errorf("changelog requested with Accept %q", r.Header.Get("Accept"))
		}
		body, ok := f.files[r.URL.Query().Get("ref")+"|"+file]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"Not Found"}`)
			return
		}
		_, _ = io.WriteString(w, body)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"message":"Not Found"}`)
	}
}

func (f *fakeGitHub) count(prefix string) int {
	n := 0
	for _, r := range f.requests {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func start(t *testing.T, f *fakeGitHub, vars map[string]string) *plugin {
	t.Helper()
	f.t = t
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	if vars == nil {
		vars = map[string]string{}
	}
	vars["GITHUB_API_URL"] = server.URL
	cfg, problems := loadConfig(env(vars))
	require.Empty(t, problems)
	return newPlugin(cfg, problems, slog.New(slog.DiscardHandler), http.DefaultTransport)
}

func fetch(t *testing.T, p *plugin, src map[string]any, versions ...string) map[string]sdk.NotesReleaseNote {
	t.Helper()
	notes, err := p.FetchReleaseNotes(t.Context(), sdk.NotesFetchReleaseNotesParams{Source: src, Versions: versions})
	require.NoError(t, err)
	out := map[string]sdk.NotesReleaseNote{}
	for _, n := range notes {
		out[n.Version] = n
	}
	return out
}

func rel(tag, body string) release {
	return release{Tag: tag, URL: "https://github.com/acme/foo/releases/tag/" + tag, Body: body}
}

var repo = map[string]any{"repository": "https://github.com/acme/foo"}

func TestReleaseFoundAndMissing(t *testing.T) {
	f := &fakeGitHub{releases: []release{rel("v1.3.0", "three"), rel("v1.2.0", "two")}}
	p := start(t, f, nil)
	notes := fetch(t, p, repo, "1.3.0", "1.4.0")
	require.Len(t, notes, 1)
	require.Equal(
		t,
		sdk.NotesReleaseNote{Version: "1.3.0", URL: "https://github.com/acme/foo/releases/tag/v1.3.0", Body: "three"},
		notes["1.3.0"],
	)
}

func TestDraftsAndBlankReleasesFallToChangelogs(t *testing.T) {
	d := rel("v1.3.0", "draft")
	d.Draft = true
	f := &fakeGitHub{
		releases: []release{d, rel("v1.4.0", "  \n")},
		files:    map[string]string{"|CHANGELOG.md": "# Changelog\n\n## 1.4.0\n\nfour\n\n## 1.3.0\n\nthree\n"},
	}
	notes := fetch(t, start(t, f, nil), repo, "1.3.0", "1.4.0")
	require.Equal(t, "three", notes["1.3.0"].Body)
	require.Equal(t, "four", notes["1.4.0"].Body)
	require.Equal(t, "https://github.com/acme/foo/blob/HEAD/CHANGELOG.md#130", notes["1.3.0"].URL)
}

func TestWhichReleaseWins(t *testing.T) {
	f := &fakeGitHub{
		releases: []release{
			rel("v1.2.3", "bare"),
			rel("service/s3/v1.2.3", "s3"),
			rel("service/s3-1.2.3", "same prefix, listed later"),
		},
	}
	p := start(t, f, nil)
	src := map[string]any{"repository": "acme/foo", "tagPrefixes": []any{"service/s3"}}
	notes := fetch(t, p, src, "v1.2.3")
	require.Equal(t, "s3", notes["v1.2.3"].Body)
	require.Equal(t, "https://github.com/acme/foo/releases/tag/service/s3/v1.2.3", notes["v1.2.3"].URL)

	f2 := &fakeGitHub{releases: []release{rel("v1.2.3", "bare"), rel("pkg@1.2.3", "named"), rel("pkg-1.2.3", "dash")}}
	notes = fetch(
		t,
		start(t, f2, nil),
		map[string]any{"repository": "acme/foo", "tagPrefixes": []any{"@scope/pkg", "pkg", ""}},
		"1.2.3",
	)
	require.Equal(t, "named", notes["1.2.3"].Body)

	f3 := &fakeGitHub{releases: []release{rel("pkg@1.2.3", "first"), rel("pkg-1.2.3", "second")}}
	notes = fetch(t, start(t, f3, nil), map[string]any{"repository": "acme/foo", "tagPrefixes": []any{"pkg"}}, "1.2.3")
	require.Equal(t, "first", notes["1.2.3"].Body)
}

func TestPrereleaseAndSpellings(t *testing.T) {
	f := &fakeGitHub{releases: []release{rel("v1.3.0", "stable"), rel("v1.3.0-rc.1", "candidate")}}
	notes := fetch(t, start(t, f, nil), repo, "1.3.0-rc.1", "v1.3.0", "1.3.0+build")
	require.Equal(t, "candidate", notes["1.3.0-rc.1"].Body)
	require.Equal(t, "stable", notes["v1.3.0"].Body)
	require.Len(t, notes, 2)

	f = &fakeGitHub{releases: []release{rel("v2.0.0", "two")}}
	notes = fetch(t, start(t, f, nil), repo, "v2.0.0+incompatible")
	require.Equal(t, "two", notes["v2.0.0+incompatible"].Body)
}

func manyReleases(n int) []release {
	var out []release
	for i := n; i > 0; i-- {
		out = append(out, rel(fmt.Sprintf("v1.%d.0", i), fmt.Sprintf("body %d", i)))
	}
	return out
}

func TestPagingStopsWhenAllFound(t *testing.T) {
	f := &fakeGitHub{releases: manyReleases(250)}
	notes := fetch(t, start(t, f, nil), repo, "1.250.0", "1.249.0")
	require.Len(t, notes, 2)
	require.Equal(t, 1, f.count("/repos/acme/foo/releases"))
}

func TestPagingIsBounded(t *testing.T) {
	f := &fakeGitHub{releases: manyReleases(2000)}
	notes := fetch(t, start(t, f, nil), repo, "1.1.0")
	require.Empty(t, notes)
	require.Equal(t, 10, f.count("/repos/acme/foo/releases"))
}

func TestLongBodiesAreCut(t *testing.T) {
	long := strings.Repeat("a line of the notes\n", 5000)
	f := &fakeGitHub{releases: []release{rel("v1.0.0", long)}}
	body := fetch(t, start(t, f, nil), repo, "1.0.0")["1.0.0"].Body
	require.Less(t, len(body), 17<<10)
	require.True(
		t,
		strings.HasSuffix(body, "\n\n[See the full release notes](https://github.com/acme/foo/releases/tag/v1.0.0)"),
	)
	require.Equal(t, "short", truncate("short", "x", false))
}

func TestMissingRepositoryAndNoReleases(t *testing.T) {
	f := &fakeGitHub{}
	p := start(t, f, nil)
	require.Empty(t, fetch(t, p, map[string]any{"repository": "acme/missing"}, "1.0.0"))
	require.Empty(t, fetch(t, p, repo, "1.0.0"))
}

func TestFailures(t *testing.T) {
	f := &fakeGitHub{custom: func(w http.ResponseWriter, r *http.Request) bool {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "2000000000")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"message":"API rate limit exceeded"}`)
		return true
	}}
	_, err := start(t, f, map[string]string{"GITHUB_TOKEN": "s3cr3t"}).FetchReleaseNotes(t.Context(),
		sdk.NotesFetchReleaseNotesParams{Source: repo, Versions: []string{"1.0.0"}})
	require.ErrorIs(t, err, sdk.ErrHTTP)

	f = &fakeGitHub{custom: func(w http.ResponseWriter, r *http.Request) bool {
		_, _ = io.WriteString(w, "not json")
		return true
	}}
	_, err = start(
		t,
		f,
		nil,
	).FetchReleaseNotes(t.Context(), sdk.NotesFetchReleaseNotesParams{Source: repo, Versions: []string{"1.0.0"}})
	require.ErrorIs(t, err, sdk.ErrInvalidResponse)

	f = &fakeGitHub{custom: func(w http.ResponseWriter, r *http.Request) bool {
		if strings.Contains(r.URL.Path, "/contents/") {
			w.WriteHeader(http.StatusInternalServerError)
			return true
		}
		return false
	}}
	_, err = start(
		t,
		f,
		nil,
	).FetchReleaseNotes(t.Context(), sdk.NotesFetchReleaseNotesParams{Source: repo, Versions: []string{"1.0.0"}})
	require.ErrorIs(t, err, sdk.ErrHTTP)
}

func TestTokenGoesToTheAPIOnlyAndNeverInErrors(t *testing.T) {
	f := &fakeGitHub{custom: func(w http.ResponseWriter, r *http.Request) bool {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"message":"bad s3cr3t token"}`)
		return true
	}}
	p := start(t, f, map[string]string{"GITHUB_TOKEN": "s3cr3t"})
	_, err := p.FetchReleaseNotes(
		t.Context(),
		sdk.NotesFetchReleaseNotesParams{Source: repo, Versions: []string{"1.0.0"}},
	)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "s3cr3t")
	for _, cause := range sdk.Causes(err) {
		require.NotContains(t, cause, "s3cr3t")
	}
	require.Equal(t, "Bearer s3cr3t", f.auth[0])
}

func TestRedirects(t *testing.T) {
	f := &fakeGitHub{releases: []release{rel("v1.0.0", "moved")}}
	f.custom = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/repos/acme/old/releases" {
			http.Redirect(w, r, "/repos/acme/foo/releases?"+r.URL.RawQuery, http.StatusMovedPermanently)
			return true
		}
		return false
	}
	notes := fetch(t, start(t, f, nil), map[string]any{"repository": "acme/old"}, "1.0.0")
	require.Equal(t, "moved", notes["1.0.0"].Body)

	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a redirect was followed to another origin, with %q", r.Header.Get("Authorization"))
	}))
	defer other.Close()
	f = &fakeGitHub{custom: func(w http.ResponseWriter, r *http.Request) bool {
		http.Redirect(w, r, other.URL+"/x", http.StatusMovedPermanently)
		return true
	}}
	_, err := start(t, f, map[string]string{"GITHUB_TOKEN": "s3cr3t"}).FetchReleaseNotes(t.Context(),
		sdk.NotesFetchReleaseNotesParams{Source: repo, Versions: []string{"1.0.0"}})
	require.ErrorIs(t, err, sdk.ErrHTTP)
}

func TestUnusableInputSendsNothing(t *testing.T) {
	f := &fakeGitHub{}
	p := start(t, f, nil)
	for _, params := range []sdk.NotesFetchReleaseNotesParams{
		{Source: map[string]any{}, Versions: []string{"1.0.0"}},
		{Source: repo, Versions: []string{"latest"}},
	} {
		_, err := p.FetchReleaseNotes(t.Context(), params)
		require.ErrorIs(t, err, sdk.ErrInvalidInput)
	}
	require.Empty(t, f.requests)
}

func TestInvalidConfigFailsEveryCall(t *testing.T) {
	cfg, problems := loadConfig(env(map[string]string{"GITHUB_API_URL": "ftp://x", "GITHUB_TOKEN": "a b"}))
	p := newPlugin(cfg, problems, slog.New(slog.DiscardHandler), http.DefaultTransport)
	_, err := p.FetchReleaseNotes(
		t.Context(),
		sdk.NotesFetchReleaseNotesParams{Source: repo, Versions: []string{"1.0.0"}},
	)
	require.ErrorIs(t, err, sdk.ErrInvalidConfig)
	causes := strings.Join(sdk.Causes(err), " ")
	require.Contains(t, causes, "GITHUB_API_URL")
	require.Contains(t, causes, "GITHUB_TOKEN")
	require.NotContains(t, causes, "a b")
}

type failingTransport struct{ err error }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

func TestTransportErrorsAreRedactedInLogsAndErrors(t *testing.T) {
	cfg, problems := loadConfig(env(map[string]string{"GITHUB_TOKEN": "s3cr3t"}))
	require.Empty(t, problems)
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	p := newPlugin(cfg, problems, logger, failingTransport{errors.New("proxy answered with the credentials s3cr3t")})
	_, err := p.FetchReleaseNotes(
		t.Context(),
		sdk.NotesFetchReleaseNotesParams{Source: repo, Versions: []string{"1.0.0"}},
	)
	require.ErrorIs(t, err, sdk.ErrHTTP)
	require.NotContains(t, err.Error(), "s3cr3t")
	require.NotContains(t, strings.Join(sdk.Causes(err), " "), "s3cr3t")
	require.Contains(t, logs.String(), "GitHub request failed")
	require.NotContains(t, logs.String(), "s3cr3t")
}
