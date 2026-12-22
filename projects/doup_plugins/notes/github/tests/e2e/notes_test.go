package e2e

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

const token = "ghp_e2e-test-token"

// fakeGitHub is the API of a repository, acme/foo, with the releases & changelogs a test sets.
type fakeGitHub struct {
	*httptest.Server
	releases []map[string]any
	files    map[string]string
	limited  bool
}

func newFake(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{files: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
			return
		}
		if f.limited {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", "2000000000")
			http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
			return
		}
		switch {
		case r.URL.Path == "/repos/acme/foo/releases":
			_ = json.NewEncoder(w).Encode(f.releases)
		case strings.HasPrefix(r.URL.Path, "/repos/acme/foo/contents/"):
			body, ok := f.files[strings.TrimPrefix(r.URL.Path, "/repos/acme/foo/contents/")]
			if !ok {
				http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
				return
			}
			_, _ = io.WriteString(w, body)
		default:
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeGitHub) env() map[string]string {
	return map[string]string{"GITHUB_API_URL": f.URL, "GITHUB_TOKEN": token}
}

func release(tag, body string) map[string]any {
	return map[string]any{"tag_name": tag, "html_url": "https://github.com/acme/foo/releases/tag/" + tag, "body": body}
}

func fetch(
	t *testing.T,
	plugin *doupplugin.NotesExportsClient,
	source map[string]any,
	versions ...string,
) []doupplugin.NotesReleaseNote {
	t.Helper()
	notes, err := plugin.FetchReleaseNotes(
		t.Context(),
		doupplugin.NotesFetchReleaseNotesParams{Source: source, Versions: versions},
	)
	require.NoError(t, err)
	return notes
}

func TestFindsSomeVersions(t *testing.T) {
	f := newFake(t)
	f.releases = []map[string]any{release("v1.3.0", "three")}
	notes := fetch(t, start(t, f.env()), map[string]any{"repository": "https://github.com/acme/foo"}, "1.3.0", "1.4.0")
	require.Equal(t, []doupplugin.NotesReleaseNote{
		{Version: "1.3.0", URL: "https://github.com/acme/foo/releases/tag/v1.3.0", Body: "three"},
	}, notes)
}

func TestNothingFound(t *testing.T) {
	f := newFake(t)
	require.Empty(t, fetch(t, start(t, f.env()), map[string]any{"repository": "acme/foo"}, "1.4.0"))
}

func TestEcosystemConventions(t *testing.T) {
	f := newFake(t)
	f.releases = []map[string]any{
		release("v1.0.1", "bare"),
		release("service/s3/v1.0.1", "go submodule"),
		release("my_crate-v0.4.0", "cargo"),
		release("@scope/pkg@2.0.0", "npm"),
	}
	f.files["CHANGELOG.md"] = "## [0.3.0] - 2024-01-01\n\nroot\n"
	f.files["crates/my-crate/CHANGELOG.md"] = "## 0.3.0\n\ncrate\n"
	plugin := start(t, f.env())

	goNotes := fetch(t, plugin, map[string]any{"repository": "acme/foo", "tagPrefixes": []any{"service/s3"}}, "v1.0.1")
	require.Equal(t, "go submodule", goNotes[0].Body)
	require.Equal(t, "v1.0.1", goNotes[0].Version)

	cargo := fetch(t, plugin, map[string]any{
		"repository":  "git+https://github.com/acme/foo.git",
		"directory":   "crates/my-crate",
		"tagPrefixes": []any{"my-crate"},
	}, "0.4.0", "0.3.0")
	require.Len(t, cargo, 2)
	require.Equal(t, "cargo", cargo[0].Body)
	require.Equal(t, "crate", cargo[1].Body)
	require.Equal(t, "https://github.com/acme/foo/blob/HEAD/crates/my-crate/CHANGELOG.md#030", cargo[1].URL)

	npm := fetch(
		t,
		plugin,
		map[string]any{"repository": "github:acme/foo", "tagPrefixes": []any{"@scope/pkg", "pkg", ""}},
		"2.0.0",
	)
	require.Equal(t, "npm", npm[0].Body)
}

func TestInvalidSource(t *testing.T) {
	f := newFake(t)
	_, err := start(t, f.env()).FetchReleaseNotes(t.Context(),
		doupplugin.NotesFetchReleaseNotesParams{
			Source:   map[string]any{"tagPrefixes": []any{""}},
			Versions: []string{"1.0.0"},
		})
	require.ErrorIs(t, err, doupplugin.ErrInvalidInput)
	require.Contains(t, err.Error(), "repository")
}

func TestRateLimit(t *testing.T) {
	f := newFake(t)
	f.limited = true
	_, err := start(t, f.env()).FetchReleaseNotes(t.Context(),
		doupplugin.NotesFetchReleaseNotesParams{
			Source:   map[string]any{"repository": "acme/foo"},
			Versions: []string{"1.0.0"},
		})
	require.ErrorIs(t, err, doupplugin.ErrHTTP)
	require.NotContains(t, err.Error(), token)
}

func TestInvalidConfig(t *testing.T) {
	_, err := start(
		t,
		map[string]string{"GITHUB_API_URL": "ftp://example.com", "GITHUB_TOKEN": "a b"},
	).FetchReleaseNotes(t.Context(),
		doupplugin.NotesFetchReleaseNotesParams{
			Source:   map[string]any{"repository": "acme/foo"},
			Versions: []string{"1.0.0"},
		})
	require.ErrorIs(t, err, doupplugin.ErrInvalidConfig)
	causes := strings.Join(doupplugin.Causes(err), " ")
	require.Contains(t, causes, "GITHUB_API_URL")
	require.Contains(t, causes, "GITHUB_TOKEN")
	require.NotContains(t, causes, "ftp://example.com")
}

func TestExitsWhenStdinCloses(t *testing.T) {
	cmd := exec.Command(binary)
	cmd.Env = []string{}
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	require.NoError(t, stdin.Close())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the plugin did not exit once its standard input closed")
	}
}
