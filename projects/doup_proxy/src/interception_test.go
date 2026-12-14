package src

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func echoHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Proto", r.Proto)
		w.Header().Set("X-Proxy-Authorization", r.Header.Get("Proxy-Authorization"))
		w.Header().Set("X-Connection-Named", r.Header.Get("X-Hop"))
		_, _ = fmt.Fprintf(w, "%s %s", r.Method, r.URL.RequestURI())
	})
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()
	return string(must(io.ReadAll(resp.Body)))
}

// Scenario: Plugin connects (on its session's address)
// Scenario: Absolute form
func TestPlainHTTPIsForwarded(t *testing.T) {
	env := newTestEnv(t)
	port := env.server(echoHandler(), false)
	proxy := newTestProxy(t, env)
	proxy.open(SessionConfig{})

	resp, err := proxy.client(false).Get(fmt.Sprintf("http://example.com:%d/a?b=c", port))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "GET /a?b=c", readBody(t, resp))
	report := env.lastReport()
	assert.Equal(t, DecisionAllowed, report.Decision)
	assert.Equal(t, fmt.Sprintf("http://example.com:%d/a?b=c", port), report.URL)
	assert.Equal(t, "plugin-1", report.SessionID)
}

// Scenario: Origin form
func TestOriginFormOutsideATunnelIsRefused(t *testing.T) {
	env := newTestEnv(t)
	proxy := newTestProxy(t, env)
	proxy.open(SessionConfig{})
	resp := proxy.raw("GET /a HTTP/1.1\r\nHost: example.com\r\n\r\n")
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// Scenario: Tunnel
func TestHTTPSIsIntercepted(t *testing.T) {
	env := newTestEnv(t)
	port := env.server(echoHandler(), true)
	proxy := newTestProxy(t, env)
	proxy.open(SessionConfig{Allow: rules(t, "api.example.com")})

	resp, err := proxy.client(false).Get(fmt.Sprintf("https://api.example.com:%d/a", port))
	require.NoError(t, err)
	assert.Equal(t, "GET /a", readBody(t, resp))
	assert.Equal(t, "doup proxy CA", resp.TLS.PeerCertificates[0].Issuer.Organization[0]+" proxy CA")
	assert.Equal(t, fmt.Sprintf("https://api.example.com:%d/a", port), env.lastReport().URL)

	// HTTPS without CONNECT.
	raw := proxy.raw(fmt.Sprintf("GET https://api.example.com:%d/a HTTP/1.1\r\nHost: api.example.com\r\n\r\n", port))
	assert.Equal(t, http.StatusBadRequest, raw.StatusCode)
}

// Scenario: Wrong host in tunnel
func TestAWrongHostInATunnelIsMisdirected(t *testing.T) {
	env := newTestEnv(t)
	port := env.server(echoHandler(), true)
	proxy := newTestProxy(t, env)
	proxy.open(SessionConfig{})

	req := must(http.NewRequest(http.MethodGet, fmt.Sprintf("https://api.example.com:%d/a", port), nil))
	req.Host = "other.example.com"
	resp, err := proxy.client(false).Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusMisdirectedRequest, resp.StatusCode)
}

// Scenario: Denied host (CONNECT, before the handshake)
// Scenario: Denied request (refusals say why)
func TestTunnelsAreCheckedBeforeTheHandshake(t *testing.T) {
	env := newTestEnv(t)
	proxy := newTestProxy(t, env)
	proxy.open(SessionConfig{Deny: rules(t, "denied.example.com")})

	resp := proxy.raw("CONNECT denied.example.com:443 HTTP/1.1\r\nHost: denied.example.com:443\r\n\r\n")
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	reason := resp.Header.Get("X-Doup-Reason")
	assert.Equal(t, `denied.example.com:443 is denied by "denied.example.com"`, reason)
	assert.Contains(t, readBody(t, resp), reason)
	assert.Equal(t, "text/plain; charset=utf-8", resp.Header.Get("Content-Type"))
	report := env.lastReport()
	assert.Equal(t, http.MethodConnect, report.Method)
	assert.Equal(t, DecisionDenied, report.Decision)
}

// Scenario: Self-signed destination
func TestUpstreamTLSIsVerified(t *testing.T) {
	env := newTestEnv(t)
	server := httptest.NewTLSServer(echoHandler())
	t.Cleanup(server.Close)
	proxy := newTestProxy(t, env)
	proxy.open(SessionConfig{})

	resp, err := proxy.client(false).Get("https://example.com:" + strings.Split(server.URL, ":")[2] + "/")
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadGateway, resp.StatusCode)
	assert.Contains(t, readBody(t, resp), "certificate")
	assert.Equal(t, DecisionError, env.lastReport().Decision)
}

