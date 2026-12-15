package src

import (
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recorder is a transport that records each request it is given & answers with a fixed error.
type recorder struct {
	mu   sync.Mutex
	urls []string
}

var errRecorded = errors.New("recorded")

func (r *recorder) RoundTrip(request *http.Request) (*http.Response, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.urls = append(r.urls, request.URL.String())
	return nil, errRecorded
}

func (r *recorder) sent() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.urls...)
}

func TestLoopbackOnlyHTTP(t *testing.T) {
	sent := []string{
		"https://ghcr.io/v2/",
		"https://10.0.0.5:5000/v2/",
		"http://localhost:5000/v2/",
		"http://127.0.0.1:5000/v2/",
		"http://127.1.2.3/v2/",
		"http://[::1]:5000/v2/",
	}
	refused := []string{
		"http://10.0.0.5:5000/v2/",
		"http://192.168.1.2/v2/",
		"http://registry.localhost/v2/",
		"http://ghcr.io/token",
	}
	for _, url := range sent {
		t.Run(url, func(t *testing.T) {
			next := &recorder{}
			_, err := loopbackOnlyHTTP{next: next}.RoundTrip(newRequest(t, url))
			assert.ErrorIs(t, err, errRecorded)
			assert.Equal(t, []string{url}, next.sent())
		})
	}
	for _, url := range refused {
		t.Run(url, func(t *testing.T) {
			next := &recorder{}
			_, err := loopbackOnlyHTTP{next: next}.RoundTrip(newRequest(t, url))
			var refusal *PlainHTTPRefusedError
			require.ErrorAs(t, err, &refusal)
			assert.Contains(t, err.Error(), "plain HTTP is only allowed to loopback registries")
			assert.Empty(t, next.sent(), "never sent")
		})
	}
}

func newRequest(t *testing.T, url string) *http.Request {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, url, nil)
	require.NoError(t, err)
	return request
}
