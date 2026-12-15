package src

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// tracerName is this module's instrumentation scope.
const tracerName = "github.com/brad-jones/doup-openspec/projects/doup_registry"

// Span & log attributes.
const (
	attrRepository = attribute.Key("registry.repository")
	attrTag        = attribute.Key("registry.tag")
	attrDigest     = attribute.Key("registry.digest")
	attrTagCount   = attribute.Key("registry.tag_count")
)

// call is one traced & logged public call.
type call struct {
	ctx    context.Context
	span   trace.Span
	logger *slog.Logger
	name   string
	start  time.Time
	attrs  []attribute.KeyValue
}

// startCall starts the `registry.<operation>` span around one public call, with the global tracer provider, which is a
// no-op until one is installed.
func startCall(ctx context.Context, logger *slog.Logger, operation string, attrs ...attribute.KeyValue) *call {
	// The tracer is looked up every time, so a provider installed later (eg: by the CLI, or a test) is always used.
	ctx, span := otel.Tracer(tracerName).Start(ctx, "registry."+operation, trace.WithAttributes(attrs...))
	return &call{ctx: ctx, span: span, logger: logger, name: operation, start: time.Now(), attrs: attrs}
}

// end records the call's outcome: on success its result attributes, on failure its error & an error status. It logs
// one debug record either way.
func (c *call) end(err error, results ...attribute.KeyValue) {
	defer c.span.End()
	attrs := c.attrs
	if err != nil {
		c.span.RecordError(err)
		c.span.SetStatus(codes.Error, err.Error())
	} else {
		c.span.SetAttributes(results...)
		attrs = append(attrs, results...)
	}
	if !c.logger.Enabled(c.ctx, slog.LevelDebug) {
		return
	}
	records := make([]slog.Attr, 0, len(attrs)+2)
	for _, attr := range attrs {
		records = append(records, slog.Any(string(attr.Key), attr.Value.AsInterface()))
	}
	records = append(records, slog.Duration("duration", time.Since(c.start)))
	message := "registry " + c.name
	if err != nil {
		records = append(records, slog.String("error", err.Error()))
		message += " failed"
	}
	c.logger.LogAttrs(c.ctx, slog.LevelDebug, message, records...)
}
