//go:build !windows

package src

import (
	"errors"
	"os"
	"syscall"
)

const exeSuffix = ""

// replace renames newExe over exe, which is atomic on one file system & fine while exe runs.
func replace(exe, newExe string) error {
	return os.Rename(newExe, exe)
}

func isBusy(err error) bool {
	return errors.Is(err, syscall.ETXTBSY)
}
