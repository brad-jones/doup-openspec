package main

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"time"
)

// probeTimeout bounds checking the new doup accepts the hand over.
const probeTimeout = 30 * time.Second

// exitError is an exit status to exit with, without showing an error, as the doup handed over to already showed its
// own.
type exitError struct {
	code int
}

func (e *exitError) Error() string { return fmt.Sprintf("exit status %d", e.code) }

// probe checks the new doup at exe accepts the hand over, by running it with args plus `--help`, its output discarded:
// cobra rejects an unknown command or flag before it shows help, so it fails when exe can't be started or exits with a
// non-zero status.
func probe(ctx context.Context, exe string, args []string) error {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	return exec.CommandContext(ctx, exe, append(slices.Clone(args), "--help")...).Run()
}

// flush ends the root span & shuts telemetry down, as teardown would, before the process is handed over.
func (a *app) flush() {
	a.teardown(nil)
	a.span, a.telemetry = nil, nil
}
