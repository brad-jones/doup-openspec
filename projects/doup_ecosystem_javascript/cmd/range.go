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
	firstVer  = regexp.MustCompile(`(\d+)(?:\.(\d+|[xX*]))?(?:\.(\d+|[xX*]))?(-[0-9A-Za-z.-]+)?`)
)

func isWild(s string) bool { return s == "x" || s == "X" || s == "*" }

// parseRange reports whether text is a range the plugin can reason about.
func parseRange(text string) (*semver.Constraints, bool) {
	c, err := semver.NewConstraint(strings.TrimSpace(text))
	return c, err == nil
}

func allows(text string, v *semver.Version) bool {
	c, ok := parseRange(text)
	return ok && c.Check(v)
}

// usesPrerelease reports whether a range names a pre-release.
func usesPrerelease(text string) bool { return prereRe.MatchString(text) }

// lowest is the lowest version a range allows, from its first comparator.
func lowest(text string) *semver.Version {
	text = strings.TrimSpace(text)
	if text == "" || isWild(text) {
		return semver.MustParse("0.0.0")
	}
	m := firstVer.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	num := func(s string) string {
		if s == "" || isWild(s) {
			return "0"
		}
		return s
	}
	v, err := semver.NewVersion(fmt.Sprintf("%s.%s.%s%s", m[1], num(m[2]), num(m[3]), m[4]))
	if err != nil {
		return nil
	}
	return v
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
		default:
			add = fmt.Sprintf("^0.%d.0", target.Minor())
		}
	}
	return strings.TrimSpace(text) + " || " + add
}
