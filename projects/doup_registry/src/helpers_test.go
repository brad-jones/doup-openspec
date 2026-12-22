package src

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	dockerconfig "github.com/docker/go-sdk/config"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	dockerregistry "github.com/moby/moby/api/types/registry"
	"github.com/stretchr/testify/require"
)

// fastBackoff keeps retries quick in tests.
var fastBackoff = remote.Backoff{Duration: time.Millisecond, Factor: 1, Steps: 3}

// startRegistry serves an in-memory registry over plain HTTP on 127.0.0.1, wrapped by wrap (if any), & returns its
// host.
func startRegistry(t *testing.T, wrap func(http.Handler) http.Handler) string {
	t.Helper()
	handler := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	if wrap != nil {
		handler = wrap(handler)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://")
}

// pushImage pushes a random single-platform image as repository:tag & returns its digest.
func pushImage(t *testing.T, repository, tag string) string {
	t.Helper()
	image, err := random.Image(64, 1)
	require.NoError(t, err)
	ref, err := name.NewTag(repository + ":" + tag)
	require.NoError(t, err)
	require.NoError(t, remote.Write(ref, image))
	digest, err := image.Digest()
	require.NoError(t, err)
	return digest.String()
}

// pushIndex pushes a random multi-platform image index as repository:tag & returns its digest.
func pushIndex(t *testing.T, repository, tag string) string {
	t.Helper()
	index, err := random.Index(64, 1, 2)
	require.NoError(t, err)
	ref, err := name.NewTag(repository + ":" + tag)
	require.NoError(t, err)
	require.NoError(t, remote.WriteIndex(ref, index))
	digest, err := index.Digest()
	require.NoError(t, err)
	return digest.String()
}

// tagImages pushes one random image to repository, then puts its manifest under every one of tags.
func tagImages(t *testing.T, repository string, tags []string) {
	t.Helper()
	pushImage(t, repository, tags[0])
	image, err := remote.Get(mustTag(t, repository+":"+tags[0]))
	require.NoError(t, err)
	host, path, _ := strings.Cut(repository, "/")
	for _, tag := range tags[1:] {
		request, err := http.NewRequest(http.MethodPut,
			"http://"+host+"/v2/"+path+"/manifests/"+tag, bytes.NewReader(image.Manifest))
		require.NoError(t, err)
		request.Header.Set("Content-Type", string(image.MediaType))
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		_ = response.Body.Close()
		require.Equal(t, http.StatusCreated, response.StatusCode)
	}
}

func mustTag(t *testing.T, reference string) name.Tag {
	t.Helper()
	tag, err := name.NewTag(reference)
	require.NoError(t, err)
	return tag
}

// withLinkHeader adds the `Link` header a paging registry sends, which the in-memory registry leaves out, to every
// tags list holding as many tags as were asked for.
func withLinkHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/tags/list") || r.URL.Query().Get("n") == "" {
			next.ServeHTTP(w, r)
			return
		}
		recorder := httptest.NewRecorder()
		next.ServeHTTP(recorder, r)
		var body struct {
			Tags []string `json:"tags"`
		}
		_ = json.Unmarshal(recorder.Body.Bytes(), &body)
		if n, _ := strconv.Atoi(r.URL.Query().Get("n")); n > 0 && len(body.Tags) == n {
			next := url.URL{Path: r.URL.Path, RawQuery: url.Values{
				"n": {strconv.Itoa(n)}, "last": {body.Tags[len(body.Tags)-1]},
			}.Encode()}
			w.Header().Set("Link", fmt.Sprintf(`<%s>; rel="next"`, next.String()))
		}
		for key, values := range recorder.Header() {
			w.Header()[key] = values
		}
		w.WriteHeader(recorder.Code)
		_, _ = w.Write(recorder.Body.Bytes())
	})
}

// withoutDigestHeader removes `Docker-Content-Digest` from every manifest response.
func withoutDigestHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/manifests/") {
			w = &headerDropper{ResponseWriter: w, drop: "Docker-Content-Digest"}
		}
		next.ServeHTTP(w, r)
	})
}

type headerDropper struct {
	http.ResponseWriter
	drop string
}

