package src

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chunkReader returns at most size bytes per Read, so matches are split across chunks.
type chunkReader struct {
	data []byte
	size int
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if len(c.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p[:min(len(p), c.size)], c.data)
	c.data = c.data[n:]
	return n, nil
}

// replaceWhole is the reference: leftmost-longest replacement of the whole body at once.
func replaceWhole(body []byte, pairs [][2]string) []byte {
	var out []byte
	for i := 0; i < len(body); {
		best := -1
		for k, pair := range pairs {
			if pair[0] != "" && bytes.HasPrefix(body[i:], []byte(pair[0])) &&
				(best < 0 || len(pair[0]) > len(pairs[best][0])) {
				best = k
			}
		}
		if best < 0 {
			out = append(out, body[i])
			i++
			continue
		}
		out = append(out, pairs[best][1]...)
		i += len(pairs[best][0])
	}
	return out
}

func replaceStream(t *testing.T, body []byte, chunk int, pairs [][2]string) []byte {
	t.Helper()
	streamPairs := make([]streamPair, len(pairs))
	for i, pair := range pairs {
		streamPairs[i] = staticPair(pair[0], pair[1])
	}
	out, err := io.ReadAll(newStreamReplacer(&chunkReader{data: body, size: chunk}, streamPairs))
	require.NoError(t, err)
	return out
}

// ADR-0013's Confirmation: streaming matches whole body replacement, for random bodies read in several chunk sizes,
// with matches split across chunks & overlapping strings.
func TestStreamingMatchesWholeBodyReplacement(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	pairs := [][2]string{{"abcab", "X"}, {"abc", "YY"}, {"bca", ""}, {"cc", "LONGER_THAN_IT_WAS"}, {"a", "a"}}
	for range 2000 {
		body := make([]byte, rng.IntN(300))
		for i := range body {
			body[i] = "abcd"[rng.IntN(4)]
		}
		want := replaceWhole(body, pairs)
		for _, chunk := range []int{1, 2, 3, 7, 64} {
			assert.Equal(t, string(want), string(replaceStream(t, body, chunk, pairs)), "chunk %d of %q", chunk, body)
		}
	}
}

// Scenario: Split across chunks
func TestStreamingFindsAMatchSplitAcrossChunks(t *testing.T) {
	body := []byte(strings.Repeat("x", streamChunk-3) + "SECRET" + strings.Repeat("y", 10))
	out := replaceStream(t, body, streamChunk, [][2]string{{"SECRET", "PLACEHOLDER"}})
	assert.Equal(t, strings.Repeat("x", streamChunk-3)+"PLACEHOLDER"+strings.Repeat("y", 10), string(out))
}

func TestStreamingResolvesValuesLazily(t *testing.T) {
	calls := 0
	matched := 0
	pair := streamPair{
		from:    []byte("P"),
		to:      func() ([]byte, error) { calls++; return []byte("V"), nil },
		matched: func() { matched++ },
	}
	out, err := io.ReadAll(newStreamReplacer(strings.NewReader("no match"), []streamPair{pair}))
	require.NoError(t, err)
	assert.Equal(t, "no match", string(out))
	assert.Zero(t, calls)

	replacer := newStreamReplacer(strings.NewReader("aPbP"), []streamPair{pair})
	out, err = io.ReadAll(replacer)
	require.NoError(t, err)
	assert.Equal(t, "aVbV", string(out))
	assert.Equal(t, 1, calls)
	assert.Equal(t, 2, matched)
	assert.Equal(t, 2, replacer.Count())

	failing := streamPair{from: []byte("P"), to: func() ([]byte, error) { return nil, errors.New("no token") }}
	_, err = io.ReadAll(newStreamReplacer(strings.NewReader("aP"), []streamPair{failing}))
	assert.EqualError(t, err, "no token")
}

func TestStreamingHoldsOneChunkPlusTheLongestMatch(t *testing.T) {
	from := strings.Repeat("z", 100)
	replacer := newStreamReplacer(&chunkReader{data: bytes.Repeat([]byte("a"), 10*streamChunk), size: streamChunk},
		[]streamPair{staticPair(from, "")})
	buf := make([]byte, 1)
	for {
		_, err := replacer.Read(buf)
		if err != nil {
			break
		}
		assert.LessOrEqual(t, cap(replacer.buf), streamChunk+len(from))
	}
}
