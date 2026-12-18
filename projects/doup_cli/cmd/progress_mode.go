package main

import (
	"fmt"
	"io"

	"github.com/charmbracelet/x/term"
)

// logTimeFormat is the time human log records start with when progress isn't drawn live: RFC 3339 to the millisecond,
// so records from machines in other time zones compare.
const logTimeFormat = "2006-01-02T15:04:05.000Z07:00"

// pickLiveProgress is whether a run's progress is drawn live, from --progress, see ADR-0043: auto is live only on a
// terminal that can redraw, with human logs. A Windows console that can't be made to redraw falls back to plain.
func (a *app) pickLiveProgress() (bool, error) {
	switch a.progressMode {
	case "tty":
		enableVirtualTerminal(a.stderr.w)
		return true, nil
	case "plain":
		return false, nil
	case "auto":
		return a.logFormat == "human" && a.getenv("TERM") != "dumb" && a.errTerminal() &&
			enableVirtualTerminal(a.stderr.w), nil
	default:
		return false, fmt.Errorf("invalid argument %q for \"--progress\" flag: must be auto, tty or plain",
			a.progressMode)
	}
}

// logTimestamps is whether human log records start with their time: whenever stderr isn't a terminal, or progress
// isn't drawn live, so the whole of stderr reads as one stream of records.
func (a *app) logTimestamps() bool {
	return !a.liveProgress || !a.errTerminal()
}

// isTerminal is whether w is a terminal.
func isTerminal(w io.Writer) bool {
	f, ok := w.(interface{ Fd() uintptr })
	return ok && term.IsTerminal(f.Fd())
}
