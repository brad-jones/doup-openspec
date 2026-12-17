package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
)

// line is a line read from stdin, or why there are no more.
type line struct {
	text string
	err  error
}

// stdinLines reads stdin a line at a time on a goroutine, started on the first question, so a question can return as
// soon as its context is done & later questions read on from where it left off.
func (a *app) stdinLines() <-chan line {
	a.linesOnce.Do(func() {
		lines := make(chan line)
		a.lines = lines
		go func() {
			reader := bufio.NewReader(a.stdin)
			for {
				text, err := reader.ReadString('\n')
				if text != "" || err == nil {
					lines <- line{text: text}
				}
				if err != nil {
					lines <- line{err: err}
					close(lines)
					return
				}
			}
		}()
	})
	return a.lines
}

// ask asks question on stderr, whatever the log level, & reads the answer from stdin: `y` or `yes` is yes, `n` or `no`
// is no, in any case, & an empty answer is defaultYes. Any other answer asks again. The end of stdin is no. A done ctx
// returns its error straight away.
func (a *app) ask(ctx context.Context, question string, defaultYes bool) (bool, error) {
	choices := "[y/N]"
	if defaultYes {
		choices = "[Y/n]"
	}
	lines := a.stdinLines()
	for {
		_, _ = fmt.Fprintf(a.stderr, "%s %s ", a.secrets.mask(question), choices)
		var answer line
		select {
		case <-ctx.Done():
			_, _ = fmt.Fprintln(a.stderr)
			return false, ctx.Err()
		case got, ok := <-lines:
			if !ok {
				got = line{err: io.EOF}
			}
			answer = got
		}
		if answer.err != nil {
			_, _ = fmt.Fprintln(a.stderr)
			return false, nil
		}
		switch strings.ToLower(strings.TrimSpace(answer.text)) {
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		case "":
			return defaultYes, nil
		default:
			_, _ = fmt.Fprintln(a.stderr, "Please answer y or n.")
		}
	}
}
