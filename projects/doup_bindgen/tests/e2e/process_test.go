package e2e

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/plugin"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// buildDir holds the binaries the tests build, removed by TestMain.
var buildDir string

func TestMain(m *testing.M) {
	var err error
	if buildDir, err = os.MkdirTemp("", "doup_bindgen_tests-"); err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(buildDir)
	os.Exit(code)
}

// buildFixturePlugin builds cmd/fixtureplugin once.
var buildFixturePlugin = sync.OnceValues(func() (string, error) {
	bin := filepath.Join(buildDir, exe("fixtureplugin"))
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/fixtureplugin").CombinedOutput(); err != nil {
		return "", errors.New(string(out))
	}
	return bin, nil
})

// processStream joins a process's stdout & stdin into one stream, for the peer side.
type processStream struct {
	io.Reader
	io.WriteCloser
}

// frameChecker reads everything a process writes to stdout, checking it is nothing but framed messages.
type frameChecker struct {
	frames int
	err    error
	done   chan struct{}
}

func checkFrames(r io.Reader) *frameChecker {
	c := &frameChecker{done: make(chan struct{})}
	go func() {
		defer close(c.done)
		br := bufio.NewReader(r)
		for {
			if _, err := br.Peek(1); err != nil {
				return // The stream ended between messages.
			}
			if _, err := readFrame(br); err != nil {
				c.err = err
				_, _ = io.Copy(io.Discard, br)
				return
			}
			c.frames++
		}
	}()
	return c
}

// fixturePlugin is the fixture plugin's process, driven by the host's peer side over its stdin & stdout.
type fixturePlugin struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	exports *plugin.ExportsClient
	frames  *frameChecker
	stderr  *strings.Builder
}

// startPlugin starts the fixture plugin, & the host's peer side over its stdin & stdout.
func startPlugin(t *testing.T, h plugin.Imports) *fixturePlugin {
	t.Helper()
	bin, err := buildFixturePlugin()
	require.NoError(t, err)
	return startProcess(t, h, exec.Command(bin))
}

// startProcess starts cmd as the plugin, & the host's peer side over its stdin & stdout.
func startProcess(t *testing.T, h plugin.Imports, cmd *exec.Cmd) *fixturePlugin {
	t.Helper()
	p := &fixturePlugin{cmd: cmd, stderr: &strings.Builder{}}
	var err error
	p.stdin, err = p.cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := p.cmd.StdoutPipe()
	require.NoError(t, err)
	p.cmd.Stderr = p.stderr
	require.NoError(t, p.cmd.Start())

	// Everything read from stdout is also checked to be nothing but frames.
	pr, pw := io.Pipe()
	p.frames = checkFrames(pr)
	tee := io.TeeReader(stdout, pw)
	stream := &processStream{Reader: readerFunc(func(b []byte) (int, error) {
		n, err := tee.Read(b)
		if err != nil {
			_ = pw.CloseWithError(err)
		}
		return n, err
	}), WriteCloser: p.stdin}

	conn := plugin.NewPeer(stream, func(c *plugin.ExportsClient) plugin.Imports {
		p.exports = c
		return h
	})
	t.Cleanup(func() {
		_ = conn.Close()
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
	})
	return p
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// blockingHost is a host whose host.version blocks until released.
type blockingHost struct {
	host
	entered chan struct{}
	release chan struct{}
}

func (h *blockingHost) HostVersion(ctx context.Context) (string, error) {
	close(h.entered)
	select {
	case <-h.release:
	case <-ctx.Done():
	}
	return "0.1.7", nil
}

func TestComponentAsAProcess(t *testing.T) {
	h := &host{logs: make(chan string, 10)}
	p := startPlugin(t, h)

	deps, err := p.exports.DiscoverDeps(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "host 0.1.7", *deps[0].Registry)
	assert.Equal(t, "info discovering ", <-h.logs)
	doc, err := p.exports.Discover(context.Background())
	require.NoError(t, err)
	assert.JSONEq(t, plugin.DocumentJSON, string(doc))

	// Closing its stdin ends the connection, & so the process.
	require.NoError(t, p.stdin.Close())
	require.NoError(t, p.cmd.Wait())
	<-p.frames.done
	assert.NoError(t, p.frames.err, "stdout held something other than framed messages")
	assert.Equal(t, 4, p.frames.frames, "host.log, host.version & the two results")
	assert.Contains(t, p.stderr.String(), "fixtureplugin: discovering dependencies", "stderr is free for diagnostics")
}

func TestComponentExitsMidCall(t *testing.T) {
	h := &blockingHost{
		host: host{logs: make(chan string, 10)}, entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	p := startPlugin(t, h)
	errs := make(chan error, 1)
	go func() {
		_, err := p.exports.DiscoverDeps(context.Background())
		errs <- err
	}()
	<-h.entered // The plugin is waiting for host.version, so discoverDeps is mid-call.
	require.NoError(t, p.cmd.Process.Kill())
	select {
	case err := <-errs:
		assert.ErrorIs(t, err, doupjsonrpc.ErrClosed)
	case <-time.After(10 * time.Second):
		t.Fatal("the call didn't fail when the plugin exited")
	}
	close(h.release)
}

// exe is name as an executable's file name, with .exe on Windows, which won't run a binary without it.
func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
