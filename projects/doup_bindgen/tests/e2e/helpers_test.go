package e2e

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/plugin"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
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
