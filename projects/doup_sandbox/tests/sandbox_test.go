package tests

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// gatewayAlias is what the tests' gateways are reached by.
const gatewayAlias = "doup-proxy"

// listenerSpec runs the probe, listening on :port & printing its addresses.
func listenerSpec(port int) doupsandbox.Spec {
	return doupsandbox.Spec{
		Image:   image,
		Files:   []doupsandbox.File{probeFile()},
		Command: []string{"/probe", "-listen", ":" + strconv.Itoa(port)},
	}
}

// readAddresses reads the addresses a listening probe printed, then drains the rest of its stdout.
func readAddresses(t *testing.T, process *doupsandbox.Process) []string {
	t.Helper()
	stdout := bufio.NewReader(process.Stdout())
	line, err := stdout.ReadString('\n')
	require.NoError(t, err)
	go func() { _, _ = io.Copy(io.Discard, stdout) }()
	return strings.Split(strings.TrimSpace(line), ",")
}

// startGateway starts a probe listening on :3128 as the runtime's gateway.
func startGateway(t *testing.T, rt *doupsandbox.Runtime) *doupsandbox.Gateway {
	t.Helper()
	gateway, err := rt.StartGateway(
		timeout(t, 5*time.Minute),
		doupsandbox.GatewaySpec{Alias: gatewayAlias, Spec: listenerSpec(3128)},
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = gateway.Stop(context.Background()) })
	readAddresses(t, gateway.Process)
	return gateway
}

// startListener starts a probe listening on :port in sandbox, returning it & its address.
func startListener(t *testing.T, sandbox *doupsandbox.Sandbox, port int) (*doupsandbox.Process, netip.Addr) {
	t.Helper()
	process, err := sandbox.Start(timeout(t, 5*time.Minute), listenerSpec(port))
	require.NoError(t, err)
	t.Cleanup(func() { _ = process.Stop(context.Background()) })
	addresses := readAddresses(t, process)
	prefix, err := netip.ParsePrefix(addresses[0])
	require.NoError(t, err, "%v", addresses)
	return process, prefix.Addr()
}

// jsonDecode decodes the first JSON value of r, then drains the rest.
func jsonDecode(r io.Reader, v any) error {
	err := json.NewDecoder(r).Decode(v)
	go func() { _, _ = io.Copy(io.Discard, r) }()
	return err
}

// hostServer is an HTTP server on every address of the host, returning those addresses (with its port), & the
// address of the host on docker's default bridge.
func hostServer(t *testing.T) (addresses []string, bridge string) {
	t.Helper()
	listener, err := net.Listen("tcp", ":0")
	require.NoError(t, err)
	server := &http.Server{
		Handler:           http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}),
		ReadHeaderTimeout: time.Second,
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)

	interfaces, err := net.InterfaceAddrs()
	require.NoError(t, err)
	for _, addr := range interfaces {
		prefix, err := netip.ParsePrefix(addr.String())
		if err != nil || prefix.Addr().IsLinkLocalUnicast() {
			continue
		}
		addresses = append(addresses, net.JoinHostPort(prefix.Addr().String(), port))
	}
	gateway := docker(t, "network", "inspect", "bridge", "--format", "{{range .IPAM.Config}}{{println .Gateway}}{{end}}")
	require.NotEmpty(t, gateway)
	return addresses, net.JoinHostPort(gateway[0], port)
}

func assertAllFailed(t *testing.T, report probeReport) {
	t.Helper()
	require.NotEmpty(t, report.Attempts)
	for attempt, outcome := range report.Attempts {
		assert.NotEqual(t, "ok", outcome, attempt)
	}
}

// Scenario: "Gateway reaches the network".
func TestGatewayReachesTheNetwork(t *testing.T) {
	rt := open(t, noReaper)
	_, bridge := hostServer(t)
	gateway, err := rt.StartGateway(
		timeout(t, 5*time.Minute),
		doupsandbox.GatewaySpec{Alias: gatewayAlias, Spec: doupsandbox.Spec{
			Image: image, Files: []doupsandbox.File{probeFile()}, Command: []string{"/probe", "-connect", bridge},
		}},
	)
	require.NoError(t, err)
	var report probeReport
	require.NoError(t, jsonDecode(gateway.Stdout(), &report))
	assert.Equal(t, "ok", report.Attempts["connect "+bridge])
	assert.Equal(t, "0000000000000000", report.Capabilities, "the gateway drops every capability too")
	require.NoError(t, gateway.Stop(t.Context()))
}

