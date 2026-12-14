package src

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func addr(text string) netip.Addr { return netip.MustParseAddr(text) }

func prefix(text string) netip.Prefix { return netip.MustParsePrefix(text) }

func registered(t *testing.T, env *testEnv, sessions ...SessionConfig) *registry {
	t.Helper()
	r := newRegistry()
	for _, config := range sessions {
		require.NoError(t, r.add(env.session(config)))
	}
	return r
}

// Scenario: Session network
func TestAConnectionBelongsToTheSessionOfItsNetwork(t *testing.T) {
	env := newTestEnv(t)
	r := registered(t, env, SessionConfig{ID: "plugin-1", Network: prefix("172.18.0.2/16")})
	session := r.lookup(addr("172.18.0.2"), addr("172.18.0.5"))
	require.NotNil(t, session)
	assert.Equal(t, "plugin-1", session.ID())
	assert.NotNil(t, r.lookup(addr("::ffff:172.18.0.2"), addr("::ffff:172.18.200.1")))
}

// Scenario: Peer from another network
// Scenario: No session for the address
func TestAConnectionNeedsBothAddressesOnTheSessionsNetwork(t *testing.T) {
	env := newTestEnv(t)
	r := registered(t, env,
		SessionConfig{ID: "a", Network: prefix("172.18.0.2/16")},
		SessionConfig{ID: "b", Network: prefix("172.19.0.2/16")})
	assert.Nil(t, r.lookup(addr("172.19.0.2"), addr("172.18.0.5")))
	assert.Nil(t, r.lookup(addr("172.20.0.2"), addr("172.20.0.5")))
	assert.Equal(t, "b", r.lookup(addr("172.19.0.2"), addr("172.19.0.5")).ID())
}

// Scenario: Overlapping network
// Scenario: Same ID twice
func TestSessionNetworksNeverOverlap(t *testing.T) {
	env := newTestEnv(t)
	r := registered(t, env, SessionConfig{ID: "plugin-1", Network: prefix("172.18.0.2/16")})
	var conflict *ConflictError
	err := r.add(env.session(SessionConfig{ID: "plugin-2", Network: prefix("172.18.5.2/24")}))
	require.ErrorAs(t, err, &conflict)
	assert.Contains(t, conflict.Reason, "overlaps")
	err = r.add(env.session(SessionConfig{ID: "plugin-2", Network: prefix("172.0.0.2/8")}))
	require.ErrorAs(t, err, &conflict, "a network holding another overlaps it too")
	err = r.add(env.session(SessionConfig{ID: "plugin-1", Network: prefix("172.30.0.2/16")}))
	require.ErrorAs(t, err, &conflict)
	assert.Contains(t, conflict.Reason, "already open")
}

// Scenario: Foreign network
func TestASessionsAddressMustBeOneOfTheProxys(t *testing.T) {
	interfaces := fakeInterfaces("172.18.0.2/16")
	assert.NoError(t, checkNetwork(prefix("172.18.0.2/16"), interfaces))
	assert.EqualError(t, checkNetwork(prefix("10.9.9.1/24"), interfaces), "the proxy has no address 10.9.9.1")
	assert.EqualError(t, checkNetwork(prefix("172.18.0.2/24"), interfaces),
		"the proxy's address 172.18.0.2 is on 172.18.0.2/16, not 172.18.0.2/24")
}

// Scenario: Close unknown session
func TestClosingASessionForgetsIt(t *testing.T) {
	env := newTestEnv(t)
	r := registered(t, env, SessionConfig{ID: "plugin-1", Network: prefix("172.18.0.2/16")})
	r.remove("never-opened")
	r.remove("plugin-1")
	assert.Nil(t, r.lookup(addr("172.18.0.2"), addr("172.18.0.5")))
	assert.NoError(t, r.add(env.session(SessionConfig{ID: "plugin-1", Network: prefix("172.18.0.2/16")})))
}

// Scenario: Another plugin's placeholder
func TestAnotherSessionsPlaceholderIsOrdinaryText(t *testing.T) {
	env := newTestEnv(t)
	port := env.server(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("Authorization"))
	}), true)
	secret := []SecretConfig{{Name: "token", Hosts: rules(t, "api.example.com"), Value: "value-of-b-0123456789"}}
	a := env.session(SessionConfig{ID: "a", Secrets: []SecretConfig{{
		Name: "token", Hosts: rules(t, "api.example.com"), Value: "value-of-a-0123456789",
	}}})
	b := env.session(SessionConfig{ID: "b", Network: prefix("172.19.0.2/16"), Secrets: secret})
	other := b.Placeholders()["token"]

	_, body, err := env.send(a, http.MethodGet, SchemeHTTPS, "api.example.com", port, "/",
		headers("Authorization", "Bearer "+other), "")
	require.NoError(t, err)
	assert.Equal(t, "Bearer "+other, body)
	assert.Empty(t, env.lastReport().SecretsUsed)
}

