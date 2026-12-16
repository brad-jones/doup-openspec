//go:build !unix

package tests

import "os"

// ownerUID is the uid owning a file. Only the Docker tests call it, & they only run on Linux (ADR-0032), so off unix it
// only has to compile.
func ownerUID(os.FileInfo) int {
	return -1
}