func TestIsolation(t *testing.T) {
	rt := open(t, noReaper)
	hostAddresses, bridge := hostServer(t)
	gateway := startGateway(t, rt)
	a := newSandbox(t, rt, gateway)
	b := newSandbox(t, rt, gateway)
	aNetwork, ok := a.GatewayNetwork()
	require.True(t, ok)
	bNetwork, ok := b.GatewayNetwork()
	require.True(t, ok)
	_, bListener := startListener(t, b, 8080)

	t.Run("Gateway network", func(t *testing.T) {
		report := runProbe(t, a, doupsandbox.Spec{})
		require.Len(t, report.Addresses, 1)
		mine := netip.MustParsePrefix(report.Addresses[0])
		assert.True(t, aNetwork.Contains(mine.Addr()), "%s isn't in %s", mine, aNetwork)
		assert.Equal(t, aNetwork.Bits(), mine.Bits())
		assert.NotEqual(t, aNetwork.Addr(), mine.Addr())
	})

	t.Run("No overlap", func(t *testing.T) {
		assert.False(t, aNetwork.Overlaps(bNetwork), "%s & %s", aNetwork, bNetwork)
	})

	t.Run("Gateway by alias", func(t *testing.T) {
		target := gatewayAlias + ":3128"
		report := runProbe(
			t,
			a,
			doupsandbox.Spec{},
			"-connect",
			target+","+net.JoinHostPort(aNetwork.Addr().String(), "3128"),
		)
		for attempt, outcome := range report.Attempts {
			assert.Equal(t, "ok", outcome, attempt)
		}
	})

	t.Run("No route out", func(t *testing.T) {
		assertAllFailed(t, runProbe(t, a, doupsandbox.Spec{}, "-connect", "1.1.1.1:443,8.8.8.8:53"))
	})

	// For a sandbox that isn't direct.
	t.Run("Host unreachable", func(t *testing.T) {
		assertAllFailed(t, runProbe(t, a, doupsandbox.Spec{}, "-connect", strings.Join(append(hostAddresses, bridge), ",")))
	})

	t.Run("Other sandboxes unreachable", func(t *testing.T) {
		report := runProbe(t, a, doupsandbox.Spec{}, "-connect", net.JoinHostPort(bListener.String(), "8080"))
		assertAllFailed(t, report)
		// While it's reachable from its own sandbox.
		report = runProbe(t, b, doupsandbox.Spec{}, "-connect", net.JoinHostPort(bListener.String(), "8080"))
		assert.Equal(t, "ok", report.Attempts["connect "+net.JoinHostPort(bListener.String(), "8080")])
	})

	t.Run("Gateway's address on another sandbox", func(t *testing.T) {
		assertAllFailed(
			t,
			runProbe(t, a, doupsandbox.Spec{}, "-connect", net.JoinHostPort(bNetwork.Addr().String(), "3128")),
		)
	})

	t.Run("Taking another network's address", func(t *testing.T) {
		taken := netip.PrefixFrom(bNetwork.Addr().Next().Next(), bNetwork.Bits())
		route := netip.PrefixFrom(bNetwork.Addr(), bNetwork.Addr().BitLen())
		report := runProbe(t, a, doupsandbox.Spec{}, "-add-address", taken.String(), "-add-route", route.String())
		assert.Equal(t, "operation not permitted", report.Attempts["add-address"])
		assert.Equal(t, "operation not permitted", report.Attempts["add-route"])
	})
}

