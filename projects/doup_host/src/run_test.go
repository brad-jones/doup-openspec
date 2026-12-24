package src

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: Empty command, & every other problem.
func TestValidateRunRequest(t *testing.T) {
	assert.Equal(t, []string{"the command is empty"}, validateRunRequest(doupplugin.RunRequest{Image: "busybox"}))

	relative := "workspace"
	assert.Equal(t, []string{
		"the image is empty", "the command is empty", `the working dir "workspace" isn't absolute`,
		"an env var's name is empty", "the env var name \"A=B\" holds `=`",
	}, validateRunRequest(doupplugin.RunRequest{
		Image: " ", WorkingDir: &relative, Env: map[string]string{"": "x", "A=B": "y", "OK": "z"},
	}))

	absolute := "/workspace/sub"
	assert.Empty(t, validateRunRequest(doupplugin.RunRequest{
		Image: "busybox", Command: []string{"true"}, WorkingDir: &absolute, Env: map[string]string{"A": "1"},
	}))
}

func TestToolEnvOrder(t *testing.T) {
	assert.Equal(t, []string{
		"A=1", "HTTPS_PROXY=http://elsewhere:8080", "Z=2", "HTTPS_PROXY=http://doup-proxy:3128",
	}, toolEnv(map[string]string{"Z": "2", "A": "1", "HTTPS_PROXY": "http://elsewhere:8080"},
		[]string{"HTTPS_PROXY=http://doup-proxy:3128"}))
}

// The slot admits tools only during an update, & its end awaits every tool it admitted.
func TestUpdateSlot(t *testing.T) {
	var s updateSlot
	_, _, ok := s.admit()
	assert.False(t, ok, "no update")

	s.begin()
	var running, finished atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		ctx, done, ok := s.admit()
		require.True(t, ok)
		running.Add(1)
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer done()
			<-ctx.Done() // A tool, killed when the update ends.
			time.Sleep(10 * time.Millisecond)
			finished.Add(1)
		}()
	}
	s.end()
	assert.Equal(t, running.Load(), finished.Load(), "every admitted tool is gone once the update has ended")
	_, _, ok = s.admit()
	assert.False(t, ok, "after the update")
	wg.Wait()
}

func TestUpdateSlotConcurrentAdmitAndEnd(t *testing.T) {
	for range 50 {
		var s updateSlot
		s.begin()
		var admitted, gone atomic.Int32
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				ctx, done, ok := s.admit()
				if !ok {
					return
				}
				admitted.Add(1)
				<-ctx.Done()
				gone.Add(1)
				done()
			})
		}
		s.end()
		assert.Equal(t, admitted.Load(), gone.Load())
		wg.Wait()
	}
}

// Scenario: During discovery, & a late `host.run` refused: through a fake plugin calling the host.
func TestHostRunNotPermitted(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{Dir: t.TempDir()})
	run := func() error {
		return fake.imports.Call(t.Context(), "host.run", map[string]any{"request": map[string]any{
			"image": "busybox", "command": []string{"true"},
		}}, nil)
	}
	require.ErrorIs(t, run(), doupplugin.ErrRunNotPermitted, "no update in flight")

	fake.on("applyUpdates", answer(nil))
	require.NoError(t, (&EcosystemContainer{c}).ApplyUpdates(t.Context(), dep, "2.0.0"))
	require.ErrorIs(t, run(), doupplugin.ErrRunNotPermitted, "after the update")

	_, fake = testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	require.ErrorIs(t, fake.imports.Call(t.Context(), "host.run", map[string]any{"request": map[string]any{
		"image": "busybox", "command": []string{"true"},
	}}, nil), doupplugin.ErrRunNotPermitted, "a read-only container")
}

func TestHostRunInvalidRequest(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{Dir: t.TempDir()})
	errs := make(chan error, 1)
	fake.on("applyUpdates", func(ctx context.Context, _ json.RawMessage) (any, error) {
		errs <- fake.imports.Call(ctx, "host.run", map[string]any{"request": map[string]any{
			"image": "busybox", "command": []string{},
		}}, nil)
		return nil, nil
	})
	require.NoError(t, (&EcosystemContainer{c}).ApplyUpdates(t.Context(), dep, "2.0.0"))
	err := <-errs
	require.ErrorIs(t, err, doupplugin.ErrRunInvalidRequest)
	var rpcErr *doupjsonrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	assert.JSONEq(t, `{"problems":["the command is empty"]}`, string(rpcErr.Data))
}

// observed records what a ContainerObserver is told, in order.
type observed struct {
	mu     sync.Mutex
	events []string
}

func (o *observed) add(e string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = append(o.events, e)
}

func (o *observed) all() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string{}, o.events...)
}

func (o *observed) ToolStarted(image, command, dir string) ToolObserver {
	o.add("started " + image + " | " + command + " | " + dir)
	return observedTool{o}
}

func (o *observed) PluginLogged(level, message string) { o.add("logged " + level + " " + message) }

type observedTool struct{ o *observed }

