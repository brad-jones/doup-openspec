package src

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCallingBackWhileHandling(t *testing.T) {
	pluginTable := func(plugin *Conn) *Table {
		return &Table{Methods: []Method{{
			Name: "discoverDeps", Kind: Request,
			Call: func(ctx context.Context, _ json.RawMessage) (any, error) {
				var version string
				if err := plugin.Call(ctx, "host.version", nil, &version); err != nil {
					return nil, err
				}
				return []string{"serde@" + version}, nil
			},
		}}}
	}
	hostTable := &Table{Methods: []Method{{
		Name: "host.version", Kind: Request,
		Call: func(context.Context, json.RawMessage) (any, error) { return "1.0.0", nil },
	}}}
	x, y := net.Pipe()
	plugin := NewConn(x, pluginTable)
	host := NewConn(y, static(hostTable))
	defer func() { _ = plugin.Close() }()
	defer func() { _ = host.Close() }()

	var deps []string
	require.NoError(t, host.Call(context.Background(), "discoverDeps", nil, &deps))
	assert.Equal(t, []string{"serde@1.0.0"}, deps)
}

// A component started on its own goroutine may be called, & its handler call back, before NewConn has returned there.
func TestCallingBackBeforeNewConnReturns(t *testing.T) {
	x, y := net.Pipe()
	component := make(chan *Conn, 1)
	go func() {
		component <- NewConn(x, func(c *Conn) *Table {
			return &Table{Methods: []Method{{
				Name: "ping", Kind: Request,
				Call: func(ctx context.Context, _ json.RawMessage) (any, error) {
					return "pong", c.Notify(ctx, "host.log", nil)
				},
			}}}
		})
	}()
	peer := NewConn(y, static(&Table{Methods: []Method{{
		Name: "host.log", Kind: Notification,
		Call: func(context.Context, json.RawMessage) (any, error) { return nil, nil },
	}}}))
	defer func() { _ = peer.Close() }()

	var result string
	require.NoError(t, peer.Call(context.Background(), "ping", nil, &result))
	assert.Equal(t, "pong", result)
	_ = (<-component).Close()
}

func TestTwoCallsInFlight(t *testing.T) {
	release := make(chan struct{})
	table := &Table{Methods: []Method{{
		Name: "echo", Kind: Request, Params: []string{"v"},
		Call: func(ctx context.Context, params json.RawMessage) (any, error) {
			var p struct {
				V string `json:"v"`
			}
			if err := DecodeParams(params, &p); err != nil {
				return nil, err
			}
			if p.V == "slow" {
				<-release
			}
			return p.V, nil
		},
	}}}
	_, client := pair(t, table, nil)

	var wg sync.WaitGroup
	var slow string
	wg.Go(func() {
		assert.NoError(t, client.Call(context.Background(), "echo", map[string]string{"v": "slow"}, &slow))
	})
	var fast string
	require.NoError(t, client.Call(context.Background(), "echo", map[string]string{"v": "fast"}, &fast))
	assert.Equal(t, "fast", fast, "the second call finishes first")
	close(release)
	wg.Wait()
	assert.Equal(t, "slow", slow)
}

func TestCancellingACall(t *testing.T) {
	table := &Table{Methods: []Method{
		{Name: "slow", Kind: Request, Call: func(context.Context, json.RawMessage) (any, error) {
			time.Sleep(300 * time.Millisecond)
			return "late", nil
		}},
		{Name: "fast", Kind: Request, Call: func(context.Context, json.RawMessage) (any, error) { return "ok", nil }},
	}}
	_, client := pair(t, table, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	var result string
	err := client.Call(ctx, "slow", nil, &result)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 250*time.Millisecond)

	// The late response is ignored, & the connection still works.
	time.Sleep(300 * time.Millisecond)
	assert.Empty(t, result)
	require.NoError(t, client.Call(context.Background(), "fast", nil, &result))
	assert.Equal(t, "ok", result)
}

func TestTheEndOfAConnection(t *testing.T) {
	t.Run("the other side goes away mid-call", func(t *testing.T) {
		c, raw := newRaw(t, nil)
		errs := make(chan error, 1)
		go func() { errs <- c.Call(context.Background(), "discoverDeps", nil, nil) }()
		raw.read()
		_ = raw.conn.Close()
		err := <-errs
		assert.ErrorIs(t, err, ErrClosed)
		assert.ErrorIs(t, err, io.EOF)
		<-c.Done()
		assert.ErrorIs(t, c.Err(), io.EOF)
	})
	t.Run("handlers are told to stop", func(t *testing.T) {
		stopped := make(chan error, 1)
		started := make(chan struct{})
		table := &Table{Methods: []Method{{
			Name: "wait", Kind: Request,
			Call: func(ctx context.Context, _ json.RawMessage) (any, error) {
				close(started)
				<-ctx.Done()
				stopped <- ctx.Err()
				return nil, ctx.Err()
			},
		}}}
		_, raw := newRaw(t, table)
		raw.send(`{"jsonrpc":"2.0","method":"wait","id":1}`)
		<-started
		_ = raw.conn.Close()
		select {
		case err := <-stopped:
			assert.ErrorIs(t, err, context.Canceled)
		case <-time.After(5 * time.Second):
			t.Fatal("the handler's context wasn't cancelled")
		}
	})
	t.Run("closing it", func(t *testing.T) {
		c, _ := newRaw(t, nil)
		assert.NoError(t, c.Err())
		require.NoError(t, c.Close())
		<-c.Done()
		assert.ErrorIs(t, c.Err(), ErrClosed)
		assert.ErrorIs(t, c.Call(context.Background(), "x", nil, nil), ErrClosed)
		assert.ErrorIs(t, c.Close(), ErrClosed)
	})
	t.Run("closing it after the other side went away keeps the reason", func(t *testing.T) {
		c, raw := newRaw(t, nil)
		_ = raw.conn.Close()
		<-c.Done()
		_ = c.Close()
		assert.ErrorIs(t, c.Err(), io.EOF)
	})
}

func TestServiceDiscovery(t *testing.T) {
	t.Run("answered when the table says so", func(t *testing.T) {
		_, client := pair(t, testTable(newRecorder()), nil)
		var doc json.RawMessage
		require.NoError(t, client.Call(context.Background(), "rpc.discover", nil, &doc))
		assert.JSONEq(t, `{"openrpc":"2.0.0-rc1"}`, string(doc))
	})
	t.Run("method not found otherwise", func(t *testing.T) {
		_, client := pair(t, &Table{}, nil)
		err := client.Call(context.Background(), "rpc.discover", nil, nil)
		assert.True(t, errors.Is(err, &Error{Code: CodeMethodNotFound}), "got %v", err)
	})
}
