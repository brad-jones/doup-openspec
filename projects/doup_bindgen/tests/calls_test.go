package tests

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/calls"
	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/plugin"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupopenrpc "github.com/brad-jones/doup-openspec/projects/doup_openrpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const traceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

// The plugin & the host, from one document: the host calls discoverDeps on the plugin, which calls host.version &
// host.log on the host while handling it.
func TestPluginAndHostFromOneDocument(t *testing.T) {
	exports, h := pluginPair(t, &ecosystem{})
	deps, err := exports.DiscoverDeps(context.Background())
	require.NoError(t, err)
	assert.Equal(t, plugin.Dependencies{{
		Name: "serde", Registry: doupjsonrpc.Ptr("host 0.1.7"), CurrentVersion: "1.0.100",
		Occurrences: []plugin.Occurrence{
			{ManifestPath: "Cargo.toml", CurrentVersion: "1.0.100", LockPath: doupjsonrpc.Ptr("Cargo.lock")},
		},
	}}, deps)
	assert.Equal(t, "info discovering ", <-h.logs, "the host's host.log handler ran")
}

func TestDeclaredErrors(t *testing.T) {
	exports, _ := pluginPair(t, &ecosystem{err: plugin.ErrInvalidWorkspace.WithData(map[string]string{"path": "."})})
	_, err := exports.DiscoverDeps(context.Background())
	assert.True(t, errors.Is(err, plugin.ErrInvalidWorkspace), "got %v", err)
	assert.False(t, errors.Is(err, plugin.ErrIo))
	var rpcErr *doupjsonrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, int64(1001), rpcErr.Code)
	assert.JSONEq(t, `{"path":"."}`, string(rpcErr.Data))

	t.Run("inline", func(t *testing.T) {
		client, _, _, _ := callsPair(t)
		_, err := client.ReadFile(context.Background(), calls.ReadFileParams{Path: "huge"})
		assert.True(t, errors.Is(err, calls.ErrReadFile2000), "got %v", err)
		_, err = client.ReadFile(context.Background(), calls.ReadFileParams{Path: "missing"})
		assert.True(t, errors.Is(err, calls.ErrNotFound), "got %v", err)
	})
}

func TestOtherHandlerErrors(t *testing.T) {
	client, _, _, _ := callsPair(t)
	_, err := client.ReadFile(context.Background(), calls.ReadFileParams{Path: "full"})
	var rpcErr *doupjsonrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, &doupjsonrpc.Error{Code: -32603, Message: "disk full"}, rpcErr)
}

// host.log, sent by the plugin while handling discoverDeps, carries the call's traceparent.
func TestLogsCarryTheCallsTraceContext(t *testing.T) {
	meta := make(chan doupjsonrpc.Meta, 1)
	exports, h := pluginPair(t, &ecosystem{meta: meta})
	ctx := doupjsonrpc.WithMeta(context.Background(), doupjsonrpc.Meta{Traceparent: traceparent})
	_, err := exports.DiscoverDeps(ctx)
	require.NoError(t, err)
	assert.Equal(t, traceparent, (<-meta).Traceparent, "the plugin's handler can read the traceparent")
	assert.Equal(t, "info discovering "+traceparent, <-h.logs)
}

func TestCallingBackWhileHandling(t *testing.T) {
	client, _, _, _ := callsPair(t)
	info, err := client.HostInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "host 1.2.3", info)

	// The same method name, both ways.
	pong, err := client.Ping(context.Background(), calls.ExportPingParams{Message: "hi"})
	require.NoError(t, err)
	assert.Equal(t, "pong: hi (pong: back at you: hi)", pong)
}

