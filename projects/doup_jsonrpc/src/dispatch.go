package src

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sourcegraph/jsonrpc2"
)

// Kind is whether a method is a request, which is answered, or a notification, which never is.
type Kind int

const (
	Request Kind = iota + 1
	Notification
)

// ParamStructure is how a method accepts its params.
type ParamStructure int

const (
	Either ParamStructure = iota
	ByName
	ByPosition
)

// Method is one method a side handles, as generated bindings declare it.
type Method struct {
	Name           string
	Kind           Kind
	ParamStructure ParamStructure
	// Params are the names of the method's params, in order.
	Params []string
	// Required are the names of its required params.
	Required []string
	// Call decodes the params, a JSON object keyed by param name, & calls the handler, returning the result to answer a
	// request with. Decoding failures should be returned as they come from DecodeParams.
	Call func(ctx context.Context, params json.RawMessage) (any, error)
}

// Table is every method a side handles, as generated bindings declare them.
type Table struct {
	Methods []Method
	// Discover is whether the side answers `rpc.discover`, with Document.
	Discover bool
	// Document is the interface's document as JSON.
	Document string
}

// dispatcher handles the incoming calls of a connection, from a Table.
type dispatcher struct {
	methods  map[string]*Method
	discover bool
	document json.RawMessage
	onError  func(method string, err error)
}

func newDispatcher(t *Table, onError func(string, error)) *dispatcher {
	d := &dispatcher{methods: map[string]*Method{}, onError: onError}
	if t != nil {
		for i := range t.Methods {
			d.methods[t.Methods[i].Name] = &t.Methods[i]
		}
		d.discover = t.Discover
		d.document = json.RawMessage(t.Document)
	}
	return d
}

func (d *dispatcher) Handle(ctx context.Context, conn *jsonrpc2.Conn, req *jsonrpc2.Request) {
	result, err := d.handle(ctx, req)
	if req.Notif {
		if err != nil && !errors.Is(err, errIgnore) {
			d.onError(req.Method, err)
		}
		return
	}
	if err != nil {
		var rpcErr *Error
		if !errors.As(err, &rpcErr) {
			rpcErr = &Error{Code: CodeInternalError, Message: err.Error()}
		}
		_ = conn.ReplyWithError(ctx, req.ID, toRPCError(rpcErr))
		return
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		_ = conn.ReplyWithError(ctx, req.ID, toRPCError(&Error{
			Code: CodeInternalError, Message: "the result could not be encoded: " + err.Error(),
		}))
		return
	}
	_ = conn.Reply(ctx, req.ID, json.RawMessage(encoded))
}

// errIgnore marks a notification that is ignored, rather than handled & failed.
var errIgnore = errors.New("ignored")

func (d *dispatcher) handle(ctx context.Context, req *jsonrpc2.Request) (result any, err error) {
	if req.Method == "rpc.discover" && d.discover {
		if req.Notif {
			return nil, errIgnore
		}
		return d.document, nil
	}
	m, ok := d.methods[req.Method]
	if !ok {
		if req.Notif {
			return nil, errIgnore
		}
		return nil, &Error{Code: CodeMethodNotFound, Message: fmt.Sprintf("method not found: %s", req.Method)}
	}
	if m.Kind == Notification && !req.Notif {
		return nil, &Error{
			Code:    CodeInvalidRequest,
			Message: fmt.Sprintf("invalid request: %s is a notification, so must not have an id", req.Method),
		}
	}
	if m.Kind == Request && req.Notif {
		return nil, errIgnore
	}

	params, meta, err := namedParams(m, req.Params)
	if err != nil {
		if req.Notif {
			return nil, errIgnore
		}
		return nil, err
	}
	if meta != nil {
		ctx = withReceivedMeta(ctx, *meta)
	}

	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the %s handler panicked: %v", m.Name, r)
		}
	}()
	result, err = m.Call(ctx, params)
	var rpcErr *Error
	if req.Notif && errors.As(err, &rpcErr) && rpcErr.Code == CodeInvalidParams {
		return nil, errIgnore
	}
	return result, err
}

// namedParams turns a call's params into a JSON object keyed by param name, splitting out any `_meta`, & checks the
// call passes them the way the method accepts & has every required param.
func namedParams(m *Method, raw *json.RawMessage) (json.RawMessage, *Meta, error) {
	obj := map[string]json.RawMessage{}
	var meta *Meta
	if raw != nil {
		var positional []json.RawMessage
		switch {
		case json.Unmarshal(*raw, &positional) == nil && positional != nil:
			if m.ParamStructure == ByName {
				return nil, nil, invalidParams("%s takes its params by name, as an object", m.Name)
			}
			if len(positional) > len(m.Params) {
				return nil, nil, invalidParams("%s takes at most %d params, got %d", m.Name, len(m.Params), len(positional))
			}
			for i, v := range positional {
				obj[m.Params[i]] = v
			}
		case json.Unmarshal(*raw, &obj) == nil && obj != nil:
			if m.ParamStructure == ByPosition {
				return nil, nil, invalidParams("%s takes its params by position, as an array", m.Name)
			}
			if v, ok := obj["_meta"]; ok {
				delete(obj, "_meta")
				var received Meta
				if json.Unmarshal(v, &received) == nil {
					meta = &received
				}
			}
		default:
			return nil, nil, invalidParams("params must be an object or an array")
		}
	}
	for _, name := range m.Required {
		if _, ok := obj[name]; !ok {
			return nil, nil, invalidParams("%s requires the param %q", m.Name, name)
		}
	}
	params, err := json.Marshal(obj)
	return params, meta, err
}

func invalidParams(format string, args ...any) *Error {
	return &Error{Code: CodeInvalidParams, Message: "invalid params: " + fmt.Sprintf(format, args...)}
}
