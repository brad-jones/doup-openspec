package src

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

// testProxy serves sessions on a loopback listener, as the proxy does on its port.
type testProxy struct {
	env      *testEnv
	registry *registry
	ca       *CertAuthority
	addr     string
	accepted atomic.Int32
}

func newTestProxy(t *testing.T, env *testEnv) *testProxy {
	t.Helper()
	ca := must(NewCertAuthority())
	listener := must(net.Listen("tcp", "127.0.0.1:0"))
	p := &testProxy{env: env, registry: newRegistry(), ca: ca, addr: listener.Addr().String()}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = NewServer(ca).Serve(ctx, &attributingListener{
			Listener: &countingListener{listener, &p.accepted},
			registry: p.registry,
		})
	}()
	t.Cleanup(func() {
		cancel()
		p.registry.closeAll()
		<-done
	})
	return p
}

type countingListener struct {
	net.Listener
	count *atomic.Int32
}

func (l *countingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err == nil {
		l.count.Add(1)
	}
	return conn, err
}

// open opens a session whose network holds the test's loopback clients.
func (p *testProxy) open(config SessionConfig) *Session {
	p.env.t.Helper()
	config.Network = netip.MustParsePrefix("127.0.0.1/8")
	session := p.env.session(config)
	require.NoError(p.env.t, p.registry.add(session))
	return session
}

// client sends requests through the proxy, trusting its CA.
func (p *testProxy) client(http2 bool) *http.Client {
	roots := x509.NewCertPool()
	roots.AddCert(p.ca.Certificate())
	transport := &http.Transport{
		Proxy:             http.ProxyURL(&url.URL{Scheme: "http", Host: p.addr}),
		TLSClientConfig:   &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2: http2,
	}
	p.env.t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

// raw sends text to the proxy as is & reads the response.
func (p *testProxy) raw(text string) *http.Response {
	p.env.t.Helper()
	conn := must(net.Dial("tcp", p.addr))
	p.env.t.Cleanup(func() { _ = conn.Close() })
	_, err := conn.Write([]byte(text))
	require.NoError(p.env.t, err)
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(p.env.t, err)
	return resp
}
