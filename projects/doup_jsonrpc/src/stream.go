package src

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
)

// objectStream reads & writes JSON-RPC messages with content-length framing, as SPEC.md defines it. Before a message
// reaches jsonrpc2, it is guarded: content jsonrpc2 can't handle, eg: a batch or something that isn't JSON, is answered
// with an error response right away, & the stream reads on, rather than letting jsonrpc2 close the connection.
type objectStream struct {
	rwc io.ReadWriteCloser
	r   *bufio.Reader
	// wmu is held for every write, so the guard's answers never interleave with jsonrpc2's messages.
	wmu sync.Mutex

	errMu sync.Mutex
	err   error // why reading stopped
}

func newObjectStream(rwc io.ReadWriteCloser) *objectStream {
	return &objectStream{rwc: rwc, r: bufio.NewReader(rwc)}
}

// WriteObject writes obj as one framed message.
func (s *objectStream) WriteObject(obj any) error {
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return s.writeFrame(data)
}

func (s *objectStream) writeFrame(content []byte) error {
	var buf bytes.Buffer
	buf.Grow(len(content) + 32)
	buf.WriteString("Content-Length: ")
	buf.WriteString(strconv.Itoa(len(content)))
	buf.WriteString("\r\n\r\n")
	buf.Write(content)
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_, err := s.rwc.Write(buf.Bytes())
	return err
}

// ReadObject reads the next message jsonrpc2 can handle into v, answering & skipping any it can't.
func (s *objectStream) ReadObject(v any) error {
	for {
		content, err := s.readFrame()
		if err != nil {
			s.setErr(err)
			return err
		}
		answer, ok := guard(content)
		if ok {
			if err := json.Unmarshal(content, v); err == nil {
				return nil
			}
			answer = errorResponse(CodeInvalidRequest, "invalid request: not a JSON-RPC 2.0 request or response")
		}
		if answer != nil {
			_ = s.writeFrame(answer) // A broken stream fails the next read.
		}
	}
}

func (s *objectStream) Close() error { return s.rwc.Close() }

func (s *objectStream) setErr(err error) {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	if s.err == nil {
		s.err = err
	}
}

// readErr is why reading stopped, or nil while it hasn't.
func (s *objectStream) readErr() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.err
}

// readFrame reads one message's content. It returns io.EOF when the stream ends between messages, & a *ProtocolError
// for broken framing.
func (s *objectStream) readFrame() ([]byte, error) {
	length := -1
	for first := true; ; first = false {
		line, err := s.r.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) && first && line == "" {
				return nil, io.EOF
			}
			if errors.Is(err, io.EOF) {
				return nil, &ProtocolError{Reason: "the stream ended inside a message's header part"}
			}
			return nil, err
		}
		if !strings.HasSuffix(line, "\r\n") {
			return nil, &ProtocolError{Reason: fmt.Sprintf("header field %q doesn't end in \\r\\n", line)}
		}
		line = strings.TrimSuffix(line, "\r\n")
		if line == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, &ProtocolError{Reason: fmt.Sprintf("header field %q has no name", line)}
		}
		if !strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 31)
		if err != nil {
			return nil, &ProtocolError{Reason: fmt.Sprintf("invalid Content-Length %q", strings.TrimSpace(value))}
		}
		length = int(n)
	}
	if length < 0 {
		return nil, &ProtocolError{Reason: "a message's header part has no Content-Length"}
	}
	// The content is read as it arrives, rather than allocated up front, so a huge Content-Length can't exhaust
	// memory before the bytes exist.
	var content bytes.Buffer
	if _, err := io.CopyN(&content, s.r, int64(length)); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, &ProtocolError{Reason: fmt.Sprintf("the stream ended inside a message's content, after %d of "+
				"%d bytes", content.Len(), length)}
		}
		return nil, err
	}
	return content.Bytes(), nil
}

// Stdio is the process's standard input & output as one stream, for a component served by its peer over stdio.
// Closing it closes both.
func Stdio() io.ReadWriteCloser { return stdio{} }

type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return errors.Join(os.Stdin.Close(), os.Stdout.Close()) }
