package src

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWritesExactFraming(t *testing.T) {
	a, b := net.Pipe()
	defer func() { _ = a.Close() }()
	defer func() { _ = b.Close() }()
	content := strings.Repeat("x", 50)
	content = `"` + content + `"` // 52 bytes
	go func() { _ = newObjectStream(a).writeFrame([]byte(content)) }()
	buf := make([]byte, 100)
	n, err := io.ReadAtLeast(b, buf, len("Content-Length: 52\r\n\r\n")+52)
	require.NoError(t, err)
	assert.Equal(t, "Content-Length: 52\r\n\r\n"+content, string(buf[:n]))
}

func TestNonASCIIContentIsCountedInBytes(t *testing.T) {
	c, raw := newRaw(t, nil)
	go func() {
		_ = c.Notify(context.Background(), "host.log", map[string]string{"level": "info", "message": "café"})
	}()
	require.NoError(t, raw.conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	want := "Content-Length: 81\r\n\r\n" +
		`{"jsonrpc":"2.0","method":"host.log","params":{"level":"info","message":"café"}}`
	buf := make([]byte, len(want))
	_, err := io.ReadFull(raw.conn, buf)
	require.NoError(t, err)
	assert.Equal(t, want, string(buf))
}

func TestContentWithNewlinesIsReadWhole(t *testing.T) {
	_, raw := newRaw(t, testTable(newRecorder()))
	raw.send("{\n  \"jsonrpc\": \"2.0\",\n  \"method\": \"add\",\n  \"params\": [1, 2],\n  \"id\": 1\n}")
	assert.Equal(t, map[string]any{"jsonrpc": "2.0", "id": 1.0, "result": 3.0}, raw.read())
}

func TestExtraHeaderFieldsAreIgnored(t *testing.T) {
	_, raw := newRaw(t, testTable(newRecorder()))
	content := `{"jsonrpc":"2.0","method":"add","params":[1,2],"id":1}`
	raw.sendBytes("Content-Type: application/vscode-jsonrpc; charset=utf-8\r\nContent-Length: " +
		strconv.Itoa(len(content)) + "\r\n\r\n" + content)
	assert.Equal(t, 3.0, raw.read()["result"])
}

func TestBrokenFramingEndsTheConnection(t *testing.T) {
	for name, data := range map[string]string{
		"missing length":         "Content-Type: application/json\r\n\r\n{}",
		"invalid length":         "Content-Length: abc\r\n\r\n{}",
		"bare newline":           "Content-Length: 2\n\n{}",
		"ends inside a message":  "Content-Length: 100\r\n\r\n{",
		"ends inside the header": "Content-Length: 10",
	} {
		t.Run(name, func(t *testing.T) {
			c, raw := newRaw(t, testTable(newRecorder()))
			raw.sendBytes(data)
			_ = raw.conn.Close()
			select {
			case <-c.Done():
			case <-time.After(5 * time.Second):
				t.Fatal("the connection didn't end")
			}
			var protocolErr *ProtocolError
			assert.True(t, errors.As(c.Err(), &protocolErr), "expected a *ProtocolError, got %v", c.Err())
		})
	}
}

func TestBatchesAreRejected(t *testing.T) {
	rec := newRecorder()
	_, raw := newRaw(t, testTable(rec))
	raw.send(`[{"jsonrpc":"2.0","method":"add","params":[1,2],"id":1},` +
		`{"jsonrpc":"2.0","method":"add","params":[3,4],"id":2}]`)
	msg := raw.read()
	assert.Equal(t, -32600.0, errorCode(msg))
	assert.Contains(t, msg, "id")
	assert.Nil(t, msg["id"])
	assert.Zero(t, rec.count(), "no request in a batch is handled")

	// The connection stays open.
	raw.send(`{"jsonrpc":"2.0","method":"add","params":[1,2],"id":3}`)
	assert.Equal(t, 3.0, raw.read()["result"])
}

func TestMalformedMessages(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		code    float64
	}{
		"not JSON":                {`{oops`, -32700},
		"truncated JSON":          {`{"jsonrpc":"2.0",`, -32700},
		"empty object":            {`{}`, -32600},
		"not an object":           {`"hello"`, -32600},
		"no jsonrpc member":       {`{"method":"add","params":[1,2],"id":1}`, -32600},
		"wrong jsonrpc version":   {`{"jsonrpc":"1.0","method":"add","params":[1,2],"id":1}`, -32600},
		"non-string method":       {`{"jsonrpc":"2.0","method":1,"id":1}`, -32600},
		"params not structured":   {`{"jsonrpc":"2.0","method":"add","params":"x","id":1}`, -32600},
		"null params":             {`{"jsonrpc":"2.0","method":"add","params":null,"id":1}`, -32600},
		"fractional id":           {`{"jsonrpc":"2.0","method":"add","params":[1,2],"id":1.5}`, -32600},
		"negative id":             {`{"jsonrpc":"2.0","method":"add","params":[1,2],"id":-1}`, -32600},
		"null id request":         {`{"jsonrpc":"2.0","method":"add","params":[1,2],"id":null}`, -32600},
		"request & response":      {`{"jsonrpc":"2.0","method":"add","result":1,"id":1}`, -32600},
		"result & error":          {`{"jsonrpc":"2.0","result":1,"error":{"code":1,"message":"x"},"id":1}`, -32600},
		"response without id":     {`{"jsonrpc":"2.0","result":1}`, -32600},
		"error without a message": {`{"jsonrpc":"2.0","error":{"code":1},"id":1}`, -32600},
	} {
		t.Run(name, func(t *testing.T) {
			_, raw := newRaw(t, testTable(newRecorder()))
			raw.send(tc.content)
			msg := raw.read()
			assert.Equal(t, tc.code, errorCode(msg), "%v", msg)
			assert.Nil(t, msg["id"])

			raw.send(`{"jsonrpc":"2.0","method":"add","params":[1,2],"id":7}`)
			assert.Equal(t, map[string]any{"jsonrpc": "2.0", "id": 7.0, "result": 3.0}, raw.read())
		})
	}
}

func TestAResponseWithANullIDIsIgnored(t *testing.T) {
	_, raw := newRaw(t, testTable(newRecorder()))
	raw.send(`{"jsonrpc":"2.0","error":{"code":-32700,"message":"parse error"},"id":null}`)
	raw.expectNothing()
}
