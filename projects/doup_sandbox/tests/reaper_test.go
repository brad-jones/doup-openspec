package tests

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// runHelper runs a helper, in a process of its own (see TestMain).
func runHelper(name string) error {
	switch name {
	case "crash":
		return crashingRuntime(doupsandbox.DockerOptions{})
	case "crash-without-reaper":
		return crashingRuntime(noReaper)
	default:
		return fmt.Errorf("unknown helper %q", name)
	}
}

// crashingRuntime starts a gateway & a sandbox with it, waits for the reaper (unless it's disabled), prints its
// session & then waits to be killed, never cleaning up.
func crashingRuntime(options doupsandbox.DockerOptions) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, err := doupsandbox.OpenDocker(ctx, options)
	if err != nil {
		return err
	}
	gateway, err := rt.StartGateway(ctx, doupsandbox.GatewaySpec{
		Alias: gatewayAlias, Spec: doupsandbox.Spec{Image: image, Command: []string{"sleep", "600"}},
	})
	if err != nil {
		return err
	}
	if _, err := rt.NewSandbox(ctx, doupsandbox.SandboxSpec{Gateway: gateway}); err != nil {
		return err
	}
	if err := rt.WaitCleanup(ctx); err != nil {
		return err
	}
	fmt.Println(rt.Session())
	select {}
}

// crash runs a crashing runtime as a helper, returning its session & a func that SIGKILLs it.
func crash(t *testing.T, helper string) (session string, kill func()) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs SIGKILL")
	}
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), helperEnv+"="+helper)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Start())
	kill = func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
	t.Cleanup(kill)

	sessions := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		sessions <- strings.TrimSpace(line)
	}()
	select {
	case session = <-sessions:
		require.NotEmpty(t, session, "the helper failed: %s", stderr.String())
	case <-time.After(5 * time.Minute):
		t.Fatalf("the helper didn't start: %s", stderr.String())
	}
	return session, kill
}

// Scenario: "doup is killed".
func TestTheReaperRemovesWhatACrashedRunLeft(t *testing.T) {
	open(t, noReaper) // skips without a daemon
	session, kill := crash(t, "crash")
	containers, networks := leftovers(t, session)
	require.Len(t, containers, 1)
	require.Len(t, networks, 1)

	kill()
	assert.Eventually(t, func() bool {
		containers, networks := leftovers(t, session)
		reapers := docker(t, "ps", "-aq", "--filter", "label="+doupsandbox.ReaperLabel+"="+session)
		return len(containers) == 0 && len(networks) == 0 && len(reapers) == 0
	}, 2*time.Minute, time.Second, "the reaper didn't remove what the helper left, & itself")
}

func TestTheReaperIsStartedForARuntime(t *testing.T) {
	rt := open(t, doupsandbox.DockerOptions{})
	newSandbox(t, rt, nil)
	require.NoError(t, rt.WaitCleanup(timeout(t, 5*time.Minute)))
	reapers := docker(t, "ps", "--format", "{{.Names}}", "--filter", "label="+doupsandbox.ReaperLabel+"="+rt.Session())
	assert.Equal(t, []string{"doup-reaper-" + rt.Session()}, reapers)
}

// Scenario: "Disabled reaper".
func TestADisabledReaperIsNeverStarted(t *testing.T) {
	rt := open(t, noReaper)
	sandbox := newSandbox(t, rt, nil)
	_, err := sandbox.Run(timeout(t, 5*time.Minute), doupsandbox.Spec{Image: image, Command: []string{"true"}})
	require.NoError(t, err)
	require.NoError(t, rt.WaitCleanup(t.Context()))
	assert.Empty(t, docker(t, "ps", "-aq", "--filter", "label="+doupsandbox.ReaperLabel+"="+rt.Session()))
}

// Scenario: "Finding doup's containers".
func TestFindingDoupsContainers(t *testing.T) {
	rt := open(t, noReaper)
	startGateway(t, rt)
	lines := docker(t, "ps", "--filter", "label="+doupsandbox.ManagedLabel,
		"--format", `{{.Names}}|{{.Label "`+doupsandbox.SessionLabel+`"}}`)
	assert.Contains(t, strings.Join(lines, "\n"), "|"+rt.Session())
	var found bool
	for _, line := range lines {
		name, session, _ := strings.Cut(line, "|")
		if session == rt.Session() {
			found = true
			assert.True(t, strings.HasPrefix(name, "doup-gateway-"), name)
		}
	}
	assert.True(t, found)
}
