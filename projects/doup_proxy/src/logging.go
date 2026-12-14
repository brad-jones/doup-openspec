package src

import (
	"context"
	"io"
	"log/slog"
	"sync"

	"github.com/brad-jones/doup-openspec/projects/doup_proxy/gen/management"
)

// hostLogHandler is the proxy's slog.Handler: every record is written to stderr & sent to the host as a host.log
// notification, once the host is connected (ADR-0012). Secret values are SecretValues, which log as `<redacted>`.
type hostLogHandler struct {
	stderr slog.Handler
	host   *hostSink
	attrs  []slog.Attr
	groups []string
}

// hostSink is where records go to the host, shared by every handler derived from the proxy's.
type hostSink struct {
	mu      sync.RWMutex
	imports management.Imports
}

func (s *hostSink) set(imports management.Imports) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.imports = imports
}

func (s *hostSink) get() management.Imports {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.imports
}

func newHostLogHandler(stderr io.Writer, host *hostSink) *hostLogHandler {
	return &hostLogHandler{
		stderr: slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelInfo}),
		host:   host,
	}
}

func (h *hostLogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.stderr.Enabled(ctx, level)
}

func (h *hostLogHandler) Handle(ctx context.Context, record slog.Record) error {
	err := h.stderr.Handle(ctx, record)
	imports := h.host.get()
	if imports == nil {
		return err
	}
	attributes := map[string]any{}
	add := func(attr slog.Attr) bool {
		addAttr(attributes, h.groups, attr)
		return true
	}
	for _, attr := range h.attrs {
		add(attr)
	}
	record.Attrs(add)
	params := management.HostLogParams{Level: hostLevel(record.Level), Message: record.Message}
	if len(attributes) > 0 {
		params.Attributes = attributes
	}
	// A notification, so the host never answers: a failure only means the host has gone.
	_ = imports.HostLog(context.WithoutCancel(ctx), params)
	return err
}

func (h *hostLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := *h
	clone.stderr = h.stderr.WithAttrs(attrs)
	clone.attrs = append(append([]slog.Attr{}, h.attrs...), qualify(h.groups, attrs)...)
	return &clone
}

func (h *hostLogHandler) WithGroup(name string) slog.Handler {
	clone := *h
	clone.stderr = h.stderr.WithGroup(name)
	clone.groups = append(append([]string{}, h.groups...), name)
	return &clone
}

// qualify records attrs added under groups as groups themselves, so they are nested like record attrs.
func qualify(groups []string, attrs []slog.Attr) []slog.Attr {
	if len(groups) == 0 {
		return attrs
	}
	group := slog.Attr{Key: groups[len(groups)-1], Value: slog.GroupValue(attrs...)}
	return qualify(groups[:len(groups)-1], []slog.Attr{group})
}

// addAttr adds attr to attributes, nested under groups, resolving slog.LogValuers.
func addAttr(attributes map[string]any, groups []string, attr slog.Attr) {
	for _, group := range groups {
		nested, ok := attributes[group].(map[string]any)
		if !ok {
			nested = map[string]any{}
			attributes[group] = nested
		}
		attributes = nested
	}
	value := attr.Value.Resolve()
	if value.Kind() == slog.KindGroup {
		if attr.Key == "" {
			for _, inner := range value.Group() {
				addAttr(attributes, nil, inner)
			}
			return
		}
		nested := map[string]any{}
		for _, inner := range value.Group() {
			addAttr(nested, nil, inner)
		}
		attributes[attr.Key] = nested
		return
	}
	switch value.Kind() {
	case slog.KindString:
		attributes[attr.Key] = value.String()
	case slog.KindInt64:
		attributes[attr.Key] = value.Int64()
	case slog.KindUint64:
		attributes[attr.Key] = value.Uint64()
	case slog.KindFloat64:
		attributes[attr.Key] = value.Float64()
	case slog.KindBool:
		attributes[attr.Key] = value.Bool()
	default:
		attributes[attr.Key] = value.String()
	}
}

func hostLevel(level slog.Level) management.HostLogLevel {
	switch {
	case level >= slog.LevelError:
		return management.HostLogLevelError
	case level >= slog.LevelWarn:
		return management.HostLogLevelWarn
	case level >= slog.LevelInfo:
		return management.HostLogLevelInfo
	}
	return management.HostLogLevelDebug
}
