package e2e

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "doup-javascript-")
	if err != nil {
		panic(err)
	}
	name := "plugin"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary = filepath.Join(dir, name)
	cmd := exec.Command("go", "build", "-ldflags", "-X main.workspace=.", "-o", binary, "../../cmd")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	code := 1
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = m.Run()
	}
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type runner func(context.Context, sdk.RunRequest) (sdk.RunOutput, error)

func (r runner) HostVersion(context.Context) (string, error)               { return "test", nil }
func (r runner) HostLog(context.Context, sdk.EcosystemHostLogParams) error { return nil }
func (r runner) HostRun(ctx context.Context, params sdk.HostRunParams) (sdk.RunOutput, error) {
	if r == nil {
		return sdk.RunOutput{}, sdk.ErrRunNotPermitted
	}
	return r(ctx, params.Request)
}

type pipe struct {
	io.Reader
	io.WriteCloser
}

// start runs the plugin on dir with env, as the host would.
func start(t *testing.T, dir string, run runner, env ...string) *sdk.EcosystemExportsClient {
	t.Helper()
	cmd := exec.Command(binary)
	cmd.Dir = dir
	cmd.Env = append([]string{}, env...)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	require.NoError(t, err)
	out, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	var peer *sdk.EcosystemExportsClient
	conn := sdk.NewEcosystemPeer(pipe{out, in}, func(client *sdk.EcosystemExportsClient) sdk.EcosystemImports {
		peer = client
		return run
	})
	t.Cleanup(func() { _ = conn.Close(); require.NoError(t, cmd.Wait()) })
	return peer
}

func put(t *testing.T, root, name, body string) {
	t.Helper()
	file := filepath.Join(root, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, []byte(body), 0o644))
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	return string(data)
}

// registry serves JSON documents by package name.
func registry(t *testing.T, docs map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		doc, ok := docs[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, doc)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func dependency(t *testing.T, c *sdk.EcosystemExportsClient, name string) sdk.Dependency {
	t.Helper()
	deps, err := c.DiscoverDeps(t.Context())
	require.NoError(t, err)
	for _, d := range deps {
		if d.Name == name {
			return d
		}
	}
	t.Fatalf("%s wasn't discovered in %v", name, deps)
	return sdk.Dependency{}
}

// dockerRunner runs host.run requests with the docker CLI, the workspace & a cache mounted as the host would.
func dockerRunner(t *testing.T, root string) runner {
	t.Helper()
	cache := t.TempDir()
	require.NoError(t, os.Chmod(cache, 0o777))
	root, err := filepath.Abs(root)
	require.NoError(t, err)
	return func(ctx context.Context, r sdk.RunRequest) (sdk.RunOutput, error) {
		args := []string{
			"run", "--rm", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
			"-v", root + ":/workspace", "-v", cache + ":/container-cache", "-w", *r.WorkingDir,
		}
		for k, v := range r.Env {
			args = append(args, "-e", k+"="+v)
		}
		args = append(args, r.Image)
		args = append(args, r.Command...)
		cmd := exec.CommandContext(ctx, "docker", args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			if cmd.ProcessState == nil {
				return sdk.RunOutput{}, err
			}
			code := int64(cmd.ProcessState.ExitCode())
			return sdk.RunOutput{}, sdk.ErrRunExited.WithData(
				sdk.RunExitedData{Code: &code, Stderr: stderr.String(), Stdout: stdout.String()},
			)
		}
		return sdk.RunOutput{Stdout: stdout.String(), Stderr: stderr.String()}, nil
	}
}

// skipIfDockerDisabled skips the test when the runner says it can't run Linux containers, by setting
// DOUP_TEST_DOCKER=false (eg: GitHub's Windows & macOS runners), or has no Docker, except in CI, where it fails.
func skipIfNoDocker(t *testing.T) {
	t.Helper()
	if os.Getenv("DOUP_TEST_DOCKER") == "false" {
		t.Skip("DOUP_TEST_DOCKER=false: this runner can't run Linux containers")
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("docker isn't available: ", err)
		}
		t.Skip("docker isn't available: ", err)
	}
}