func TestTwoCallsInFlight(t *testing.T) {
	client, _, _, _ := callsPair(t)
	slow := make(chan int64, 1)
	go func() {
		waited, err := client.Wait(context.Background(), calls.WaitParams{Ms: 300})
		assert.NoError(t, err)
		slow <- waited
	}()
	time.Sleep(20 * time.Millisecond)
	fast, err := client.Wait(context.Background(), calls.WaitParams{Ms: 1})
	require.NoError(t, err)
	assert.Equal(t, int64(1), fast)
	select {
	case <-slow:
		t.Fatal("the second call should finish first")
	default:
	}
	assert.Equal(t, int64(300), <-slow)
}

func TestCancellingACall(t *testing.T) {
	client, _, _, _ := callsPair(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := client.Wait(ctx, calls.WaitParams{Ms: 400})
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 300*time.Millisecond)

	// The late response is ignored, & the connection still works.
	time.Sleep(400 * time.Millisecond)
	sum, err := client.Add(context.Background(), calls.AddParams{A: 1, B: 2})
	require.NoError(t, err)
	assert.Equal(t, int64(3), sum)
}

func TestNotifications(t *testing.T) {
	client, _, _, component := callsPair(t)
	require.NoError(t, client.Event(context.Background(), calls.EventParams{Name: "started"}))
	assert.Equal(t, "event started", <-component.ran)

	r := rawPeer(t, func(s io.ReadWriteCloser) *doupjsonrpc.Conn {
		return calls.NewComponent(s, func(calls.Imports) calls.Exports { return component })
	})
	r.send(`{"jsonrpc":"2.0","method":"event","params":{"name":"raw"}}`)
	assert.Equal(t, "event raw", <-component.ran)
	r.send(`{"jsonrpc":"2.0","method":"add","params":[1,2],"id":1}`)
	assert.Equal(t, 1.0, r.read()["id"], "nothing was sent for the notification, so the next message is the response")
}

func TestUnknownMethods(t *testing.T) {
	_, _, peer, _ := callsPair(t)
	err := peer.Call(context.Background(), "frobnicate", nil, nil)
	assert.True(t, errors.Is(err, &doupjsonrpc.Error{Code: doupjsonrpc.CodeMethodNotFound}), "got %v", err)
}

func TestInvalidParams(t *testing.T) {
	_, _, peer, component := callsPair(t)
	err := peer.Call(context.Background(), "readFile", map[string]any{}, nil)
	assert.True(t, errors.Is(err, &doupjsonrpc.Error{Code: doupjsonrpc.CodeInvalidParams}), "got %v", err)
	err = peer.Call(context.Background(), "readFile", map[string]any{"path": 1}, nil)
	assert.True(t, errors.Is(err, &doupjsonrpc.Error{Code: doupjsonrpc.CodeInvalidParams}), "got %v", err)
	assert.Empty(t, component.ran, "the handler doesn't run")
}

func TestCallsMustMatchTheirMethodsKind(t *testing.T) {
	_, component, _, _ := callsPair(t)
	err := component.Call(context.Background(), "host.log", calls.HostLogParams{
		Level:   calls.HostLogLevelInfo,
		Message: "hi",
	}, nil)
	assert.True(t, errors.Is(err, &doupjsonrpc.Error{Code: doupjsonrpc.CodeInvalidRequest}), "got %v", err)
}

func TestParamStructures(t *testing.T) {
	client, _, peer, _ := callsPair(t)
	t.Run("by position", func(t *testing.T) {
		sum, err := client.Add(context.Background(), calls.AddParams{A: 2, B: 3})
		require.NoError(t, err)
		assert.Equal(t, int64(5), sum)
	})
	t.Run("by position without params, with _meta in ctx", func(t *testing.T) {
		ctx := doupjsonrpc.WithMeta(context.Background(), doupjsonrpc.Meta{Traceparent: "T"})
		count, err := client.Count(ctx)
		require.NoError(t, err)
		assert.Equal(t, int64(42), count)
	})
	t.Run("either, called by position", func(t *testing.T) {
		var joined string
		require.NoError(t, peer.Call(context.Background(), "concat", doupjsonrpc.Positional{"a", "b"}, &joined))
		assert.Equal(t, "ab", joined)
	})
	t.Run("either, called by name", func(t *testing.T) {
		joined, err := client.Concat(context.Background(), calls.ConcatParams{A: "a", B: doupjsonrpc.Ptr("b")})
		require.NoError(t, err)
		assert.Equal(t, "ab", joined)
	})
	t.Run("a positional call is a JSON array, in the order of the params", func(t *testing.T) {
		var exports *calls.ExportsClient
		r := rawPeer(t, func(s io.ReadWriteCloser) *doupjsonrpc.Conn {
			return calls.NewPeer(s, func(c *calls.ExportsClient) calls.Imports {
				exports = c
				return &callsPeer{}
			})
		})
		go func() { _, _ = exports.Add(context.Background(), calls.AddParams{A: 1, B: 2}) }()
		assert.Equal(t, []any{1.0, 2.0}, r.read()["params"])
	})
}

