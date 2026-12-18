package tests

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// lockedBuffer is a bytes.Buffer safe to log to from many goroutines.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func TestSpansAndLogs(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	tmp := scratch(t)
	r := newRemote(t, repoOptions{platformWith: `, token: "sekrit-config"`}, "serde 1.2.3", "tokio 1.0.0")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.versions["tokio"] = &doupplugin.Versions{Next: "1.1.0"}
	w.beforeApply = func(_ context.Context, dep, _ string) error {
		if dep == "tokio" {
			return errors.New("boom")
		}
		return nil
	}
	logs := &lockedBuffer{}
	opts := options(w, bot(r), tmp, nil)
	opts.Logger = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

	update(t, opts)
	require.NoError(t, provider.ForceFlush(t.Context()))
	spans := map[string][]sdktrace.ReadOnlySpan{}
	for _, s := range exporter.GetSpans().Snapshots() {
		spans[s.Name()] = append(spans[s.Name()], s)
	}
	for _, name := range []string{
		"core.update", "core.repo", "core.clone", "core.config", "core.plugins",
		"core.discover", "core.lookup", "core.observe", "core.reconcile", "core.execute",
	} {
		assert.Len(t, spans[name], 1, name)
	}
	require.Len(t, spans["core.action"], 2)
	failed := 0
	for _, s := range spans["core.action"] {
		if s.Status().Code == codes.Error {
			failed++
			assert.Contains(t, s.Status().Description, "boom")
		}
	}
	assert.Equal(t, 1, failed, "the failed action's span records its error")
	assert.NotEmpty(t, spans["git.clone"], "doup_git's spans sit beneath")

	text := logs.String()
	// Moments shown as progress are only logged at debug, so -v shows them once; failures keep their error record.
	assert.Contains(t, text, "level=DEBUG msg=\"update available: serde 1.2.3 -> 1.4.0")
	assert.Contains(t, text, "level=DEBUG msg=\"planned create PR: cargo serde 1.2.3 -> 1.4.0 (next)")
	assert.Contains(t, text, "level=DEBUG msg=\"done create PR")
	assert.NotContains(t, text, "level=INFO msg=\"update available")
	assert.NotContains(t, text, "level=INFO msg=\"planned")
	assert.NotContains(t, text, "level=INFO msg=\"done")
	assert.Contains(t, text, "level=ERROR msg=\"failed create PR: cargo tokio")
	assert.NotContains(t, text, "sekrit-config", "a plugin's config is never logged")
}
