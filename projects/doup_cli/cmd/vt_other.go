//go:build !windows

package main

import "io"

// enableVirtualTerminal makes w redraw with escape sequences, which every terminal but a Windows console already does.
func enableVirtualTerminal(io.Writer) bool { return true }
