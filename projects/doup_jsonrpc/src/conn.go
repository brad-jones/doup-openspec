package src

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"sync"

	"github.com/sourcegraph/jsonrpc2"
)

// GeneratedCodeVersion1 is referenced by code generated for this version of the runtime, so bindings & a runtime
// that don't match fail to build.
const GeneratedCodeVersion1 = true

// Ptr returns a pointer to v, for optional values in generated types.
func Ptr[T any](v T) *T { return &v }

// Conn is one side of a bidirectional JSON-RPC connection: it handles the calls the other side makes, from a Table,
// & makes calls to the other side.
type Conn struct {
	// rpc is set once jsonrpc2 has started reading, which handlers may already be running by, so it is only read
	// through jsonrpc, after ready is closed.
	rpc    *jsonrpc2.Conn
	ready  chan struct{}
	stream *objectStream

	mu     sync.Mutex
	closed bool // Close was called
}

// Option configures a Conn.
type Option func(*options)

type options struct {
	onError func(method string, err error)
}

// WithErrorHandler is called with the error of a notification handler that fails, as a notification is never
// answered. By default the error is written to stderr.
func WithErrorHandler(f func(method string, err error)) Option {
	return func(o *options) { o.onError = f }
}

func defaultErrorHandler(method string, err error) {
	fmt.Fprintf(os.Stderr, "doupjsonrpc: the %s notification handler failed: %v\n", method, err)
}

// NewConn starts a connection over stream, handling incoming calls, each in its own goroutine, from the table that
// newTable returns. newTable is called with the connection before it starts reading, so the handlers it builds can make
// calls on it, but newTable itself must not. Generated bindings call NewConn; see NewComponent & NewPeer in them.
func NewConn(stream io.ReadWriteCloser, newTable func(*Conn) *Table, opts ...Option) *Conn {
	o := options{onError: defaultErrorHandler}
	for _, opt := range opts {
		opt(&o)
	}
	c := &Conn{stream: newObjectStream(stream), ready: make(chan struct{})}
	var table *Table
	if newTable != nil {
		table = newTable(c)
	}
	c.rpc = jsonrpc2.NewConn(
		context.Background(),
		c.stream,
		jsonrpc2.AsyncHandler(newDispatcher(table, o.onError)),
		// jsonrpc2 would log late responses & protocol errors to stderr. Err() reports why the connection ended.
		jsonrpc2.SetLogger(log.New(io.Discard, "", 0)),
	)
	close(c.ready)
	return c
}

// jsonrpc is the underlying jsonrpc2 connection, once NewConn has made it.
func (c *Conn) jsonrpc() *jsonrpc2.Conn {
	<-c.ready
	return c.rpc
}

// Call calls method with params, waiting for its result, which is decoded into result unless it is nil. params is nil
// for none, a Positional to pass them by position, or else a value encoded as a JSON object to pass them by name. A
// call passing params by name carries the `_meta` from ctx, see WithMeta.
//
// Cancelling ctx stops waiting, & the call fails with ctx's error. A response arriving later is ignored. The call fails
// with an error wrapping ErrClosed when the connection ends first, & with an *Error when the other side answers with
// one.
func (c *Conn) Call(ctx context.Context, method string, params, result any) error {
	raw, err := encodeParams(ctx, params)
	if err != nil {
		return fmt.Errorf("encode the params of %s: %w", method, err)
	}
	var p any // An untyped nil, so a call without params has no params member.
	if raw != nil {
		p = raw
	}
	err = c.jsonrpc().Call(ctx, method, p, result)
	return c.callError(method, err)
}

// Notify sends a notification of method with params (see Call), returning once it is sent.
func (c *Conn) Notify(ctx context.Context, method string, params any) error {
	raw, err := encodeParams(ctx, params)
	if err != nil {
		return fmt.Errorf("encode the params of %s: %w", method, err)
	}
	var p any
	if raw != nil {
		p = raw
	}
	return c.callError(method, c.jsonrpc().Notify(ctx, method, p))
}

func (c *Conn) callError(method string, err error) error {
	var rpcErr *jsonrpc2.Error
	var syntax *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &rpcErr):
		return fromRPCError(rpcErr)
	case errors.Is(err, jsonrpc2.ErrClosed):
		return closedError(c.reason())
	case errors.As(err, &syntax), errors.As(err, &typeErr):
		return fmt.Errorf("decode the result of %s: %w", method, err)
	}
	return err
}

// Done is closed when the connection ends.
func (c *Conn) Done() <-chan struct{} { return c.jsonrpc().DisconnectNotify() }

// Err is why the connection ended: ErrClosed when Close was called, io.EOF when the other side closed it, a
// *ProtocolError when it broke the framing, or the stream's own error. It is nil while the connection is open.
func (c *Conn) Err() error {
	select {
	case <-c.Done():
		return c.reason()
	default:
		return nil
	}
}

func (c *Conn) reason() error {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return ErrClosed
	}
	if err := c.stream.readErr(); err != nil {
		return err
	}
	return ErrClosed
}

// Close ends the connection & closes its stream. Calls still waiting fail, & handlers still running have their context
// cancelled.
func (c *Conn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrClosed
	}
	// A connection that already ended keeps the reason it ended for.
	c.closed = c.stream.readErr() == nil
	c.mu.Unlock()
	if err := c.jsonrpc().Close(); err != nil && !errors.Is(err, jsonrpc2.ErrClosed) {
		return err
	}
	return nil
}
