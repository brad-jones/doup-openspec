package src

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"sync"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

// decodableEncodings are the content encodings the proxy decodes, & asks secret hosts for.
var decodableEncodings = []string{"gzip", "deflate", "br", "zstd"}

// acceptEncoding is sent to secret hosts in place of a plugin's own Accept-Encoding.
const acceptEncoding = "gzip, deflate, br, zstd"

// UnsupportedEncodingError is a body in a content encoding the proxy can't decode.
type UnsupportedEncodingError struct {
	Encoding string
}

func (e *UnsupportedEncodingError) Error() string {
	return "the content encoding " + e.Encoding + " can't be decoded to swap secrets"
}

// contentEncoding is a body's single content encoding, lower case, empty for none or identity. Fails with an
// *UnsupportedEncodingError for one the proxy can't decode, or several.
func contentEncoding(values []string) (string, error) {
	var encodings []string
	for _, value := range values {
		for part := range strings.SplitSeq(value, ",") {
			if part = strings.ToLower(strings.TrimSpace(part)); part != "" && part != "identity" {
				encodings = append(encodings, part)
			}
		}
	}
	switch {
	case len(encodings) == 0:
		return "", nil
	case len(encodings) > 1:
		return "", &UnsupportedEncodingError{Encoding: strings.Join(encodings, ", ")}
	case encodings[0] == "x-gzip":
		return "gzip", nil
	}
	for _, known := range decodableEncodings {
		if encodings[0] == known {
			return known, nil
		}
	}
	return "", &UnsupportedEncodingError{Encoding: encodings[0]}
}

// lazyReader opens its reader on the first Read, so an empty body (eg: the response to a HEAD) is never decoded.
type lazyReader struct {
	open   func() (io.Reader, error)
	reader io.Reader
	err    error
}

func (l *lazyReader) Read(p []byte) (int, error) {
	if l.reader == nil && l.err == nil {
		l.reader, l.err = l.open()
		if l.err == nil && l.reader == nil {
			l.err = io.EOF
		}
	}
	if l.err != nil {
		return 0, l.err
	}
	return l.reader.Read(p)
}

// decode decodes body from encoding, see contentEncoding. The decoder is only made once there is something to
// decode, so an empty body (eg: the response to a HEAD) reads as empty.
func decode(body io.Reader, encoding string) io.Reader {
	if encoding == "" {
		return body
	}
	return &lazyReader{open: func() (io.Reader, error) {
		buffered := &peekReader{src: body}
		start, err := buffered.peek(2)
		if len(start) == 0 {
			if err = ignoreEOF(err); err != nil {
				return nil, err
			}
			return nil, io.EOF
		}
		switch encoding {
		case "gzip":
			return gzip.NewReader(buffered)
		case "deflate":
			// Meant to be zlib, but sometimes raw deflate.
			if len(start) == 2 && start[0]&0x0f == 8 && (uint16(start[0])<<8|uint16(start[1]))%31 == 0 {
				return zlib.NewReader(buffered)
			}
			return flate.NewReader(buffered), nil
		case "br":
			return brotli.NewReader(buffered), nil
		case "zstd":
			decoder, err := zstd.NewReader(buffered, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
			if err != nil {
				return nil, err
			}
			return decoder.IOReadCloser(), nil
		}
		return nil, &UnsupportedEncodingError{Encoding: encoding}
	}}
}

func ignoreEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// encode re-encodes what is written to it into w in encoding, for a request body that was decoded to swap its
// placeholders. Close flushes it, it doesn't close w.
func encode(w io.Writer, encoding string) (io.WriteCloser, error) {
	switch encoding {
	case "gzip":
		return gzip.NewWriter(w), nil
	case "deflate":
		return zlib.NewWriter(w), nil
	case "br":
		return brotli.NewWriter(w), nil
	case "zstd":
		return zstd.NewWriter(w, zstd.WithEncoderConcurrency(1))
	}
	return nopWriteCloser{w}, nil
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// reencode streams src, decoded from encoding, through transform & back into encoding.
func reencode(src io.ReadCloser, encoding string, transform func(io.Reader) io.Reader) io.ReadCloser {
	reader, writer := io.Pipe()
	go func() {
		defer func() { _ = src.Close() }()
		encoder, err := encode(writer, encoding)
		if err == nil {
			_, err = io.Copy(encoder, transform(decode(src, encoding)))
			err = errors.Join(err, encoder.Close())
		}
		_ = writer.CloseWithError(err)
	}()
	return reader
}

type peekReader struct {
	src     io.Reader
	pending []byte
}

func (p *peekReader) peek(n int) ([]byte, error) {
	for len(p.pending) < n {
		buf := make([]byte, n-len(p.pending))
		read, err := p.src.Read(buf)
		p.pending = append(p.pending, buf[:read]...)
		if err != nil {
			return p.pending, err
		}
	}
	return p.pending, nil
}

func (p *peekReader) Read(b []byte) (int, error) {
	if len(p.pending) > 0 {
		n := copy(b, p.pending)
		p.pending = p.pending[n:]
		return n, nil
	}
	return p.src.Read(b)
}

// scrubForms are what a secret's value is replaced with its placeholder in, in a response body: the raw value, its
// URL & JSON escaped forms, & the core of its base64 & base64url encodings at each of the 3 byte alignments, ie: the
// encoded characters that only depend on the value's bytes, which are swapped for the placeholder's core at the same
// alignment. Values shorter than minScrubLength aren't scrubbed.
func scrubForms(value, placeholder string) [][2]string {
	if len(value) < minScrubLength {
		return nil
	}
	forms := [][2]string{{value, placeholder}}
	add := func(from, to string) {
		if from == "" || from == value {
			return
		}
		for _, form := range forms {
			if form[0] == from {
				return
			}
		}
		forms = append(forms, [2]string{from, to})
	}
	add(url.QueryEscape(value), placeholder)
	add(url.PathEscape(value), placeholder)
	add(jsonEscape(value, true), placeholder)
	add(jsonEscape(value, false), placeholder)
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding} {
		for align := range 3 {
			add(base64Core(encoding, value, align), base64Core(encoding, placeholder, align))
		}
	}
	return forms
}

// jsonEscape is value as it would be written inside a JSON string, with or without HTML characters escaped.
func jsonEscape(value string, html bool) string {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(html)
	_ = encoder.Encode(value)
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSuffix(buf.String(), "\n"), `"`), `"`)
}

// base64Core is the part of value's encoding, when it follows align bytes in its 3 byte group, made of characters
// that only depend on value's bytes.
func base64Core(encoding *base64.Encoding, value string, align int) string {
	encoded := encoding.EncodeToString(append(make([]byte, align), value...))
	start := (8*align + 5) / 6
	end := (8 * (align + len(value))) / 6
	if end <= start {
		return ""
	}
	return encoded[start:end]
}

// scrubber replaces the forms of secrets in a response body as it streams, counting what it replaced.
type scrubber struct {
	*streamReplacer
}

func newScrubber(body io.Reader, reals []replacement) *scrubber {
	var pairs []streamPair
	for _, r := range reals {
		for _, form := range scrubForms(r.from, r.to) {
			pairs = append(pairs, staticPair(form[0], form[1]))
		}
	}
	return &scrubber{newStreamReplacer(body, pairs)}
}

// readCloser pairs a Reader with the Close of what it reads from.
type readCloser struct {
	io.Reader
	close func() error
	once  sync.Once
	err   error
}

func (r *readCloser) Close() error {
	r.once.Do(func() { r.err = r.close() })
	return r.err
}