func (t observedTool) Output(stream doupsandbox.Stream, line string) {
	t.o.add(stream.String() + " " + line)
}

func (t observedTool) Finished(exitCode *int, reason string) {
	if exitCode != nil {
		t.o.add(fmt.Sprintf("finished %d", *exitCode))
		return
	}
	t.o.add("finished: " + reason)
}

// observedContainer is a writable container with an observer & LogAttrs, whose tools are run by run, & whose host logs
// to the returned capture.
func observedContainer(t *testing.T, run func(context.Context, doupsandbox.Spec) (*doupsandbox.Result, error),
) (*container, *fakePlugin, *observed, *capture) {
	t.Helper()
	o := &observed{}
	c, fake := testContainer(t, roleEcosystem, &Workspace{
		Dir: t.TempDir(), Observer: o, LogAttrs: []slog.Attr{slog.String("repo", "r"), slog.String("action", "a")},
	})
	logger, logs := newCapture()
	c.p.h.logger = logger
	c.p.net.runSandbox = run
	return c, fake, o, logs
}

// runThroughPlugin has the fake plugin run request with `host.run` while it applies an update, & returns what it got.
func runThroughPlugin(t *testing.T, c *container, fake *fakePlugin, request map[string]any,
) (doupplugin.RunOutput, error) {
	t.Helper()
	var out doupplugin.RunOutput
	var runErr error
	fake.on("applyUpdates", func(ctx context.Context, _ json.RawMessage) (any, error) {
		runErr = fake.imports.Call(ctx, "host.run", map[string]any{"request": request}, &out)
		return nil, nil
	})
	require.NoError(t, (&EcosystemContainer{c}).ApplyUpdates(t.Context(), dep, "2.0.0"))
	return out, runErr
}

// Scenario: Lines as they are written & Secret in output, & Tool line, with the fake sandbox.
func TestToolOutputReported(t *testing.T) {
	recorder := spans(t)
	c, fake, o, logs := observedContainer(t, func(_ context.Context, spec doupsandbox.Spec) (*doupsandbox.Result, error) {
		spec.Output(doupsandbox.Stdout, "token s3cret")
		spec.Output(doupsandbox.Stderr, "\x1b[2m   \x1b[0m")
		spec.Output(doupsandbox.Stderr, "\rfetching  12%\r\x1b[32mfetching 100%\x1b[0m\r")
		return &doupsandbox.Result{Stdout: []byte("token s3cret\n"), Stderr: []byte("raw\n")}, nil
	})
	out, err := runThroughPlugin(t, c, fake, map[string]any{
		"image": "golang:1.27", "command": []string{"go", "mod", "tidy", "-e", "s3cret arg"},
	})
	require.NoError(t, err)
	assert.Equal(t, doupplugin.RunOutput{Stdout: "token s3cret\n", Stderr: "raw\n"}, out,
		"the plugin gets its output unchanged & unmasked")

	assert.Equal(t, []string{
		`started golang:1.27 | go mod tidy -e "<redacted> arg" | /workspace`,
		"stdout token <redacted>",
		"stderr fetching 100%",
		"finished 0",
	}, o.all())

	var lines []map[string]any
	var messages []string
	for _, r := range logs.all() {
		messages = append(messages, r.message)
		if r.message == "tool output" {
			assert.Equal(t, slog.LevelDebug, r.level)
			lines = append(lines, r.attrs)
		}
	}
	assert.Equal(t, []string{"tool started", "tool output", "tool output", "tool finished"}, messages)
	require.Len(t, lines, 2)
	assert.Equal(t, map[string]any{
		"plugin": "fake", "image": "golang:1.27", "command": `go mod tidy -e "<redacted> arg"`, "dir": "/workspace",
		"repo": "r", "action": "a", "stream": "stdout", "line": "token <redacted>",
	}, lines[0])

	for _, span := range recorder.Ended() {
		for _, a := range span.Attributes() {
			assert.NotContains(t, a.Value.String(), "token", "no span holds a line: %s", span.Name())
		}
		for _, e := range span.Events() {
			for _, a := range e.Attributes {
				assert.NotContains(t, a.Value.String(), "token", "no span holds a line: %s", span.Name())
			}
		}
	}
}

