package main

import (
	"regexp"
	"strings"
)

// versionPattern is a semantic version of three numeric parts, without leading zeros, & an optional prerelease & build
// metadata, after an optional `v`.
var versionPattern = regexp.MustCompile(
	`^[vV]?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`,
)

// normalize is s as `major.minor.patch[-prerelease]`, without a `v` or build metadata, & whether s is a version.
func normalize(s string) (string, bool) {
	m := versionPattern.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	return m[1] + "." + m[2] + "." + m[3] + m[4], true
}

// fold is s in lower case, with `_` as `-`, as a package's tags are matched. It only changes ASCII, so it keeps the
// length.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		case r == '_':
			return '-'
		}
		return r
	}, s)
}

// matchTag is the version tag is of, normalized, & the index of the earliest of prefixes it belongs to, ok being false
// when it belongs to none. A tag belongs to a prefix when it is `<prefix><separator><version>`, or for the empty prefix
// when it is the version.
func matchTag(tag string, prefixes []string) (version string, rank int, ok bool) {
	folded := fold(tag)
	for i, prefix := range prefixes {
		rest := tag
		if prefix != "" {
			want := fold(prefix)
			if len(folded) <= len(want) || !strings.HasPrefix(folded, want) ||
				!strings.ContainsRune("@-/", rune(folded[len(want)])) {
				continue
			}
			rest = tag[len(want)+1:]
		}
		if v, ok := normalize(rest); ok {
			return v, i, true
		}
	}
	return "", 0, false
}
