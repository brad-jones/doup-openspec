package e2e

import (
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
			notes, err := c.FetchReleaseNotes(t.Context(), sdk.EcosystemFetchReleaseNotesParams{Dependency: d, To: vs.Next})
			require.NoError(t, err)
			require.Len(t, notes, 2)
			require.Equal(t, "patch notes", *notes[0].Body)
			require.Contains(t, notes[0].URL, "#go1.27.5")
			require.Equal(t, "minor notes", *notes[1].Body)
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
		if strings.HasPrefix(r.URL.Path, "/api/") || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected GitHub request or credential: %s", r.URL)
		}
		if text, ok := files[r.URL.Path]; ok {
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
	notes, err := c.FetchReleaseNotes(t.Context(), sdk.EcosystemFetchReleaseNotesParams{Dependency: d, To: *vs.Latest})
	require.NoError(t, err)
	require.Equal(
		t,
		[]sdk.EcosystemReleaseNote{
			{Version: "v1.1.0", URL: "https://pkg.go.dev/" + name + "@v1.1.0"},
			{Version: "v1.2.0", URL: "https://pkg.go.dev/" + name + "@v1.2.0"},
			{Version: "v2.0.0", URL: "https://pkg.go.dev/" + name + "/v2@v2.0.0"},
		},
		notes,
	)
}

func origin(repo, subdir string) string {
	return `{"Origin":{"URL":"` + repo + `","Subdir":"` + subdir + `"}}`
}

