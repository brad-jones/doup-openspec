package tests

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

// The tests drive a freshly built doup as a subprocess, & reach ghcr.io anonymously over the network. They are skipped
// with `go test -short`.

// doup is the path of the binary TestMain built, empty under -short.
var doup string

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "doup-cli-tests-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code, err := buildAndRun(m, dir)
	_ = os.RemoveAll(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}

// buildAndRun builds doup into dir from the doup_cli module, then runs the tests.
func buildAndRun(m *testing.M, dir string) (int, error) {
	doup = filepath.Join(dir, "doup")
	if runtime.GOOS == "windows" {
		doup += ".exe"
	}
	cmd := exec.Command("go", "build", "-trimpath", "-o", doup, "./cmd")
	cmd.Dir = ".."
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return 0, fmt.Errorf("building doup: %w: %s", err, out)
	}
	return m.Run(), nil
}

// needsNetwork skips t under -short.
func needsNetwork(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("reaches ghcr.io over the network")
	}
}

// newRepo is a temp dir that config searches stop at, holding doupYAML as its doup.yaml (none when empty).
func newRepo(t *testing.T, doupYAML string) string {
	t.Helper()
	// Resolved, as on macOS the temp dir is under the /var symlink while doup reports the /private/var it really is.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	if doupYAML != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"), []byte(doupYAML), 0o644))
	}
	return dir
}

// result is how one run of doup turned out.
type result struct {
	code           int
	stdout, stderr string
}

// runDoup runs doup in dir with args, with an empty docker config, so registries are reached anonymously whatever the
// machine's own credentials are.
func runDoup(t *testing.T, dir string, args ...string) result {
	t.Helper()
	return runDoupEnv(t, dir, nil, args...)
}

// runDoupEnv is runDoup with env (`KEY=value` pairs) added after the process env, so they win over it.
func runDoupEnv(t *testing.T, dir string, env []string, args ...string) result {
	t.Helper()
	dockerConfig := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dockerConfig, "config.json"), []byte("{}"), 0o644))

	var stdout, stderr bytes.Buffer
	cmd := exec.Command(doup, args...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "DOCKER_CONFIG="+dockerConfig, "NO_COLOR=1"), env...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	r := result{stdout: stdout.String(), stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		r.code = exit.ExitCode()
	case err != nil:
		require.NoError(t, err)
	}
	return r
}

// readLock is the doup.lock in dir, nil when there is none.
func readLock(t *testing.T, dir string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "doup.lock"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	require.NoError(t, err)
	return data
}

// writeLock seeds dir's doup.lock with data.
func writeLock(t *testing.T, dir, data string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.lock"), []byte(data), 0o644))
}
