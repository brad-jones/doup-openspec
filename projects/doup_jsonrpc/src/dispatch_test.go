package src

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTypedCalls(t *testing.T) {
	_, client := pair(t, testTable(newRecorder()), nil)
	var sum int
	require.NoError(t, client.Call(context.Background(), "add", abParams{A: 1, B: 2}, &sum))
	assert.Equal(t, 3, sum)
}

func TestNotifications(t *testing.T) {
	rec := newRecorder()
	_, raw := newRaw(t, testTable(rec))
	raw.send(`{"jsonrpc":"2.0","method":"log","params":{"message":"hello"}}`)
	assert.Equal(t, "log hello ", <-rec.ch)
	raw.expectNothing()
}

func TestNotifyReturnsOnceSent(t *testing.T) {
	rec := newRecorder()
	_, client := pair(t, testTable(rec), nil)
	require.NoError(t, client.Notify(context.Background(), "log", map[string]string{"message": "hello"}))
	assert.Equal(t, "log hello ", <-rec.ch)
}

func TestNotificationHandlerErrorsGoToTheErrorHandler(t *testing.T) {
	errs := make(chan string, 1)
	onError := WithErrorHandler(func(method string, err error) { errs <- method + ": " + err.Error() })
	_, raw := newRaw(t, testTable(newRecorder()), onError)
	raw.send(`{"jsonrpc":"2.0","method":"log","params":{"message":"fail"}}`)
	assert.Equal(t, "log: log failed", <-errs)
	raw.expectNothing()
}

func TestDeclaredErrors(t *testing.T) {
	_, client := pair(t, testTable(newRecorder()), nil)
	err := client.Call(context.Background(), "failDeclared", nil, nil)
	assert.True(t, errors.Is(err, errDeclared), "expected the declared error, got %v", err)
	var rpcErr *Error
	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, int64(1001), rpcErr.Code)
	assert.Equal(t, "The workspace can't be read.", rpcErr.Message)
	assert.JSONEq(t, `{"path":"Cargo.toml"}`, string(rpcErr.Data))
	assert.False(t, errors.Is(err, &Error{Code: 1000}))
}

func TestOtherHandlerErrors(t *testing.T) {
	_, client := pair(t, testTable(newRecorder()), nil)
	err := client.Call(context.Background(), "failPlain", nil, nil)
	var rpcErr *Error
	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, &Error{Code: -32603, Message: "disk full"}, rpcErr)
}

func TestUnknownMethods(t *testing.T) {
	_, raw := newRaw(t, testTable(newRecorder()))
	raw.send(`{"jsonrpc":"2.0","method":"frobnicate","id":1}`)
	msg := raw.read()
	assert.Equal(t, -32601.0, errorCode(msg))
	assert.Equal(t, 1.0, msg["id"])

	raw.send(`{"jsonrpc":"2.0","method":"frobnicate"}`)
	raw.expectNothing()
}

func TestInvalidParams(t *testing.T) {
	for name, params := range map[string]string{
		"missing required param": `{}`,
		"wrong type":             `{"path":1}`,
		"absent":                 ``,
		"positional for by-name": `["a"]`,
	} {
		t.Run(name, func(t *testing.T) {
			rec := newRecorder()
			_, raw := newRaw(t, testTable(rec))
			msg := `{"jsonrpc":"2.0","method":"readFile","id":1`
			if params != "" {
				msg += `,"params":` + params
			}
			raw.send(msg + "}")
			assert.Equal(t, -32602.0, errorCode(raw.read()))
			assert.Zero(t, rec.count(), "the handler must not run")
		})
	}
}

func TestNotificationsWithInvalidParamsAreIgnored(t *testing.T) {
	errs := make(chan string, 1)
	rec := newRecorder()
	_, raw := newRaw(t, testTable(rec), WithErrorHandler(func(method string, err error) { errs <- method }))
	raw.send(`{"jsonrpc":"2.0","method":"log","params":{}}`)
	raw.send(`{"jsonrpc":"2.0","method":"log","params":{"message":1}}`)
	raw.expectNothing()
	assert.Zero(t, rec.count())
	assert.Empty(t, errs)
}

