package src

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// rawPeer is the other end of a connection, reading & writing frames by hand.
type rawPeer struct {
	t      *testing.T
	conn   net.Conn
	stream *objectStream
}

// newRaw starts a Conn handling table over one end of a pipe, & returns it with the raw other end.
func newRaw(t *testing.T, table *Table, opts ...Option) (*Conn, *rawPeer) {
	t.Helper()
	a, b := net.Pipe()
	c := NewConn(a, static(table), opts...)
	t.Cleanup(func() { _ = c.Close(); _ = b.Close() })
	return c, &rawPeer{t: t, conn: b, stream: newObjectStream(b)}
}

func (p *rawPeer) sendBytes(data string) {
	p.t.Helper()
	require.NoError(p.t, p.conn.SetWriteDeadline(time.Now().Add(5*time.Second)))
	_, err := p.conn.Write([]byte(data))
	require.NoError(p.t, err)
}

func (p *rawPeer) send(content string) {
	p.t.Helper()
	p.sendBytes(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(content), content))
}

func (p *rawPeer) readContent() []byte {
	p.t.Helper()
	require.NoError(p.t, p.conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	content, err := p.stream.readFrame()
	require.NoError(p.t, err)
	return content
}

func (p *rawPeer) read() map[string]any {
	p.t.Helper()
	var msg map[string]any
	require.NoError(p.t, json.Unmarshal(p.readContent(), &msg))
	return msg
}

// expectNothing checks nothing is written to the raw peer for a short while.
func (p *rawPeer) expectNothing() {
	p.t.Helper()
	require.NoError(p.t, p.conn.SetReadDeadline(time.Now().Add(100*time.Millisecond)))
	buf := make([]byte, 1)
	n, err := p.conn.Read(buf)
	require.Zero(p.t, n, "expected nothing to be written")
	var timeout net.Error
	require.True(p.t, errors.As(err, &timeout) && timeout.Timeout(), "expected a timeout, got %v", err)
}

func errorCode(msg map[string]any) float64 {
	e, _ := msg["error"].(map[string]any)
	code, _ := e["code"].(float64)
	return code
}

// static is a table builder that ignores the connection.
func static(t *Table) func(*Conn) *Table {
	if t == nil {
		return nil
	}
	return func(*Conn) *Table { return t }
}

// pair connects two Conns over a pipe.
func pair(t *testing.T, aTable, bTable *Table, opts ...Option) (*Conn, *Conn) {
	t.Helper()
	x, y := net.Pipe()
	a, b := NewConn(x, static(aTable), opts...), NewConn(y, static(bTable), opts...)
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	return a, b
}

// recorder records the calls a test table's handlers get.
type recorder struct {
	mu    sync.Mutex
	calls []string
	ch    chan string
}

func newRecorder() *recorder { return &recorder{ch: make(chan string, 100)} }

func (r *recorder) record(s string) {
	r.mu.Lock()
	r.calls = append(r.calls, s)
	r.mu.Unlock()
	r.ch <- s
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

var errDeclared = &Error{Code: 1001, Message: "The workspace can't be read."}

type abParams struct {
	A int `json:"a"`
	B int `json:"b"`
}

// testTable is a table of methods covering each kind & param structure.
func testTable(rec *recorder) *Table {
	add := func(ctx context.Context, params json.RawMessage) (any, error) {
		var p abParams
		if err := DecodeParams(params, &p); err != nil {
			return nil, err
		}
		rec.record(fmt.Sprintf("add %d %d", p.A, p.B))
		return p.A + p.B, nil
	}
	return &Table{
		Discover: true,
		Document: `{"openrpc":"2.0.0-rc1"}`,
		Methods: []Method{
			{
				Name: "add", Kind: Request, ParamStructure: Either, Params: []string{"a", "b"},
				Required: []string{"a", "b"}, Call: add,
			},
			{
				Name: "addByName", Kind: Request, ParamStructure: ByName, Params: []string{"a", "b"},
				Required: []string{"a", "b"}, Call: add,
			},
			{
				Name: "addByPosition", Kind: Request, ParamStructure: ByPosition, Params: []string{"a", "b"},
				Required: []string{"a", "b"}, Call: add,
			},
			{
				Name: "readFile", Kind: Request, ParamStructure: ByName, Params: []string{"path"},
				Required: []string{"path"}, Call: func(ctx context.Context, params json.RawMessage) (any, error) {
					var p struct {
						Path string `json:"path"`
					}
					if err := DecodeParams(params, &p); err != nil {
						return nil, err
					}
					rec.record("readFile " + p.Path)
					return "content of " + p.Path, nil
				},
			},
			{Name: "version", Kind: Request, Call: func(ctx context.Context, params json.RawMessage) (any, error) {
				rec.record("version " + string(params))
				return "1.2.3", nil
			}},
			{
				Name: "log", Kind: Notification, ParamStructure: ByName, Params: []string{"message"},
				Required: []string{"message"}, Call: func(ctx context.Context, params json.RawMessage) (any, error) {
					var p struct {
						Message string `json:"message"`
					}
					if err := DecodeParams(params, &p); err != nil {
						return nil, err
					}
					m, _ := MetaFrom(ctx)
					rec.record("log " + p.Message + " " + m.Traceparent)
					if p.Message == "fail" {
						return nil, errors.New("log failed")
					}
					return nil, nil
				},
			},
			{Name: "failPlain", Kind: Request, Call: func(context.Context, json.RawMessage) (any, error) {
				return nil, errors.New("disk full")
			}},
			{Name: "failDeclared", Kind: Request, Call: func(context.Context, json.RawMessage) (any, error) {
				return nil, errDeclared.WithData(map[string]string{"path": "Cargo.toml"})
			}},
		},
	}
}
