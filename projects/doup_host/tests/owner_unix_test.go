//go:build unix

package tests

import (
	"os"
	"syscall"
)

// ownerUID is the uid owning a file.
func ownerUID(info os.FileInfo) int {
	return int(info.Sys().(*syscall.Stat_t).Uid)
}
