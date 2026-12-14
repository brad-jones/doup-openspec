package src

import (
	"context"
	"encoding/json"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const traceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

func TestReceivingMeta(t *testing.T) {
	t.Run("trace context reaches the handler", func(t *testing.T) {
		rec := newRecorder()
		_, raw := newRaw(t, testTable(rec))
		raw.send(`{"jsonrpc":"2.0","method":"log","params":{"message":"hi","_meta":{"traceparent":"` + traceparent + `"}}}`)
		assert.Equal(t, "log hi "+traceparent, <-rec.ch)
	})
	t.Run("unknown member, method without params", func(t *testing.T) {
		rec := newRecorder()
		_, raw := newRaw(t, testTable(rec))
		raw.send(`{"jsonrpc":"2.0","method":"version","params":{"_meta":{"foo":1}},"id":1}`)
		assert.Equal(t, "1.2.3", raw.read()["result"])
		assert.Equal(t, "version {}", <-rec.ch, "handled as if it had no params")
	})
	t.Run("required params beside _meta", func(t *testing.T) {
		rec := newRecorder()
		_, raw := newRaw(t, testTable(rec))
		raw.send(`{"jsonrpc":"2.0","method":"readFile","params":{"_meta":{},"path":"a"},"id":1}`)
		assert.Equal(t, "content of a", raw.read()["result"])
	})
	t.Run("a _meta that isn't an object is ignored", func(t *testing.T) {
		_, raw := newRaw(t, testTable(newRecorder()))
		raw.send(`{"jsonrpc":"2.0","method":"version","params":{"_meta":"x"},"id":1}`)
		assert.Equal(t, "1.2.3", raw.read()["result"])
	})
}

func TestSendingMeta(t *testing.T) {
	ctx := WithMeta(context.Background(), Meta{
		Traceparent: traceparent, Tracestate: "a=b",
		Other: map[string]json.RawMessage{"foo": json.RawMessage(`1`)},
	})

	t.Run("by name", func(t *testing.T) {
		c, raw := newRaw(t, nil)
		go func() { _ = c.Call(ctx, "readFile", map[string]string{"path": "a"}, nil) }()
		assert.Equal(t, map[string]any{
			"path":  "a",
			"_meta": map[string]any{"traceparent": traceparent, "tracestate": "a=b", "foo": 1.0},
		}, raw.read()["params"])
	})
	t.Run("without params", func(t *testing.T) {
		c, raw := newRaw(t, nil)
		go func() { _ = c.Call(ctx, "version", nil, nil) }()
		assert.Equal(t, map[string]any{
			"_meta": map[string]any{"traceparent": traceparent, "tracestate": "a=b", "foo": 1.0},
		}, raw.read()["params"])
	})
	t.Run("never by position", func(t *testing.T) {
		c, raw := newRaw(t, nil)
		go func() { _ = c.Call(ctx, "addByPosition", Positional{1, 2}, nil) }()
		assert.Equal(t, []any{1.0, 2.0}, raw.read()["params"])
	})
	t.Run("no params & no _meta sends no params member", func(t *testing.T) {
		c, raw := newRaw(t, nil)
		go func() { _ = c.Call(context.Background(), "version", nil, nil) }()
		assert.NotContains(t, raw.read(), "params")
	})
	t.Run("no positional params sends no params member", func(t *testing.T) {
		c, raw := newRaw(t, nil)
		go func() { _ = c.Call(ctx, "version", Positional{}, nil) }()
		assert.NotContains(t, raw.read(), "params")
	})
}

// A call made while handling another carries its traceparent & tracestate, but not its other _meta members.
func TestCallsCarryTheTraceContextOfTheCallBeingHandled(t *testing.T) {
	hostSide, pluginSide := net.Pipe()
	plugin := NewConn(pluginSide, func(plugin *Conn) *Table {
		return &Table{Methods: []Method{{
			Name: "discoverDeps", Kind: Request,
			Call: func(ctx context.Context, _ json.RawMessage) (any, error) {
				return []string{}, plugin.Notify(ctx, "host.log", map[string]string{"message": "working"})
			},
		}}}
	})
	defer func() { _ = plugin.Close() }()
	defer func() { _ = hostSide.Close() }()

	raw := &rawPeer{t: t, conn: hostSide, stream: newObjectStream(hostSide)}
	raw.send(`{"jsonrpc":"2.0","method":"discoverDeps","id":1,"params":{"_meta":{"traceparent":"` + traceparent +
		`","tracestate":"a=b","foo":1}}}`)
	log := raw.read()
	require.Equal(t, "host.log", log["method"])
	assert.Equal(t, map[string]any{
		"message": "working",
		"_meta":   map[string]any{"traceparent": traceparent, "tracestate": "a=b"},
	}, log["params"])
	assert.Equal(t, 1.0, raw.read()["id"])
}
