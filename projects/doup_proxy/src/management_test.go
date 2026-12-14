package src

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/brad-jones/doup-openspec/projects/doup_proxy/gen/management"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeHost is the host's side of the management interface.
type fakeHost struct {
	mu       sync.Mutex
	logs     []management.HostLogParams
	reports  []management.RequestReport
	audience []string
}

func (h *fakeHost) HostLog(_ context.Context, params management.HostLogParams) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.logs = append(h.logs, params)
	return nil
}

func (h *fakeHost) HostRequest(_ context.Context, params management.HostRequestParams) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reports = append(h.reports, params.Report)
	return nil
}

func (h *fakeHost) HostIDToken(_ context.Context, params management.HostIDTokenParams) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.audience = append(h.audience, params.Audience)
	return "", errors.New("no ID token here")
}

func (h *fakeHost) lastReport(t *testing.T) management.RequestReport {
	t.Helper()
	return h.reportAfter(t, 0)
}

// reportAfter waits for more than seen reports, returning the last.
func (h *fakeHost) reportAfter(t *testing.T, seen int) management.RequestReport {
	t.Helper()
	require.Eventually(t, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.reports) > seen
	}, 5*time.Second, 5*time.Millisecond)
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.reports[len(h.reports)-1]
}

// managed is a proxy served over a pipe, driven by the generated peer.
type managed struct {
	t      *testing.T
	env    *testEnv
	proxy  *Proxy
	client *management.ExportsClient
	host   *fakeHost
	port   uint16
	conn   *doupjsonrpc.Conn
	served chan error
}

func freePort(t *testing.T) uint16 {
	t.Helper()
	listener := must(net.Listen("tcp", ":0"))
	defer func() { _ = listener.Close() }()
	return uint16(listener.Addr().(*net.TCPAddr).Port)
}

func newManaged(t *testing.T) *managed {
	t.Helper()
	env := newTestEnv(t)
	m := &managed{t: t, env: env, host: &fakeHost{}, port: freePort(t), served: make(chan error, 1)}
	m.proxy = must(New(Options{
		CacheDir:                  t.TempDir(),
		Port:                      m.port,
		Interfaces:                fakeInterfaces("127.0.0.1/8", "172.19.0.2/16"),
		AllowLoopbackDestinations: true,
		Resolver:                  fixedResolver(publicIP),
		UpstreamRoots:             env.roots,
		Stderr:                    io.Discard,
	}))
	// Destinations run on loopback, but are reached as a public address, & the session's address on loopback isn't
	// counted as the proxy's own, so they can be reached.
	m.proxy.upstream.route = env.upstream.route
	m.proxy.own = env.own
	m.proxy.upstream.own = env.own
	proxySide, hostSide := net.Pipe()
	go func() { m.served <- m.proxy.Serve(proxySide) }()
	m.conn = management.NewPeer(hostSide, func(client *management.ExportsClient) management.Imports {
		m.client = client
		return m.host
	})
	t.Cleanup(func() {
		_ = m.conn.Close()
		assert.NoError(t, <-m.served)
	})
	return m
}

func (m *managed) initialize(cache *management.CacheLimits) management.InitializeResult {
	m.t.Helper()
	result, err := m.client.Initialize(m.t.Context(), management.InitializeParams{Cache: cache})
	require.NoError(m.t, err)
	return result
}

func valueSecret(name, value string, hosts ...string) management.Secret {
	return management.Secret{Value: &management.ValueSecret{Name: name, Hosts: hosts, Value: value}}
}

func (m *managed) open(id string, secrets ...management.Secret) management.OpenedSession {
	m.t.Helper()
	opened, err := m.client.SessionsOpen(m.t.Context(), management.SessionsOpenParams{Session: management.Session{
		ID: management.SessionID(id), Network: "127.0.0.1/8", Cache: true, Secrets: secrets,
		Allow: management.Rules{}, Deny: management.Rules{"denied.example.com"},
	}})
	require.NoError(m.t, err)
	return opened
}

// httpClient sends requests through the proxy, trusting caPEM.
func (m *managed) httpClient(caPEM string) *http.Client {
	block, _ := pem.Decode([]byte(caPEM))
	roots := x509.NewCertPool()
	roots.AddCert(must(x509.ParseCertificate(block.Bytes)))
	transport := &http.Transport{
		Proxy:           http.ProxyURL(&url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(int(m.port))}),
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
	}
	m.t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport}
}

func problemsOf(t *testing.T, err error) []string {
	t.Helper()
	var rpcErr *doupjsonrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	var data struct{ Problems []string }
	require.NoError(t, json.Unmarshal(rpcErr.Data, &data))
	return data.Problems
}

// Scenario: Discover
func TestTheProxyDescribesItself(t *testing.T) {
	m := newManaged(t)
	document, err := m.client.Discover(t.Context())
	require.NoError(t, err)
	assert.JSONEq(t, management.DocumentJSON, string(document))
}

