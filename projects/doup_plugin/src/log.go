package src

import (
	"context"
	"encoding"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/ecosystem"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/notes"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/platform"
)

// EcosystemLogHandler is a slog.Handler that sends each record to the host as a `host.log` notification, through an
// ecosystem plugin's imports. Log with the ctx of the call being handled, eg: `logger.InfoContext(ctx, ...)`, & the
// record carries that call's trace context. Only opts' Level & ReplaceAttr are used. opts may be nil.
func EcosystemLogHandler(host ecosystem.Imports, opts *slog.HandlerOptions) slog.Handler {
	return newLogHandler(opts, func(ctx context.Context, level, message string, attrs map[string]any) error {
		return host.HostLog(ctx, ecosystem.HostLogParams{
			Level: ecosystem.HostLogLevel(level), Message: message, Attributes: attrs,
		})
	})
}

// PlatformLogHandler is EcosystemLogHandler for a platform plugin.
func PlatformLogHandler(host platform.Imports, opts *slog.HandlerOptions) slog.Handler {
	return newLogHandler(opts, func(ctx context.Context, level, message string, attrs map[string]any) error {
		return host.HostLog(ctx, platform.HostLogParams{
			Level: platform.HostLogLevel(level), Message: message, Attributes: attrs,
		})
	})
}

// NotesLogHandler is EcosystemLogHandler for a notes plugin.
func NotesLogHandler(host notes.Imports, opts *slog.HandlerOptions) slog.Handler {
	return newLogHandler(opts, func(ctx context.Context, level, message string, attrs map[string]any) error {
		return host.HostLog(ctx, notes.HostLogParams{
			Level: notes.HostLogLevel(level), Message: message, Attributes: attrs,
		})
	})
}

type sendFunc func(ctx context.Context, level, message string, attrs map[string]any) error

// logHandler turns records into `host.log` params. Attributes added with WithAttrs & groups opened with WithGroup are
// kept as a list of steps, replayed into each record's attributes.
type logHandler struct {
	opts  slog.HandlerOptions
	send  sendFunc
	steps []step
}

// step is either a group being opened, or attributes added within the groups opened so far.
type step struct {
	group string
	attrs []slog.Attr
}

func newLogHandler(opts *slog.HandlerOptions, send sendFunc) *logHandler {
	h := &logHandler{send: send}
	if opts != nil {
		h.opts = *opts
	}
	return h
}

func (h *logHandler) Enabled(_ context.Context, level slog.Level) bool {
	min := slog.LevelInfo
	if h.opts.Level != nil {
		min = h.opts.Level.Level()
	}
	return level >= min
}

func (h *logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	return h.with(step{attrs: slices.Clone(attrs)})
}

func (h *logHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return h.with(step{group: name})
}

func (h *logHandler) with(s step) *logHandler {
	out := *h
	out.steps = append(slices.Clip(h.steps), s)
	return &out
}

func (h *logHandler) Handle(ctx context.Context, r slog.Record) error {
	root := map[string]any{}
	current, groups := root, []string(nil)
	for _, s := range h.steps {
		if s.group != "" {
			current = h.openGroup(current, s.group)
			groups = append(groups, s.group)
			continue
		}
		for _, a := range s.attrs {
			h.add(current, groups, a)
		}
	}
	r.Attrs(func(a slog.Attr) bool {
		h.add(current, groups, a)
		return true
	})
	pruneEmpty(root)
	if len(root) == 0 {
		root = nil
	}
	return h.send(ctx, levelName(r.Level), r.Message, root)
}

// openGroup returns the map of the group name within m, made when it isn't there yet.
func (h *logHandler) openGroup(m map[string]any, name string) map[string]any {
	if g, ok := m[name].(map[string]any); ok {
		return g
	}
	g := map[string]any{}
	m[name] = g
	return g
}

// add adds a to m, as slog's built in handlers would: resolved, replaced, & left out when empty.
func (h *logHandler) add(m map[string]any, groups []string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if h.opts.ReplaceAttr != nil && a.Value.Kind() != slog.KindGroup {
		a = h.opts.ReplaceAttr(groups, a)
		a.Value = a.Value.Resolve()
	}
	if a.Equal(slog.Attr{}) {
		return
	}
	if a.Value.Kind() == slog.KindGroup {
		attrs := a.Value.Group()
		if len(attrs) == 0 {
			return
		}
		target, inner := m, groups
		if a.Key != "" {
			target, inner = h.openGroup(m, a.Key), append(slices.Clip(groups), a.Key)
		}
		for _, ga := range attrs {
			h.add(target, inner, ga)
		}
		return
	}
	m[a.Key] = jsonValue(a.Value)
}

// jsonValue converts v into a value that encodes to JSON as a person reading the log would expect.
func jsonValue(v slog.Value) any {
	switch v.Kind() {
	case slog.KindString:
		return v.String()
	case slog.KindInt64:
		return v.Int64()
	case slog.KindUint64:
		return v.Uint64()
	case slog.KindFloat64:
		return v.Float64()
	case slog.KindBool:
		return v.Bool()
	case slog.KindDuration:
		return v.Duration().String()
	case slog.KindTime:
		return v.Time().Format(time.RFC3339Nano)
	}
	switch a := v.Any().(type) {
	case error:
		return a.Error()
	case json.Marshaler:
		return a
	case encoding.TextMarshaler:
		return a
	case fmt.Stringer:
		return a.String()
	default:
		if _, err := json.Marshal(a); err != nil {
			return fmt.Sprintf("%+v", a)
		}
		return a
	}
}

// pruneEmpty removes groups left empty, as slog's built in handlers don't show them.
func pruneEmpty(m map[string]any) {
	for k, v := range m {
		if g, ok := v.(map[string]any); ok {
			pruneEmpty(g)
			if len(g) == 0 {
				delete(m, k)
			}
		}
	}
}

// levelName maps a slog level onto one of `host.log`'s four, rounding down between them.
func levelName(l slog.Level) string {
	switch {
	case l < slog.LevelInfo:
		return "debug"
	case l < slog.LevelWarn:
		return "info"
	case l < slog.LevelError:
		return "warn"
	default:
		return "error"
	}
}
