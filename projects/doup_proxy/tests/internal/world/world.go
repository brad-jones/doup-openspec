package world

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

func Must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// The Networks of the tests' sessions, & where their destinations run. On Linux every 127.0.0.0/8 address is local.
var Networks = []string{"127.0.1.1/24", "127.0.2.1/24", "127.0.3.1/24"}

const DestinationIP = "127.0.9.1"

func RequireLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has every 127.0.0.0/8 address on loopback")
	}
}

// Host is the Host's side of the management interface.
type Host struct {
	mu      sync.Mutex
	reports []doupproxy.RequestReport
}

func (h *Host) HostLog(context.Context, doupproxy.HostLogParams) error { return nil }

func (h *Host) HostRequest(_ context.Context, params doupproxy.HostRequestParams) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reports = append(h.reports, params.Report)
	return nil
}

func (h *Host) HostIDToken(context.Context, doupproxy.HostIDTokenParams) (string, error) {
	return "", errors.New("no ID token")
}

func (h *Host) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.reports)
}

// reportAfter waits for more than seen reports, returning the last.
func (h *Host) ReportAfter(t *testing.T, seen int) doupproxy.RequestReport {
	t.Helper()
	require.Eventually(t, func() bool { return h.Count() > seen }, 5*time.Second, 5*time.Millisecond)
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.reports[len(h.reports)-1]
}

// World is a proxy served over a pipe, its Host, & destinations on DestinationIP.
type World struct {
	T      *testing.T
	Client *doupproxy.ExportsClient
	Host   *Host
	Port   uint16
	CAPEM  string
	Cert   tls.Certificate
	// cacheDir is the proxy's cache dir.
	CacheDir string
}

func NewWorld(t *testing.T, cache *doupproxy.CacheLimits) *World {
	t.Helper()
	return NewWorldIn(t, t.TempDir(), cache)
}

// NewWorldIn is a World whose proxy keeps its cache in cacheDir, eg: one another World's proxy uses too.
func NewWorldIn(t *testing.T, cacheDir string, cache *doupproxy.CacheLimits) *World {
	t.Helper()
	RequireLinux(t)
	cert, roots := testCert(t)
	w := &World{T: t, Host: &Host{}, Cert: cert, CacheDir: cacheDir}
	listener := Must(net.Listen("tcp", ":0"))
	w.Port = uint16(listener.Addr().(*net.TCPAddr).Port)
	_ = listener.Close()
	proxy := Must(doupproxy.New(doupproxy.Options{
		CacheDir: w.CacheDir,
		Port:     w.Port,
		Interfaces: func() ([]netip.Prefix, error) {
			prefixes := make([]netip.Prefix, len(Networks))
			for i, network := range Networks {
				prefixes[i] = netip.MustParsePrefix(network)
			}
			return prefixes, nil
		},
		// The destinations run on loopback.
		AllowLoopbackDestinations: true,
		Resolver: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr(DestinationIP)}, nil
		},
		UpstreamRoots: roots,
		Stderr:        io.Discard,
	}))
	proxySide, hostSide := net.Pipe()
	served := make(chan error, 1)
	go func() { served <- proxy.Serve(proxySide) }()
	conn := doupproxy.NewPeer(hostSide, func(client *doupproxy.ExportsClient) doupproxy.Imports {
		w.Client = client
		return w.Host
	})
	t.Cleanup(func() {
		_ = conn.Close()
		require.NoError(t, <-served)
	})
	result, err := w.Client.Initialize(t.Context(), doupproxy.InitializeParams{Cache: cache})
	require.NoError(t, err)
	w.CAPEM = result.CaCertPem
	return w
}

// open opens a session on network, allowed to reach the destinations, returning its placeholders.
func (w *World) Open(id, network string, allow []string, secrets ...doupproxy.Secret) map[string]string {
	w.T.Helper()
	opened, err := w.Client.SessionsOpen(w.T.Context(), doupproxy.SessionsOpenParams{Session: doupproxy.Session{
		ID: doupproxy.SessionID(id), Network: network, Cache: true, Secrets: secrets,
		Allow: append(doupproxy.Rules{"127.0.9.0/24"}, allow...),
	}})
	require.NoError(w.T, err)
	return opened.Placeholders
}

func Secret(name, value string) doupproxy.Secret {
	return doupproxy.Secret{Value: &doupproxy.ValueSecret{Name: name, Hosts: []string{"api.example.com"}, Value: value}}
}

// destination serves handler over TLS on DestinationIP, returning its port.
func (w *World) Destination(handler http.Handler) uint16 {
	w.T.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.Listener = Must(net.Listen("tcp", DestinationIP+":0"))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{w.Cert}, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	w.T.Cleanup(server.Close)
	return uint16(server.Listener.Addr().(*net.TCPAddr).Port)
}

// clientIn sends requests through the proxy from an address on network, trusting the proxy's CA.
func (w *World) ClientIn(network string) *http.Client {
	prefix := netip.MustParsePrefix(network)
	proxyAddr := net.JoinHostPort(prefix.Addr().String(), strconv.Itoa(int(w.Port)))
	return w.ClientVia(prefix.Addr().Next().Next().Next().Next().String(), proxyAddr)
}

func (w *World) ClientVia(from, proxyAddr string) *http.Client {
	block, _ := pem.Decode([]byte(w.CAPEM))
	roots := x509.NewCertPool()
	roots.AddCert(Must(x509.ParseCertificate(block.Bytes)))
	dialer := &net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(from)}, Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy:           http.ProxyURL(&url.URL{Scheme: "http", Host: proxyAddr}),
		DialContext:     dialer.DialContext,
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
	}
	w.T.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport}
}

// testCert is a certificate for the destinations' hosts & the pool that trusts it.
func testCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key := Must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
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
	der := Must(x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key))
	pool := x509.NewCertPool()
	pool.AddCert(Must(x509.ParseCertificate(der)))
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}
