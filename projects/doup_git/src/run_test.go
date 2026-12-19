package src

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestRunWithoutGitFailsWithErrGitNotInstalled(t *testing.T) {
	t.Setenv("PATH", "")
	_, err := run(t.Context(), invocation{args: []string{"version"}}, nil)
	assert.ErrorIs(t, err, ErrGitNotInstalled)
}

func TestGitRunsUntranslatedWhateverTheLocale(t *testing.T) {
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	t.Setenv("LANG", "de_DE.UTF-8")

	var locales []string
	for _, entry := range gitCommand(t.Context(), invocation{args: []string{"version"}}).Environ() {
		if name, value, _ := strings.Cut(entry, "="); name == "LC_ALL" {
			locales = append(locales, value)
		}
	}
	// gettext ignores LANGUAGE in the C locale, so this alone keeps git's messages in English.
	assert.Equal(t, []string{"C"}, locales)
}

func TestRunLogsTheInvocationRedactedAndWithoutItsEnv(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	t.Setenv("PATH", "")

	_, _ = run(t.Context(), invocation{
		args: []string{"clone", "--", "https://u:secret@example.com/a/b.git", "/tmp/b"},
		env:  []string{"GIT_CONFIG_KEY_0=http.https://example.com/.extraheader", "GIT_CONFIG_VALUE_0=hidden-token"},
	}, nil)

	logged := logs.String()
	assert.Contains(t, logged, "level=DEBUG")
	assert.Contains(t, logged, "https://u@example.com/a/b.git")
	assert.Contains(t, logged, "exit_code=-1")
	assert.Contains(t, logged, "duration=")
	assert.NotContains(t, logged, "secret")
	assert.NotContains(t, logged, "hidden-token")
	assert.NotContains(t, logged, "GIT_CONFIG")
}

func TestSpansRecordAFailedOperationAsAnError(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })

	operation := func(ctx context.Context, fail error) (err error) {
		_, end := startSpan(ctx, "clone", attrURL.String(RedactURL("https://u:secret@example.com/a/b.git")))
		defer end(&err)
		return fail
	}
	require.NoError(t, operation(t.Context(), nil))
	require.Error(t, operation(t.Context(), errors.New("boom")))

	spans := recorder.Ended()
	require.Len(t, spans, 2)
	for _, span := range spans {
		assert.Equal(t, "git.clone", span.Name())
		assert.Contains(t, span.Attributes(), attrURL.String("https://u@example.com/a/b.git"))
	}
	assert.Equal(t, codes.Unset, spans[0].Status().Code)
	assert.Empty(t, spans[0].Events())
	assert.Equal(t, codes.Error, spans[1].Status().Code)
	assert.Equal(t, "boom", spans[1].Status().Description)
	require.Len(t, spans[1].Events(), 1)
	assert.Equal(t, "exception", spans[1].Events()[0].Name)
}

func TestIsTransient(t *testing.T) {
	transient := func(stderr string) bool {
		err := classifyFailure("https://x", stderr)
		if err == nil {
			err = &CommandError{ExitCode: 128, Stderr: stderr}
		}
		return isTransient(err, stderr)
	}
	assert.True(t, transient("fatal: unable to access 'x': SSL connection timeout\n"))
	assert.True(t, transient("error: RPC failed; curl 56 GnuTLS recv error\nfatal: early EOF\n"))
	assert.True(t, transient("fatal: the remote end hung up unexpectedly\n"))
	assert.True(
		t,
		transient("ssh: connect to host x port 22: Connection timed out\nfatal: Could not read from remote repository.\n"),
	)
	assert.True(
		t,
		transient("error: RPC failed; HTTP/2 stream 1 was not closed cleanly\nfatal: expected flush after ref listing\n"),
	)
	assert.False(t, transient("fatal: unable to access 'x': Failed to connect to 127.0.0.1 port 1: Connection refused\n"))
	assert.False(t, transient("fatal: unable to access 'x': Could not resolve host: x\n"))
	assert.False(t, transient("fatal: Authentication failed for 'x'\n"))
}

// fakeGit puts a git on the PATH that appends a line to its returned count file on every run, then writes stderr and
// exits 128 for the first failures runs, succeeding after.
func fakeGit(t *testing.T, failures int, stderr string) (attempts func() int) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake git is a shell script")
	}
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	script := "#!/bin/sh\necho x >> '" + count + "'\n" +
		"if [ \"$(wc -l < '" + count + "')\" -le " + strconv.Itoa(failures) + " ]; then echo '" + stderr + "' >&2; exit 128; fi\n" +
		"echo ok\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	savedDelay := retryDelay
	retryDelay = time.Millisecond
	t.Cleanup(func() { retryDelay = savedDelay })
	return func() int {
		data, err := os.ReadFile(count)
		require.NoError(t, err)
		return strings.Count(string(data), "\n")
	}
}

func classifyAsFailure(stderr string) error { return classifyFailure("https://x", stderr) }

func TestRunNetworkRetriesATransientFailureUntilItSucceeds(t *testing.T) {
	attempts := fakeGit(t, 2, "fatal: unable to access 'x': SSL connection timeout")
	out, err := runNetwork(context.Background(), invocation{args: []string{"ls-remote"}}, classifyAsFailure)
	require.NoError(t, err)
	assert.Equal(t, "ok\n", string(out))
	assert.Equal(t, 3, attempts())
}

func TestRunNetworkGivesUpAfterThreeAttempts(t *testing.T) {
	attempts := fakeGit(t, 100, "fatal: unable to access 'x': SSL connection timeout")
	_, err := runNetwork(context.Background(), invocation{args: []string{"ls-remote"}}, classifyAsFailure)
	var unreachable *RemoteUnreachableError
	require.ErrorAs(t, err, &unreachable)
	assert.Equal(t, networkAttempts, attempts())
}

func TestRunNetworkDoesNotRetryAPermanentFailure(t *testing.T) {
	attempts := fakeGit(t, 100, "fatal: Authentication failed for 'x'")
	_, err := runNetwork(context.Background(), invocation{args: []string{"ls-remote"}}, classifyAsFailure)
	var authFailed *AuthenticationFailedError
	require.ErrorAs(t, err, &authFailed)
	assert.Equal(t, 1, attempts())
}

func TestRunNetworkStopsWaitingToRetryWhenCancelled(t *testing.T) {
	attempts := fakeGit(t, 100, "fatal: unable to access 'x': SSL connection timeout")
	retryDelay = time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := runNetwork(ctx, invocation{args: []string{"ls-remote"}}, classifyAsFailure)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, 1, attempts())
}
