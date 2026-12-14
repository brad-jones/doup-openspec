package src

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/net/http/httpguts"
)

// SecretValue is a secret's real value. It formats, logs & encodes as `<redacted>`, so printing it (or anything
// holding it) never leaks it. Reveal returns the value itself.
type SecretValue string

const redacted = "<redacted>"

func (v SecretValue) Reveal() string { return string(v) }

func (SecretValue) String() string                 { return redacted }
func (SecretValue) GoString() string               { return redacted }
func (SecretValue) Format(f fmt.State, _ rune)     { _, _ = f.Write([]byte(redacted)) }
func (SecretValue) LogValue() slog.Value           { return slog.StringValue(redacted) }
func (SecretValue) MarshalText() ([]byte, error)   { return []byte(redacted), nil }
func (SecretValue) MarshalJSON() ([]byte, error)   { return []byte(`"` + redacted + `"`), nil }
func (SecretValue) MarshalBinary() ([]byte, error) { return []byte(redacted), nil }

const (
	// placeholderPrefix starts every placeholder, so they are easy to recognise in a plugin's logs.
	placeholderPrefix = "doup_"
	// minPlaceholderLength holds 35 random base62 characters after the prefix, ~208 bits, over ADR-0006's 160.
	minPlaceholderLength = 40
	base62               = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
)

// placeholderLength is how long a secret's placeholder is: as long as its value when that is known & at least
// minPlaceholderLength long, so a body's Content-Length doesn't change when it is swapped (ADR-0013).
func placeholderLength(value string) int {
	return max(minPlaceholderLength, len(value))
}

// mintPlaceholder is placeholderPrefix followed by random base62 characters, to a total of length. It only holds
// `[A-Za-z0-9_]`, so it is its own URL & JSON escaped form.
func mintPlaceholder(length int) string {
	out := make([]byte, 0, length)
	out = append(out, placeholderPrefix...)
	buf := make([]byte, 64)
	for len(out) < length {
		_, _ = rand.Read(buf) // crypto/rand.Read never fails, it crashes the program instead.
		for _, b := range buf {
			// 248 is the largest multiple of 62 below 256, rejecting the rest keeps every character equally likely.
			if b < 248 && len(out) < length {
				out = append(out, base62[b%62])
			}
		}
	}
	return string(out)
}

// secret is a session's secret: its placeholder, where it may be sent & where its value comes from.
type secret struct {
	name        string
	placeholder string
	hosts       []Rule
	// value is the secret's value, empty for an OIDC secret, whose value is minted by oidc.
	value SecretValue
	oidc  *OIDCToken
	// identity identifies the secret's credential in the response cache, see cacheIdentity. Empty when the session
	// doesn't use the cache.
	identity string

	mu sync.Mutex
	// minted are every value oidc has minted so far, scrubbed from responses like value.
	minted []SecretValue
}

