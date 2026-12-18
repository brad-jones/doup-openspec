package tests

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

func dep(t *testing.T, c *sdk.EcosystemExportsClient, name string) sdk.Dependency {
	t.Helper()
	deps, err := c.DiscoverDeps(t.Context())
	require.NoError(t, err)
	for _, d := range deps {
		if d.Name == name {
			return d
		}
	}
	t.Fatalf("missing %s in %v", name, deps)
	return sdk.Dependency{}
}

func TestGoReleases(t *testing.T) {
	root := t.TempDir()
	put(t, root, "go.mod", "module a\ngo 1.27.4\ntoolchain go1.27.5\n")
	put(t, root, "go.work", "go 1.27.5\nuse .\n")
	c := start(t, root, nil)
	for _, name := range []string{"go", "toolchain"} {
		d := dep(t, c, name)
		vs, err := c.LookupVersions(t.Context(), sdk.LookupVersionsParams{Dependency: d})
		require.NoError(t, err)
		require.Equal(t, &sdk.Versions{Next: "1.28.0"}, vs)
		if name == "go" {
			notes, err := c.FetchReleaseNotes(t.Context(), sdk.FetchReleaseNotesParams{Dependency: d, To: vs.Next})
			require.NoError(t, err)
			require.Len(t, notes, 2)
			require.Equal(t, "patch notes", notes[0].Body)
			require.Contains(t, notes[0].URL, "#go1.27.5")
			require.Equal(t, "minor notes", notes[1].Body)
		}
	}
	put(t, root, "go.mod", "module a\ngo 1.28.0\n")
	put(t, root, "go.work", "go 1.28.0\nuse .\n")
	got, err := c.LookupVersions(t.Context(), sdk.LookupVersionsParams{Dependency: dep(t, c, "go")})
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestModuleNotes(t *testing.T) {
	const name = "example.org/vanity"
	root := t.TempDir()
	put(t, root, "go.mod", "module app\ngo 1.27.5\nrequire "+name+" v1.0.0\n")
	files := map[string]string{
		"/" + name + "/@v/list":          "v1.0.0\nv1.1.0\nv1.1.0\nv1.2.0",
		"/" + name + "/@v/v1.2.0.mod":    "module " + name,
		"/" + name + "/v2/@v/list":       "v2.0.0",
		"/" + name + "/v2/@v/v2.0.0.mod": "module " + name + "/v2",
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/v3/") {
			if r.Header.Get("Authorization") != "Bearer test-token" {
				t.Error("missing auth")
			}
			w.Header().Set("Content-Type", "application/json")
			if strings.HasSuffix(p, "/releases") {
				if r.URL.Query().Get("page") != "2" {
					w.Header().Set("Link", `<http://`+r.Host+p+`?page=2>; rel="next"`)
					_, _ = io.WriteString(w, `[{"tag_name":"v1.1.0","body":"other","html_url":"https://example.org/other"}]`)
				} else {
					_, _ = io.WriteString(w, `[{"tag_name":"sub/v1.1.0","body":"right","html_url":"https://example.org/right"}]`)
				}
				return
			}
			if strings.HasSuffix(p, "/sub/CHANGELOG.md") && r.URL.Query().Get("ref") == "sub/v1.2.0" {
				if strings.Contains(r.Header.Get("Accept"), "raw") {
					_, _ = io.WriteString(w, "## [1.2.0]\nfix\n"+strings.Repeat("x\n", 20000)+"## 1.1.0\nold")
					return
				}
				_, _ = io.WriteString(
					w,
					`{"type":"file","encoding":"none","content":"","html_url":"https://example.org/changelog"}`,
				)
				return
			}
		} else if r.Header.Get("Authorization") != "" {
			t.Error("credential sent to source")
		}
		if strings.HasSuffix(p, ".info") {
			_, _ = io.WriteString(w, `{"Origin":{"URL":"https://github.com/acme/repo","Subdir":"sub"}}`)
			return
		}
		if text, ok := files[p]; ok {
			_, _ = io.WriteString(w, text)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	c := start(t, root, nil, "GOPROXY="+server.URL, "GITHUB_API_URL="+server.URL+"/api/v3", "GITHUB_TOKEN=test-token")
	d := dep(t, c, name)
	vs, err := c.LookupVersions(t.Context(), sdk.LookupVersionsParams{Dependency: d})
	require.NoError(t, err)
	require.Equal(t, "v1.2.0", vs.Next)
	require.Equal(t, "v2.0.0", *vs.Latest)
	notes, err := c.FetchReleaseNotes(t.Context(), sdk.FetchReleaseNotesParams{Dependency: d, To: *vs.Latest})
	require.NoError(t, err)
	require.Len(t, notes, 3)
	require.Equal(t, "right", notes[0].Body)
	require.True(t, strings.HasPrefix(notes[1].Body, "fix\n"))
	require.LessOrEqual(t, len(notes[1].Body), 20<<10)
	require.True(t, strings.HasSuffix(notes[1].Body, "(https://example.org/changelog#120)"))
	require.Equal(t, "https://example.org/changelog#120", notes[1].URL)
	require.Equal(
		t,
		sdk.ReleaseNote{
			Version: "v2.0.0",
			Body:    "No release notes published",
			URL:     "https://pkg.go.dev/" + name + "/v2@v2.0.0",
		},
		notes[2],
	)
}

func TestNoteErrors(t *testing.T) {
	for _, status := range []int{429, 503, 302, 200} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			root := t.TempDir()
			put(t, root, "go.mod", "module app\nrequire github.com/acme/lib v1.0.0\n")
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/list") {
					_, _ = io.WriteString(w, "v1.1.0")
					return
				}
				if r.URL.Path == "/redirect" {
					t.Error("unexpected redirect")
				}
				w.Header().Set("Location", "/redirect")
				w.WriteHeader(status)
				_, _ = io.WriteString(w, "not json")
			}))
			defer s.Close()
			c := start(t, root, nil, "GOPROXY="+s.URL, "GITHUB_API_URL="+s.URL, "GITHUB_TOKEN=test-token")
			_, err := c.FetchReleaseNotes(
				t.Context(),
				sdk.FetchReleaseNotesParams{Dependency: dep(t, c, "github.com/acme/lib"), To: "v1.1.0"},
			)
			want := sdk.ErrHTTP
			if status == 200 {
				want = sdk.ErrInvalidResponse
			}
			require.ErrorIs(t, err, want)
			require.NotContains(t, err.Error(), "test-token")
		})
	}
}
