package src

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeGitHub serves GitHub's API & downloads, & records every request's headers.
type fakeGitHub struct {
	*httptest.Server
	mu       sync.Mutex
	requests map[string]http.Header // by path
	handlers map[string]http.HandlerFunc
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{requests: map[string]http.Header{}, handlers: map[string]http.HandlerFunc{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests[r.URL.Path] = r.Header.Clone()
		handler, ok := f.handlers[r.URL.Path]
		f.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		handler(w, r)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeGitHub) handle(path string, handler http.HandlerFunc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handlers[path] = handler
}

func (f *fakeGitHub) request(path string) http.Header {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[path]
}

func (f *fakeGitHub) json(path string, status int, body any) {
	f.handle(path, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	})
}

const latestPath = "/repos/brad-jones/doup-openspec/releases/latest"

// release serves a latest release tagged tag, with an asset per name, each downloaded from /download/<name>.
func (f *fakeGitHub) release(tag string, assets map[string]string) {
	list := []map[string]any{}
	for name, digest := range assets {
		list = append(list, map[string]any{
			"name":                 name,
			"browser_download_url": f.URL + "/download/" + name,
			"size":                 3,
			"digest":               digest,
		})
	}
	f.json(latestPath, http.StatusOK, map[string]any{
		"tag_name": tag,
		"html_url": "https://github.com/brad-jones/doup-openspec/releases/tag/" + tag,
		"assets":   list,
	})
}

func (f *fakeGitHub) client(opts Options) *Client {
	opts.APIURL = f.URL
	return New(opts)
}

func sha256Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestLatestRelease(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.release("v0.2.0", map[string]string{"doup-linux-amd64.tar.gz": ""})

	release, err := gh.client(Options{GOOS: "linux", GOARCH: "amd64"}).Latest(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "0.2.0", release.Version.String())
	assert.Equal(t, "https://github.com/brad-jones/doup-openspec/releases/tag/v0.2.0", release.URL)
	require.NotNil(t, release.Asset)
	assert.Equal(t, "doup-linux-amd64.tar.gz", release.Asset.Name)
	assert.Equal(t, gh.URL+"/download/doup-linux-amd64.tar.gz", release.Asset.URL)
	assert.Equal(t, int64(3), release.Asset.Size)

	header := gh.request(latestPath)
	assert.Equal(t, "application/vnd.github+json", header.Get("Accept"))
	assert.Equal(t, "2022-11-28", header.Get("X-GitHub-Api-Version"))
}

func TestLatestReleaseOfAnotherRepo(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.json("/repos/acme/doup/releases/latest", http.StatusOK, map[string]any{"tag_name": "v1.0.0"})

	release, err := gh.client(Options{Repo: "acme/doup"}).Latest(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "1.0.0", release.Version.String())
}

func TestTagThatIsntAVersion(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.release("nightly", nil)

	_, err := gh.client(Options{}).Latest(context.Background())
	var invalid *InvalidVersionError
	require.ErrorAs(t, err, &invalid)
	assert.Contains(t, err.Error(), `"nightly"`)
}

func TestNoToken(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.release("v0.2.0", map[string]string{"doup-linux-amd64.tar.gz": ""})
	gh.handle("/download/doup-linux-amd64.tar.gz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("abc"))
	})
	client := gh.client(Options{GOOS: "linux", GOARCH: "amd64", UserAgent: "doup/0.1.2"})

	release, err := client.Latest(context.Background())
	require.NoError(t, err)
	_, err = client.Download(context.Background(), release.Asset, nil)
	require.NoError(t, err)

	for _, path := range []string{latestPath, "/download/doup-linux-amd64.tar.gz"} {
		assert.Empty(t, gh.request(path).Get("Authorization"), path)
		assert.Equal(t, "doup/0.1.2", gh.request(path).Get("User-Agent"), path)
	}
}

func TestTokenSet(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.release("v0.2.0", map[string]string{"doup-linux-amd64.tar.gz": ""})
	gh.handle("/download/doup-linux-amd64.tar.gz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("abc"))
	})
	client := gh.client(Options{GOOS: "linux", GOARCH: "amd64", Token: "ghp_secret", UserAgent: "doup/0.1.2"})

	release, err := client.Latest(context.Background())
	require.NoError(t, err)
	_, err = client.Download(context.Background(), release.Asset, nil)
	require.NoError(t, err)

	assert.Equal(t, "Bearer ghp_secret", gh.request(latestPath).Get("Authorization"))
	assert.Empty(t, gh.request("/download/doup-linux-amd64.tar.gz").Get("Authorization"))
	assert.Equal(t, "doup/0.1.2", gh.request("/download/doup-linux-amd64.tar.gz").Get("User-Agent"))
}

