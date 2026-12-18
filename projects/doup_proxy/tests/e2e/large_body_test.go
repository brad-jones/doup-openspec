package e2e

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brad-jones/doup-openspec/projects/doup_proxy/tests/internal/world"
)

const tokenA = "ghp_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// ADR-0013's Confirmation: a 1 GiB gzip encoded body, with secrets in it, is decoded & scrubbed in bounded memory.
// Scenario: Large body
func TestALargeBodyIsScrubbedInBoundedMemory(t *testing.T) {
	w := world.NewWorld(t, nil)
	// 1 MiB of text holding the secret, gzipped once & sent 1,024 times as one multi-member gzip stream.
	chunk := bytes.Repeat([]byte("lorem ipsum "+tokenA+" dolor sit amet\n"), (1<<20)/(len(tokenA)+29))
	var member bytes.Buffer
	writer := gzip.NewWriter(&member)
	_, _ = writer.Write(chunk)
	_ = writer.Close()
	const members = 1024
	port := w.Destination(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Encoding", "gzip")
		for range members {
			if _, err := rw.Write(member.Bytes()); err != nil {
				return
			}
		}
	}))
	placeholder := w.Open("a", world.Networks[0], nil, world.Secret("token", tokenA))["token"]

	var peak atomic.Uint64
	stop := make(chan struct{})
	var sampled sync.WaitGroup
	sampled.Go(func() {
		var stats runtime.MemStats
		for {
			runtime.ReadMemStats(&stats)
			peak.Store(max(peak.Load(), stats.HeapAlloc))
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	})

	resp := world.Must(w.ClientIn(world.Networks[0]).Get(fmt.Sprintf("https://api.example.com:%d/big", port)))
	reader := bufio.NewReaderSize(resp.Body, 64*1024)
	var total int64
	var placeholders, secrets int
	for {
		line, err := reader.ReadSlice('\n')
		total += int64(len(line))
		placeholders += bytes.Count(line, []byte(placeholder))
		secrets += bytes.Count(line, []byte(tokenA))
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
	}
	_ = resp.Body.Close()
	close(stop)
	sampled.Wait()

	assert.Equal(t, int64(len(chunk)*members), total)
	assert.Zero(t, secrets)
	assert.Equal(t, bytes.Count(chunk, []byte(tokenA))*members, placeholders)
	t.Logf("peak heap: %d MiB", peak.Load()>>20)
	assert.Less(t, peak.Load(), uint64(64<<20))
}