func (d *headerDropper) WriteHeader(code int) {
	d.Header().Del(d.drop)
	d.ResponseWriter.WriteHeader(code)
}

func (d *headerDropper) Write(b []byte) (int, error) {
	d.Header().Del(d.drop)
	return d.ResponseWriter.Write(b)
}

// failOnce answers the first manifest read (HEAD or GET) after it is armed with status, then serves normally. It is
// armed after the fixtures are pushed, as pushing reads manifests too.
type failOnce struct {
	status        int
	armed, failed atomic.Bool
}

func (f *failOnce) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		read := r.Method == http.MethodHead || r.Method == http.MethodGet
		if f.armed.Load() && read && strings.Contains(r.URL.Path, "/manifests/") && f.failed.CompareAndSwap(false, true) {
			w.WriteHeader(f.status)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requests counts the requests a registry gets.
type requests struct {
	mu   sync.Mutex
	seen []string
}

func (c *requests) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.seen = append(c.seen, r.Method+" "+r.URL.Path)
		c.mu.Unlock()
		next.ServeHTTP(w, r)
	})
}

func (c *requests) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.seen)
}

// tokenAuth puts a registry behind a bearer challenge, with a token service on the same server that wants user &
// password as basic auth, counts its requests, records their scopes & can fail its first request.
type tokenAuth struct {
	user, password, token string
	failFirst             bool

	tokens atomic.Int32
	mu     sync.Mutex
	scopes []string
}

func (a *tokenAuth) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			a.serveToken(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+a.token {
			w.Header().Set("WWW-Authenticate",
				fmt.Sprintf(`Bearer realm="http://%s/token",service="test"`, r.Host))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"errors":[{"code":"UNAUTHORIZED","message":"authentication required"}]}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *tokenAuth) serveToken(w http.ResponseWriter, r *http.Request) {
	count := a.tokens.Add(1)
	a.mu.Lock()
	a.scopes = append(a.scopes, r.URL.Query()["scope"]...)
	a.mu.Unlock()
	user, password, ok := r.BasicAuth()
	if (a.failFirst && count == 1) || !ok || user != a.user || password != a.password {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"errors":[{"code":"UNAUTHORIZED","message":"bad credentials"}]}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"token": a.token})
}

// staticKeys is a keychain over a docker config holding user & password for host.
func staticKeys(logger *slog.Logger, host, user, password string) *keychain {
	keys := newKeychain(logger)
	keys.load = func() (dockerconfig.Config, error) {
		return dockerconfig.Config{AuthConfigs: map[string]dockerregistry.AuthConfig{
			host: {Username: user, Password: password},
		}}, nil
	}
	return keys
}

// anonymousKeys is a keychain over an empty docker config.
func anonymousKeys(logger *slog.Logger) *keychain {
	keys := newKeychain(logger)
	keys.load = func() (dockerconfig.Config, error) { return dockerconfig.Config{}, nil }
	return keys
}

// debugLogger logs every record as JSON into the returned buffer.
func debugLogger() (*slog.Logger, *syncBuffer) {
	buffer := &syncBuffer{}
	return slog.New(slog.NewJSONHandler(buffer, &slog.HandlerOptions{Level: slog.LevelDebug})), buffer
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// testClient is a client for tests: quick retries & a docker config with no credentials unless keys is given.
func testClient(logger *slog.Logger, keys *keychain) *Client {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if keys == nil {
		keys = anonymousKeys(logger)
	}
	backoff := fastBackoff
	return newClient(Options{Logger: logger}, internal{backoff: &backoff, keys: keys})
}

// labelled is a random image whose config has labels.
func labelled(t *testing.T, labels map[string]string) v1.Image {
	t.Helper()
	image, err := random.Image(64, 1)
	require.NoError(t, err)
	config, err := image.ConfigFile()
	require.NoError(t, err)
	config.Config.Labels = labels
	image, err = mutate.ConfigFile(image, config)
	require.NoError(t, err)
	return image
}

// pushLabelled pushes a random single-platform image with labels as repository:tag.
func pushLabelled(t *testing.T, repository, tag string, labels map[string]string) {
	t.Helper()
	require.NoError(t, remote.Write(mustTag(t, repository+":"+tag), labelled(t, labels)))
}
