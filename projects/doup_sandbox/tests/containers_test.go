package tests

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

func run(t *testing.T, sandbox *doupsandbox.Sandbox, spec doupsandbox.Spec) (*doupsandbox.Result, error) {
	t.Helper()
	if spec.Image == "" {
		spec.Image = image
	}
	return sandbox.Run(timeout(t, 5*time.Minute), spec)
}

// jobsOf are the job containers of session.
func jobsOf(t *testing.T, session string) []string {
	t.Helper()
	return docker(t, "ps", "-aq", "--filter", "label="+doupsandbox.SessionLabel+"="+session,
		"--filter", "label=dev.doup.role=job")
}

func TestRunningToCompletion(t *testing.T) {
	rt := open(t, noReaper)
	sandbox := newSandbox(t, rt, nil)

	t.Run("Image defaults", func(t *testing.T) {
		result, err := run(t, sandbox, doupsandbox.Spec{})
		require.NoError(t, err)
		assert.Equal(t, 0, result.ExitCode)
		result, err = run(t, sandbox, doupsandbox.Spec{Command: []string{"sh", "-c", "id -u; pwd"}})
		require.NoError(t, err)
		assert.Equal(t, "0\n/\n", string(result.Stdout))
	})

	t.Run("No implicit shell", func(t *testing.T) {
		result, err := run(t, sandbox, doupsandbox.Spec{Command: []string{"echo", "$HOME"}})
		require.NoError(t, err)
		assert.Equal(t, "$HOME\n", string(result.Stdout))
	})

	t.Run("Repeated key", func(t *testing.T) {
		result, err := run(t, sandbox, doupsandbox.Spec{Env: []string{"A=1", "A=2"}, Command: []string{"printenv", "A"}})
		require.NoError(t, err)
		assert.Equal(t, "2\n", string(result.Stdout))
	})

	t.Run("Success", func(t *testing.T) {
		result, err := run(t, sandbox, doupsandbox.Spec{Command: []string{"sh", "-c", "echo out; echo err >&2"}})
		require.NoError(t, err)
		assert.Equal(t, &doupsandbox.Result{ExitCode: 0, Stdout: []byte("out\n"), Stderr: []byte("err\n")}, result)
	})

	t.Run("Non-zero exit", func(t *testing.T) {
		_, err := run(t, sandbox, doupsandbox.Spec{Command: []string{"sh", "-c", "echo oops >&2; exit 3"}})
		var exitErr *doupsandbox.ExitError
		require.True(t, errors.As(err, &exitErr), "%v", err)
		assert.Equal(t, 3, exitErr.ExitCode)
		assert.Equal(t, "oops\n", string(exitErr.Stderr))
	})

	t.Run("Streaming output", func(t *testing.T) {
		var mu sync.Mutex
		seen := map[string]time.Time{}
		_, err := run(t, sandbox, doupsandbox.Spec{
			Command: []string{"sh", "-c", "echo a; sleep 2; echo b"},
			Output: func(stream doupsandbox.Stream, line string) {
				mu.Lock()
				defer mu.Unlock()
				assert.Equal(t, doupsandbox.Stdout, stream)
				seen[line] = time.Now()
			},
		})
		require.NoError(t, err)
		assert.Greater(t, seen["b"].Sub(seen["a"]), time.Second)
	})

	t.Run("Invalid descriptions", func(t *testing.T) {
		for name, spec := range map[string]doupsandbox.Spec{
			"Relative mount":            {Mounts: []doupsandbox.Mount{{Source: "./workspace", Target: "/w"}}},
			"Bad env entry":             {Env: []string{"FOO"}},
			"Files on a read-only root": {ReadOnlyRoot: true, Files: []doupsandbox.File{{Path: "/x"}}},
		} {
			_, err := run(t, sandbox, spec)
			var invalid *doupsandbox.InvalidSpecError
			assert.True(t, errors.As(err, &invalid), "%s: %v", name, err)
		}
		_, err := sandbox.Run(t.Context(), doupsandbox.Spec{})
		var invalid *doupsandbox.InvalidSpecError
		assert.True(t, errors.As(err, &invalid), "Invalid description: %v", err)
		assert.Empty(t, jobsOf(t, rt.Session()))
	})
}

