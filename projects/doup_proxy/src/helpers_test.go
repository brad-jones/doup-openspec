package src

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func rule(t *testing.T, entry string) Rule {
	t.Helper()
	parsed, errs := parseRules("test", []string{entry})
	require.Empty(t, errs)
	return parsed[0]
}

func rules(t *testing.T, entries ...string) []Rule {
	t.Helper()
	parsed, errs := parseRules("test", entries)
	require.Empty(t, errs)
	return parsed
}

// fixedResolver resolves every host to ips.
func fixedResolver(ips ...string) Resolver {
	return func(context.Context, string) ([]netip.Addr, error) {
		addrs := make([]netip.Addr, len(ips))
		for i, ip := range ips {
			addrs[i] = netip.MustParseAddr(ip)
		}
		return addrs, nil
	}
}

// fakeInterfaces are the proxy's addresses as the tests see them.
func fakeInterfaces(prefixes ...string) Interfaces {
	return func() ([]netip.Prefix, error) {
		out := make([]netip.Prefix, len(prefixes))
		for i, prefix := range prefixes {
			out[i] = netip.MustParsePrefix(prefix)
		}
		return out, nil
	}
}

// publicIP is the address the tests' destinations resolve to: public, but routed to the test's own servers on
// loopback, which the fake interfaces don't count as the proxy's.
const publicIP = "93.184.216.34"

// testCert is a certificate for every host the tests use, & the pool that trusts it.
func testCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "doup test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IsCA:         true,
		KeyUsage:     x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames: []string{
			"example.com", "*.example.com", "example.org", "*.example.org", "*.corp.example.com",
			"sts.amazonaws.com", "*.amazonaws.com", "login.microsoftonline.com",
			"*.d.codeartifact.us-east-1.amazonaws.com", "codeartifact.us-east-1.amazonaws.com",
			"registry.npmjs.org",
		},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP(publicIP)},
		BasicConstraintsValid: true,
	}
	der := must(x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key))
	leaf := must(x509.ParseCertificate(der))
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}

// testEnv is what a test's sessions share: destinations on loopback, reached as publicIP, & reports.
type testEnv struct {
	t        *testing.T
	cert     tls.Certificate
	roots    *x509.CertPool
	own      ownAddresses
	upstream *Upstream
	deps     sessionDeps

	mu      sync.Mutex
	reports []Report
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	cert, roots := testCert(t)
	env := &testEnv{t: t, cert: cert, roots: roots}
	env.own = ownAddresses{interfaces: fakeInterfaces("172.18.0.2/16", "172.19.0.2/16")}
	env.upstream = NewUpstream(roots, env.own)
	env.upstream.route = func(netip.Addr) netip.Addr { return netip.MustParseAddr("127.0.0.1") }
	t.Cleanup(env.upstream.CloseIdleConnections)
	env.deps = sessionDeps{
		own:      &env.own,
		resolver: fixedResolver(publicIP),
		upstream: env.upstream,
		fetch:    newFetchClient(fixedResolver("127.0.0.1"), env.own, roots),
		idToken: func(context.Context, string, string) (string, error) {
			return "", ErrNoIDToken
		},
		report:   env.record,
		timeouts: DefaultTimeouts(),
	}
	return env
}

func (e *testEnv) record(report Report) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reports = append(e.reports, report)
}

// lastReport waits for a report, as one is sent once a response's body is done.
func (e *testEnv) lastReport() Report {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		e.mu.Lock()
		if len(e.reports) > 0 {
			defer e.mu.Unlock()
			return e.reports[len(e.reports)-1]
		}
		e.mu.Unlock()
		if time.Now().After(deadline) {
			e.t.Fatal("no request was reported")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (e *testEnv) reportCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.reports)
}

func (e *testEnv) clearReports() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reports = nil
}

// server starts a destination, over TLS when tls, returning its port.
func (e *testEnv) server(handler http.Handler, useTLS bool) uint16 {
	e.t.Helper()
	server := httptest.NewUnstartedServer(handler)
	if useTLS {
		server.TLS = &tls.Config{Certificates: []tls.Certificate{e.cert}, MinVersion: tls.VersionTLS12}
		server.EnableHTTP2 = true
		server.StartTLS()
	} else {
		server.Start()
	}
	e.t.Cleanup(server.Close)
	return uint16(must(strconv.ParseUint(must(url.Parse(server.URL)).Port(), 10, 16)))
}

// session opens a session on 172.18.0.2/16.
func (e *testEnv) session(config SessionConfig) *Session {
	e.t.Helper()
	if config.ID == "" {
		config.ID = "plugin-1"
	}
	if !config.Network.IsValid() {
		config.Network = netip.MustParsePrefix("172.18.0.2/16")
	}
	session := newSession(config, e.deps)
	e.t.Cleanup(session.close)
	return session
}

// send sends a request through session to scheme://host:port/path & returns the response, its body read & closed.
func (e *testEnv) send(session *Session, method string, scheme Scheme, host string, port uint16, path string,
	header http.Header, body string,
) (*http.Response, string, error) {
	e.t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, "http://placeholder"+path, reader)
	if header != nil {
		req.Header = header
	}
	resp, err := session.Send(NewTarget(scheme, host, port), req, false)
	if err != nil {
		return nil, "", err
	}
	data, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, string(data), readErr
}

func headers(pairs ...string) http.Header {
	header := http.Header{}
	for i := 0; i < len(pairs); i += 2 {
		header.Add(pairs[i], pairs[i+1])
	}
	return header
}

func base64Of(text string) string {
	return base64.StdEncoding.EncodeToString([]byte(text))
}