// Scenario: Initialized
// Scenario: Not listening before initialize
func TestInitializeStartsTheProxy(t *testing.T) {
	m := newManaged(t)
	_, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(int(m.port)))
	assert.ErrorContains(t, err, "connection refused")

	result := m.initialize(&management.CacheLimits{MaxSize: 1 << 30, MaxEntrySize: 100 << 20})
	assert.Equal(t, Version, result.Version)
	block, _ := pem.Decode([]byte(result.CaCertPem))
	require.NotNil(t, block)
	assert.Equal(t, "CERTIFICATE", block.Type)
	assert.NotContains(t, result.CaCertPem, "PRIVATE KEY")
	conn, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(int(m.port)))
	require.NoError(t, err)
	_ = conn.Close()
}

// Scenario: Bad bot-wide rule
func TestInvalidBotWideRulesAreRejected(t *testing.T) {
	m := newManaged(t)
	_, err := m.client.Initialize(t.Context(), management.InitializeParams{
		Network: management.BotNetwork{Deny: management.Rules{"exa mple.com"}},
	})
	var rpcErr *doupjsonrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, int64(doupjsonrpc.CodeInvalidParams), rpcErr.Code)
	assert.Contains(t, rpcErr.Message, "exa mple.com")
	assert.ErrorIs(t, m.client.SessionsClose(t.Context(), management.SessionsCloseParams{ID: "x"}),
		management.ErrNotInitialized, "the proxy is left uninitialized")
	m.initialize(nil)
}

// Scenario: Opening a session too early
// Scenario: Initializing twice
func TestInitializeIsCalledOnceFirst(t *testing.T) {
	m := newManaged(t)
	_, err := m.client.SessionsOpen(t.Context(), management.SessionsOpenParams{})
	assert.ErrorIs(t, err, management.ErrNotInitialized)
	_, err = m.client.CacheStats(t.Context())
	assert.ErrorIs(t, err, management.ErrNotInitialized)
	assert.ErrorIs(t, m.client.CacheClear(t.Context()), management.ErrNotInitialized)

	first := m.initialize(nil)
	_, err = m.client.Initialize(t.Context(), management.InitializeParams{})
	assert.ErrorIs(t, err, management.ErrAlreadyInitialized)
	assert.NotEmpty(t, problemsOf(t, err))
	assert.Equal(t, first.CaCertPem, m.proxy.ca.CertPEM(), "nothing changed")
}

// Scenario: Session with a secret
// Scenario: Request with a secret
// Scenario: Denied request (reported)
func TestOpeningASessionAdmitsAPlugin(t *testing.T) {
	m := newManaged(t)
	dest := &destination{respond: respondWith("left-pad")}
	port := m.env.server(dest, true)
	ca := m.initialize(nil).CaCertPem
	opened := m.open(
		"plugin-1",
		valueSecret("npm_token", "npm_0123456789abcdef0123456789abcdef0123", "registry.npmjs.org"),
	)
	placeholder := opened.Placeholders["npm_token"]
	assert.Len(t, placeholder, 40)

	client := m.httpClient(ca)
	req := must(http.NewRequest(http.MethodGet, fmt.Sprintf("https://registry.npmjs.org:%d/left-pad", port), nil))
	req.Header.Set("Authorization", "Bearer "+placeholder)
	resp, err := client.Do(req)
	require.NoError(t, err)
	assert.Equal(t, "left-pad", readBody(t, resp))
	report := m.host.lastReport(t)
	assert.Equal(t, management.SessionID("plugin-1"), report.SessionID)
	assert.Equal(t, fmt.Sprintf("https://registry.npmjs.org:%d/left-pad", port), report.URL)
	assert.Equal(t, int64(200), *report.Status)
	assert.Equal(t, management.RequestReportDecisionAllowed, report.Decision)
	assert.Equal(t, []string{"npm_token"}, report.SecretsUsed)
	assert.NotContains(t, string(must(json.Marshal(report))), "npm_0123456789")

	resp, err = client.Get(fmt.Sprintf("http://denied.example.com:%d/", port))
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	report = m.host.reportAfter(t, 1)
	assert.Equal(t, management.RequestReportDecisionDenied, report.Decision)
	assert.Contains(t, *report.Reason, "denied.example.com")
}

// Scenario: Bad rule
// Scenario: Foreign network
func TestInvalidSessionsAreRejected(t *testing.T) {
	m := newManaged(t)
	m.initialize(nil)
	open := func(session management.Session) []string {
		_, err := m.client.SessionsOpen(t.Context(), management.SessionsOpenParams{Session: session})
		require.ErrorIs(t, err, management.ErrInvalidSession)
		return problemsOf(t, err)
	}
	assert.Contains(t, open(management.Session{ID: "a", Network: "127.0.0.1/8", Deny: management.Rules{"exa mple.com"}}),
		"deny: exa mple.com: is not a host, IP address or CIDR range")
	assert.Equal(t, []string{"network: the proxy has no address 10.9.9.1"},
		open(management.Session{ID: "a", Network: "10.9.9.1/24"}))
	problems := open(management.Session{ID: "a", Network: "127.0.0.1/8", Secrets: []management.Secret{
		valueSecret("token", "super-secret-value"),
		valueSecret("token", "super-secret-value", "a.example.com"),
	}})
	assert.Contains(t, problems, "secrets[0] (token): has no hosts, it would never be sent anywhere")
	assert.Contains(t, problems, "secrets[1]: another secret is named token")
	assert.NotContains(t, strings.Join(problems, " "), "super-secret-value")

	// Nothing was opened.
	m.open("a")
}