func TestMountsAndFiles(t *testing.T) {
	rt := open(t, noReaper)
	sandbox := newSandbox(t, rt, nil)

	t.Run("Read-only mount", func(t *testing.T) {
		dir := t.TempDir()
		_, err := run(t, sandbox, doupsandbox.Spec{
			Mounts:  []doupsandbox.Mount{{Source: dir, Target: "/init", ReadOnly: true}},
			Command: []string{"sh", "-c", "echo x > /init/x"},
		})
		var exitErr *doupsandbox.ExitError
		require.True(t, errors.As(err, &exitErr), "%v", err)
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	t.Run("A writable mount, as the mount's owner", func(t *testing.T) {
		dir := t.TempDir()
		_, err := run(t, sandbox, doupsandbox.Spec{
			User:    doupsandbox.OwnerOf(dir),
			Mounts:  []doupsandbox.Mount{{Source: dir, Target: "/work"}},
			Command: []string{"sh", "-c", "echo x > /work/x"},
		})
		require.NoError(t, err)
		content, err := os.ReadFile(filepath.Join(dir, "x"))
		require.NoError(t, err)
		assert.Equal(t, "x\n", string(content))
	})

	t.Run("CA certificate", func(t *testing.T) {
		pem := "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"
		result, err := run(t, sandbox, doupsandbox.Spec{
			Files:   []doupsandbox.File{{Path: "/etc/doup/ca.pem", Content: []byte(pem)}},
			Command: []string{"sh", "-c", "cat /etc/doup/ca.pem; stat -c '%a %u:%g' /etc/doup/ca.pem"},
		})
		require.NoError(t, err)
		assert.Equal(t, pem+"644 0:0\n", string(result.Stdout))
	})

	t.Run("Executable file", func(t *testing.T) {
		report := runProbe(t, sandbox, doupsandbox.Spec{})
		assert.Equal(t, 0, report.EUID)
	})
}

func TestProcesses(t *testing.T) {
	rt := open(t, noReaper)
	sandbox := newSandbox(t, rt, nil)
	start := func(t *testing.T, command ...string) *doupsandbox.Process {
		t.Helper()
		process, err := sandbox.Start(timeout(t, 5*time.Minute), doupsandbox.Spec{Image: image, Command: command})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, process.Stop(context.Background())) })
		return process
	}

	t.Run("Speaking over stdio", func(t *testing.T) {
		process := start(t, "cat")
		_, err := process.Stdin().Write([]byte("hello\n"))
		require.NoError(t, err)
		line, err := bufio.NewReader(process.Stdout()).ReadString('\n')
		require.NoError(t, err)
		assert.Equal(t, "hello\n", line)
	})

	t.Run("Exit is observable", func(t *testing.T) {
		process := start(t, "sh", "-c", "exit 2")
		go func() { _, _ = io.Copy(io.Discard, process.Stdout()) }()
		code, err := process.Wait(timeout(t, time.Minute))
		require.NoError(t, err)
		assert.Equal(t, 2, code)
	})

	t.Run("Last line delivered", func(t *testing.T) {
		var mu sync.Mutex
		var lines []string
		process, err := sandbox.Start(timeout(t, time.Minute), doupsandbox.Spec{
			Image: image, Command: []string{"sh", "-c", "printf fatal >&2; exit 3"},
			Output: func(_ doupsandbox.Stream, line string) {
				mu.Lock()
				defer mu.Unlock()
				lines = append(lines, line)
			},
		})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, process.Stop(context.Background())) })
		go func() { _, _ = io.Copy(io.Discard, process.Stdout()) }()
		select {
		case <-process.Finished():
		case <-time.After(time.Minute):
			t.Fatal("the process never finished")
		}
		mu.Lock()
		assert.Equal(t, []string{"fatal"}, lines)
		mu.Unlock()
		select {
		case <-process.Done():
		default:
			t.Fatal("finished before its exit code was known")
		}
		code, err := process.Wait(t.Context())
		require.NoError(t, err)
		assert.Equal(t, 3, code)
	})

	t.Run("Stderr goes to Output", func(t *testing.T) {
		lines := make(chan string, 1)
		process, err := sandbox.Start(timeout(t, time.Minute), doupsandbox.Spec{
			Image: image, Command: []string{"sh", "-c", "echo started >&2; sleep 600"},
			Output: func(_ doupsandbox.Stream, line string) { lines <- line },
		})
		require.NoError(t, err)
		t.Cleanup(func() { _ = process.Stop(context.Background()) })
		select {
		case line := <-lines:
			assert.Equal(t, "started", line)
		case <-time.After(time.Minute):
			t.Fatal("no output")
		}
	})

	t.Run("Exits on end of input", func(t *testing.T) {
		process := start(t, "cat")
		started := time.Now()
		require.NoError(t, process.Stop(timeout(t, time.Minute)))
		assert.Less(t, time.Since(started), 5*time.Second)
		code, err := process.Wait(t.Context())
		require.NoError(t, err)
		assert.Equal(t, 0, code)
	})

	t.Run("Ignores end of input", func(t *testing.T) {
		process := start(t, "sleep", "600")
		started := time.Now()
		require.NoError(t, process.Stop(timeout(t, time.Minute)))
		assert.GreaterOrEqual(t, time.Since(started), 5*time.Second)
		code, err := process.Wait(t.Context())
		require.NoError(t, err)
		assert.Equal(t, 137, code)
	})
}

// Scenarios: "Cancelled run" & "Deadline".
func TestCancellation(t *testing.T) {
	rt := open(t, noReaper)
	sandbox := newSandbox(t, rt, nil)
	_, err := run(t, sandbox, doupsandbox.Spec{Command: []string{"true"}}) // pulls the image
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(2*time.Second, cancel)
	_, err = sandbox.Run(ctx, doupsandbox.Spec{Image: image, Command: []string{"sleep", "600"}})
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, jobsOf(t, rt.Session()))

	ctx, cancel = context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	_, err = sandbox.Run(ctx, doupsandbox.Spec{Image: image, Command: []string{"sleep", "600"}})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, jobsOf(t, rt.Session()))
}

// Scenario: "Concurrent runs".
func TestConcurrentRuns(t *testing.T) {
	rt := open(t, noReaper)
	sandbox := newSandbox(t, rt, nil)
	var wg sync.WaitGroup
	results := make([]string, 4)
	for i := range results {
		wg.Go(func() {
			result, err := run(
				t,
				sandbox,
				doupsandbox.Spec{Command: []string{"sh", "-c", "sleep 1; echo " + string(rune('a'+i))}},
			)
			if assert.NoError(t, err) {
				results[i] = string(result.Stdout)
			}
		})
	}
	wg.Wait()
	assert.Equal(t, []string{"a\n", "b\n", "c\n", "d\n"}, results)
}
