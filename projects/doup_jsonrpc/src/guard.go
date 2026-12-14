package src

import (
	"bytes"
	"encoding/json"
)

// guard decides what to do with a message's content before jsonrpc2 sees it. It returns ok for a well-formed request,
// notification or response, which jsonrpc2 handles. Otherwise it returns the error response to answer with, or nil to
// drop the message unanswered, eg: a response whose id is null, which answers no call.
//
// jsonrpc2 closes the connection on content it can't classify, & SPEC.md wants an error response with a null id & the
// connection kept instead: -32700 for content that isn't JSON, & -32600 for a batch or JSON that isn't a JSON-RPC 2.0
// message.
func guard(content []byte) (answer []byte, ok bool) {
	if !json.Valid(content) {
		return errorResponse(CodeParseError, "parse error: the message is not valid JSON"), false
	}
	trimmed := bytes.TrimLeft(content, " \t\r\n")
	if len(trimmed) > 0 && trimmed[0] == '[' {
		return errorResponse(CodeInvalidRequest, "invalid request: batches are not supported"), false
	}
	var msg map[string]json.RawMessage
	if err := json.Unmarshal(content, &msg); err != nil || msg == nil {
		return errorResponse(CodeInvalidRequest, "invalid request: a message must be a JSON object"), false
	}
	var version string
	if json.Unmarshal(msg["jsonrpc"], &version) != nil || version != "2.0" {
		return errorResponse(CodeInvalidRequest, `invalid request: "jsonrpc" must be "2.0"`), false
	}

	method, isRequest := msg["method"]
	_, hasResult := msg["result"]
	errValue, hasError := msg["error"]
	id, hasID := msg["id"]

	if isRequest {
		var name string
		switch {
		case hasResult || hasError:
			return invalid("a message can't be both a request & a response")
		case json.Unmarshal(method, &name) != nil:
			return invalid(`"method" must be a string`)
		case hasID && !validID(id):
			return invalid(`"id" must be a string or a non-negative integer`)
		}
		if params, ok := msg["params"]; ok {
			p := bytes.TrimLeft(params, " \t\r\n")
			if len(p) == 0 || (p[0] != '{' && p[0] != '[') {
				return invalid(`"params" must be an object or an array`)
			}
		}
		return nil, true
	}

	if hasResult == hasError {
		return invalid(`a response must have one of "result" or "error"`)
	}
	if !hasID {
		return invalid(`a response must have an "id"`)
	}
	if string(bytes.TrimSpace(id)) == "null" {
		return nil, false // The answer to a message the other side couldn't read, which matches no call.
	}
	if !validID(id) {
		return invalid(`"id" must be a string or a non-negative integer`)
	}
	if hasError {
		var e struct {
			Code    *json.Number `json:"code"`
			Message *string      `json:"message"`
		}
		if json.Unmarshal(errValue, &e) != nil || e.Code == nil || e.Message == nil {
			return invalid(`a response's "error" must be an object with a "code" & a "message"`)
		}
		if _, err := e.Code.Int64(); err != nil {
			return invalid(`an error's "code" must be an integer`)
		}
	}
	return nil, true
}

// validID is whether an id is one jsonrpc2 can read: a string, or an integer from 0 to the largest int64.
func validID(id json.RawMessage) bool {
	if string(bytes.TrimSpace(id)) == "null" {
		return false
	}
	var s string
	if json.Unmarshal(id, &s) == nil {
		return true
	}
	var n json.Number
	if json.Unmarshal(id, &n) != nil {
		return false
	}
	i, err := n.Int64()
	return err == nil && i >= 0
}

func invalid(reason string) ([]byte, bool) {
	return errorResponse(CodeInvalidRequest, "invalid request: "+reason), false
}

// errorResponse is an error response with a null id, for a message whose id can't be known.
func errorResponse(code int64, message string) []byte {
	b, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      nil,
		"error":   map[string]any{"code": code, "message": message},
	})
	return b
}
