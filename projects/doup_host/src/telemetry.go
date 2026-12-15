package src

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "doup_host"

// Span attributes.
const (
	attrPlugin    = attribute.Key("doup.plugin")
	attrImage     = attribute.Key("doup.plugin.image")
	attrRole      = attribute.Key("doup.plugin.role")
	attrRPCMethod = attribute.Key("rpc.method")
	attrToolImage = attribute.Key("doup.tool.image")
	attrExitCode  = attribute.Key("doup.tool.exit_code")
)

// propagator carries W3C trace context into & out of `_meta`.
var propagator = propagation.TraceContext{}

func tracer() trace.Tracer { return otel.Tracer(tracerName) }

// endSpan records err on span, masked, & ends it.
func endSpan(span trace.Span, m *masker, err error) {
	if err != nil {
		msg := m.mask(err.Error())
		span.AddEvent("exception", trace.WithAttributes(attribute.String("exception.message", msg)))
		span.SetStatus(codes.Error, msg)
	}
	span.End()
}

// withTraceMeta returns a ctx whose calls carry the W3C trace context of ctx's span in `_meta`.
func withTraceMeta(ctx context.Context) context.Context {
	carrier := propagation.MapCarrier{}
	propagator.Inject(ctx, carrier)
	return doupjsonrpc.WithMeta(ctx, doupjsonrpc.Meta{
		Traceparent: carrier.Get("traceparent"), Tracestate: carrier.Get("tracestate"),
	})
}

// fromTraceMeta returns ctx with the remote span context the `_meta` of the call being handled carries, when it does.
func fromTraceMeta(ctx context.Context) context.Context {
	meta, ok := doupjsonrpc.MetaFrom(ctx)
	if !ok || meta.Traceparent == "" {
		return ctx
	}
	return propagator.Extract(ctx, propagation.MapCarrier{
		"traceparent": meta.Traceparent, "tracestate": meta.Tracestate,
	})
}

// pluginLog logs a plugin's `host.log` record, masked & tagged with the plugin, within the span of the call that sent
// it, when it carried one. A level the interfaces don't define is logged at info, with the level as an attribute.
func pluginLog(ctx context.Context, logger *slog.Logger, m *masker, plugin, level, message string,
	attributes map[string]any,
) {
	ctx = fromTraceMeta(ctx)
	lvl, args := slogLevel(m.mask(level))
	for _, key := range slices.Sorted(maps.Keys(attributes)) {
		args = append(args, slog.Any(m.mask(key), m.maskValue(attributes[key])))
	}
	args = append(args, slog.String("plugin", plugin))
	logger.Log(ctx, lvl, m.mask(message), args...)
}

// stderrLogger returns the Output of a plugin's container: each stderr line is masked, logged at debug tagged with the
// plugin, & kept in tail.
func stderrLogger(logger *slog.Logger, m *masker, plugin string, tail *tailBuffer) func(string) {
	return func(line string) {
		line = m.mask(line)
		tail.writeLine(line)
		logger.Debug(line, slog.String("plugin", plugin), slog.String("stream", "stderr"))
	}
}

// masker replaces every secret value the host holds for a plugin with `<redacted>`, in anything the plugin sends
// before it is logged, recorded on a span or returned in an error. A nil masker masks nothing.
type masker struct {
	replacer *strings.Replacer
}

const redacted = "<redacted>"

func newMasker(secrets []string) *masker {
	var values []string
	for _, s := range secrets {
		if s != "" && !slices.Contains(values, s) {
			values = append(values, s)
		}
	}
	if len(values) == 0 {
		return &masker{}
	}
	// Longest first, so a secret containing another is masked whole.
	slices.SortFunc(values, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	pairs := make([]string, 0, 2*len(values))
	for _, v := range values {
		pairs = append(pairs, v, redacted)
	}
	return &masker{replacer: strings.NewReplacer(pairs...)}
}

func (m *masker) mask(s string) string {
	if m == nil || m.replacer == nil {
		return s
	}
	return m.replacer.Replace(s)
}

// maskValue masks every string of a decoded JSON value, at any depth, keys included.
func (m *masker) maskValue(v any) any {
	switch v := v.(type) {
	case string:
		return m.mask(v)
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, inner := range v {
			out[m.mask(k)] = m.maskValue(inner)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, inner := range v {
			out[i] = m.maskValue(inner)
		}
		return out
	default:
		return v
	}
}

// tailBuffer keeps the last max bytes of the lines written to it.
type tailBuffer struct {
	mu   sync.Mutex
	max  int
	data []byte
}

const tailSize = 4 << 10

func newTail() *tailBuffer { return &tailBuffer{max: tailSize} }

func (t *tailBuffer) writeLine(line string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.data) > 0 {
		t.data = append(t.data, '\n')
	}
	t.data = append(t.data, line...)
	if over := len(t.data) - t.max; over > 0 {
		t.data = append(t.data[:0], t.data[over:]...)
	}
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.data)
}
