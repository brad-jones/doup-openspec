package src

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func newFakeRuntime(t *testing.T, logger *slog.Logger) (*Runtime, *fakeStrategy) {
	t.Helper()
	fake := newFakeStrategy()
	rt := newRuntime(fake, logger)
	rt.stopGrace = 50 * time.Millisecond
	t.Cleanup(func() { _ = rt.Close(context.Background()) })
	return rt, fake
}

func newFakeSandbox(t *testing.T, rt *Runtime) *Sandbox {
	t.Helper()
	sandbox, err := rt.NewSandbox(t.Context(), SandboxSpec{})
	require.NoError(t, err)
	return sandbox
}

func countCalls(calls []string, prefix string) int {
	n := 0
	for _, call := range calls {
		if strings.HasPrefix(call, prefix) {
			n++
		}
	}
	return n
}

// Scenario: "Invalid description".
func TestInvalidDescriptionsNeverReachTheStrategy(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	sandbox := newFakeSandbox(t, rt)
	var invalid *InvalidSpecError

	_, err := sandbox.Run(t.Context(), Spec{})
	require.ErrorAs(t, err, &invalid)
	_, err = sandbox.Start(t.Context(), Spec{Image: "busybox", Capabilities: []string{"NET_RAW"}})
	require.ErrorAs(t, err, &invalid)
	_, err = rt.StartGateway(
		t.Context(),
		GatewaySpec{Alias: "doup-proxy", Spec: Spec{Image: "busybox", Env: []string{"X"}}},
	)
	require.ErrorAs(t, err, &invalid)
	_, err = rt.StartGateway(t.Context(), GatewaySpec{Alias: "not a label", Spec: Spec{Image: "busybox"}})
	require.ErrorAs(t, err, &invalid)

	assert.Equal(t, []string{"newNetwork net-1"}, fake.recorded())
}

// Scenarios: "Success", "Streaming output" & "Results hold no strategy types" (a result is exactly its exit code &
// output). Also "Same description, any strategy": tests/containers_test.go runs this description, unchanged, on Docker.
func TestRunSuccess(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["job"] = fakeScript{stdout: "out\n", stderr: "err\n"}
	sandbox := newFakeSandbox(t, rt)

	var lines []string
	result, err := sandbox.Run(t.Context(), Spec{Image: "job", Output: func(s Stream, line string) {
		lines = append(lines, s.String()+":"+line)
	}})
	require.NoError(t, err)
	assert.Equal(t, &Result{ExitCode: 0, Stdout: []byte("out\n"), Stderr: []byte("err\n")}, result)
	assert.Equal(t, []string{"stdout:out", "stderr:err"}, lines)
	assert.Equal(t, 1, countCalls(fake.recorded(), "remove job job"))
}

// Scenario: "Non-zero exit".
func TestRunNonZeroExit(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["job"] = fakeScript{stderr: "oops\n", code: 3}
	sandbox := newFakeSandbox(t, rt)

	result, err := sandbox.Run(t.Context(), Spec{Image: "job", Command: []string{"sh", "-c", "exit 3"}})
	var exitErr *ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 3, exitErr.ExitCode)
	assert.Equal(t, "oops\n", string(exitErr.Stderr))
	assert.Same(t, result, exitErr.Result)
	assert.Equal(t, "`sh -c exit 3` in job exited with code 3", exitErr.Error())
}

// Scenarios: "Cancelled run" & "Deadline".
func TestRunCancelled(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["sleep"] = fakeScript{block: true}
	sandbox := newFakeSandbox(t, rt)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := sandbox.Run(ctx, Spec{Image: "sleep"})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, 1, countCalls(fake.recorded(), "remove job sleep"))
}

