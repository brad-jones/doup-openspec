package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestProbeHelper stands in for the new doup: the probe runs the test binary with it, & it exits 1 when asked to.
func TestProbeHelper(t *testing.T) {
	if os.Getenv("DOUP_TEST_PROBE_EXIT") == "1" {
		os.Exit(1)
	}
}

// The test binary ignores the `--help` the probe adds, as it comes after `--`.
var probeArgs = []string{"-test.run=^TestProbeHelper$", "--"}

func TestProbeSucceedsWhenTheNewDoupExitsZero(t *testing.T) {
	require.NoError(t, probe(context.Background(), os.Args[0], probeArgs))
}

func TestProbeFailsWhenTheNewDoupExitsNonZero(t *testing.T) {
	t.Setenv("DOUP_TEST_PROBE_EXIT", "1")
	err := probe(context.Background(), os.Args[0], probeArgs)
	assert.ErrorContains(t, err, "exit status 1")
}

func TestProbeFailsWhenTheNewDoupCantBeStarted(t *testing.T) {
	err := probe(context.Background(), filepath.Join(t.TempDir(), "doup"), nil)
	assert.Error(t, err)
}

// TestHandOverHelper hands over to TestProbeHelper, which exits 1, so the process handing over must too.
func TestHandOverHelper(t *testing.T) {
	if os.Getenv("DOUP_TEST_HAND_OVER") != "1" {
		return
	}
	err := handOver(os.Args[0], probeArgs)
	if exit := (*exitError)(nil); errors.As(err, &exit) {
		os.Exit(exit.code)
	}
	t.Fatalf("handOver returned %v", err)
}

func TestHandOverEndsWithTheNewDoupsExitStatus(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHandOverHelper$")
	cmd.Env = append(os.Environ(), "DOUP_TEST_HAND_OVER=1", "DOUP_TEST_PROBE_EXIT=1")
	err := cmd.Run()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	assert.Equal(t, 1, exit.ExitCode())
}
