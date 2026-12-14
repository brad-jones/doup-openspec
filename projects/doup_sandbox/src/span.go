package src

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// tracerName is this module's instrumentation scope.
const tracerName = "github.com/brad-jones/doup-openspec/projects/doup_sandbox"

// Span attributes. Env values, file contents & output never go in a span.
const (
	attrStrategy = attribute.Key("sandbox.strategy")
	attrImage    = attribute.Key("sandbox.image")
	attrExitCode = attribute.Key("sandbox.exit_code")
)

// startSpan starts the `sandbox.<operation>` span, with the global tracer provider, which is a no-op until a
// provider is installed. Defer the returned func with a pointer to the operation's error, so a failure is recorded &
// sets the span's status to error.
func (r *Runtime) startSpan(ctx context.Context, operation string, attrs ...attribute.KeyValue) (
	context.Context, trace.Span, func(*error),
) {
	attrs = append(attrs, attrStrategy.String(r.strategy.name()))
	// The tracer is looked up every time, so a provider installed later (eg: by the CLI, or a test) is always used.
	ctx, span := otel.Tracer(tracerName).Start(ctx, "sandbox."+operation, trace.WithAttributes(attrs...))
	return ctx, span, func(errp *error) {
		if err := *errp; err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}
}