// Scenarios: "Removal fails" & "Env values stay out of telemetry".
func TestRunRemovalFailsAndTelemetryHoldsNoEnv(t *testing.T) {
	var logs bytes.Buffer
	rt, fake := newFakeRuntime(t, slog.New(slog.NewTextHandler(&logs, nil)))
	fake.removeErr = errors.New("daemon says no")
	spans := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	sandbox := newFakeSandbox(t, rt)

	result, err := sandbox.Run(t.Context(), Spec{
		Image: "job", Env: []string{"TOKEN=abc123"},
		Files: []File{{Path: "/secret", Content: []byte("abc123")}},
	})
	require.NoError(t, err)
	assert.Equal(t, 0, result.ExitCode)
	assert.Contains(t, logs.String(), "failed to remove a container")
	assert.Contains(t, logs.String(), "image=job")

	assert.NotContains(t, logs.String(), "abc123")
	ended := spans.Ended()
	require.NotEmpty(t, ended)
	var names []string
	for _, span := range ended {
		names = append(names, span.Name())
		for _, attr := range span.Attributes() {
			assert.NotContains(t, attr.Value.String(), "abc123")
		}
		for _, event := range span.Events() {
			for _, attr := range event.Attributes {
				assert.NotContains(t, attr.Value.String(), "abc123")
			}
		}
	}
	assert.Contains(t, names, "sandbox.run")
	assert.Contains(t, names, "sandbox.pull")
}

// Scenario: "Speaking over stdio".
func TestStartSpeaksOverStdio(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["cat"] = fakeScript{echo: true}
	sandbox := newFakeSandbox(t, rt)

	process, err := sandbox.Start(t.Context(), Spec{Image: "cat"})
	require.NoError(t, err)
	_, err = process.Stdin().Write([]byte("hello\n"))
	require.NoError(t, err)
	line, err := bufio.NewReader(process.Stdout()).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "hello\n", line)
	require.NoError(t, process.Stop(t.Context()))
}

// Scenario: "Exit is observable".
func TestStartExitIsObservable(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["exit2"] = fakeScript{code: 2, stderr: "bye"}
	sandbox := newFakeSandbox(t, rt)

	var lines []string
	var mu sync.Mutex
	process, err := sandbox.Start(t.Context(), Spec{Image: "exit2", Output: func(_ Stream, line string) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, line)
	}})
	require.NoError(t, err)
	code, err := process.Wait(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 2, code)
	_, _ = io.Copy(io.Discard, process.Stdout())
	assert.Eventually(t, func() bool { return countCalls(fake.recorded(), "remove process exit2") == 1 },
		time.Second, 5*time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{"bye"}, lines)
}

// Scenario: "Last line delivered".
func TestFinishedOnceTheLastLineIsDelivered(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["fatal"] = fakeScript{code: 1, stderr: "fatal"}
	sandbox := newFakeSandbox(t, rt)

	var lines []string
	var mu sync.Mutex
	process, err := sandbox.Start(t.Context(), Spec{Image: "fatal", Output: func(_ Stream, line string) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, line)
	}})
	require.NoError(t, err)
	go func() { _, _ = io.Copy(io.Discard, process.Stdout()) }()
	select {
	case <-process.Finished():
	case <-time.After(10 * time.Second):
		t.Fatal("the process never finished")
	}
	mu.Lock()
	assert.Equal(t, []string{"fatal"}, lines)
	mu.Unlock()
	select {
	case <-process.Done():
	default:
		t.Fatal("finished before it was done")
	}
	code, err := process.Wait(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, code)
}

// Scenario: "Exits on end of input".
func TestStopExitsOnEndOfInput(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["eof"] = fakeScript{waitStdin: true}
	rt.stopGrace = time.Minute
	sandbox := newFakeSandbox(t, rt)

	process, err := sandbox.Start(t.Context(), Spec{Image: "eof"})
	require.NoError(t, err)
	started := time.Now()
	require.NoError(t, process.Stop(t.Context()))
	assert.Less(t, time.Since(started), 10*time.Second)
	code, err := process.Wait(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 0, code)
	assert.Equal(t, 1, countCalls(fake.recorded(), "remove process eof"))
}

