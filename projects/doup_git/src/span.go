package src

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// tracerName is this module's instrumentation scope.
const tracerName = "github.com/brad-jones/doup-openspec/projects/doup_git"

// Span attributes. URLs are always redacted with RedactURL first.
const (
	attrURL    = attribute.Key("git.url")
	attrDir    = attribute.Key("git.dir")
	attrBranch = attribute.Key("git.branch")
	attrDepth  = attribute.Key("git.depth")
)

// startSpan starts the `git.<operation>` span around one public operation, with the global tracer provider, which is
// a no-op until a provider is installed. Defer the returned func with a pointer to the operation's error, so a
// failure is recorded & sets the span's status to error:
//
//	ctx, end := startSpan(ctx, "clone", attrURL.String(RedactURL(url)))
//	defer end(&err)
func startSpan(ctx context.Context, operation string, attrs ...attribute.KeyValue) (context.Context, func(*error)) {
	// The tracer is looked up every time, so a provider installed later (eg: by the CLI, or a test) is always used.
	ctx, span := otel.Tracer(tracerName).Start(ctx, "git."+operation, trace.WithAttributes(attrs...))
	return ctx, func(errp *error) {
		if err := *errp; err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}
}
