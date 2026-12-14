package src

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sourcegraph/jsonrpc2"
)

// The error codes JSON-RPC 2.0 defines.
const (
	CodeParseError     = jsonrpc2.CodeParseError
	CodeInvalidRequest = jsonrpc2.CodeInvalidRequest
	CodeMethodNotFound = jsonrpc2.CodeMethodNotFound
	CodeInvalidParams  = jsonrpc2.CodeInvalidParams
	CodeInternalError  = jsonrpc2.CodeInternalError
)

// Error is a JSON-RPC error: what a handler returns to answer with a particular error, eg: one its method declares,
// & what a call returns when the other side answers with one.
type Error struct {
	Code    int64           `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string {
	if len(e.Data) > 0 {
		return fmt.Sprintf("jsonrpc error %d: %s (data: %s)", e.Code, e.Message, e.Data)
	}
	return fmt.Sprintf("jsonrpc error %d: %s", e.Code, e.Message)
}

// Is matches another *Error with the same code, so `errors.Is(err, ErrSomething)` recognises a declared error
// whatever its message or data.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t != nil && t.Code == e.Code
}

// WithData returns a copy of the error that carries data, encoded as JSON. It panics if data can't be encoded, as
// that is a bug in the caller.
func (e *Error) WithData(data any) *Error {
	b, err := json.Marshal(data)
	if err != nil {
		panic(fmt.Sprintf("doupjsonrpc: Error.WithData: %v", err))
	}
	return &Error{Code: e.Code, Message: e.Message, Data: b}
}

// ErrClosed is returned by calls made on, or still waiting when, a connection ends. It wraps the reason the connection
// ended, eg: io.EOF when the other side closed it, or a *ProtocolError.
var ErrClosed = errors.New("jsonrpc connection closed")

// ProtocolError is why a connection ended when the other side broke the framing, eg: a header part without a
// Content-Length, after which no message can be read.
type ProtocolError struct {
	Reason string
}

func (e *ProtocolError) Error() string { return "jsonrpc protocol error: " + e.Reason }

// closedError is the error for a call that failed as the connection ended for reason.
func closedError(reason error) error {
	if reason == nil || errors.Is(reason, ErrClosed) {
		return ErrClosed
	}
	return fmt.Errorf("%w: %w", ErrClosed, reason)
}

// DecodeParams decodes a method's params, a JSON object keyed by param name, into v. A failure is an *Error with code
// -32602 (Invalid params), so it is answered as one.
func DecodeParams(params json.RawMessage, v any) error {
	if err := json.Unmarshal(params, v); err != nil {
		return &Error{Code: CodeInvalidParams, Message: "invalid params: " + err.Error()}
	}
	return nil
}

func fromRPCError(e *jsonrpc2.Error) *Error {
	out := &Error{Code: e.Code, Message: e.Message}
	if e.Data != nil {
		out.Data = append(json.RawMessage(nil), *e.Data...)
	}
	return out
}

func toRPCError(e *Error) *jsonrpc2.Error {
	out := &jsonrpc2.Error{Code: e.Code, Message: e.Message}
	if len(e.Data) > 0 {
		data := append(json.RawMessage(nil), e.Data...)
		out.Data = &data
	}
	return out
}
