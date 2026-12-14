package src

import (
	"bytes"
	"io"
)

// streamChunk is how much of a body a streamReplacer reads at once.
const streamChunk = 32 * 1024

// streamPair swaps from for to. to is resolved the first time from is found, so a value that has to be fetched (eg:
// a minted OIDC token) is only fetched when used.
type streamPair struct {
	from []byte
	to   func() ([]byte, error)
	// matched is called on each match, eg: to note which secret was used. Optional.
	matched func()
}

// staticPair swaps from for to.
func staticPair(from, to string) streamPair {
	value := []byte(to)
	return streamPair{from: []byte(from), to: func() ([]byte, error) { return value, nil }}
}

// streamReplacer replaces a fixed set of strings in a body as it streams, in bounded memory: it holds at most one
// chunk read from the body plus the longest string searched for, less one byte. Everything before the last possible
// partial match is passed on, the rest is carried until more is read. Matches are leftmost-longest, so where strings
// overlap the result is the same as replacing the whole body at once.
type streamReplacer struct {
	src     io.Reader
	pairs   []streamPair
	longest int
	values  [][]byte
	// next caches where each pair is next found in buf, -1 when it isn't, -2 when not yet searched.
	next  []int
	buf   []byte
	out   []byte
	err   error
	count int
}

// newStreamReplacer replaces pairs in src. Pairs with an empty from are ignored.
func newStreamReplacer(src io.Reader, pairs []streamPair) *streamReplacer {
	r := &streamReplacer{src: src}
	for _, pair := range pairs {
		if len(pair.from) == 0 {
			continue
		}
		r.pairs = append(r.pairs, pair)
		r.longest = max(r.longest, len(pair.from))
	}
	r.values = make([][]byte, len(r.pairs))
	r.next = make([]int, len(r.pairs))
	return r
}

// Count is how many replacements have been made so far.
func (r *streamReplacer) Count() int {
	return r.count
}

func (r *streamReplacer) Read(p []byte) (int, error) {
	if len(r.pairs) == 0 {
		return r.src.Read(p)
	}
	for len(r.out) == 0 && r.err == nil {
		start := len(r.buf)
		if cap(r.buf)-start < streamChunk {
			grown := make([]byte, start, start+streamChunk+r.longest)
			copy(grown, r.buf)
			r.buf = grown
		}
		n, err := r.src.Read(r.buf[start : start+streamChunk])
		r.buf = r.buf[:start+n]
		if err != nil {
			r.err = err
		}
		if perr := r.process(err != nil); perr != nil {
			r.err = perr
		}
	}
	if len(r.out) > 0 {
		n := copy(p, r.out)
		r.out = r.out[n:]
		return n, nil
	}
	return 0, r.err
}

// process replaces what it can in buf, moving it to out, & carries the rest. When final, buf is replaced to its end.
func (r *streamReplacer) process(final bool) error {
	safe := len(r.buf)
	if !final {
		safe = max(len(r.buf)-(r.longest-1), 0)
	}
	for i := range r.next {
		r.next[i] = -2
	}
	pos := 0
	for pos < safe {
		at, k := r.find(pos)
		if at < 0 || at >= safe {
			r.out = append(r.out, r.buf[pos:safe]...)
			pos = safe
			break
		}
		r.out = append(r.out, r.buf[pos:at]...)
		pair := r.pairs[k]
		if r.values[k] == nil {
			to, err := pair.to()
			if err != nil {
				return err
			}
			r.values[k] = to
		}
		r.out = append(r.out, r.values[k]...)
		r.count++
		if pair.matched != nil {
			pair.matched()
		}
		pos = at + len(pair.from)
	}
	r.buf = r.buf[:copy(r.buf, r.buf[pos:])]
	return nil
}

// find is where the leftmost-longest match at or after pos starts & which pair it is, -1 when there is none.
func (r *streamReplacer) find(pos int) (int, int) {
	best, which := -1, -1
	for k, pair := range r.pairs {
		at := r.next[k]
		if at == -2 || (at >= 0 && at < pos) {
			at = -1
			if i := bytes.Index(r.buf[pos:], pair.from); i >= 0 {
				at = pos + i
			}
			r.next[k] = at
		}
		if at < 0 {
			continue
		}
		if best < 0 || at < best || (at == best && len(pair.from) > len(r.pairs[which].from)) {
			best, which = at, k
		}
	}
	return best, which
}
