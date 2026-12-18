package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// onTerminal makes doup believe stderr is a terminal.
func onTerminal(a *app) { a.errTerminal = func() bool { return true } }

func TestProgressMode(t *testing.T) {
	cases := []struct {
		name     string
		terminal bool
		env      map[string]string
		flags    []string
		live     bool
	}{
		{"terminal", true, nil, nil, true},                                              // Scenario: "Terminal".
		{"redirected", false, nil, nil, false},                                          // Scenario: "Redirected".
		{"json logs in a terminal", true, nil, []string{"--log-format", "json"}, false}, // Scenario: "JSON logs ...".
		{"dumb terminal", true, map[string]string{"TERM": "dumb"}, nil, false},          // Can't redraw.
		{"forced plain", true, nil, []string{"--progress", "plain"}, false},             // Scenario: "Forced plain".
		{"forced tty", false, nil, []string{"--progress", "tty"}, true},                 // Even into a file.
		{"auto", true, nil, []string{"--progress", "auto"}, true},                       // The default, explicitly.
		{"forced tty with json logs", true, nil, []string{"--progress=tty", "--log-format=json"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := logEveryLevel
			if c.terminal {
				f.configure = onTerminal
			}
			r := runDoup(t, c.env, f, append([]string{"update", "--local"}, c.flags...)...)
			assert.Equal(t, 0, r.code, r.stderr)
			assert.Equal(t, c.live, r.app.liveProgress)
		})
	}
}

// Scenario: "Invalid mode".
func TestAnInvalidProgressModeIsAUsageError(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "update", "--local", "--progress", "fancy")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, `invalid argument "fancy" for "--progress" flag: must be auto, tty or plain`)
	assert.Nil(t, r.local, "nothing runs")
}

var startsWithTime = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}(Z|[+-]\d\d:\d\d) `)

// Scenario: "Not a terminal" & "Terminal" of cli/logging.
func TestHumanLogsAreTimestampedUnlessProgressIsLive(t *testing.T) {
	r := runDoup(t, nil, logEveryLevel, "update", "--local", "-v")
	assert.Regexp(t, startsWithTime, recordLine(t, r.stderr, "info record"))
	assert.NotContains(t, r.stderr, "\x1b[")

	r = runDoup(t, nil, fakes{local: logEveryLevel.local, configure: onTerminal}, "update", "--local", "-v",
		"--progress", "plain")
	assert.Regexp(t, startsWithTime, recordLine(t, r.stderr, "info record"), "plain progress on a terminal")

	r = runDoup(t, nil, fakes{local: logEveryLevel.local, configure: onTerminal}, "update", "--local", "-v")
	assert.NotRegexp(t, startsWithTime, recordLine(t, r.stderr, "info record"), "live progress on a terminal")
}

// recordLine is the line of stderr holding text.
func recordLine(t *testing.T, stderr, text string) string {
	t.Helper()
	for line := range strings.Lines(stderr) {
		if strings.Contains(line, text) {
			return line
		}
	}
	t.Fatalf("no line holds %q in:\n%s", text, stderr)
	return ""
}
