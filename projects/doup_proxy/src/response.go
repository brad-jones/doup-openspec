package src

import (
	"io"
	"net/http"
	"strconv"
	"strings"
)

// SendError is why Session.Send sent nothing on. Reason never holds a secret.
type SendError struct {
	// Denied is whether the request isn't allowed, rather than sending it failed.
	Denied bool
	// Status is what the plugin should get, 502 when sending the request failed.
	Status int
	Reason string
	// Err is why sending the request failed, eg: ErrConnectTimeout or a *net.OpError.
	Err error
}

func (e *SendError) Error() string {
	return e.Reason
}

func (e *SendError) Unwrap() error {
	return e.Err
}

// Response is what the plugin gets instead of a response, see ErrorResponse.
func (e *SendError) Response() *http.Response {
	return ErrorResponse(e.Status, e.Reason)
}

func denied(status int, reason string) *SendError {
	return &SendError{Denied: true, Status: status, Reason: reason}
}

func failed(reason string, err error) *SendError {
	return &SendError{Status: http.StatusBadGateway, Reason: reason, Err: err}
}

// ErrorResponse is a text/plain response from the proxy itself, with the reason in its body & `X-Doup-Reason`. It has
// no Request, set it before writing it with http.Response.Write so a response to a HEAD is written without a body.
func ErrorResponse(status int, reason string) *http.Response {
	body := "doup proxy: " + reason + "\n"
	header := http.Header{"Content-Type": {"text/plain; charset=utf-8"}}
	if !strings.ContainsAny(reason, "\r\n") {
		header.Set("X-Doup-Reason", reason)
	}
	return &http.Response{
		Status:        strconv.Itoa(status) + " " + http.StatusText(status),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        header,
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}

var hopByHop = []string{
	"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authorization", "Proxy-Authenticate", "Te", "Trailer",
	"Transfer-Encoding", "Upgrade", "Expect",
}

// endToEnd is header without hop-by-hop headers, which are only meant for the connection they arrived on.
func endToEnd(header http.Header) http.Header {
	out := header.Clone()
	if out == nil {
		out = http.Header{}
	}
	for _, value := range header.Values("Connection") {
		for name := range strings.SplitSeq(value, ",") {
			if name = strings.TrimSpace(name); name != "" {
				out.Del(name)
			}
		}
	}
	for _, name := range hopByHop {
		out.Del(name)
	}
	return out
}
