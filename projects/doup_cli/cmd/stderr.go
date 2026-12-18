package main

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

// stderrWriter is the one writer of stderr, shared by log records & progress, so neither ever splits a line of the
// other. While live progress is drawn, it keeps a region at the bottom of the terminal, redrawn in place, & writes
// everything else above it, see ADR-0043.
type stderrWriter struct {
	mu sync.Mutex
	w  io.Writer
	// live is whether a region is attached; frame is its last frame & height how many lines of it are on screen.
	live   bool
	frame  []string
	height int
	size   func() (width, height int)
}

// Write writes p whole, above the region when one is attached.
func (s *stderrWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.live {
		return s.w.Write(p)
	}
	var b bytes.Buffer
	s.erase(&b)
	b.Write(p)
	if len(p) > 0 && p[len(p)-1] != '\n' {
		b.WriteByte('\n')
	}
	s.put(&b)
	if _, err := s.w.Write(b.Bytes()); err != nil {
		return 0, err
	}
	return len(p), nil
}

// attach starts keeping a region, sized by size, empty until drawn.
func (s *stderrWriter) attach(size func() (width, height int)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live, s.frame, s.height, s.size = true, nil, 0, size
}

// draw replaces the region's frame, in one write so it is never seen half drawn. Each line must be styled for the
// terminal already; it is cut to fit.
func (s *stderrWriter) draw(frame []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.live {
		return
	}
	var b bytes.Buffer
	s.erase(&b)
	s.frame = frame
	s.put(&b)
	_, _ = s.w.Write(b.Bytes())
}

// detach clears the region & goes back to writing straight through.
func (s *stderrWriter) detach() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.live {
		return
	}
	var b bytes.Buffer
	s.erase(&b)
	_, _ = s.w.Write(b.Bytes())
	s.live, s.frame = false, nil
}

// erase moves back to the region's first line & clears to the end of the screen.
func (s *stderrWriter) erase(b *bytes.Buffer) {
	if s.height > 0 {
		fmt.Fprintf(b, "\x1b[%dA\r\x1b[J", s.height)
	}
	s.height = 0
}

// put writes the frame, every line cut to the terminal's width (a wrapped line would break the cursor arithmetic) &
// the frame to the terminal's height, leaving the cursor on the line after it.
func (s *stderrWriter) put(b *bytes.Buffer) {
	width, height := s.size()
	lines := s.frame
	if len(lines) > height-1 {
		lines = lines[:max(height-1, 1)]
	}
	for _, line := range lines {
		line = strings.ReplaceAll(line, "\n", " ")
		b.WriteString(ansi.Truncate(line, max(width-1, 1), "…"))
		b.WriteString("\n")
	}
	s.height = len(lines)
}

// terminalSize is the size of the terminal w is, 80×24 when it isn't one, eg: --progress tty into a file.
func terminalSize(w io.Writer) func() (int, int) {
	return func() (int, int) {
		if f, ok := w.(interface{ Fd() uintptr }); ok {
			if width, height, err := term.GetSize(f.Fd()); err == nil && width > 0 && height > 0 {
				return width, height
			}
		}
		return 80, 24
	}
}
