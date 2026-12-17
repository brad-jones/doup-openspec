//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
)

// handOver runs the new doup at exe with args as a child with this process's streams, as Windows can't replace a
// process, & ends with its exit status: nil for `0`, else an exitError. Ctrl+C reaches the child too, so this process
// ignores it while the child runs.
func handOver(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	signal.Ignore(os.Interrupt)
	err := cmd.Run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		return &exitError{code: exit.ExitCode()}
	}
	return err
}
