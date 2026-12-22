package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Masterminds/semver/v3"
)

var (
	partial   = `v?(\d+|[xX*])(?:\.(\d+|[xX*]))?(?:\.(\d+|[xX*]))?(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?`
	caretTild = regexp.MustCompile(`^([\^~])\s*` + partial + `$`)
	exactRe   = regexp.MustCompile(`^(=?\s*v?)(\d+)\.(\d+)\.(\d+)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	xRangeRe  = regexp.MustCompile(`^(v?)(\d+|[xX*])(?:\.(\d+|[xX*]))?(?:\.(\d+|[xX*]))?$`)
	prereRe   = regexp.MustCompile(`\d-[0-9A-Za-z]`)
)

func isWild(s string) bool { return s == "x" || s == "X" || s == "*" }

var (
	caretTildeTok = regexp.MustCompile(
		`([\^~])\s*v?(\d+|[xX*])(?:\.(\d+|[xX*]))?(?:\.(\d+|[xX*]))?(-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?`,
	)
	opSpace  = regexp.MustCompile(`(>=|<=|>|<|=)\s+`)
	boundTok = regexp.MustCompile(
		`^(>=|<=|>|<|=)?v?(\d+|[xX*])(?:\.(\d+|[xX*]))?(?:\.(\d+|[xX*]))?(-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`,
	)
)

func num(s string) (uint64, bool) {
	if s == "" || isWild(s) {
		return 0, false
	}
	n, _ := strconv.ParseUint(s, 10, 64)
	return n, true
}

// normalizeRange writes the ^ & ~ comparators of a range as explicit bounds, as npm reads them, so the semver library's
// own readings of them (eg: `~0.0.0` as unrestricted) never apply.
func normalizeRange(text string) string {
	return caretTildeTok.ReplaceAllStringFunc(text, func(m string) string {
		sub := caretTildeTok.FindStringSubmatch(m)
		major, hasMajor := num(sub[2])
		minor, hasMinor := num(sub[3])
		patch, hasPatch := num(sub[4])
		if !hasMajor {
			return ">=0.0.0"
		}
		lower := fmt.Sprintf("%d.%d.%d%s", major, minor, patch, sub[5])
		var upper string
		switch {
		case sub[1] == "~" && hasMinor:
			upper = fmt.Sprintf("%d.%d.0", major, minor+1)
		case sub[1] == "~", major > 0:
			upper = fmt.Sprintf("%d.0.0", major+1)
		case !hasMinor:
			upper = "1.0.0"
		case minor > 0 || !hasPatch:
			upper = fmt.Sprintf("0.%d.0", minor+1)
		default:
			upper = fmt.Sprintf("0.0.%d", patch+1)
		}
		return ">=" + lower + " <" + upper
	})
}

// parseRange reports whether text is a range the plugin can reason about.
func parseRange(text string) (*semver.Constraints, bool) {
	c, err := semver.NewConstraint(normalizeRange(strings.TrimSpace(text)))
	return c, err == nil
}

var prereleaseTuple = regexp.MustCompile(`v?(\d+)\.(\d+)\.(\d+)-[0-9A-Za-z]`)

// allows is whether a range allows a version. A pre-release is only allowed by a range that names a pre-release of the
// same major, minor & patch, as npm has it, where the semver library lets any one pre-release enable all of them.
func allows(text string, v *semver.Version) bool {
	c, ok := parseRange(text)
	if !ok || !c.Check(v) {
		return false
	}
	if v.Prerelease() == "" {
		return true
	}
	for _, m := range prereleaseTuple.FindAllStringSubmatch(text, -1) {
		if m[1] == fmt.Sprint(v.Major()) && m[2] == fmt.Sprint(v.Minor()) && m[3] == fmt.Sprint(v.Patch()) {
			return true
		}
	}
	return false
}

// usesPrerelease reports whether a range names a pre-release.
func usesPrerelease(text string) bool { return prereRe.MatchString(text) }

// lowest is the lowest version a range allows: the least, over its `||` alternatives, of the greatest lower bound of
// each.
func lowest(text string) *semver.Version {
	text = strings.TrimSpace(text)
	if text == "" || isWild(text) {
		return semver.MustParse("0.0.0")
	}
	var best *semver.Version
	for _, alt := range strings.Split(normalizeRange(text), "||") {
		alt = opSpace.ReplaceAllString(strings.TrimSpace(alt), "$1")
		var low *semver.Version
		if first, _, ok := strings.Cut(alt, " - "); ok {
			alt = first
		}
		for _, tok := range strings.Fields(alt) {
			m := boundTok.FindStringSubmatch(tok)
			if m == nil || m[1] == "<" || m[1] == "<=" {
				continue
			}
			major, _ := num(m[2])
			minor, hasMinor := num(m[3])
			patch, hasPatch := num(m[4])
			// An exclusive partial bound skips everything its precision covers: `>1.2` starts at 1.3.0, `>1` at 2.0.0.
			pre := m[5]
			if m[1] == ">" {
				switch {
				case hasPatch && pre != "":
					// The next version after a pre-release is that pre-release with one more identifier.
					pre += ".0"
				case hasPatch:
					patch++
				case hasMinor:
					minor, patch = minor+1, 0
				default:
					major, minor, patch = major+1, 0, 0
				}
			}
			v, err := semver.NewVersion(fmt.Sprintf("%d.%d.%d%s", major, minor, patch, pre))
			if err != nil {
				return nil
			}
			if low == nil || v.GreaterThan(low) {
				low = v
			}
		}
		// Without a lower bound a range starts at the very first version, 0.0.0.
		if low == nil {
			low = semver.MustParse("0.0.0")
		}
		if best == nil || low.LessThan(best) {
			best = low
		}
	}
	return best
}

func core(v *semver.Version) string {
	s := fmt.Sprintf("%d.%d.%d", v.Major(), v.Minor(), v.Patch())
	if v.Prerelease() != "" {
		s += "-" + v.Prerelease()
	}
	return s
}

// bump rewrites a range so it allows target, keeping its style.
func bump(text string, target *semver.Version) string {
	t := strings.TrimSpace(text)
	if t == "" || isWild(t) {
		return text
	}
	if m := caretTild.FindStringSubmatch(t); m != nil {
		return m[1] + bumpPartial(m[2], m[3], m[4], m[5], target)
	}
	if m := exactRe.FindStringSubmatch(t); m != nil {
		return m[1] + core(target)
	}
	if m := xRangeRe.FindStringSubmatch(
		t,
	); m != nil &&
		(isWild(m[2]) || isWild(m[3]) || isWild(m[4]) || m[3] == "" || m[4] == "") {
		// A wildcard can't allow a pre-release of another version, so one is written out as it is.
		if target.Prerelease() != "" {
			return m[1] + core(target)
		}
		return m[1] + bumpWild(m[2:5], target)
	}
	if allows(t, target) {
		return text
	}
	return "^" + core(target)
}

// bumpPartial keeps the precision of a partial version: `^1.2` becomes `^2.1`, not `^2.1.0`.
func bumpPartial(major, minor, patch, pre string, target *semver.Version) string {
	if pre != "" || target.Prerelease() != "" || patch != "" {
		return core(target)
	}
	if minor == "" {
		return strconv.FormatUint(target.Major(), 10)
	}
	return fmt.Sprintf("%d.%d", target.Major(), target.Minor())
}

// bumpWild keeps the position of an x-range's wildcard: `1.x` becomes `2.x`, `1.2.x` becomes `2.1.x`.
func bumpWild(parts []string, target *semver.Version) string {
	nums := []uint64{target.Major(), target.Minor(), target.Patch()}
	out := make([]string, 0, 3)
	wild := ""
	for i, p := range parts {
		switch {
		case p == "":
			if wild == "" {
				wild = "x"
			}
			out = append(out, wild)
		case isWild(p):
			wild = p
			out = append(out, p)
		default:
			out = append(out, strconv.FormatUint(nums[i], 10))
		}
	}
	for len(out) > 1 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	// A bare `1` stays `2`, only the written parts are kept.
	n := 0
	for _, p := range parts {
		if p != "" {
			n++
		}
	}
	return strings.Join(out[:n], ".")
}

// widen extends a peer range to also allow target, keeping the old range.
func widen(text string, target *semver.Version) string {
	if allows(text, target) {
		return text
	}
	add := "^" + core(target)
	if target.Prerelease() == "" {
		switch {
		case target.Major() > 0:
			add = fmt.Sprintf("^%d.0.0", target.Major())
		case target.Minor() > 0:
			add = fmt.Sprintf("^0.%d.0", target.Minor())
		default:
			add = fmt.Sprintf("^0.0.%d", target.Patch())
		}
	}
	return strings.TrimSpace(text) + " || " + add
}