func TestUnknownMetaMembersAreIgnored(t *testing.T) {
	_, _, peer, _ := callsPair(t)
	var info string
	require.NoError(t, peer.Call(context.Background(), "hostInfo", map[string]any{"_meta": map[string]any{"foo": 1}},
		&info))
	assert.Equal(t, "host 1.2.3", info)
}

func TestBatchesAndMalformedMessages(t *testing.T) {
	_, _, _, component := callsPair(t)
	r := rawPeer(t, func(s io.ReadWriteCloser) *doupjsonrpc.Conn {
		return calls.NewComponent(s, func(calls.Imports) calls.Exports { return component })
	})
	r.send(`[{"jsonrpc":"2.0","method":"readFile","params":{"path":"a"},"id":1},` +
		`{"jsonrpc":"2.0","method":"readFile","params":{"path":"b"},"id":2}]`)
	msg := r.read()
	assert.Equal(t, -32600.0, errorCode(msg))
	assert.Nil(t, msg["id"])
	assert.Empty(t, component.ran, "no request in the batch is handled")

	r.send(`{oops`)
	msg = r.read()
	assert.Equal(t, -32700.0, errorCode(msg))
	assert.Nil(t, msg["id"])

	r.send(`{"jsonrpc":"2.0","method":"readFile","params":{"path":"c"},"id":3}`)
	assert.Equal(t, "content of c", r.read()["result"], "later calls still work")
}

// The plugin goes away while the host waits for discoverDeps.
func TestTheEndOfAConnection(t *testing.T) {
	var exports *plugin.ExportsClient
	component := rawPeer(t, func(s io.ReadWriteCloser) *doupjsonrpc.Conn {
		return plugin.NewPeer(s, func(c *plugin.ExportsClient) plugin.Imports {
			exports = c
			return &host{logs: make(chan string, 10)}
		})
	})
	errs := make(chan error, 1)
	go func() {
		_, err := exports.DiscoverDeps(context.Background())
		errs <- err
	}()
	component.read()
	_ = component.conn.Close()
	err := <-errs
	assert.ErrorIs(t, err, doupjsonrpc.ErrClosed)
	assert.ErrorIs(t, err, io.EOF)
}

func TestDiscover(t *testing.T) {
	client, _, _, _ := callsPair(t)
	doc, err := client.Discover(context.Background())
	require.NoError(t, err)
	_, err = doupopenrpc.Parse(doc, doupopenrpc.JSON, "discovered.json")
	require.NoError(t, err, "the result passes the meta-schema, & every other rule")
	var value map[string]any
	require.NoError(t, json.Unmarshal(doc, &value))
	assert.Equal(t, "Calls", value["info"].(map[string]any)["title"])

	// A document that doesn't export rpc.discover doesn't answer it.
	_, _, typesPeer := typesPair(t)
	err = typesPeer.Call(context.Background(), "rpc.discover", nil, nil)
	assert.True(t, errors.Is(err, &doupjsonrpc.Error{Code: doupjsonrpc.CodeMethodNotFound}), "got %v", err)
}
