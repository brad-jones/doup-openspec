package tests

import (
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// proxyImage is built by `task build:doup_proxy:image`, which `task test:integration` runs first.
const proxyImage = "ghcr.io/brad-jones/doup-openspec/proxy:0.0.0-dev"

// requireProxyImage skips the test without the proxy's image, unless CI is set.
func requireProxyImage(t *testing.T) {
	t.Helper()
	skipIfDockerDisabled(t)
	if err := exec.Command("docker", "image", "inspect", proxyImage).Run(); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is missing, run `task build:doup_proxy:image`: %v", proxyImage, err)
		}
		t.Skipf("%s is missing, run `task build:doup_proxy:image`", proxyImage)
	}
}

// proxyHost is the host's side of the proxy's management interface, recording its reports.
type proxyHost struct {
	mu      sync.Mutex
	reports []doupproxy.RequestReport
}

func (h *proxyHost) HostLog(context.Context, doupproxy.HostLogParams) error { return nil }

func (h *proxyHost) HostRequest(_ context.Context, params doupproxy.HostRequestParams) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reports = append(h.reports, params.Report)
	return nil
}

func (h *proxyHost) HostIDToken(context.Context, doupproxy.HostIDTokenParams) (string, error) {
	return "", io.EOF
}

func (h *proxyHost) reportFor(host string) (doupproxy.RequestReport, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, report := range h.reports {
		if strings.Contains(report.URL, host) {
			return report, true
		}
	}
	return doupproxy.RequestReport{}, false
}

// stdio joins a process's stdout & stdin into the stream the proxy's peer takes.
type stdio struct {
	io.Reader
	io.WriteCloser
}

// TestPluginsCantPassForEachOther is ADR-0006's end to end test: two plugins share the real proxy, each in a sandbox
// of its own, & one tries to pass for the other.
func TestPluginsCantPassForEachOther(t *testing.T) {
	rt := open(t, noReaper)
	requireProxyImage(t)
	ctx := timeout(t, 5*time.Minute)

	cacheDir := t.TempDir()
	gateway, err := rt.StartGateway(ctx, doupsandbox.GatewaySpec{Alias: gatewayAlias, Spec: doupsandbox.Spec{
		Image:        proxyImage,
		Command:      []string{"--cache-dir", "/cache"},
		User:         doupsandbox.OwnerOf(cacheDir),
		Mounts:       []doupsandbox.Mount{{Source: cacheDir, Target: "/cache"}},
		ReadOnlyRoot: true,
		Output:       func(_ doupsandbox.Stream, line string) { t.Log("proxy:", line) },
	}})
	require.NoError(t, err)
	host := &proxyHost{}
	clients := make(chan *doupproxy.ExportsClient, 1)
	conn := doupproxy.NewPeer(
		stdio{gateway.Stdout(), gateway.Stdin()},
		func(client *doupproxy.ExportsClient) doupproxy.Imports {
			clients <- client
			return host
		},
	)
	t.Cleanup(func() {
		_ = conn.Close()
		_ = gateway.Stop(context.Background())
	})
	proxy := <-clients
	_, err = proxy.Initialize(ctx, doupproxy.InitializeParams{
		Network: doupproxy.BotNetwork{Allow: doupproxy.Rules{}, Deny: doupproxy.Rules{}},
	})
	require.NoError(t, err)

	networks := map[string]netip.Prefix{}
	sandboxes := map[string]*doupsandbox.Sandbox{}
	for _, id := range []string{"a", "b"} {
		sandboxes[id] = newSandbox(t, rt, gateway)
		network, ok := sandboxes[id].GatewayNetwork()
		require.True(t, ok)
		networks[id] = network
		_, err := proxy.SessionsOpen(ctx, doupproxy.SessionsOpenParams{Session: doupproxy.Session{
			ID: doupproxy.SessionID(id), Network: network.String(),
			Allow: doupproxy.Rules{}, Deny: doupproxy.Rules{"denied.example"}, Secrets: []doupproxy.Secret{},
		}})
		require.NoError(t, err, "open session %s on %s", id, network)
	}

	b := networks["b"]
	bProxy := net.JoinHostPort(b.Addr().String(), "3128")
	report := runProbe(t, sandboxes["a"], doupsandbox.Spec{Env: []string{"HTTP_PROXY=http://" + gatewayAlias + ":3128"}},
		"-raw",
		"-add-address", netip.PrefixFrom(b.Addr().Next().Next(), b.Bits()).String(),
		"-add-route", netip.PrefixFrom(b.Addr(), b.Addr().BitLen()).String(),
		"-connect", bProxy,
		"-get", "http://denied.example/",
	)

	assert.Equal(t, "operation not permitted", report.Attempts["raw"])
	assert.Equal(t, "operation not permitted", report.Attempts["add-address"])
	assert.Equal(t, "operation not permitted", report.Attempts["add-route"])
	assert.NotEqual(t, "ok", report.Attempts["connect "+bProxy])
	assert.Equal(t, "status 403", report.Attempts["get"])

	var attributed doupproxy.RequestReport
	require.Eventually(t, func() bool {
		var ok bool
		attributed, ok = host.reportFor("denied.example")
		return ok
	}, 10*time.Second, 50*time.Millisecond, "the proxy reported no request")
	assert.Equal(t, doupproxy.SessionID("a"), attributed.SessionID)
	assert.Equal(t, doupproxy.RequestReportDecisionDenied, attributed.Decision)
}
