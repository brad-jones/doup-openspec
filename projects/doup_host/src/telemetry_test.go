package src

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: Trace context received.
func TestTraceContextReceived(t *testing.T) {
	recorder := spans(t)
	ctx, span := tracer().Start(context.Background(), "plugin.discoverDeps")
	meta, ok := doupjsonrpc.MetaFrom(withTraceMeta(ctx))
	span.End()

	require.True(t, ok)
	sc := recorder.Ended()[0].SpanContext()
	assert.Equal(t, "00-"+sc.TraceID().String()+"-"+sc.SpanID().String()+"-01", meta.Traceparent)
}

// handling returns the ctx a handler gets for a call carrying traceparent.
func handling(t *testing.T, traceparent string) context.Context {
	t.Helper()
	// A handler's ctx carries the received `_meta`, which WithMeta stands in for here.
	return doupjsonrpc.WithMeta(context.Background(), doupjsonrpc.Meta{Traceparent: traceparent})
}

// Scenario: Logs of concurrent calls.
func TestLogsOfConcurrentCalls(t *testing.T) {
	recorder := spans(t)
	logger, records := newCapture()
	ctxA, a := tracer().Start(context.Background(), "a")
	ctxB, b := tracer().Start(context.Background(), "b")
	metaA, _ := doupjsonrpc.MetaFrom(withTraceMeta(ctxA))
	metaB, _ := doupjsonrpc.MetaFrom(withTraceMeta(ctxB))

	done := make(chan struct{})
	go func() {
		pluginLog(handling(t, metaB.Traceparent), logger, nil, "cargo", "info", "b", nil)
		close(done)
	}()
	pluginLog(handling(t, metaA.Traceparent), logger, nil, "cargo", "info", "a", nil)
	<-done
	a.End()
	b.End()

	ended := map[string]string{}
	for _, s := range recorder.Ended() {
		ended[s.Name()] = s.SpanContext().SpanID().String()
	}
	for _, r := range records.all() {
		assert.Equal(t, ended[r.message], r.span.SpanID().String(), "record %s", r.message)
		assert.True(t, r.span.IsRemote())
	}
}

// Scenario: Log without trace context.
func TestLogWithoutTraceContext(t *testing.T) {
	logger, records := newCapture()
	pluginLog(context.Background(), logger, nil, "cargo", "warn", "slow", map[string]any{"manifest": "Cargo.toml"})
	r := records.all()[0]
	assert.Equal(t, slog.LevelWarn, r.level)
	assert.Equal(t, "slow", r.message)
	assert.Equal(t, map[string]any{"manifest": "Cargo.toml", "plugin": "cargo"}, r.attrs)
	assert.False(t, r.span.IsValid())
}

// Scenario: Unknown level.
func TestUnknownLevel(t *testing.T) {
	logger, records := newCapture()
	pluginLog(context.Background(), logger, nil, "cargo", "fatal", "boom", nil)
	r := records.all()[0]
	assert.Equal(t, slog.LevelInfo, r.level)
	assert.Equal(t, "fatal", r.attrs["level"])
	assert.Equal(t, "cargo", r.attrs["plugin"])
}

func TestLevels(t *testing.T) {
	logger, records := newCapture()
	for _, level := range []string{"debug", "info", "warn", "error"} {
		pluginLog(context.Background(), logger, nil, "p", level, level, nil)
	}
	var levels []slog.Level
	for _, r := range records.all() {
		levels = append(levels, r.level)
	}
	assert.Equal(t, []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError}, levels)
}

// Scenario: Stderr line.
func TestStderrLine(t *testing.T) {
	logger, records := newCapture()
	tail := newTail()
	stderrLogger(logger, nil, "cargo", tail)("warning: slow registry")
	r := records.all()[0]
	assert.Equal(t, slog.LevelDebug, r.level)
	assert.Equal(t, "warning: slow registry", r.message)
	assert.Equal(t, "cargo", r.attrs["plugin"])
	assert.Equal(t, "warning: slow registry", tail.String())
}

func TestMasking(t *testing.T) {
	m := newMasker([]string{"s3cret", "s3cret-longer", ""})
	logger, records := newCapture()

	t.Run("messages & nested attributes", func(t *testing.T) {
		pluginLog(context.Background(), logger, m, "p", "info", "token s3cret", map[string]any{
			"outer": map[string]any{"inner": []any{"x s3cret-longer y", 3.0}, "s3cret": true},
		})
		r := records.all()[0]
		assert.Equal(t, "token <redacted>", r.message)
		assert.Equal(t, map[string]any{"inner": []any{"x <redacted> y", 3.0}, "<redacted>": true}, r.attrs["outer"])
	})

	t.Run("stderr lines & tails", func(t *testing.T) {
		tail := newTail()
		stderrLogger(logger, m, "p", tail)("echo s3cret")
		assert.Equal(t, "echo <redacted>", records.all()[1].message)
		assert.Equal(t, "echo <redacted>", tail.String())
	})

	t.Run("error messages & causes", func(t *testing.T) {
		c := &container{p: &plugin{spec: PluginSpec{Name: "p"}, net: &pluginNetwork{masker: m}}}
		err := c.pluginError("discoverDeps", &doupjsonrpc.Error{
			Code: -32026, Message: "reading s3cret", Data: []byte(`{"causes":["s3cret-longer missing", 3]}`),
		})
		assert.Equal(t, "reading <redacted>", err.Message)
		assert.Equal(t, []string{"<redacted> missing"}, err.Causes)
	})

	t.Run("nothing to mask", func(t *testing.T) {
		assert.Equal(t, "s3cret", newMasker(nil).mask("s3cret"))
		assert.Equal(t, "s3cret", (*masker)(nil).mask("s3cret"))
	})
}

func TestTailKeepsTheLast4KiB(t *testing.T) {
	tail := newTail()
	tail.writeLine(strings.Repeat("a", 3000))
	tail.writeLine(strings.Repeat("b", 3000))
	got := tail.String()
	assert.Len(t, got, tailSize)
	assert.True(t, strings.HasSuffix(got, "\n"+strings.Repeat("b", 3000)))
}
