package src

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
)

// Meta is the reserved `_meta` param: protocol metadata a call passing its params by name may carry, eg: W3C trace
// context.
type Meta struct {
	Traceparent string
	Tracestate  string
	// Other holds any other members, as received or to send.
	Other map[string]json.RawMessage
}

func (m Meta) isZero() bool { return m.Traceparent == "" && m.Tracestate == "" && len(m.Other) == 0 }

func (m Meta) MarshalJSON() ([]byte, error) {
	obj := make(map[string]any, len(m.Other)+2)
	for k, v := range m.Other {
		obj[k] = v
	}
	if m.Traceparent != "" {
		obj["traceparent"] = m.Traceparent
	}
	if m.Tracestate != "" {
		obj["tracestate"] = m.Tracestate
	}
	return json.Marshal(obj)
}

func (m *Meta) UnmarshalJSON(data []byte) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	*m = Meta{}
	for k, v := range obj {
		switch k {
		case "traceparent":
			_ = json.Unmarshal(v, &m.Traceparent) // A member of the wrong type is ignored, as an unknown one would be.
		case "tracestate":
			_ = json.Unmarshal(v, &m.Tracestate)
		default:
			if m.Other == nil {
				m.Other = map[string]json.RawMessage{}
			}
			m.Other[k] = v
		}
	}
	return nil
}

type metaKey struct{}

type metaValue struct {
	meta Meta
	// received is whether the meta came with the call being handled, rather than from WithMeta.
	received bool
}

// MetaFrom returns the `_meta` in ctx: in a handler, the `_meta` of the call being handled, unless WithMeta replaced
// it.
func MetaFrom(ctx context.Context) (Meta, bool) {
	v, ok := ctx.Value(metaKey{}).(metaValue)
	return v.meta, ok
}

// WithMeta returns a ctx whose calls carry m as their `_meta`, when they pass params by name.
func WithMeta(ctx context.Context, m Meta) context.Context {
	return context.WithValue(ctx, metaKey{}, metaValue{meta: m})
}

func withReceivedMeta(ctx context.Context, m Meta) context.Context {
	return context.WithValue(ctx, metaKey{}, metaValue{meta: m, received: true})
}

// outgoingMeta is the `_meta` a call made with ctx carries. A call made while handling another carries the
// `traceparent` & `tracestate` of the call being handled, but not its other members.
func outgoingMeta(ctx context.Context) Meta {
	v, ok := ctx.Value(metaKey{}).(metaValue)
	if !ok {
		return Meta{}
	}
	if v.received {
		return Meta{Traceparent: v.meta.Traceparent, Tracestate: v.meta.Tracestate}
	}
	m := v.meta
	m.Other = maps.Clone(m.Other)
	return m
}

// Positional is params passed by position, as a JSON array in the order of the method's params. Calls passing params
// by position never carry `_meta`.
type Positional []any

// encodeParams encodes a call's params, merging in the `_meta` from ctx when they are passed by name. It returns nil
// when the call should have no `params` member: no params, & no `_meta` to carry.
func encodeParams(ctx context.Context, params any) (json.RawMessage, error) {
	if p, ok := params.(Positional); ok {
		if len(p) == 0 {
			return nil, nil
		}
		return json.Marshal([]any(p))
	}
	var raw json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(b, []byte("null")) {
			raw = b
		}
	}
	meta := outgoingMeta(ctx)
	if meta.isZero() || (raw != nil && raw[0] != '{') {
		return raw, nil
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	if raw == nil || bytes.Equal(raw, []byte("{}")) {
		return json.RawMessage(`{"_meta":` + string(metaJSON) + `}`), nil
	}
	// Appended rather than re-encoded, so the params keep their order.
	merged := append(raw[:len(raw)-1:len(raw)-1], `,"_meta":`...)
	merged = append(merged, metaJSON...)
	return append(merged, '}'), nil
}