// Scenario: "Ignores end of input".
func TestStopKillsOnceTheGraceEnds(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["stubborn"] = fakeScript{block: true}
	sandbox := newFakeSandbox(t, rt)

	process, err := sandbox.Start(t.Context(), Spec{Image: "stubborn"})
	require.NoError(t, err)
	started := time.Now()
	require.NoError(t, process.Stop(t.Context()))
	assert.GreaterOrEqual(t, time.Since(started), rt.stopGrace)
	code, err := process.Wait(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 137, code)
	assert.Equal(t, 1, countCalls(fake.recorded(), "remove process stubborn"))
}

// Scenario: "Second gateway".
func TestSecondGateway(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["proxy"] = fakeScript{block: true}

	gateway, err := rt.StartGateway(t.Context(), GatewaySpec{Alias: "doup-proxy", Spec: Spec{Image: "proxy"}})
	require.NoError(t, err)
	assert.Equal(t, "doup-proxy", gateway.Alias())
	_, err = rt.StartGateway(t.Context(), GatewaySpec{Alias: "doup-proxy", Spec: Spec{Image: "proxy"}})
	require.ErrorIs(t, err, ErrGatewayStarted)
	select {
	case <-gateway.Done():
		t.Fatal("the first gateway stopped")
	default:
	}
	assert.Equal(t, 1, countCalls(fake.recorded(), "start gateway"))
}

// Scenarios: "Gateway network" & "Offline sandbox".
func TestGatewayNetwork(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["proxy"] = fakeScript{block: true}
	gateway, err := rt.StartGateway(t.Context(), GatewaySpec{Alias: "doup-proxy", Spec: Spec{Image: "proxy"}})
	require.NoError(t, err)

	online, err := rt.NewSandbox(t.Context(), SandboxSpec{Gateway: gateway})
	require.NoError(t, err)
	prefix, ok := online.GatewayNetwork()
	assert.True(t, ok)
	assert.Equal(t, netip.MustParsePrefix("172.18.0.2/16"), prefix)

	offline := newFakeSandbox(t, rt)
	_, ok = offline.GatewayNetwork()
	assert.False(t, ok)
	assert.Equal(t, 1, countCalls(fake.recorded(), "join "))
}

// Closing a sandbox whose gateway has exited succeeds, though the gateway can't be detached any more.
func TestCloseSandboxOfAnExitedGateway(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["proxy"] = fakeScript{waitStdin: true}
	gateway, err := rt.StartGateway(t.Context(), GatewaySpec{Alias: "doup-proxy", Spec: Spec{Image: "proxy"}})
	require.NoError(t, err)
	sandbox, err := rt.NewSandbox(t.Context(), SandboxSpec{Gateway: gateway})
	require.NoError(t, err)
	fake.leaveErr = errors.New("container is marked for removal")

	running, err := rt.NewSandbox(t.Context(), SandboxSpec{Gateway: gateway})
	require.NoError(t, err)
	require.Error(t, running.Close(t.Context()), "a running gateway that can't be detached is an error")

	require.NoError(t, gateway.Stdin().Close())
	<-gateway.Done()
	require.NoError(t, sandbox.Close(t.Context()))
	assert.Equal(t, 1, countCalls(fake.recorded(), "removeNetwork "+sandbox.network.name()))
}

// Scenarios: "Direct sandbox" (no gateway network) & "Direct with the gateway".
func TestDirectSandbox(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["proxy"] = fakeScript{block: true}
	gateway, err := rt.StartGateway(t.Context(), GatewaySpec{Alias: "doup-proxy", Spec: Spec{Image: "proxy"}})
	require.NoError(t, err)

	_, err = rt.NewSandbox(t.Context(), SandboxSpec{Gateway: gateway, Direct: true})
	var invalid *InvalidSpecError
	require.ErrorAs(t, err, &invalid)
	assert.Contains(t, invalid.Error(), "direct")
	assert.Equal(t, 0, countCalls(fake.recorded(), "newNetwork"))

	direct, err := rt.NewSandbox(t.Context(), SandboxSpec{Direct: true})
	require.NoError(t, err)
	_, ok := direct.GatewayNetwork()
	assert.False(t, ok)
	assert.Equal(t, 1, countCalls(fake.recorded(), "newNetwork net-1 direct"))
	assert.Equal(t, 0, countCalls(fake.recorded(), "join "))
}