// Scenario: Same secret, two sessions
func TestPlaceholdersAreMintedPerSession(t *testing.T) {
	env := newTestEnv(t)
	secret := []SecretConfig{{Name: "token", Hosts: rules(t, "api.example.com"), Value: "same"}}
	a := env.session(SessionConfig{ID: "a", Secrets: secret})
	b := env.session(SessionConfig{ID: "b", Network: prefix("172.19.0.2/16"), Secrets: secret})
	assert.NotEqual(t, a.Placeholders()["token"], b.Placeholders()["token"])
}

// listenOnLoopback serves sessions on 127.0.1.1/24 & 127.0.2.1/24, which are only distinct local addresses on Linux.
func listenOnLoopback(t *testing.T, env *testEnv) (*testProxy, uint16) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has every 127.0.0.0/8 address on loopback")
	}
	proxy := newTestProxy(t, env)
	// newTestProxy listens on 127.0.0.1, these tests need every loopback address.
	listener := must(net.Listen("tcp", ":0"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = NewServer(proxy.ca).Serve(ctx, &attributingListener{Listener: listener, registry: proxy.registry})
	}()
	t.Cleanup(func() {
		cancel()
		proxy.registry.closeAll()
		<-done
	})
	for _, network := range []string{"127.0.1.1/24", "127.0.2.1/24"} {
		session := env.session(SessionConfig{ID: network, Network: prefix(network)})
		require.NoError(t, proxy.registry.add(session))
	}
	return proxy, uint16(listener.Addr().(*net.TCPAddr).Port)
}

func dialFrom(t *testing.T, from, to string, port uint16) net.Conn {
	t.Helper()
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(from)}, Timeout: 5 * time.Second}
	conn, err := dialer.Dial("tcp", net.JoinHostPort(to, strconv.Itoa(int(port))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// Scenario: Peer from another network (over real sockets)
func TestAPeerFromAnotherNetworkIsClosedUnread(t *testing.T) {
	env := newTestEnv(t)
	port := env.server(echoHandler(), false)
	_, proxyPort := listenOnLoopback(t, env)
	request := fmt.Sprintf("GET http://example.com:%d/ HTTP/1.1\r\nHost: example.com\r\n\r\n", port)

	own := dialFrom(t, "127.0.1.5", "127.0.1.1", proxyPort)
	_, err := io.WriteString(own, request)
	require.NoError(t, err)
	resp, err := http.ReadResponse(bufio.NewReader(own), nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "127.0.1.1/24", env.lastReport().SessionID)

	env.clearReports()
	foreign := dialFrom(t, "127.0.1.5", "127.0.2.1", proxyPort)
	_, _ = io.WriteString(foreign, request)
	_ = foreign.SetReadDeadline(time.Now().Add(5 * time.Second))
	// Closed with the request unread, so the peer sees either the end of the stream or a reset.
	n, err := foreign.Read(make([]byte, 1))
	assert.Zero(t, n)
	assert.Error(t, err, "the proxy closes the connection")
	assert.NotErrorIs(t, err, os.ErrDeadlineExceeded)
	assert.Zero(t, env.reportCount(), "it is never served")
}

// Scenario: Close with an open connection
func TestClosingASessionClosesItsConnections(t *testing.T) {
	env := newTestEnv(t)
	proxy, proxyPort := listenOnLoopback(t, env)
	conn := dialFrom(t, "127.0.1.5", "127.0.1.1", proxyPort)
	// The connection is attributed once accepted, which a CONNECT's answer shows.
	_, err := io.WriteString(conn, "CONNECT denied.invalid:0 HTTP/1.1\r\n\r\n")
	require.NoError(t, err)
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, nil)
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, resp.Body)

	proxy.registry.remove("127.0.1.1/24")
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, err = reader.ReadByte()
	assert.ErrorIs(t, err, io.EOF)

	again := dialFrom(t, "127.0.1.5", "127.0.1.1", proxyPort)
	_ = again.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, err = again.Read(make([]byte, 1))
	assert.ErrorIs(t, err, io.EOF, "new connections from its network are refused")
}
