package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// logEveryLevel is a local run that logs one record at each level.
var logEveryLevel = fakes{
	local: func(ctx context.Context, _ string, opts doupcore.Options) (*doupcore.UpdateReport, error) {
		opts.Logger.Log(ctx, levelTrace, "trace record")
		opts.Logger.DebugContext(ctx, "debug record")
		opts.Logger.InfoContext(ctx, "info record")
		opts.Logger.WarnContext(ctx, "warn record")
		opts.Logger.ErrorContext(ctx, "error record")
		return &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{Repo: testRepo}}}, nil
	},
}

func logged(stderr string) []string {
	var records []string
	for _, name := range []string{"trace", "debug", "info", "warn", "error"} {
		if strings.Contains(stderr, name+" record") {
			records = append(records, name)
		}
	}
	return records
}

func TestVerbosityFlagsPickTheLogLevel(t *testing.T) {
	cases := []struct {
		flags []string
		want  []string
	}{
		{nil, []string{"warn", "error"}}, // Scenario: "Default".
		{[]string{"-v"}, []string{"info", "warn", "error"}},
		{[]string{"-vv"}, []string{"debug", "info", "warn", "error"}},
		{[]string{"-vvv"}, []string{"trace", "debug", "info", "warn", "error"}}, // Scenario: "Trace".
		{[]string{"-q"}, []string{"error"}},
		{[]string{"-qq"}, nil}, // Scenario: "Very quiet".
	}
	for _, c := range cases {
		t.Run(strings.Join(c.flags, " "), func(t *testing.T) {
			r := runDoup(t, nil, logEveryLevel, append([]string{"update", "--local"}, c.flags...)...)
			assert.Equal(t, 0, r.code)
			assert.Equal(t, c.want, logged(r.stderr))
			assert.Contains(t, r.stdout, testRepo.Origin, "the report is written whatever the level")
		})
	}
}

func TestVerboseAndQuietTogetherIsAUsageError(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "update", "--local", "-v", "-q")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "--verbose & --quiet can't be given together")
	assert.Nil(t, r.local, "nothing runs")
}

// Scenario: "Override".
func TestDOUPLOGOverridesTheFlags(t *testing.T) {
	r := runDoup(t, map[string]string{"DOUP_LOG": "Debug"}, logEveryLevel, "update", "--local", "-q")
	assert.Equal(t, []string{"debug", "info", "warn", "error"}, logged(r.stderr))

	r = runDoup(t, map[string]string{"DOUP_LOG": "OFF"}, logEveryLevel, "update", "--local")
	assert.Empty(t, logged(r.stderr))

	r = runDoup(t, map[string]string{"DOUP_LOG": "info"}, logEveryLevel, "update", "--local", "-v", "-q")
	assert.Equal(t, 0, r.code, "DOUP_LOG wins whatever flags are given, even conflicting ones: %s", r.stderr)
	assert.Equal(t, []string{"info", "warn", "error"}, logged(r.stderr))
}

// Scenario: "Invalid level".
func TestAnInvalidDOUPLOGIsAUsageError(t *testing.T) {
	r := runDoup(t, map[string]string{"DOUP_LOG": "loud"}, logEveryLevel, "update", "--local")
	assert.Equal(t, 1, r.code)
	assert.Contains(
		t,
		r.stderr,
		`invalid argument "loud" for DOUP_LOG: must be one of trace, debug, info, warn, error, off`,
	)
	assert.Nil(t, r.local, "nothing runs")
}

// Scenario: "Piping the report".
func TestLogsGoToStandardError(t *testing.T) {
	r := runDoup(t, nil, logEveryLevel, "update", "--local", "-vvv")
	assert.Empty(t, logged(r.stdout))
	assert.Len(t, logged(r.stderr), 5)
	assert.True(t, strings.HasPrefix(r.stdout, "\n"+testRepo.Origin+"\n"), "stdout holds only the report: %q", r.stdout)
}

// Scenario: "JSON logs in CI".
func TestJSONLogs(t *testing.T) {
	r := runDoup(t, nil, logEveryLevel, "update", "--local", "--log-format", "json", "-vvv", "-q", "-q")
	require.Equal(t, 1, r.code, "-v & -q together still fail with json logs")

	r = runDoup(t, map[string]string{"DOUP_LOG": "trace"}, logEveryLevel, "update", "--local", "--log-format", "json")
	var levels []string
	for line := range strings.Lines(r.stderr) {
		if !strings.HasPrefix(line, "{") {
			continue // a progress line
		}
		var record map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &record), line)
		assert.Contains(t, record, "time")
		assert.Contains(t, record, "msg")
		levels = append(levels, record["level"].(string))
	}
	assert.Equal(t, []string{"TRACE", "DEBUG", "INFO", "WARN", "ERROR"}, levels)
}

func TestAnInvalidLogFormatIsAUsageError(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "update", "--local", "--log-format", "xml")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, `invalid argument "xml" for "--log-format" flag: must be human or json`)
	assert.Nil(t, r.local)
}

// Scenario: "Not a terminal".
func TestHumanLogsAreUnstyledWhenNotATerminal(t *testing.T) {
	r := runDoup(t, map[string]string{"DOUP_LOG": "trace"}, logEveryLevel, "update", "--local")
	assert.NotContains(t, r.stderr, "\x1b[")
	assert.Contains(t, r.stderr, "TRAC  trace record")
	assert.Contains(t, r.stderr, "WARN  warn record")
}

func TestStderrWriterKeepsLinesWhole(t *testing.T) {
	var buf bytes.Buffer
	w := &stderrWriter{w: &buf}
	logger := slog.New(slog.NewTextHandler(w, nil))
	done := make(chan struct{})
	for range 8 {
		go func() {
			for range 100 {
				logger.Info(strings.Repeat("x", 200))
			}
			done <- struct{}{}
		}()
	}
	for range 8 {
		<-done
	}
	for line := range strings.Lines(buf.String()) {
		assert.Contains(t, line, "level=INFO msg="+strings.Repeat("x", 200)+"\n")
	}
}