func TestCallsMustMatchTheirMethodsKind(t *testing.T) {
	t.Run("request for a notification", func(t *testing.T) {
		rec := newRecorder()
		_, raw := newRaw(t, testTable(rec))
		raw.send(`{"jsonrpc":"2.0","method":"log","params":{"message":"hi"},"id":1}`)
		msg := raw.read()
		assert.Equal(t, -32600.0, errorCode(msg))
		assert.Equal(t, 1.0, msg["id"])
		assert.Zero(t, rec.count())
	})
	t.Run("notification for a request", func(t *testing.T) {
		rec := newRecorder()
		_, raw := newRaw(t, testTable(rec))
		raw.send(`{"jsonrpc":"2.0","method":"add","params":[1,2]}`)
		raw.expectNothing()
		assert.Zero(t, rec.count())
	})
}

func TestParamStructures(t *testing.T) {
	t.Run("either called by position", func(t *testing.T) {
		rec := newRecorder()
		_, raw := newRaw(t, testTable(rec))
		raw.send(`{"jsonrpc":"2.0","method":"add","params":[1,2],"id":1}`)
		assert.Equal(t, 3.0, raw.read()["result"])
		assert.Equal(t, "add 1 2", <-rec.ch)
	})
	t.Run("either called by name", func(t *testing.T) {
		_, raw := newRaw(t, testTable(newRecorder()))
		raw.send(`{"jsonrpc":"2.0","method":"add","params":{"a":1,"b":2},"id":1}`)
		assert.Equal(t, 3.0, raw.read()["result"])
	})
	t.Run("by-position called by name", func(t *testing.T) {
		_, raw := newRaw(t, testTable(newRecorder()))
		raw.send(`{"jsonrpc":"2.0","method":"addByPosition","params":{"a":1,"b":2},"id":1}`)
		assert.Equal(t, -32602.0, errorCode(raw.read()))
	})
	t.Run("too many positional params", func(t *testing.T) {
		_, raw := newRaw(t, testTable(newRecorder()))
		raw.send(`{"jsonrpc":"2.0","method":"add","params":[1,2,3],"id":1}`)
		assert.Equal(t, -32602.0, errorCode(raw.read()))
	})
	t.Run("a method without params accepts absent params", func(t *testing.T) {
		_, raw := newRaw(t, testTable(newRecorder()))
		raw.send(`{"jsonrpc":"2.0","method":"version","id":1}`)
		assert.Equal(t, "1.2.3", raw.read()["result"])
	})
	t.Run("positional call", func(t *testing.T) {
		c, raw := newRaw(t, nil)
		go func() { _ = c.Call(context.Background(), "addByPosition", Positional{1, 2}, nil) }()
		msg := raw.read()
		assert.Equal(t, []any{1.0, 2.0}, msg["params"])
	})
	t.Run("by-name call", func(t *testing.T) {
		c, raw := newRaw(t, nil)
		go func() { _ = c.Call(context.Background(), "addByName", abParams{A: 1, B: 2}, nil) }()
		assert.Equal(t, map[string]any{"a": 1.0, "b": 2.0}, raw.read()["params"])
	})
}

func TestHandlerPanicsAreInternalErrors(t *testing.T) {
	table := &Table{Methods: []Method{{
		Name: "boom", Kind: Request,
		Call: func(context.Context, json.RawMessage) (any, error) { panic("oh no") },
	}}}
	_, client := pair(t, table, nil)
	err := client.Call(context.Background(), "boom", nil, nil)
	var rpcErr *Error
	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, int64(-32603), rpcErr.Code)
	assert.Contains(t, rpcErr.Message, "oh no")
}

func TestUnencodableResultsAreInternalErrors(t *testing.T) {
	table := &Table{Methods: []Method{{
		Name: "bad", Kind: Request,
		Call: func(context.Context, json.RawMessage) (any, error) { return make(chan int), nil },
	}}}
	_, client := pair(t, table, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := client.Call(ctx, "bad", nil, nil)
	var rpcErr *Error
	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, int64(-32603), rpcErr.Code)
}