func TestRateLimited(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			gh := newFakeGitHub(t)
			gh.json(latestPath, status, map[string]any{"message": "API rate limit exceeded"})

			_, err := gh.client(Options{Token: "ghp_secret"}).Latest(context.Background())
			var limited *RateLimitError
			require.ErrorAs(t, err, &limited)
			assert.Equal(t, status, limited.Status)
			assert.Contains(t, err.Error(), "GitHub refused")
			assert.Contains(t, err.Error(), "probably because of its rate limit")
			assert.Contains(t, err.Error(), "set GITHUB_TOKEN")
			assert.NotContains(t, err.Error(), "ghp_secret")
		})
	}
}

func TestOtherStatus(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.json(latestPath, http.StatusInternalServerError, map[string]any{})

	_, err := gh.client(Options{}).Latest(context.Background())
	var response *ResponseError
	require.ErrorAs(t, err, &response)
	assert.Contains(t, err.Error(), gh.URL+latestPath)
	assert.Contains(t, err.Error(), "500")
}

func TestArchiveForThePlatform(t *testing.T) {
	cases := map[string]struct{ goos, goarch, want string }{
		"Linux arm64": {"linux", "arm64", "doup-linux-arm64.tar.gz"},
		"Windows":     {"windows", "amd64", "doup-windows-amd64.zip"},
		"No archive":  {"darwin", "arm64", ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			gh := newFakeGitHub(t)
			gh.release("v0.2.0", map[string]string{
				"doup-linux-arm64.tar.gz":          "",
				"doup-linux-amd64.tar.gz":          "",
				"doup-windows-amd64.zip":           "",
				"doup_bindgen-darwin-arm64.tar.gz": "",
			})

			release, err := gh.client(Options{GOOS: tc.goos, GOARCH: tc.goarch}).Latest(context.Background())
			require.NoError(t, err)
			if tc.want == "" {
				assert.Nil(t, release.Asset)
				return
			}
			require.NotNil(t, release.Asset)
			assert.Equal(t, tc.want, release.Asset.Name)
		})
	}
}

func TestDownloadChecksTheDigest(t *testing.T) {
	archive := []byte("abc")
	digest := sha256Digest(archive)
	other := sha256Digest([]byte("xyz"))

	cases := map[string]struct {
		digest  string
		wantErr func(t *testing.T, err error)
	}{
		"Match":           {digest: digest},
		"Upper case hex":  {digest: "sha256:" + strings.ToUpper(strings.TrimPrefix(digest, "sha256:"))},
		"Upper case algo": {digest: "SHA256:" + strings.TrimPrefix(digest, "sha256:")},
		"No digest":       {digest: ""},
		"Corrupt download": {digest: other, wantErr: func(t *testing.T, err error) {
			var corrupt *CorruptError
			require.ErrorAs(t, err, &corrupt)
			assert.Contains(t, err.Error(), "doup-linux-amd64.tar.gz")
			assert.Contains(t, err.Error(), digest)
			assert.Contains(t, err.Error(), other)
		}},
		"Another algorithm": {digest: "md5:900150983cd24fb0d6963f7d28e17f72", wantErr: func(t *testing.T, err error) {
			var unsupported *UnsupportedDigestError
			require.ErrorAs(t, err, &unsupported)
			assert.Contains(t, err.Error(), "md5:900150983cd24fb0d6963f7d28e17f72")
			assert.Contains(t, err.Error(), "doup-linux-amd64.tar.gz")
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			gh := newFakeGitHub(t)
			gh.handle("/download/doup-linux-amd64.tar.gz", func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(archive)
			})
			asset := &Asset{
				Name: "doup-linux-amd64.tar.gz", URL: gh.URL + "/download/doup-linux-amd64.tar.gz",
				Size: 3, Digest: tc.digest,
			}

			var progress []int64
			got, err := gh.client(Options{}).
				Download(context.Background(), asset, func(read int64) { progress = append(progress, read) })
			if tc.wantErr != nil {
				tc.wantErr(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, archive, got)
			require.NotEmpty(t, progress)
			assert.Equal(t, int64(3), progress[len(progress)-1])
		})
	}
}

func TestDownloadCancelledMidStream(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.handle("/download/doup-linux-amd64.tar.gz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		_, _ = w.Write(make([]byte, 1024))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	asset := &Asset{Name: "doup-linux-amd64.tar.gz", URL: gh.URL + "/download/doup-linux-amd64.tar.gz"}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := gh.client(Options{}).Download(ctx, asset, func(int64) { cancel() })
	require.ErrorIs(t, err, context.Canceled)
}
