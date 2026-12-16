package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// image is what most tests run, small & with a shell, nc, wget & friends.
const image = "docker.io/library/busybox:stable"

// helperEnv makes the test binary run a helper (see TestMain) rather than the tests.
const helperEnv = "DOUP_SANDBOX_TEST_HELPER"

// probe is the probe program (see probe/main.go), built for linux on the host's architecture by TestMain.
var probe []byte

func TestMain(m *testing.M) {
	if helper := os.Getenv(helperEnv); helper != "" {
		if err := runHelper(helper); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if err := buildProbe(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func buildProbe() error {
	dir, err := os.MkdirTemp("", "doup-sandbox-probe-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	out := filepath.Join(dir, "probe")
	cmd := exec.Command("go", "build", "-trimpath", "-o", out, "./probe")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+runtime.GOARCH)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build the probe: %w: %s", err, output)
	}
	probe, err = os.ReadFile(out)
	return err
}

// open is a Docker runtime closed once the test is done, which then checks nothing of its session was left behind.
// Without a daemon the test is skipped, unless CI is set.
func open(t *testing.T, options doupsandbox.DockerOptions) *doupsandbox.Runtime {
	t.Helper()
	skipIfDockerDisabled(t)
	rt, err := doupsandbox.OpenDocker(t.Context(), options)
	var unreachable *doupsandbox.DaemonUnreachableError
	if errors.As(err, &unreachable) {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, rt.Close(context.Background()))
		assertNothingLeft(t, rt.Session())
	})
	return rt
}

// noReaper is the DockerOptions of most tests, which have no need for a reaper.
var noReaper = doupsandbox.DockerOptions{Reaper: doupsandbox.ReaperOptions{Disabled: true}}

// leftovers are the ids of the containers & networks of session.
func leftovers(t *testing.T, session string) (containers, networks []string) {
	t.Helper()
	filter := "label=" + doupsandbox.SessionLabel + "=" + session
	return docker(t, "ps", "-aq", "--no-trunc", "--filter", filter),
		docker(t, "network", "ls", "-q", "--no-trunc", "--filter", filter)
}

func assertNothingLeft(t *testing.T, session string) {
	t.Helper()
	containers, networks := leftovers(t, session)
	require.Empty(t, containers, "containers left behind")
	require.Empty(t, networks, "networks left behind")
}

// docker runs the docker CLI, returning the words it printed.
func docker(t *testing.T, args ...string) []string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	require.NoError(t, err, "docker %s: %s", strings.Join(args, " "), out)
	return strings.Fields(string(out))
}

// timeout is a context for the test with a deadline, so a hung container fails the test rather than the run.
func timeout(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), d)
	t.Cleanup(cancel)
	return ctx
}

// newSandbox is a sandbox closed once the test is done.
func newSandbox(t *testing.T, rt *doupsandbox.Runtime, gateway *doupsandbox.Gateway) *doupsandbox.Sandbox {
	t.Helper()
	return newSandboxOf(t, rt, doupsandbox.SandboxSpec{Gateway: gateway})
}

// newSandboxOf is a sandbox as spec says, closed once the test is done.
func newSandboxOf(t *testing.T, rt *doupsandbox.Runtime, spec doupsandbox.SandboxSpec) *doupsandbox.Sandbox {
	t.Helper()
	sandbox, err := rt.NewSandbox(timeout(t, time.Minute), spec)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sandbox.Close(context.Background())) })
	return sandbox
}

// probeFile puts the probe into a container at /probe.
func probeFile() doupsandbox.File {
	return doupsandbox.File{Path: "/probe", Content: probe, Mode: 0o755}
}

// probeReport is what the probe prints.
type probeReport struct {
	EUID         int               `json:"euid"`
	Capabilities string            `json:"capabilities"`
	Addresses    []string          `json:"addresses"`
	Attempts     map[string]string `json:"attempts"`
}

// runProbe runs the probe in sandbox with args, as spec says (its image defaults to busybox).
func runProbe(t *testing.T, sandbox *doupsandbox.Sandbox, spec doupsandbox.Spec, args ...string) probeReport {
	t.Helper()
	if spec.Image == "" {
		spec.Image = image
	}
	spec.Files = append(spec.Files, probeFile())
	spec.Command = append([]string{"/probe"}, args...)
	result, err := sandbox.Run(timeout(t, 5*time.Minute), spec)
	require.NoError(t, err)
	var report probeReport
	require.NoError(t, json.NewDecoder(bytes.NewReader(result.Stdout)).Decode(&report), "%s", result.Stdout)
	return report
}
