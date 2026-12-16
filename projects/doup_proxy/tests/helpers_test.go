package tests

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
	"github.com/stretchr/testify/require"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// The networks of the tests' sessions, & where their destinations run. On Linux every 127.0.0.0/8 address is local.
var networks = []string{"127.0.1.1/24", "127.0.2.1/24", "127.0.3.1/24"}

const destinationIP = "127.0.9.1"

func requireLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has every 127.0.0.0/8 address on loopback")
	}
}

// host is the host's side of the management interface.
type host struct {
	mu      sync.Mutex
	reports []doupproxy.RequestReport
}

func (h *host) HostLog(context.Context, doupproxy.HostLogParams) error { return nil }

func (h *host) HostRequest(_ context.Context, params doupproxy.HostRequestParams) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reports = append(h.reports, params.Report)
	return nil
}

func (h *host) HostIDToken(context.Context, doupproxy.HostIDTokenParams) (string, error) {
	return "", errors.New("no ID token")
}

func (h *host) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.reports)
}

// reportAfter waits for more than seen reports, returning the last.
func (h *host) reportAfter(t *testing.T, seen int) doupproxy.RequestReport {
	t.Helper()
	require.Eventually(t, func() bool { return h.count() > seen }, 5*time.Second, 5*time.Millisecond)
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.reports[len(h.reports)-1]
}

// world is a proxy served over a pipe, its host, & destinations on destinationIP.
type world struct {
	t      *testing.T
	client *doupproxy.ExportsClient
	host   *host
	port   uint16
	caPEM  string
	cert   tls.Certificate
	// cacheDir is the proxy's cache dir.
	cacheDir string
}

func newWorld(t *testing.T, cache *doupproxy.CacheLimits) *world {
	t.Helper()
	return newWorldIn(t, t.TempDir(), cache)
}

// newWorldIn is a world whose proxy keeps its cache in cacheDir, eg: one another world's proxy uses too.
func newWorldIn(t *testing.T, cacheDir string, cache *doupproxy.CacheLimits) *world {
	t.Helper()
	requireLinux(t)
	cert, roots := testCert(t)
	w := &world{t: t, host: &host{}, cert: cert, cacheDir: cacheDir}
	listener := must(net.Listen("tcp", ":0"))
	w.port = uint16(listener.Addr().(*net.TCPAddr).Port)
	_ = listener.Close()
	proxy := must(doupproxy.New(doupproxy.Options{
		CacheDir: w.cacheDir,
		Port:     w.port,
		Interfaces: func() ([]netip.Prefix, error) {
			prefixes := make([]netip.Prefix, len(networks))
			for i, network := range networks {
				prefixes[i] = netip.MustParsePrefix(network)
			}
			return prefixes, nil
		},
		// The destinations run on loopback.
		AllowLoopbackDestinations: true,
		Resolver: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr(destinationIP)}, nil
		},
		UpstreamRoots: roots,
		Stderr:        io.Discard,
	}))
	proxySide, hostSide := net.Pipe()
	served := make(chan error, 1)
	go func() { served <- proxy.Serve(proxySide) }()
	conn := doupproxy.NewPeer(hostSide, func(client *doupproxy.ExportsClient) doupproxy.Imports {
		w.client = client
		return w.host
	})
	t.Cleanup(func() {
		_ = conn.Close()
		require.NoError(t, <-served)
	})
	result, err := w.client.Initialize(t.Context(), doupproxy.InitializeParams{Cache: cache})
	require.NoError(t, err)
	w.caPEM = result.CaCertPem
	return w
}

// open opens a session on network, allowed to reach the destinations, returning its placeholders.
func (w *world) open(id, network string, allow []string, secrets ...doupproxy.Secret) map[string]string {
	w.t.Helper()
	opened, err := w.client.SessionsOpen(w.t.Context(), doupproxy.SessionsOpenParams{Session: doupproxy.Session{
		ID: doupproxy.SessionID(id), Network: network, Cache: true, Secrets: secrets,
		Allow: append(doupproxy.Rules{"127.0.9.0/24"}, allow...),
	}})
	require.NoError(w.t, err)
	return opened.Placeholders
}

func secret(name, value string) doupproxy.Secret {
	return doupproxy.Secret{Value: &doupproxy.ValueSecret{Name: name, Hosts: []string{"api.example.com"}, Value: value}}
}

// destination serves handler over TLS on destinationIP, returning its port.
func (w *world) destination(handler http.Handler) uint16 {
	w.t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.Listener = must(net.Listen("tcp", destinationIP+":0"))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{w.cert}, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	w.t.Cleanup(server.Close)
	return uint16(server.Listener.Addr().(*net.TCPAddr).Port)
}

// clientIn sends requests through the proxy from an address on network, trusting the proxy's CA.
func (w *world) clientIn(network string) *http.Client {
	prefix := netip.MustParsePrefix(network)
	proxyAddr := net.JoinHostPort(prefix.Addr().String(), strconv.Itoa(int(w.port)))
	return w.clientVia(prefix.Addr().Next().Next().Next().Next().String(), proxyAddr)
}

func (w *world) clientVia(from, proxyAddr string) *http.Client {
	block, _ := pem.Decode([]byte(w.caPEM))
	roots := x509.NewCertPool()
	roots.AddCert(must(x509.ParseCertificate(block.Bytes)))
	dialer := &net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(from)}, Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy:           http.ProxyURL(&url.URL{Scheme: "http", Host: proxyAddr}),
		DialContext:     dialer.DialContext,
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
	}
	w.t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport}
}

// testCert is a certificate for the destinations' hosts & the pool that trusts it.
func testCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "doup integration test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              []string{"api.example.com", "*.example.com"},
		BasicConstraintsValid: true,
	}
	der := must(x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key))
	pool := x509.NewCertPool()
	pool.AddCert(must(x509.ParseCertificate(der)))
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}
