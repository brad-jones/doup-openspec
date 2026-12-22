package main

import (
	"strings"
	"unicode"
)

// A pull request's version & fingerprint are kept in hidden comments at the top of its body, one per value, eg:
// `<!-- doup:version=1.2.3 -->`. GitHub doesn't render them, & they survive a person editing the title.
const (
	markerPrefix = "<!--"
	markerSuffix = "-->"

	versionKey     = "version"
	fingerprintKey = "fingerprint"
)

// validMarkerValue reports whether value can be kept in a marker: non-empty, with no whitespace & nothing that ends
// the comment.
func validMarkerValue(value string) bool {
	return value != "" && !strings.ContainsFunc(value, unicode.IsSpace) && !strings.Contains(value, markerSuffix)
}

// marker is the hidden comment holding key's value.
func marker(key, value string) string {
	return markerPrefix + " doup:" + key + "=" + value + " " + markerSuffix
}

// readMarker returns the value of the first marker of key in body, or "" when there is none or it is invalid.
//
// Only the first counts, so marker-like text further down, eg: quoted release notes, can never stand in for a missing
// or invalid one. A comment naming key, eg: `<!-- doup:version -->` or `<!-- doup:version =1 -->`, is a marker, even
// when it is malformed. An empty value never equals a real one, so the host treats such a pull request as not made by
// it.
func readMarker(body, key string) string {
	rest := body
	for {
		start := strings.Index(rest, markerPrefix)
		if start < 0 {
			return ""
		}
		rest = rest[start+len(markerPrefix):]
		end := strings.Index(rest, markerSuffix)
		if end < 0 {
			return ""
		}
		comment := strings.TrimSpace(rest[:end])
		rest = rest[end+len(markerSuffix):]

		rest, ok := strings.CutPrefix(comment, "doup:"+key)
		if !ok {
			continue
		}
		value, wellFormed := strings.CutPrefix(rest, "=")
		if wellFormed {
			value = strings.TrimSpace(value)
			if !validMarkerValue(value) {
				return ""
			}
			return value
		}
		// Anything but whitespace after the key makes it another key, eg: doup:versions.
		if rest == "" || unicode.IsSpace([]rune(rest)[0]) {
			return ""
		}
	}
}
