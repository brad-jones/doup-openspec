package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// version is a semantic version without build metadata, which Cargo ignores.
type version struct {
	major, minor, patch uint64
	pre                 []string
}

func parseVersion(s string) (version, error) {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	var v version
	if i := strings.IndexByte(s, '-'); i >= 0 {
		pre := s[i+1:]
		s = s[:i]
		if pre == "" {
			return v, errors.New("empty prerelease")
		}
		v.pre = strings.Split(pre, ".")
		for _, id := range v.pre {
			if id == "" {
				return v, errors.New("empty prerelease identifier")
			}
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, fmt.Errorf("%q isn't major.minor.patch", s)
	}
	nums := [3]*uint64{&v.major, &v.minor, &v.patch}
	for i, part := range parts {
		n, err := parseNumber(part)
		if err != nil {
			return version{}, err
		}
		*nums[i] = n
	}
	return v, nil
}

func parseNumber(s string) (uint64, error) {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return 0, fmt.Errorf("invalid number %q", s)
	}
	return strconv.ParseUint(s, 10, 64)
}

func (v version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
	if len(v.pre) > 0 {
		s += "-" + strings.Join(v.pre, ".")
	}
	return s
}

func (v version) isPre() bool { return len(v.pre) > 0 }

func compareVersions(a, b version) int {
	if c := cmp.Or(cmp.Compare(a.major, b.major), cmp.Compare(a.minor, b.minor), cmp.Compare(a.patch, b.patch)); c != 0 {
		return c
	}
	switch {
	case !a.isPre() && !b.isPre():
		return 0
	case !a.isPre():
		return 1
	case !b.isPre():
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		if c := comparePre(a.pre[i], b.pre[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a.pre), len(b.pre))
}

func comparePre(a, b string) int {
	an, aerr := strconv.ParseUint(a, 10, 64)
	bn, berr := strconv.ParseUint(b, 10, 64)
	switch {
	case aerr == nil && berr == nil:
		return cmp.Compare(an, bn)
	case aerr == nil:
		return -1
	case berr == nil:
		return 1
	}
	return strings.Compare(a, b)
}

// comparator is one part of a requirement. minor & patch are nil when not written, & major is nil for a bare `*`.
type comparator struct {
	op                  string
	major, minor, patch *uint64
	pre                 []string
}

type requirement struct{ comparators []comparator }

func u64(n uint64) *uint64 { return &n }

func parseRequirement(s string) (requirement, error) {
	var req requirement
	if strings.TrimSpace(s) == "" {
		return req, errors.New("empty requirement")
	}
	for _, part := range strings.Split(s, ",") {
		c, err := parseComparator(part)
		if err != nil {
			return requirement{}, fmt.Errorf("requirement %q: %w", s, err)
		}
		req.comparators = append(req.comparators, c)
	}
	return req, nil
}

func parseComparator(s string) (comparator, error) {
	s = strings.TrimSpace(s)
	var c comparator
	for _, op := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
		if strings.HasPrefix(s, op) {
			c.op = op
			s = strings.TrimSpace(s[len(op):])
			break
		}
	}
	if s == "" {
		return c, errors.New("missing version")
	}
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '-'); i >= 0 {
		pre := s[i+1:]
		s = s[:i]
		if pre == "" {
			return c, errors.New("empty prerelease")
		}
		c.pre = strings.Split(pre, ".")
	}
	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return c, fmt.Errorf("invalid version %q", s)
	}
	slots := [3]**uint64{&c.major, &c.minor, &c.patch}
	wildcard := false
	for i, part := range parts {
		if part == "*" || part == "x" || part == "X" {
			wildcard = true
			if c.op != "" && c.op != "=" {
				return c, errors.New("wildcards need no operator")
			}
			if len(c.pre) > 0 {
				return c, errors.New("wildcards have no prerelease")
			}
			c.op = "*"
			for _, rest := range parts[i+1:] {
				if rest != "*" && rest != "x" && rest != "X" {
					return c, fmt.Errorf("invalid version %q", s)
				}
			}
			break
		}
		n, err := parseNumber(part)
		if err != nil {
			return c, err
		}
		*slots[i] = u64(n)
	}
	if len(c.pre) > 0 && (c.minor == nil || c.patch == nil) {
		return c, errors.New("a prerelease needs a full version")
	}
	if c.op == "" {
		c.op = "^"
		if wildcard {
			c.op = "*"
		}
	}
	return c, nil
}

// lowerBound is the version a comparator is written from, zero filled.
func (c comparator) lowerBound() version {
	v := version{pre: c.pre}
	if c.major != nil {
		v.major = *c.major
	}
	if c.minor != nil {
		v.minor = *c.minor
	}
	if c.patch != nil {
		v.patch = *c.patch
	}
	return v
}

