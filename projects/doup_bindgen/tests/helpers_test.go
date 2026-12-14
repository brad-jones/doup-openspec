package tests

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/calls"
	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/plugin"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/stretchr/testify/require"
)

// readFrame reads one content-length framed message.
func readFrame(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimSuffix(line, "\r\n")
		if line == "" {
			break
		}
		if value, ok := strings.CutPrefix(line, "Content-Length: "); ok {
			if length, err = strconv.Atoi(value); err != nil {
				return nil, err
			}
		}
	}
	if length < 0 {
		return nil, errors.New("no Content-Length")
	}
	content := make([]byte, length)
	_, err := io.ReadFull(r, content)
	return content, err
}

func writeFrame(w io.Writer, content string) error {
	_, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n%s", len(content), content)
	return err
}

// raw is the peer side of a connection, written & read by hand.
type raw struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

func (r *raw) send(content string) {
	r.t.Helper()
	require.NoError(r.t, r.conn.SetWriteDeadline(time.Now().Add(5*time.Second)))
	require.NoError(r.t, writeFrame(r.conn, content))
}

func (r *raw) read() map[string]any {
	r.t.Helper()
	require.NoError(r.t, r.conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	content, err := readFrame(r.r)
	require.NoError(r.t, err)
	var msg map[string]any
	require.NoError(r.t, json.Unmarshal(content, &msg))
	return msg
}

func errorCode(msg map[string]any) float64 {
	e, _ := msg["error"].(map[string]any)
	code, _ := e["code"].(float64)
	return code
}

// rawPeer starts the component side of a document over one end of a pipe, & returns the other end to drive by hand.
func rawPeer(t *testing.T, start func(io.ReadWriteCloser) *doupjsonrpc.Conn) *raw {
	t.Helper()
	a, b := net.Pipe()
	conn := start(a)
	t.Cleanup(func() { _ = conn.Close(); _ = b.Close() })
	return &raw{t: t, conn: b, r: bufio.NewReader(b)}
}

// host implements the plugin document's imports, as the doup host would.
type host struct {
	logs chan string
}

func (h *host) HostVersion(context.Context) (string, error) { return "0.1.7", nil }

func (h *host) HostLog(ctx context.Context, p plugin.HostLogParams) error {
	meta, _ := doupjsonrpc.MetaFrom(ctx)
	h.logs <- fmt.Sprintf("%s %s %s", p.Level, p.Message, meta.Traceparent)
	return nil
}

// ecosystem implements the plugin document's exports, as an ecosystem plugin would.
type ecosystem struct {
	host plugin.Imports
	err  error
	meta chan doupjsonrpc.Meta
}

func (e *ecosystem) DiscoverDeps(ctx context.Context) (plugin.Dependencies, error) {
	if meta, ok := doupjsonrpc.MetaFrom(ctx); ok && e.meta != nil {
		e.meta <- meta
	}
	if err := e.host.HostLog(
		ctx,
		plugin.HostLogParams{Level: plugin.HostLogLevelInfo, Message: "discovering"},
	); err != nil {
		return nil, err
	}
	if e.err != nil {
		return nil, e.err
	}
	version, err := e.host.HostVersion(ctx)
	if err != nil {
		return nil, err
	}
	return plugin.Dependencies{{Name: "serde", CurrentVersion: "1.0.100", Occurrences: []plugin.Occurrence{
		{ManifestPath: "Cargo.toml", CurrentVersion: "1.0.100", LockPath: doupjsonrpc.Ptr("Cargo.lock")},
	}, Registry: doupjsonrpc.Ptr("host " + version)}}, nil
}

// pluginPair connects a plugin's component side to a host's peer side, over a pipe.
func pluginPair(t *testing.T, e *ecosystem) (*plugin.ExportsClient, *host) {
	t.Helper()
	h := &host{logs: make(chan string, 10)}
	a, b := net.Pipe()
	component := plugin.NewComponent(a, func(imports plugin.Imports) plugin.Exports {
		e.host = imports
		return e
	})
	var exports *plugin.ExportsClient
	peer := plugin.NewPeer(b, func(client *plugin.ExportsClient) plugin.Imports {
		exports = client
		return h
	})
	t.Cleanup(func() { _ = component.Close(); _ = peer.Close() })
	return exports, h
}

// callsComponent implements the calls document's exports.
type callsComponent struct {
	peer   calls.Imports
	mu     sync.Mutex
	events []string
	ran    chan string
}

func (c *callsComponent) Add(_ context.Context, p calls.AddParams) (int64, error) {
	return p.A + p.B, nil
}

func (c *callsComponent) Count(context.Context) (int64, error) { return 42, nil }

func (c *callsComponent) Concat(_ context.Context, p calls.ConcatParams) (string, error) {
	b := ""
	if p.B != nil {
		b = *p.B
	}
	return p.A + b, nil
}

func (c *callsComponent) ReadFile(_ context.Context, p calls.ReadFileParams) (string, error) {
	c.ran <- "readFile " + p.Path
	switch p.Path {
	case "missing":
		return "", calls.ErrNotFound.WithData(map[string]string{"path": p.Path})
	case "huge":
		return "", calls.ErrReadFile2000
	case "full":
		return "", errors.New("disk full")
	}
	return "content of " + p.Path, nil
}

func (c *callsComponent) Ping(ctx context.Context, p calls.ExportPingParams) (string, error) {
	pong, err := c.peer.Ping(ctx, calls.ImportPingParams{Message: "back at you: " + p.Message})
	return "pong: " + p.Message + " (" + pong + ")", err
}

func (c *callsComponent) HostInfo(ctx context.Context) (string, error) {
	version, err := c.peer.HostVersion(ctx)
	return "host " + version, err
}

func (c *callsComponent) Wait(ctx context.Context, p calls.WaitParams) (int64, error) {
	select {
	case <-time.After(time.Duration(p.Ms) * time.Millisecond):
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	return p.Ms, nil
}

func (c *callsComponent) Event(_ context.Context, p calls.EventParams) error {
	c.mu.Lock()
	c.events = append(c.events, p.Name)
	c.mu.Unlock()
	c.ran <- "event " + p.Name
	return nil
}

// callsPeer implements the calls document's imports.
type callsPeer struct {
	ran chan string
}

func (p *callsPeer) Ping(_ context.Context, params calls.ImportPingParams) (string, error) {
	return "pong: " + params.Message, nil
}

func (p *callsPeer) HostVersion(context.Context) (string, error) { return "1.2.3", nil }

func (p *callsPeer) HostLog(_ context.Context, params calls.HostLogParams) error {
	p.ran <- "host.log " + params.Message
	return nil
}

// callsPair connects the calls document's two sides over a pipe.
func callsPair(t *testing.T) (*calls.ExportsClient, *doupjsonrpc.Conn, *doupjsonrpc.Conn, *callsComponent) {
	t.Helper()
	c := &callsComponent{ran: make(chan string, 10)}
	a, b := net.Pipe()
	component := calls.NewComponent(a, func(imports calls.Imports) calls.Exports {
		c.peer = imports
		return c
	})
	var exports *calls.ExportsClient
	peer := calls.NewPeer(b, func(client *calls.ExportsClient) calls.Imports {
		exports = client
		return &callsPeer{ran: make(chan string, 10)}
	})
	t.Cleanup(func() { _ = component.Close(); _ = peer.Close() })
	return exports, component, peer, c
}