// Scenario: HTTP/2 client
func TestHTTP2IsUsedWhereOffered(t *testing.T) {
	env := newTestEnv(t)
	port := env.server(echoHandler(), true)
	proxy := newTestProxy(t, env)
	proxy.open(SessionConfig{})
	client := proxy.client(true)
	url := fmt.Sprintf("https://api.example.com:%d/", port)

	// A first request opens the tunnel, then two at once share it.
	resp, err := client.Get(url)
	require.NoError(t, err)
	readBody(t, resp)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			resp, err := client.Get(url)
			if assert.NoError(t, err) {
				assert.Equal(t, 2, resp.ProtoMajor, "plugin to proxy")
				assert.Equal(t, "HTTP/2.0", resp.Header.Get("X-Proto"), "proxy to destination")
				readBody(t, resp)
			}
		})
	}
	wg.Wait()
	assert.Equal(t, int32(1), proxy.accepted.Load())
}

// Scenario: Websocket
func TestUpgradesAreNotSupported(t *testing.T) {
	env := newTestEnv(t)
	port := env.server(echoHandler(), false)
	proxy := newTestProxy(t, env)
	proxy.open(SessionConfig{})
	req := must(http.NewRequest(http.MethodGet, fmt.Sprintf("http://example.com:%d/", port), nil))
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	resp, err := proxy.client(false).Do(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotImplemented, resp.StatusCode)

	resp, _, err = env.send(env.session(SessionConfig{ID: "two-hosts"}), http.MethodGet, SchemeHTTP, "example.com",
		port, "/", headers("Host", "a.example.com", "Host", "b.example.com"), "")
	require.Nil(t, resp)
	assert.Equal(t, http.StatusBadRequest, err.(*SendError).Status)
}

// Scenario: Connection refused
func TestUnreachableDestinationsAreABadGateway(t *testing.T) {
	env := newTestEnv(t)
	proxy := newTestProxy(t, env)
	proxy.open(SessionConfig{})
	// Nothing listens on the port once the server is closed.
	closed := httptest.NewServer(echoHandler())
	closedPort := strings.Split(closed.URL, ":")[2]
	closed.Close()

	resp, err := proxy.client(false).Get("http://example.com:" + closedPort + "/")
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadGateway, resp.StatusCode)
	assert.Equal(t, DecisionError, env.lastReport().Decision)
}

// Scenario: Stalled body
func TestAStalledBodyClosesThePluginsConnection(t *testing.T) {
	env := newTestEnv(t)
	env.deps.timeouts = Timeouts{Connect: time.Second, FirstByte: time.Second, BetweenBytes: 100 * time.Millisecond}
	release := make(chan struct{})
	port := env.server(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		<-release
	}), false)
	t.Cleanup(func() { close(release) })
	proxy := newTestProxy(t, env)
	proxy.open(SessionConfig{})

	// The connection is closed: before the headers were flushed, or part way through the body.
	resp, err := proxy.client(false).Get(fmt.Sprintf("http://example.com:%d/", port))
	if err == nil {
		_, err = io.ReadAll(resp.Body)
	}
	assert.Error(t, err, "the response must not look complete")
	report := env.lastReport()
	assert.Equal(t, DecisionError, report.Decision)
	assert.Contains(t, *report.Reason, ErrBodyTimeout.Error())
}

// Scenario: Proxy-Authorization
func TestHopByHopHeadersAreDropped(t *testing.T) {
	env := newTestEnv(t)
	port := env.server(echoHandler(), false)
	session := env.session(SessionConfig{})
	resp, _, err := env.send(session, http.MethodGet, SchemeHTTP, "example.com", port, "/",
		headers("Proxy-Authorization", "Basic abc", "Connection", "X-Hop", "X-Hop", "1"), "")
	require.NoError(t, err)
	assert.Empty(t, resp.Header.Get("X-Proxy-Authorization"))
	assert.Empty(t, resp.Header.Get("X-Connection-Named"))
}

func TestErrorResponsesExplainThemselves(t *testing.T) {
	resp := ErrorResponse(http.StatusForbidden, "nope")
	assert.Equal(t, "nope", resp.Header.Get("X-Doup-Reason"))
	assert.Equal(t, "doup proxy: nope\n", readBody(t, resp))
	assert.Empty(t, ErrorResponse(http.StatusForbidden, "a\nb").Header.Get("X-Doup-Reason"))
}
