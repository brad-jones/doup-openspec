package e2e

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

// binary is the plugin, built by TestMain for the machine running the tests.
var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "doup-platform-github-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binary = filepath.Join(dir, exe("doup_platform_github"))
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags", "-X main.buildVersion=1.2.3", "-o", binary, "../../cmd")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building the plugin: %v: %s\n", err, out)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// logRecord is a host.log the plugin sent, with the trace context it carried.
type logRecord struct {
	doupplugin.PlatformHostLogParams
	Traceparent string
}

// host answers the plugin's imports, keeping every host.log it sends.
type host struct {
	mu   sync.Mutex
	logs []logRecord
}

func (h *host) HostVersion(context.Context) (string, error) { return "0.0.0-test", nil }

func (h *host) HostLog(ctx context.Context, params doupplugin.PlatformHostLogParams) error {
	meta, _ := doupjsonrpc.MetaFrom(ctx)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.logs = append(h.logs, logRecord{params, meta.Traceparent})
	return nil
}

func (h *host) records() []logRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]logRecord(nil), h.logs...)
}

// eventually returns the host.log records once there is one that matches, or every record after a while, as
// notifications are handled after the call that sent them may have returned.
func (h *host) eventually(match func(logRecord) bool) []logRecord {
	deadline := time.Now().Add(5 * time.Second)
	for {
		records := h.records()
		if slices.ContainsFunc(records, match) || time.Now().After(deadline) {
			return records
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// running is the plugin started by start.
type running struct {
	*doupplugin.PlatformExportsClient
	host   *host
	stderr *lockedBuffer
}

// start runs the plugin with exactly the env vars in env, nothing of the test's own env, & connects to it as the host
// does. It is stopped when the test ends.
func start(t *testing.T, env map[string]string) *running {
	t.Helper()
	cmd := exec.Command(binary)
	cmd.Env = []string{}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	stderr := &lockedBuffer{}
	cmd.Stderr = stderr
	require.NoError(t, cmd.Start())

	r := &running{host: &host{}, stderr: stderr}
	conn := doupplugin.NewPlatformPeer(pipe{stdout, stdin},
		func(c *doupplugin.PlatformExportsClient) doupplugin.PlatformImports {
			r.PlatformExportsClient = c
			return r.host
		})
	t.Cleanup(func() {
		_ = conn.Close()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("plugin stderr:\n%s", stderr.String())
		}
	})
	return r
}

// env is the env of a plugin configured for acme/app on fake.
func (f *fakeGitHub) env() map[string]string {
	return map[string]string{
		"GITHUB_REPOSITORY": "acme/app",
		"GITHUB_TOKEN":      fakeToken,
		"GITHUB_API_URL":    f.url(),
	}
}

type pipe struct {
	io.Reader
	io.WriteCloser
}

func (p pipe) Close() error { return p.WriteCloser.Close() }

type lockedBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	return len(p), nil
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

// exe is name as an executable's file name, with .exe on Windows, which won't run a binary without it.
func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
