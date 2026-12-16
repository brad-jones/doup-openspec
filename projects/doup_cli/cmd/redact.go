package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
)

// redacted replaces every secret value, as doup_host & doup_config show them.
const redacted = "<redacted>"

// secrets are the secret values doup knows of, which may be added to at any time from any goroutine.
type secrets struct {
	mu       sync.RWMutex
	values   []string
	replacer *strings.Replacer
}

func (s *secrets) add(values ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range values {
		if v != "" && !slices.Contains(s.values, v) {
			s.values = append(s.values, v)
		}
	}
	// Longest first, so a secret holding another is masked whole.
	slices.SortFunc(s.values, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	pairs := make([]string, 0, len(s.values)*2)
	for _, v := range s.values {
		pairs = append(pairs, v, redacted)
	}
	s.replacer = strings.NewReplacer(pairs...)
}

func (s *secrets) mask(str string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.replacer == nil {
		return str
	}
	return s.replacer.Replace(str)
}

func (s *secrets) maskAttr(attr slog.Attr) slog.Attr {
	value := attr.Value.Resolve()
	switch value.Kind() {
	case slog.KindString:
		return slog.String(attr.Key, s.mask(value.String()))
	case slog.KindGroup:
		group := value.Group()
		masked := make([]slog.Attr, len(group))
		for i, a := range group {
			masked[i] = s.maskAttr(a)
		}
		return slog.Attr{Key: attr.Key, Value: slog.GroupValue(masked...)}
	case slog.KindAny:
		switch v := value.Any().(type) {
		case error:
			return slog.String(attr.Key, s.mask(v.Error()))
		case fmt.Stringer:
			return slog.String(attr.Key, s.mask(v.String()))
		default:
			// Eg: a slice, map or struct. It is only flattened to text when that text holds a secret, so values
			// without one keep their shape (eg: as JSON).
			if text := fmt.Sprintf("%+v", v); s.mask(text) != text {
				return slog.String(attr.Key, s.mask(text))
			}
		}
	}
	return slog.Attr{Key: attr.Key, Value: value}
}

// redactHandler drops records below its level & masks every known secret in the rest, before passing them on. Attrs &
// groups added with With are kept unmasked & masked as each record is handled, so secrets added later still apply.
type redactHandler struct {
	secrets *secrets
	level   slog.Leveler
	next    slog.Handler
	ops     []handlerOp
}

// handlerOp is a WithGroup (group set) or a WithAttrs.
type handlerOp struct {
	group string
	attrs []slog.Attr
}

func newRedactHandler(s *secrets, level slog.Leveler, next slog.Handler) *redactHandler {
	return &redactHandler{secrets: s, level: level, next: next}
}

func (h *redactHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.level.Level() && h.next.Enabled(ctx, level)
}

func (h *redactHandler) Handle(ctx context.Context, record slog.Record) error {
	next := h.next
	for _, op := range h.ops {
		if op.group != "" {
			next = next.WithGroup(op.group)
			continue
		}
		masked := make([]slog.Attr, len(op.attrs))
		for i, a := range op.attrs {
			masked[i] = h.secrets.maskAttr(a)
		}
		next = next.WithAttrs(masked)
	}
	out := slog.NewRecord(record.Time, record.Level, h.secrets.mask(record.Message), record.PC)
	record.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(h.secrets.maskAttr(a))
		return true
	})
	return next.Handle(ctx, out)
}

func (h *redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	return h.with(handlerOp{attrs: attrs})
}

func (h *redactHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return h.with(handlerOp{group: name})
}

func (h *redactHandler) with(op handlerOp) *redactHandler {
	return &redactHandler{secrets: h.secrets, level: h.level, next: h.next, ops: append(slices.Clip(h.ops), op)}
}