// Scenario: Tool exits non-zero, Tool image can't be pulled & Tool killed, as the observer sees them.
func TestToolFinishedReported(t *testing.T) {
	t.Run("exit", func(t *testing.T) {
		c, fake, o, _ := observedContainer(t, func(_ context.Context, spec doupsandbox.Spec) (*doupsandbox.Result, error) {
			spec.Output(doupsandbox.Stderr, "boom")
			return nil, &doupsandbox.ExitError{Image: spec.Image, Result: &doupsandbox.Result{ExitCode: 1}}
		})
		_, err := runThroughPlugin(t, c, fake, map[string]any{"image": "busybox", "command": []string{"false"}})
		require.ErrorIs(t, err, doupplugin.ErrRunExited)
		assert.Equal(t, []string{"started busybox | false | /workspace", "stderr boom", "finished 1"}, o.all())
	})

	t.Run("pull", func(t *testing.T) {
		c, fake, o, _ := observedContainer(t, func(_ context.Context, spec doupsandbox.Spec) (*doupsandbox.Result, error) {
			return nil, &doupsandbox.ImagePullError{Image: spec.Image, Err: errors.New("not found")}
		})
		_, err := runThroughPlugin(t, c, fake, map[string]any{"image": "nope", "command": []string{"true"}})
		require.ErrorIs(t, err, doupplugin.ErrRunFailed)
		assert.Equal(
			t,
			[]string{"started nope | true | /workspace", "finished: the image nope couldn't be pulled"},
			o.all(),
		)
	})

	t.Run("killed", func(t *testing.T) {
		running := make(chan struct{})
		c, fake, o, _ := observedContainer(t, func(ctx context.Context, _ doupsandbox.Spec) (*doupsandbox.Result, error) {
			close(running)
			<-ctx.Done()
			return nil, ctx.Err()
		})
		fake.on("applyUpdates", func(ctx context.Context, _ json.RawMessage) (any, error) {
			go func() {
				_ = fake.imports.Call(context.WithoutCancel(ctx), "host.run", map[string]any{"request": map[string]any{
					"image": "busybox", "command": []string{"sleep", "60"},
				}}, nil)
			}()
			<-running
			return nil, nil
		})
		require.NoError(t, (&EcosystemContainer{c}).ApplyUpdates(t.Context(), dep, "2.0.0"))
		assert.Equal(t, []string{
			"started busybox | sleep 60 | /workspace", "finished: the tool busybox was killed as its update ended",
		}, o.all(), "the tool's end is told before ApplyUpdates returns")
	})
}

// Scenario: Working dir & Secret in working dir, & Tool end names its dir & Default dir.
func TestToolWorkingDirReported(t *testing.T) {
	for _, tc := range []struct {
		name, given, ran, reported string
	}{
		{name: "given", given: "/workspace/lib", ran: "/workspace/lib", reported: "/workspace/lib"},
		{name: "default", ran: "/workspace", reported: "/workspace"},
		{name: "secret", given: "/workspace/s3cret", ran: "/workspace/s3cret", reported: "/workspace/<redacted>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ran string
			c, fake, o, logs := observedContainer(t,
				func(_ context.Context, spec doupsandbox.Spec) (*doupsandbox.Result, error) {
					ran = spec.WorkingDir
					spec.Output(doupsandbox.Stdout, "ok")
					return &doupsandbox.Result{}, nil
				})
			request := map[string]any{"image": "golang:1.27", "command": []string{"go", "mod", "tidy"}}
			if tc.given != "" {
				request["workingDir"] = tc.given
			}
			_, err := runThroughPlugin(t, c, fake, request)
			require.NoError(t, err)

			assert.Equal(t, tc.ran, ran, "the tool runs in the dir as given")
			assert.Equal(t, "started golang:1.27 | go mod tidy | "+tc.reported, o.all()[0])
			records := logs.all()
			require.Len(t, records, 3)
			for _, r := range records {
				assert.Equal(t, slog.LevelDebug, r.level, r.message)
				assert.Equal(t, tc.reported, r.attrs["dir"], r.message)
			}
			finished := records[2]
			assert.Equal(t, "tool finished", finished.message)
			assert.Contains(t, finished.attrs, "took_ms")
			delete(finished.attrs, "took_ms")
			assert.Equal(t, map[string]any{
				"plugin": "fake", "image": "golang:1.27", "command": "go mod tidy", "dir": tc.reported,
				"repo": "r", "action": "a", "exit_code": int64(0),
			}, finished.attrs)
		})
	}
}

func TestCommandText(t *testing.T) {
	assert.Equal(t, `sh -c "echo hi" "" "'x'"`, commandText(doupplugin.RunRequest{
		Entrypoint: []string{"sh"}, Command: []string{"-c", "echo hi", "", "'x'"},
	}))
	assert.Equal(t, "go mod tidy", commandText(doupplugin.RunRequest{Command: []string{"go", "mod", "tidy"}}))
}

// Scenario: Plugin message, still logged as before.
func TestPluginLoggedReported(t *testing.T) {
	c, fake, o, logs := observedContainer(t, nil)
	fake.on("applyUpdates", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return nil, fake.imports.Notify(ctx, "host.log", map[string]any{
			"level": "info", "message": "rewriting imports for s3cret",
		})
	})
	require.NoError(t, (&EcosystemContainer{c}).ApplyUpdates(t.Context(), dep, "2.0.0"))
	require.Eventually(t, func() bool { return len(o.all()) == 1 }, time.Second, 5*time.Millisecond)
	assert.Equal(t, []string{"logged info rewriting imports for <redacted>"}, o.all())
	require.Eventually(t, func() bool { return len(logs.all()) == 1 }, time.Second, 5*time.Millisecond)
	assert.Equal(t, "rewriting imports for <redacted>", logs.all()[0].message)
	assert.Equal(t, slog.LevelInfo, logs.all()[0].level)
}
