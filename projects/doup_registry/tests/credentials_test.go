package tests

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"
)

const (
	robot    = "robot"
	password = "s3cr3t-password"
)

// basicAuthRegistry serves an in-memory registry on 127.0.0.1 that wants robot & password as basic auth, with one
// image pushed as acme/private:1.0.0, & returns its repository.
func basicAuthRegistry(t *testing.T) string {
	t.Helper()
	inner := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != robot || pass != password {
			w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	repository := strings.TrimPrefix(server.URL, "http://") + "/acme/private"
	push(t, repository+":1.0.0", remote.WithAuth(&authn.Basic{Username: robot, Password: password}))
	return repository
}

// publicRegistry serves an in-memory registry on 127.0.0.1 without auth, with one image pushed as acme/public:1.0.0, &
// returns its repository.
func publicRegistry(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(server.Close)
	repository := strings.TrimPrefix(server.URL, "http://") + "/acme/public"
	push(t, repository+":1.0.0")
	return repository
}

func push(t *testing.T, reference string, options ...remote.Option) {
	t.Helper()
	image, err := random.Image(64, 1)
	require.NoError(t, err)
	ref, err := name.NewTag(reference)
	require.NoError(t, err)
	require.NoError(t, remote.Write(ref, image, options...))
}

// dockerConfig points DOCKER_CONFIG at a temp dir holding config as its config.json.
func dockerConfig(t *testing.T, config map[string]any) {
	t.Helper()
	dir := t.TempDir()
	data, err := json.Marshal(config)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.json"), data, 0o600))
	t.Setenv("DOCKER_CONFIG", dir)
	t.Setenv("DOCKER_AUTH_CONFIG", "")
}

// credentialHelper puts a `docker-credential-<name>` script on PATH that answers robot & password for any registry.
func credentialHelper(t *testing.T, name string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake credential helper is a shell script")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\ncat >/dev/null\necho '{\"Username\":\"" + robot + "\",\"Secret\":\"" + password + "\"}'\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "docker-credential-"+name), []byte(script), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// capture is a logger keeping every record as JSON.
func capture() (*slog.Logger, *lockedBuffer) {
	buffer := &lockedBuffer{}
	return slog.New(slog.NewJSONHandler(buffer, &slog.HandlerOptions{Level: slog.LevelDebug})), buffer
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestCredentialHelper(t *testing.T) {
	repository := basicAuthRegistry(t)
	host, _, _ := strings.Cut(repository, "/")
	credentialHelper(t, "doup-test")
	dockerConfig(t, map[string]any{"credHelpers": map[string]string{host: "doup-test"}})
	logger, logs := capture()

	tags, err := doupregistry.New(doupregistry.Options{Logger: logger}).ListTags(context.Background(), repository)
	require.NoError(t, err)
	assert.Equal(t, []string{"1.0.0"}, tags)
	assert.NotContains(t, logs.String(), password)
}

func TestStoredAuths(t *testing.T) {
	repository := basicAuthRegistry(t)
	host, _, _ := strings.Cut(repository, "/")
	dockerConfig(t, map[string]any{"auths": map[string]any{
		host: map[string]string{"auth": base64.StdEncoding.EncodeToString([]byte(robot + ":" + password))},
	}})

	digest, err := doupregistry.New(doupregistry.Options{}).Resolve(context.Background(), repository, "1.0.0")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(digest, "sha256:"), digest)
}

func TestWithoutCredentials(t *testing.T) {
	repository := basicAuthRegistry(t)
	dockerConfig(t, map[string]any{})

	_, err := doupregistry.New(doupregistry.Options{}).ListTags(context.Background(), repository)
	var unauthorized *doupregistry.UnauthorizedError
	require.ErrorAs(t, err, &unauthorized)
}

func TestBrokenCredentialHelper(t *testing.T) {
	repository := publicRegistry(t)
	host, _, _ := strings.Cut(repository, "/")
	dockerConfig(t, map[string]any{"credHelpers": map[string]string{host: "doup-test-not-installed"}})
	logger, logs := capture()

	tags, err := doupregistry.New(doupregistry.Options{Logger: logger}).ListTags(context.Background(), repository)
	require.NoError(t, err, "listed anonymously")
	assert.Equal(t, []string{"1.0.0"}, tags)
	assert.Contains(t, logs.String(), `"level":"WARN"`)
	assert.Contains(t, logs.String(), `"registry":"`+host+`"`)
	assert.Contains(t, logs.String(), "doup-test-not-installed")
}

func TestNoDockerConfig(t *testing.T) {
	repository := publicRegistry(t)
	t.Setenv("DOCKER_CONFIG", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("DOCKER_AUTH_CONFIG", "")
	logger, logs := capture()

	tags, err := doupregistry.New(doupregistry.Options{Logger: logger}).ListTags(context.Background(), repository)
	require.NoError(t, err)
	assert.Equal(t, []string{"1.0.0"}, tags)
	assert.NotContains(t, logs.String(), `"level":"WARN"`)
}
