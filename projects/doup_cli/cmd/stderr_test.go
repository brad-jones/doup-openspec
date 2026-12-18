package main

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func liveWriter(width, height int) (*stderrWriter, *bytes.Buffer) {
	var buf bytes.Buffer
	w := &stderrWriter{w: &buf}
	w.attach(func() (int, int) { return width, height })
	return w, &buf
}

// Scenario: "Verbose live run".
func TestARecordIsWrittenAboveTheRegion(t *testing.T) {
	w, buf := liveWriter(40, 10)
	w.draw([]string{"row 1", "row 2"})
	_, _ = w.Write([]byte("INFO  a record\n"))
	assert.Equal(t, "row 1\nrow 2\n"+"\x1b[2A\r\x1b[J"+"INFO  a record\n"+"row 1\nrow 2\n", buf.String())

	buf.Reset()
	_, _ = w.Write([]byte("no newline"))
	assert.Equal(t, "\x1b[2A\r\x1b[J"+"no newline\n"+"row 1\nrow 2\n", buf.String(), "a line is always ended")
}

// Scenario: "Narrow terminal".
func TestTheRegionIsCutToTheTerminal(t *testing.T) {
	w, buf := liveWriter(10, 4)
	w.draw([]string{"1234567890abc", "日本語日本語", "a\nb", "4", "5"})
	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	assert.Equal(t, []string{"12345678…", "日本語日…", "a b"}, lines, "cut to 9 cells & 3 lines")
	for _, line := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(line), 9)
	}

	buf.Reset()
	w.draw([]string{"one"})
	assert.Equal(t, "\x1b[3A\r\x1b[J"+"one\n", buf.String(), "the next frame erases exactly what was drawn")
}

// Scenario: "Run ends".
func TestDetachingClearsTheRegion(t *testing.T) {
	w, buf := liveWriter(40, 10)
	w.draw([]string{"row 1", "row 2", "row 3"})
	buf.Reset()
	w.detach()
	assert.Equal(t, "\x1b[3A\r\x1b[J", buf.String())

	buf.Reset()
	w.draw([]string{"ignored"})
	_, _ = w.Write([]byte("report\n"))
	assert.Equal(t, "report\n", buf.String(), "once detached, writes go straight through")
}

func TestRecordsStayWholeWhileTheRegionIsDrawn(t *testing.T) {
	w, buf := liveWriter(400, 10)
	record := strings.Repeat("x", 200) + "\n"
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				_, _ = w.Write([]byte(record))
			}
		})
	}
	wg.Go(func() {
		for range 200 {
			w.draw([]string{"frame"})
		}
	})
	wg.Wait()
	w.detach()
	records := 0
	for line := range strings.Lines(ansi.Strip(buf.String())) {
		line = strings.TrimPrefix(line, "\r")
		switch line {
		case record:
			records++
		case "frame\n", "": // the frame, & the last erase's carriage return
		default:
			t.Fatalf("a split line: %q", line)
		}
	}
	assert.Equal(t, 400, records)
}
