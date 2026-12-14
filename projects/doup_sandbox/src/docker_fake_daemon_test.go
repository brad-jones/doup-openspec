package src

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/moby/moby/client"
	"github.com/stretchr/testify/require"
)

// apiVersion strips the API version the client prefixes paths with.
var apiVersion = regexp.MustCompile(`^/v[0-9.]+`)

// fakeDaemonServer serves a fake Docker API on handle (given the path without its version). Pings are answered, &
// versions with engineVersion. Anything handle doesn't write is a 404.
func fakeDaemonServer(
	t *testing.T,
	engineVersion string,
	handle func(w http.ResponseWriter, r *http.Request, path string),
) *client.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := apiVersion.ReplaceAllString(r.URL.Path, "")
		switch path {
		case "/_ping":
			w.Header().Set("Api-Version", "1.52")
			_, _ = w.Write([]byte("OK"))
		case "/version":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Version":"` + engineVersion + `","ApiVersion":"1.52"}`))
		default:
			handle(w, r, path)
		}
	}))
	t.Cleanup(server.Close)
	cli, err := client.New(client.WithHost("tcp://" + server.Listener.Addr().String()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = cli.Close() })
	return cli
}

// fakeDaemon is a Docker strategy talking to a fake Docker API of Docker Engine 29.
func fakeDaemon(
	t *testing.T,
	options DockerOptions,
	handle func(w http.ResponseWriter, r *http.Request, path string),
) *dockerStrategy {
	t.Helper()
	cli := fakeDaemonServer(t, "29.0.0", handle)
	s, err := newDockerStrategy(t.Context(), cli, options)
	require.NoError(t, err)
	t.Cleanup(func() {
		s.cancel()
		s.reaper.stop()
	})
	return s
}

func notFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`{"message":"not found"}`))
}

// syncBuffer is a bytes.Buffer safe to write from many goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}
