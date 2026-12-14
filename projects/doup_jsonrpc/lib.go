// Package doupjsonrpc is the runtime of the Go bindings doup_bindgen generates: a bidirectional JSON-RPC 2.0
// connection speaking the extended OpenRPC standard's `stdio` + `content-length` + `json` protocol. It is used through
// generated bindings, which declare their methods in a Table. See README.md.
package doupjsonrpc

import (
	"context"
	"encoding/json"
	"io"

	"github.com/brad-jones/doup-openspec/projects/doup_jsonrpc/src"
)

// GeneratedCodeVersion1 is referenced by code generated for this version of the runtime, so bindings & a runtime
// that don't match fail to build.
const GeneratedCodeVersion1 = src.GeneratedCodeVersion1

// The error codes JSON-RPC 2.0 defines.
const (
	CodeParseError     = src.CodeParseError
	CodeInvalidRequest = src.CodeInvalidRequest
	CodeMethodNotFound = src.CodeMethodNotFound
	CodeInvalidParams  = src.CodeInvalidParams
	CodeInternalError  = src.CodeInternalError
)

// The kinds of method.
const (
	Request      = src.Request
	Notification = src.Notification
)

// The ways a method accepts its params.
const (
	Either     = src.Either
	ByName     = src.ByName
	ByPosition = src.ByPosition
)

// ErrClosed is returned by calls made on, or still waiting when, a connection ends. It wraps the reason the connection
// ended.
var ErrClosed = src.ErrClosed

type (
	Conn           = src.Conn
	Option         = src.Option
	Table          = src.Table
	Method         = src.Method
	Kind           = src.Kind
	ParamStructure = src.ParamStructure
	Error          = src.Error
	ProtocolError  = src.ProtocolError
	Meta           = src.Meta
	Positional     = src.Positional
)

// NewConn starts a connection over stream, handling incoming calls, each in its own goroutine, from the table that
// newTable returns. newTable is called with the connection before it starts reading, so the handlers it builds can make
// calls on it, but newTable itself must not.
func NewConn(stream io.ReadWriteCloser, newTable func(*Conn) *Table, opts ...Option) *Conn {
	return src.NewConn(stream, newTable, opts...)
}

// WithErrorHandler is called with the error of a notification handler that fails, as a notification is never
// answered. By default the error is written to stderr.
func WithErrorHandler(f func(method string, err error)) Option { return src.WithErrorHandler(f) }

// Stdio is the process's standard input & output as one stream, for a component served by its peer over stdio.
func Stdio() io.ReadWriteCloser { return src.Stdio() }

// MetaFrom returns the `_meta` in ctx: in a handler, the `_meta` of the call being handled.
func MetaFrom(ctx context.Context) (Meta, bool) { return src.MetaFrom(ctx) }

// WithMeta returns a ctx whose calls carry m as their `_meta`, when they pass params by name.
func WithMeta(ctx context.Context, m Meta) context.Context { return src.WithMeta(ctx, m) }

// DecodeParams decodes a method's params into v, failing with an *Error with code -32602 (Invalid params).
func DecodeParams(params json.RawMessage, v any) error { return src.DecodeParams(params, v) }

// Ptr returns a pointer to v, for optional values in generated types.
func Ptr[T any](v T) *T { return src.Ptr(v) }