func (c comparator) matches(v version) bool {
	lo := c.lowerBound()
	next := func(minor bool) version {
		if minor && c.minor != nil {
			return version{major: lo.major, minor: lo.minor + 1}
		}
		return version{major: lo.major + 1}
	}
	inRange := func(hi version) bool { return compareVersions(v, lo) >= 0 && compareVersions(v, hi) < 0 }
	switch c.op {
	case "*":
		if c.major == nil {
			return true
		}
		return inRange(next(true))
	case "=":
		if c.patch != nil {
			return compareVersions(v, lo) == 0
		}
		return inRange(next(true))
	case ">":
		if c.patch != nil {
			return compareVersions(v, lo) > 0
		}
		return compareVersions(v, next(true)) >= 0
	case ">=":
		return compareVersions(v, lo) >= 0
	case "<":
		return compareVersions(v, lo) < 0
	case "<=":
		if c.patch != nil {
			return compareVersions(v, lo) <= 0
		}
		return compareVersions(v, next(true)) < 0
	case "~":
		return inRange(next(true))
	default:
		switch {
		case lo.major > 0 || c.minor == nil:
			return inRange(version{major: lo.major + 1})
		case lo.minor > 0 || c.patch == nil:
			return inRange(version{minor: lo.minor + 1})
		default:
			return inRange(version{patch: lo.patch + 1})
		}
	}
}

// allowsPre is whether the comparator names a prerelease of v's version, the only way a prerelease matches.
func (c comparator) allowsPre(v version) bool {
	return len(c.pre) > 0 && c.major != nil && c.minor != nil && c.patch != nil &&
		*c.major == v.major && *c.minor == v.minor && *c.patch == v.patch
}

func (r requirement) matches(v version) bool {
	for _, c := range r.comparators {
		if !c.matches(v) {
			return false
		}
	}
	if v.isPre() {
		return slices.ContainsFunc(r.comparators, func(c comparator) bool { return c.allowsPre(v) })
	}
	return true
}

func (r requirement) hasPre() bool {
	return slices.ContainsFunc(r.comparators, func(c comparator) bool { return len(c.pre) > 0 })
}

// lowest is the lowest version the requirement names: `1.2` is 1.2.0, & a requirement without a lower bound is 0.0.0.
func (r requirement) lowest() version {
	var low version
	for _, c := range r.comparators {
		if c.op == "<" || c.op == "<=" || c.major == nil {
			continue
		}
		if b := c.lowerBound(); compareVersions(b, low) > 0 {
			low = b
		}
	}
	return low
}

// bump rewrites a requirement so it allows to, keeping its operator, precision & shape.
func bump(original string, to version) string {
	req, err := parseRequirement(original)
	if err != nil {
		return formatVersion(to, 3)
	}
	trimmed := strings.TrimSpace(original)
	lead := original[:strings.Index(original, trimmed)]
	trail := original[len(lead)+len(trimmed):]
	if len(req.comparators) == 1 {
		c := req.comparators[0]
		prefix := operatorPrefix(trimmed)
		var bumped string
		switch c.op {
		case "^", "~", "=":
			precision := 3
			if !to.isPre() {
				precision = 1
				if c.minor != nil {
					precision = 2
				}
				if c.patch != nil {
					precision = 3
				}
			}
			bumped = prefix + formatVersion(to, precision)
		case "*":
			switch {
			case c.major == nil:
				// A bare `*` stays unless it can't match the target, ie: a prerelease, see below.
			case c.minor != nil:
				bumped = fmt.Sprintf("%s%d.%d.*", prefix, to.major, to.minor)
			default:
				bumped = fmt.Sprintf("%s%d.*", prefix, to.major)
			}
		}
		if bumped != "" {
			if next, err := parseRequirement(bumped); err == nil && next.matches(to) {
				if next2 := strings.TrimSpace(bumped); next2 == trimmed {
					return original
				}
				return lead + bumped + trail
			}
		}
	}
	if req.matches(to) {
		return original
	}
	return lead + formatVersion(to, 3) + trail
}

// operatorPrefix is everything before the version number, eg: `^` or `= `.
func operatorPrefix(s string) string {
	end := strings.IndexFunc(s, func(r rune) bool { return (r >= '0' && r <= '9') || r == '*' || r == 'x' || r == 'X' })
	if end < 0 {
		return ""
	}
	return s[:end]
}

func formatVersion(v version, precision int) string {
	switch precision {
	case 1:
		return strconv.FormatUint(v.major, 10)
	case 2:
		return fmt.Sprintf("%d.%d", v.major, v.minor)
	}
	return v.String()
}
