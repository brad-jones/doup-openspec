package src

import (
	"context"
	"log/slog"
	"sync"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// record is a log record a capture got, with the span context of the ctx it was logged with.
type record struct {
	level   slog.Level
	message string
	attrs   map[string]any
	span    trace.SpanContext
}

// capture is a slog.Handler keeping every record, flattening groups into dotted keys.
type capture struct {
	mu      *sync.Mutex
	records *[]record
	attrs   []slog.Attr
}

func newCapture() (*slog.Logger, *capture) {
	c := &capture{mu: &sync.Mutex{}, records: &[]record{}}
	return slog.New(c), c
}

func (c *capture) Enabled(context.Context, slog.Level) bool { return true }

func (c *capture) Handle(ctx context.Context, r slog.Record) error {
	attrs := map[string]any{}
	var add func(prefix string, a slog.Attr)
	add = func(prefix string, a slog.Attr) {
		v := a.Value.Resolve()
		if v.Kind() == slog.KindGroup {
			for _, inner := range v.Group() {
				add(prefix+a.Key+".", inner)
			}
			return
		}
		attrs[prefix+a.Key] = v.Any()
	}
	for _, a := range c.attrs {
		add("", a)
	}
	r.Attrs(func(a slog.Attr) bool { add("", a); return true })
	c.mu.Lock()
	defer c.mu.Unlock()
	*c.records = append(*c.records, record{r.Level, r.Message, attrs, trace.SpanContextFromContext(ctx)})
	return nil
}

func (c *capture) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := *c
	out.attrs = append(append([]slog.Attr{}, c.attrs...), attrs...)
	return &out
}

func (c *capture) WithGroup(string) slog.Handler { return c }

func (c *capture) all() []record {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]record{}, *c.records...)
}

// spans installs an in-memory span exporter as the global tracer provider for the test.
func spans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		_ = provider.Shutdown(context.Background())
	})
	return recorder
}

// testHost is a host without a runtime, for what needs no daemon.
func testHost(t *testing.T, bot *doupconfig.DoupBotConfigFile, logger *slog.Logger) *Host {
	t.Helper()
	if bot == nil {
		bot = &doupconfig.DoupBotConfigFile{}
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	methods, err := loadMethods()
	require.NoError(t, err)
	return &Host{
		opts:    Options{Bot: bot, Version: "1.2.3", Logger: logger, TempDir: t.TempDir()},
		bot:     bot,
		logger:  logger,
		dir:     t.TempDir(),
		methods: methods,
		plugins: map[*plugin]struct{}{},
	}
}
