package src

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// cleanLine is what a terminal would show last of a line a tool wrote: the text after its last carriage return that
// leaves anything but blanks & control sequences, without control sequences, tabs as two spaces, trimmed. It is empty
// when nothing would show.
func cleanLine(raw string) string {
	segments := strings.Split(raw, "\r")
	line := ""
	for i := len(segments) - 1; i >= 0; i-- {
		if visible(segments[i]) != "" {
			line = segments[i]
			break
		}
	}
	return visible(line)
}

// visible is s without control sequences or control runes, tabs as two spaces, trimmed.
func visible(s string) string {
	s = strings.ReplaceAll(ansi.Strip(s), "\t", "  ")
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}
