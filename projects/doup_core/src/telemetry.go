package src

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// tracerName is this module's instrumentation scope.
const tracerName = "github.com/brad-jones/doup-openspec/projects/doup_core"

// Span & log attributes. A plugin's config never goes in either.
const (
	attrRepoIndex = attribute.Key("doup.repo.index")
	attrRepo      = attribute.Key("doup.repo.origin")
	attrRepos     = attribute.Key("doup.repos")
	attrDryRun    = attribute.Key("doup.dry_run")
	attrAction    = attribute.Key("doup.action")
	attrPlugin    = attribute.Key("doup.plugin")
	attrConfig    = attribute.Key("doup.lock.config")
)

// startSpan starts the `core.<name>` span, with the global tracer provider, which is a no-op until one is installed.
// Defer the returned func with a pointer to the operation's error, so a failure is recorded on it.
func startSpan(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, func(*error)) {
	// Looked up every time, so a provider installed later (eg: by the CLI, or a test) is used.
	ctx, span := otel.Tracer(tracerName).Start(ctx, "core."+name, trace.WithAttributes(attrs...))
	return ctx, func(errp *error) {
		if errp != nil && *errp != nil {
			span.RecordError(*errp)
			span.SetStatus(codes.Error, (*errp).Error())
		}
		span.End()
	}
}

// discardLogger is the logger when none is given.
func discardLogger(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return logger
}

// semaphore bounds how many holders there are at once.
type semaphore chan struct{}

func newSemaphore(n int) semaphore {
	return make(semaphore, max(n, 1))
}

// acquire waits for a slot, or for ctx to be done.
func (s semaphore) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case s <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s semaphore) release() { <-s }

// with runs fn holding a slot.
func (s semaphore) with(ctx context.Context, fn func() error) error {
	if err := s.acquire(ctx); err != nil {
		return err
	}
	defer s.release()
	return fn()
}
