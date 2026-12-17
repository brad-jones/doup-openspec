//go:build unix

package main

import (
	"os"
	"syscall"
)

// handOver replaces this process with the new doup at exe, run with args, keeping its terminal, env & PID. It only
// returns when the new doup can't be started.
func handOver(exe string, args []string) error {
	return syscall.Exec(exe, append([]string{exe}, args...), os.Environ())
}