// resolve is the secret's value, minting it first for an OIDC secret.
func (s *secret) resolve(ctx context.Context) (SecretValue, error) {
	if s.oidc == nil {
		return s.value, nil
	}
	token, err := s.oidc.Get(ctx)
	if err != nil {
		return "", err
	}
	value := SecretValue(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, known := range s.minted {
		if known == value {
			return value, nil
		}
	}
	// Copied on write, so a response being scrubbed never sees it change.
	s.minted = append(s.minted[:len(s.minted):len(s.minted)], value)
	return value, nil
}

// known are the values of the secret known so far: its value, or every token minted for it.
func (s *secret) known() []SecretValue {
	if s.oidc == nil {
		return []SecretValue{s.value}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.minted
}

func (s *secret) allowedTo(dest Destination) bool {
	return matchesAny(s.hosts, dest)
}

// replacement swaps from for to.
type replacement struct {
	from string
	to   string
}

// InvalidHeaderError is why a secret could not be put in a header. It never holds the secret.
type InvalidHeaderError struct {
	Header string
}

func (e *InvalidHeaderError) Error() string {
	return "the value of a secret can't be used in the '" + e.Header + "' header, it holds characters a header can't"
}

// usedSecrets are the secrets whose placeholder is in any of header's values, found as is or within a base64 (or
// base64url) encoded part of a value, eg: the credentials of `Authorization: Basic dXNlcjpkb3VwXy4uLg==`, or in the
// escaped path or query of u.
func usedSecrets(header http.Header, u *url.URL, secrets []*secret) []*secret {
	if len(secrets) == 0 {
		return nil
	}
	type scanned struct {
		value string
		runs  []encodedRun
	}
	values := []scanned{{value: u.EscapedPath()}, {value: u.RawQuery}}
	for _, vs := range header {
		for _, value := range vs {
			values = append(values, scanned{value, encodedRuns(value)})
		}
	}
	var used []*secret
	for _, secret := range secrets {
		for _, value := range values {
			if hasPlaceholder(value.value, value.runs, secret.placeholder) {
				used = append(used, secret)
				break
			}
		}
	}
	return used
}

// checkHosts returns why the first of used that may not be sent to dest can't be, empty when they all may.
func checkHosts(used []*secret, dest Destination) string {
	for _, secret := range used {
		if !secret.allowedTo(dest) {
			host := dest.Host
			if strings.Contains(host, ":") {
				host = "[" + host + "]"
			}
			return "secret " + secret.name + " may not be sent to " + host + ":" + strconv.Itoa(int(dest.Port))
		}
	}
	return ""
}

// injectSecrets replaces every placeholder in header's values with its secret, as is & within base64 encoded runs.
// Fails with an *InvalidHeaderError when a secret would make a header invalid, eg: it holds a newline.
func injectSecrets(header http.Header, replacements []replacement) error {
	if len(replacements) == 0 {
		return nil
	}
	for name, values := range header {
		for i, value := range values {
			runs := encodedRuns(value)
			var found []replacement
			for _, r := range replacements {
				if hasPlaceholder(value, runs, r.from) {
					found = append(found, r)
				}
			}
			if len(found) == 0 {
				continue
			}

			var rewritten strings.Builder
			last := 0
			for _, run := range runs {
				decoded := run.decoded
				for _, r := range found {
					decoded = strings.ReplaceAll(decoded, r.from, r.to)
				}
				if decoded == run.decoded {
					continue
				}
				rewritten.WriteString(value[last:run.start])
				rewritten.WriteString(run.encode(decoded))
				last = run.end
			}
			rewritten.WriteString(value[last:])
			out := rewritten.String()
			for _, r := range found {
				out = strings.ReplaceAll(out, r.from, r.to)
			}

			if !httpguts.ValidHeaderFieldValue(out) {
				return &InvalidHeaderError{Header: name}
			}
			values[i] = out
		}
	}
	return nil
}

// injectURL replaces every placeholder in u's escaped path & query with its secret, escaped for that part of the
// URL, returning the request URI (path & query) to send. Placeholders only hold unreserved characters, so they are
// never percent-encoded themselves.
func injectURL(u *url.URL, replacements []replacement) string {
	path := u.EscapedPath()
	query := u.RawQuery
	for _, r := range replacements {
		path = strings.ReplaceAll(path, r.from, url.PathEscape(r.to))
		query = strings.ReplaceAll(query, r.from, url.QueryEscape(r.to))
	}
	if path == "" {
		path = "/"
	}
	if query != "" || u.ForceQuery {
		path += "?" + query
	}
	return path
}

// minScrubLength is the shortest value scrubbed from responses. Shorter ones would mangle unrelated text, & can't
// meaningfully leak anyway.
const minScrubLength = 4

// scrubHeader replaces real secret values in response headers with their placeholders, as is & URL escaped, eg: when
// a server echoes a token back or redirects to a URL holding it, so the plugin never sees it. Each replacement is from
// the secret to its placeholder. Returns how many values it changed.
func scrubHeader(header http.Header, reals []replacement) int {
	var forms []replacement
	for _, r := range reals {
		if len(r.from) < minScrubLength {
			continue
		}
		forms = append(forms, r)
		for _, escaped := range []string{url.QueryEscape(r.from), url.PathEscape(r.from)} {
			if escaped != r.from {
				forms = append(forms, replacement{from: escaped, to: r.to})
			}
		}
	}
	if len(forms) == 0 {
		return 0
	}
	changed := 0
	for name, values := range header {
		for i, value := range values {
			out := value
			for _, r := range forms {
				out = strings.ReplaceAll(out, r.from, r.to)
			}
			if out == value {
				continue
			}
			changed++
			if httpguts.ValidHeaderFieldValue(out) {
				values[i] = out
			} else {
				header.Del(name)
			}
		}
	}
	return changed
}

// encodedRun is a run of base64/base64url characters in a header value, that decodes & re-encodes to itself.
type encodedRun struct {
	start, end int
	url        bool
	padded     bool
	decoded    string
}

func (r encodedRun) encode(decoded string) string {
	encoding := base64.RawStdEncoding
	if r.url {
		encoding = base64.RawURLEncoding
	}
	body := encoding.EncodeToString([]byte(decoded))
	if r.padded {
		body += strings.Repeat("=", (4-len(body)%4)%4)
	}
	return body
}

func isBase64(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '+' || b == '/' || b == '_' ||
		b == '-'
}

// encodedRuns are every run of 8 or more base64 characters (plus up to 2 `=`) in value that's really base64, rather
// than a word.
func encodedRuns(value string) []encodedRun {
	var runs []encodedRun
	for i := 0; i < len(value); {
		if !isBase64(value[i]) {
			i++
			continue
		}
		start := i
		for i < len(value) && isBase64(value[i]) {
			i++
		}
		bodyEnd := i
		if bodyEnd-start < 8 {
			continue
		}
		for i < len(value) && value[i] == '=' && i-bodyEnd < 2 {
			i++
		}
		body := value[start:bodyEnd]
		url := strings.ContainsAny(body, "-_")
		if url && strings.ContainsAny(body, "+/") {
			continue
		}
		encoding := base64.RawStdEncoding
		if url {
			encoding = base64.RawURLEncoding
		}
		// Only treat it as base64 when it round-trips, otherwise it is just a word.
		decoded, err := encoding.DecodeString(body)
		if err != nil || encoding.EncodeToString(decoded) != body {
			continue
		}
		// Padded base64 is always a multiple of 4 long, so one that is (padding or not) is taken to be padded.
		runs = append(runs, encodedRun{start: start, end: i, url: url, padded: (i-start)%4 == 0, decoded: string(decoded)})
	}
	return runs
}

func hasPlaceholder(value string, runs []encodedRun, placeholder string) bool {
	if placeholder == "" {
		return false
	}
	if strings.Contains(value, placeholder) {
		return true
	}
	for _, run := range runs {
		if strings.Contains(run.decoded, placeholder) {
			return true
		}
	}
	return false
}
