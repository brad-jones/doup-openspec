package e2e

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

// binary is the plugin, built by TestMain for the machine running the tests.
var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "doup-notes-github-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binary = filepath.Join(dir, exe("doup_notes_github"))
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

// host answers the plugin's imports.
type host struct{}

func (host) HostVersion(context.Context) (string, error) { return "0.0.0-test", nil }

func (host) HostLog(context.Context, doupplugin.NotesHostLogParams) error { return nil }

// start runs the plugin with exactly the env vars in env, nothing of the test's own env, & connects to it as the host
// does. It is stopped when the test ends.
func start(t *testing.T, env map[string]string) *doupplugin.NotesExportsClient {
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

	var client *doupplugin.NotesExportsClient
	conn := doupplugin.NewNotesPeer(pipe{stdout, stdin}, func(c *doupplugin.NotesExportsClient) doupplugin.NotesImports {
		client = c
		return host{}
	})
	t.Cleanup(func() {
		_ = conn.Close()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("plugin stderr:\n%s", stderr.String())
		}
	})
	return client
}

type pipe struct {
	io.Reader
	io.WriteCloser
}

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