// Scenario: "Offline sandbox", created without the gateway & not direct.
func TestOfflineSandbox(t *testing.T) {
	rt := open(t, noReaper)
	hostAddresses, bridge := hostServer(t)
	gateway := startGateway(t, rt)
	online := newSandbox(t, rt, gateway)
	onlineNetwork, _ := online.GatewayNetwork()
	_, directListener := startListener(t, newSandboxOf(t, rt, doupsandbox.SandboxSpec{Direct: true}), 8080)
	offline := newSandbox(t, rt, nil)
	_, ok := offline.GatewayNetwork()
	assert.False(t, ok)

	targets := append(
		append([]string{
			"1.1.1.1:443",
			gatewayAlias + ":3128",
			net.JoinHostPort(onlineNetwork.Addr().String(), "3128"),
			net.JoinHostPort(directListener.String(), "8080"),
		}, hostAddresses...),
		bridge,
	)
	assertAllFailed(t, runProbe(t, offline, doupsandbox.Spec{}, "-connect", strings.Join(targets, ",")))
}

func TestDirectSandbox(t *testing.T) {
	rt := open(t, noReaper)
	_, bridge := hostServer(t)
	gateway := startGateway(t, rt)
	direct := newSandboxOf(t, rt, doupsandbox.SandboxSpec{Direct: true})
	b := newSandbox(t, rt, gateway)
	bNetwork, _ := b.GatewayNetwork()
	_, bListener := startListener(t, b, 8080)
	otherDirect := newSandboxOf(t, rt, doupsandbox.SandboxSpec{Direct: true})
	_, otherDirectListener := startListener(t, otherDirect, 8080)

	t.Run("Direct sandbox reaches the network", func(t *testing.T) {
		_, ok := direct.GatewayNetwork()
		assert.False(t, ok, "a direct sandbox has no gateway network")
		report := runProbe(t, direct, doupsandbox.Spec{}, "-connect", bridge)
		assert.Equal(t, "ok", report.Attempts["connect "+bridge])
	})

	t.Run("Direct sandbox stays apart", func(t *testing.T) {
		report := runProbe(t, direct, doupsandbox.Spec{}, "-connect", strings.Join([]string{
			net.JoinHostPort(bListener.String(), "8080"),
			net.JoinHostPort(bNetwork.Addr().String(), "3128"),
			gatewayAlias + ":3128",
			net.JoinHostPort(otherDirectListener.String(), "8080"),
		}, ","))
		assertAllFailed(t, report)
		// While they're reachable from their own sandboxes.
		target := net.JoinHostPort(otherDirectListener.String(), "8080")
		report = runProbe(t, otherDirect, doupsandbox.Spec{}, "-connect", target)
		assert.Equal(t, "ok", report.Attempts["connect "+target])
	})

	t.Run("Capabilities still dropped", func(t *testing.T) {
		report := runProbe(t, direct, doupsandbox.Spec{})
		assert.Equal(t, 0, report.EUID)
		assert.Equal(t, "0000000000000000", report.Capabilities)
	})
}

// Scenario: "Direct with the gateway".
func TestDirectWithTheGateway(t *testing.T) {
	rt := open(t, noReaper)
	gateway := startGateway(t, rt)
	_, err := rt.NewSandbox(timeout(t, time.Minute), doupsandbox.SandboxSpec{Gateway: gateway, Direct: true})
	var invalid *doupsandbox.InvalidSpecError
	require.ErrorAs(t, err, &invalid)
	_, networks := leftovers(t, rt.Session())
	assert.Empty(t, networks)
}

// Scenario: "Close with a running process".
func TestCloseWithARunningProcess(t *testing.T) {
	rt := open(t, noReaper)
	gateway := startGateway(t, rt)
	sandbox, err := rt.NewSandbox(timeout(t, time.Minute), doupsandbox.SandboxSpec{Gateway: gateway})
	require.NoError(t, err)
	process, _ := startListener(t, sandbox, 8080)

	require.NoError(t, sandbox.Close(timeout(t, time.Minute)))
	_, err = process.Wait(timeout(t, time.Minute))
	require.ErrorIs(t, err, doupsandbox.ErrClosed)
	select {
	case <-gateway.Done():
		t.Fatal("the gateway stopped")
	default:
	}
	assert.Empty(t, docker(t, "ps", "-aq", "--filter", "label="+doupsandbox.SessionLabel+"="+rt.Session(),
		"--filter", "label=dev.doup.role=process"))
	_, err = sandbox.Run(t.Context(), doupsandbox.Spec{Image: image})
	require.ErrorIs(t, err, doupsandbox.ErrClosed)
}
