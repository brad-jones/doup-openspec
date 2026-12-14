package src

import (
	"fmt"
	"go/token"
	"path/filepath"
	"strings"
	"unicode"
)

// words splits a name from a document into words: on every character other than a letter or digit, & where a lower
// case letter is followed by an upper case one. eg: `host.log` is [host log], `repoUrl` is [repo Url] &
// `Dependency.v1_2-beta` is [Dependency v1 2 beta].
func words(name string) []string {
	var out []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			out = append(out, string(word))
			word = nil
		}
	}
	var prev rune
	for _, r := range name {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && unicode.IsLower(prev):
			flush()
			word = append(word, r)
		default:
			word = append(word, r)
		}
		prev = r
	}
	flush()
	return out
}

// initialisms are written in upper case in Go identifiers, as Go's own naming conventions do.
var initialisms = map[string]bool{
	"ACL": true, "API": true, "ASCII": true, "CPU": true, "CSS": true, "DNS": true, "EOF": true, "GUID": true,
	"HTML": true, "HTTP": true, "HTTPS": true, "ID": true, "IP": true, "JSON": true, "LHS": true, "QPS": true,
	"RAM": true, "RHS": true, "RPC": true, "SLA": true, "SMTP": true, "SQL": true, "SSH": true, "TCP": true,
	"TLS": true, "TTL": true, "UDP": true, "UI": true, "UID": true, "UUID": true, "URI": true, "URL": true,
	"UTF8": true, "VM": true, "XML": true, "XMPP": true, "XSRF": true, "XSS": true,
}

// goName joins words into an exported Go identifier: each word capitalised, & initialisms in upper case. A name that
// would not start with a letter is prefixed with `X`.
func goName(ws ...[]string) string {
	var b strings.Builder
	for _, list := range ws {
		for _, w := range list {
			if initialisms[strings.ToUpper(w)] {
				b.WriteString(strings.ToUpper(w))
				continue
			}
			r := []rune(w)
			r[0] = unicode.ToUpper(r[0])
			b.WriteString(string(r))
		}
	}
	s := b.String()
	if s == "" || !unicode.IsLetter([]rune(s)[0]) {
		s = "X" + s
	}
	return s
}

// packageName is the Go package name for bindings written to out: the name given, or else out's base name, lower
// cased, with every character other than a letter or digit removed.
func packageName(given, out string) (string, error) {
	name := given
	if name == "" {
		abs, err := filepath.Abs(out)
		if err != nil {
			return "", err
		}
		name = strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, filepath.Base(abs))
	}
	if !token.IsIdentifier(name) || name == "_" {
		if given == "" {
			return "", fmt.Errorf("the output directory %q gives no valid Go package name, so give one with --package",
				out)
		}
		return "", fmt.Errorf("%q is not a valid Go package name", given)
	}
	return name, nil
}