// Scenario: "Close with a running process".
func TestCloseWithARunningProcess(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["proxy"] = fakeScript{block: true}
	fake.scripts["plugin"] = fakeScript{block: true}
	gateway, err := rt.StartGateway(t.Context(), GatewaySpec{Alias: "doup-proxy", Spec: Spec{Image: "proxy"}})
	require.NoError(t, err)
	sandbox, err := rt.NewSandbox(t.Context(), SandboxSpec{Gateway: gateway})
	require.NoError(t, err)
	process, err := sandbox.Start(t.Context(), Spec{Image: "plugin"})
	require.NoError(t, err)

	require.NoError(t, sandbox.Close(t.Context()))
	_, err = process.Wait(t.Context())
	require.ErrorIs(t, err, ErrClosed)
	select {
	case <-gateway.Done():
		t.Fatal("the gateway stopped")
	default:
	}
	calls := fake.recorded()
	assert.Equal(t, []string{"remove process plugin", "leave net-1", "removeNetwork net-1"}, calls[len(calls)-3:])

	_, err = sandbox.Start(t.Context(), Spec{Image: "plugin"})
	require.ErrorIs(t, err, ErrClosed)
	require.NoError(t, sandbox.Close(t.Context()))
}

// Scenario: "Sandbox left open", plus closing twice.
func TestCloseRemovesWhatWasLeftOpen(t *testing.T) {
	fake := newFakeStrategy()
	fake.scripts["proxy"] = fakeScript{waitStdin: true}
	fake.scripts["plugin"] = fakeScript{block: true}
	rt := newRuntime(fake, nil)
	gateway, err := rt.StartGateway(t.Context(), GatewaySpec{Alias: "doup-proxy", Spec: Spec{Image: "proxy"}})
	require.NoError(t, err)
	sandbox, err := rt.NewSandbox(t.Context(), SandboxSpec{Gateway: gateway})
	require.NoError(t, err)
	_, err = sandbox.Start(t.Context(), Spec{Image: "plugin"})
	require.NoError(t, err)

	require.NoError(t, rt.Close(t.Context()))
	require.NoError(t, rt.Close(t.Context()))
	calls := fake.recorded()
	assert.Equal(t,
		[]string{"remove process plugin", "leave net-1", "removeNetwork net-1", "remove gateway proxy", "close"},
		calls[len(calls)-5:])
}

// Scenario: "Use after close".
func TestUseAfterClose(t *testing.T) {
	rt, _ := newFakeRuntime(t, nil)
	sandbox := newFakeSandbox(t, rt)
	require.NoError(t, rt.Close(t.Context()))

	_, err := sandbox.Start(t.Context(), Spec{Image: "busybox"})
	require.ErrorIs(t, err, ErrClosed)
	_, err = sandbox.Run(t.Context(), Spec{Image: "busybox"})
	require.ErrorIs(t, err, ErrClosed)
	_, err = rt.NewSandbox(t.Context(), SandboxSpec{})
	require.ErrorIs(t, err, ErrClosed)
	_, err = rt.StartGateway(t.Context(), GatewaySpec{Alias: "doup-proxy", Spec: Spec{Image: "busybox"}})
	require.ErrorIs(t, err, ErrClosed)
	_, err = rt.Prune(t.Context())
	require.ErrorIs(t, err, ErrClosed)
}

// Scenario: "Concurrent runs".
func TestConcurrentRuns(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.scripts["a"] = fakeScript{stdout: "a"}
	fake.scripts["b"] = fakeScript{stdout: "b"}
	sandbox := newFakeSandbox(t, rt)

	var wg sync.WaitGroup
	results := make([]*Result, 2)
	for i, image := range []string{"a", "b"} {
		wg.Go(func() {
			result, err := sandbox.Run(t.Context(), Spec{Image: image})
			assert.NoError(t, err)
			results[i] = result
		})
	}
	wg.Wait()
	assert.Equal(t, "a", string(results[0].Stdout))
	assert.Equal(t, "b", string(results[1].Stdout))
}
