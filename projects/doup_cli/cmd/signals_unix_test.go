//go:build unix

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// Scenario: "Ctrl+C mid-run".
func TestAnInterruptCancelsTheRunWhichStillReports(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx, stop := notifyContext(context.Background())
	defer stop()

	var stdout, stderr bytes.Buffer
	a := newApp(&stdout, &stderr, nil)
	a.runLocal = func(ctx context.Context, _ string, _ doupcore.Options) (*doupcore.UpdateReport, error) {
		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGINT))
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
			t.Error("the run's context wasn't cancelled")
		}
		// As doup_core does: a cancelled repo fails, & the report is still returned.
		return &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{
			Repo: testRepo,
			Err:  &doupcore.RepoError{Stage: doupcore.StageDiscover, Err: ctx.Err()},
		}}}, nil
	}
	assert.Equal(t, 1, a.execute(ctx, []string{"update", "--local"}))
	assert.Contains(t, stdout.String(), "failed to discover the repo's dependencies: context canceled")
}

// Scenario: "Ctrl+C twice". The test binary runs itself as a child, which signals itself twice: the first cancels its
// context, & the second must end it straight away, rather than it waiting out its "cleanup".
func TestASecondInterruptExitsStraightAway(t *testing.T) {
	if os.Getenv("DOUP_TEST_SIGNAL_CHILD") == "1" {
		ctx, stop := notifyContext(context.Background())
		defer stop()
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		<-ctx.Done()
		time.Sleep(100 * time.Millisecond) // let notifyContext stop listening
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		time.Sleep(10 * time.Second) // the "cleanup", which the second signal must cut short
		os.Exit(0)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestASecondInterruptExitsStraightAway$")
	cmd.Env = append(os.Environ(), "DOUP_TEST_SIGNAL_CHILD=1")
	start := time.Now()
	err := cmd.Run()
	var exit *exec.ExitError
	require.True(t, errors.As(err, &exit), "the child must not exit cleanly: %v", err)
	status, ok := exit.Sys().(syscall.WaitStatus)
	require.True(t, ok)
	assert.True(t, status.Signaled(), "killed by the signal")
	assert.Equal(t, syscall.SIGINT, status.Signal())
	assert.Less(t, time.Since(start), 5*time.Second)
}
