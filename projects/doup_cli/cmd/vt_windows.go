//go:build windows

package main

import (
	"io"

	"golang.org/x/sys/windows"
)

// enableVirtualTerminal turns on a Windows console's virtual terminal processing, so it redraws with escape
// sequences, & says whether it is on. A w that isn't a console needs nothing turned on.
func enableVirtualTerminal(w io.Writer) bool {
	f, ok := w.(interface{ Fd() uintptr })
	if !ok {
		return true
	}
	handle := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return false
	}
	if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
		return true
	}
	return windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