// Scenario: Same ID twice
func TestConflictingSessionsAreRejected(t *testing.T) {
	m := newManaged(t)
	m.initialize(nil)
	m.open("plugin-1")
	_, err := m.client.SessionsOpen(t.Context(), management.SessionsOpenParams{Session: management.Session{
		ID: "plugin-1", Network: "172.19.0.2/16",
	}})
	assert.ErrorIs(t, err, management.ErrSessionConflict)
	_, err = m.client.SessionsOpen(t.Context(), management.SessionsOpenParams{Session: management.Session{
		ID: "plugin-2", Network: "127.0.0.1/8",
	}})
	assert.ErrorIs(t, err, management.ErrSessionConflict)
}

// Scenario: Close unknown session
// Scenario: Close with an open connection
func TestClosingSessions(t *testing.T) {
	m := newManaged(t)
	m.initialize(nil)
	m.open("plugin-1")
	assert.NoError(t, m.client.SessionsClose(t.Context(), management.SessionsCloseParams{ID: "never-opened"}))

	conn := must(net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(int(m.port))))
	defer func() { _ = conn.Close() }()
	require.Eventually(t, func() bool {
		session := m.proxy.registry.lookup(netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("127.0.0.1"))
		if session == nil {
			return false
		}
		session.mu.Lock()
		defer session.mu.Unlock()
		return len(session.conns) == 1
	}, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, m.client.SessionsClose(t.Context(), management.SessionsCloseParams{ID: "plugin-1"}))
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, err := conn.Read(make([]byte, 1))
	assert.ErrorIs(t, err, io.EOF)
}

// Scenario: Stats after a cached response
// Scenario: Clear
func TestCacheStatsAndClearing(t *testing.T) {
	m := newManaged(t)
	port := m.env.server(&destination{respond: respondWith(strings.Repeat("x", 4096), cacheControl, "max-age=300")},
		true)
	ca := m.initialize(&management.CacheLimits{MaxSize: 1 << 30, MaxEntrySize: 1 << 20}).CaCertPem
	m.open("plugin-1")
	resp, err := m.httpClient(ca).Get(fmt.Sprintf("https://example.com:%d/", port))
	require.NoError(t, err)
	readBody(t, resp)
	m.host.lastReport(t)
	stats, err := m.client.CacheStats(t.Context())
	require.NoError(t, err)
	assert.Equal(t, management.CacheStats{Enabled: true, Entries: 1, Size: 4096}, stats)

	require.NoError(t, m.client.CacheClear(t.Context()))
	stats, err = m.client.CacheStats(t.Context())
	require.NoError(t, err)
	assert.Zero(t, stats.Entries)

	off := newManaged(t)
	off.initialize(nil)
	stats, err = off.client.CacheStats(t.Context())
	require.NoError(t, err)
	assert.Equal(t, management.CacheStats{}, stats)
	assert.NoError(t, off.client.CacheClear(t.Context()))
}

// Scenario: Cache write failure
func TestTheProxyLogsThroughTheHost(t *testing.T) {
	m := newManaged(t)
	port := m.env.server(&destination{respond: respondWith("x", cacheControl, "max-age=300")}, true)
	ca := m.initialize(&management.CacheLimits{MaxSize: 1 << 30, MaxEntrySize: 1 << 20}).CaCertPem
	require.NoError(t, os.RemoveAll(filepath.Join(m.proxy.options.CacheDir, "bodies")))
	m.open("plugin-1")
	resp, err := m.httpClient(ca).Get(fmt.Sprintf("https://example.com:%d/", port))
	require.NoError(t, err)
	readBody(t, resp)
	require.Eventually(t, func() bool {
		m.host.mu.Lock()
		defer m.host.mu.Unlock()
		for _, log := range m.host.logs {
			if log.Level == management.HostLogLevelWarn && log.Message == "could not store a response in the cache" {
				return log.Attributes["error"] != nil
			}
		}
		return false
	}, 5*time.Second, 5*time.Millisecond)
}

// Scenario: Host exits
func TestTheProxyStopsWhenTheHostGoes(t *testing.T) {
	m := newManaged(t)
	m.initialize(nil)
	m.open("plugin-1")
	conn := must(net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(int(m.port))))
	defer func() { _ = conn.Close() }()

	require.NoError(t, m.conn.Close())
	select {
	case err := <-m.served:
		assert.NoError(t, err)
		m.served <- err
	case <-time.After(5 * time.Second):
		t.Fatal("the proxy didn't stop")
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, err := conn.Read(make([]byte, 1))
	assert.Error(t, err)
	assert.NotErrorIs(t, err, os.ErrDeadlineExceeded, "the connection is closed")
	_, err = net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(int(m.port)))
	assert.ErrorContains(t, err, "connection refused")
}