func TestResolveSources(t *testing.T) {
	infos := map[string]string{
		"/example.org/vanity/@v/v1.0.0.info":  origin("https://github.com/acme/repo", "sub/"),
		"/example.org/lib/@v/v1.3.0.info":     origin("https://github.com/acme/old", ""),
		"/example.org/lib/v2/@v/v2.0.0.info":  origin("https://github.com/acme/new", ""),
		"/example.org/lib/v2/@v/v2.1.0.info":  origin("https://github.com/acme/new", ""),
		"/example.org/gitlab/@v/v1.0.0.info":  origin("https://gitlab.com/acme/repo", ""),
		"/example.org/unknown/@v/v1.0.0.info": "",
		"/example.org/escape/@v/v1.0.0.info":  origin("https://github.com/acme/repo", "a/../.."),
		"/example.org/broken/@v/v1.0.0.info":  "{",
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/example.org/down/@v/v1.0.0.info" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if r.URL.Path == "/gopkg.in/yaml.v1/@v/v1.0.0.info" {
			_, _ = io.WriteString(w, origin("https://github.com/go-yaml/yaml", ""))
			return
		}
		if body, ok := infos[r.URL.Path]; ok && body != "" {
			_, _ = io.WriteString(w, body)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	root := t.TempDir()
	put(t, root, "go.mod", "module app\ngo 1.27.5\nrequire (\n"+strings.Join([]string{
		"github.com/acme/sdk/service/s3 v1.0.0",
		"github.com/acme/lib v1.0.0",
		"github.com/acme/lib/v2 v2.0.0",
		"golang.org/x/text v0.3.0",
		"example.org/vanity v1.0.0",
		"example.org/lib v1.0.0",
		"example.org/gitlab v1.0.0",
		"example.org/unknown v1.0.0",
		"example.org/broken v1.0.0",
		"example.org/escape v1.0.0",
		"gopkg.in/yaml.v0 v0.1.0",
		"example.org/down v1.0.0",
	}, "\n")+"\n)\n")
	c := start(t, root, nil, "GOPROXY="+server.URL)
	resolve := func(name string, versions ...string) ([]sdk.ReleaseSource, error) {
		return c.ResolveSources(
			t.Context(),
			sdk.ResolveSourcesParams{Dependency: dep(t, c, name), Versions: versions},
		)
	}
	source := func(notes string, src map[string]any, versions ...string) sdk.ReleaseSource {
		return sdk.ReleaseSource{Notes: notes, Source: src, Versions: versions}
	}
	prefixes := func(p ...string) []any {
		out := make([]any, len(p))
		for i := range p {
			out[i] = p[i]
		}
		return out
	}

	t.Run("submodule", func(t *testing.T) {
		got, err := resolve("github.com/acme/sdk/service/s3", "v1.2.3", "v1.2.4")
		require.NoError(t, err)
		require.Equal(t, []sdk.ReleaseSource{source("github", map[string]any{
			"repository": "acme/sdk", "directory": "service/s3", "tagPrefixes": prefixes("service/s3"),
		}, "v1.2.3", "v1.2.4")}, got)
	})
	t.Run("root module and incompatible", func(t *testing.T) {
		got, err := resolve("github.com/acme/lib", "v1.2.3", "v2.0.0+incompatible")
		require.NoError(t, err)
		require.Equal(t, []sdk.ReleaseSource{source("github", map[string]any{
			"repository": "acme/lib", "tagPrefixes": prefixes(""),
		}, "v1.2.3", "v2.0.0+incompatible")}, got)
	})
	t.Run("pseudo-version", func(t *testing.T) {
		got, err := resolve("github.com/acme/lib", "v0.0.0-20240101000000-abcdef123456", "v1.2.3")
		require.NoError(t, err)
		require.Equal(t, []sdk.ReleaseSource{
			source("github", map[string]any{
				"repository": "acme/lib", "tagPrefixes": prefixes(""), "ref": "abcdef123456",
			}, "v0.0.0-20240101000000-abcdef123456"),
			source("github", map[string]any{"repository": "acme/lib", "tagPrefixes": prefixes("")}, "v1.2.3"),
		}, got)
	})
	t.Run("official subrepository", func(t *testing.T) {
		got, err := resolve("golang.org/x/text", "v0.4.0")
		require.NoError(t, err)
		require.Equal(t, []sdk.ReleaseSource{source("github", map[string]any{
			"repository": "golang/text", "tagPrefixes": prefixes(""),
		}, "v0.4.0")}, got)
	})
	t.Run("vanity path", func(t *testing.T) {
		got, err := resolve("example.org/vanity", "v1.0.0")
		require.NoError(t, err)
		require.Equal(t, []sdk.ReleaseSource{source("github", map[string]any{
			"repository": "acme/repo", "directory": "sub", "tagPrefixes": prefixes("sub"),
		}, "v1.0.0")}, got)
	})
	t.Run("major versions in two repositories", func(t *testing.T) {
		got, err := resolve("example.org/lib", "v1.3.0", "v2.0.0", "v2.1.0")
		require.NoError(t, err)
		require.Equal(t, []sdk.ReleaseSource{
			source("github", map[string]any{"repository": "acme/old", "tagPrefixes": prefixes("")}, "v1.3.0"),
			source("github", map[string]any{"repository": "acme/new", "tagPrefixes": prefixes("")}, "v2.0.0", "v2.1.0"),
		}, got)
	})
	t.Run("not on GitHub", func(t *testing.T) {
		for _, name := range []string{"example.org/gitlab", "example.org/unknown"} {
			got, err := resolve(name, "v1.0.0")
			require.NoError(t, err)
			require.NotNil(t, got)
			require.Empty(t, got)
		}
	})
	t.Run("go", func(t *testing.T) {
		got, err := c.ResolveSources(
			t.Context(),
			sdk.ResolveSourcesParams{Dependency: dep(t, c, "go"), Versions: []string{"1.28.0"}},
		)
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)
	})
	t.Run("version of no path", func(t *testing.T) {
		for _, v := range []string{"latest", "v1.2.3"} {
			_, err := resolve("github.com/acme/lib/v2", v)
			require.ErrorIs(t, err, sdk.ErrInvalidInput)
		}
	})
	t.Run("gopkg.in major", func(t *testing.T) {
		got, err := resolve("gopkg.in/yaml.v0", "v1.0.0")
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, []string{"v1.0.0"}, got[0].Versions)
	})
	t.Run("shorthand version", func(t *testing.T) {
		_, err := resolve("github.com/acme/lib", "v1.2")
		require.ErrorIs(t, err, sdk.ErrInvalidInput)
	})
	t.Run("failures", func(t *testing.T) {
		_, err := resolve("example.org/down", "v1.0.0")
		require.ErrorIs(t, err, sdk.ErrHTTP)
		for _, name := range []string{"example.org/broken", "example.org/escape"} {
			_, err = resolve(name, "v1.0.0")
			require.ErrorIs(t, err, sdk.ErrInvalidResponse)
		}
	})
}
