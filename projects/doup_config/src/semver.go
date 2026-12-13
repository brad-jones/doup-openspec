package src

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
)

// Range is an npm style semver range, eg: `^1.2.3`, `~1.2`, `1.x`, `>=1 <2`, `1.2.3 - 2.3.4` or `^1 || ^2`, wrapping
// Masterminds/semver with npm's rules where they differ:
//
//   - A pre-release only matches when the range names a pre-release of the same major, minor & patch.
//   - A bare exact version is detected before parsing, see IsExactVersion, so `1.2.3` is a tag & not the range
//     `=1.2.3`.
//   - Tags are parsed strictly, so `v1.2.3`, `1.2` & `latest` are never versions.
//
// Masterminds also accepts `,` as AND, which is a harmless superset of npm.
type Range struct {
	text        string
	constraints *semver.Constraints
	// prereleases are the `major.minor.patch` of every pre-release the range names, eg: `1.2.3` for `>=1.2.3-beta.1`.
	prereleases map[string]bool
}

var prereleaseVersion = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)-[0-9A-Za-z.-]+`)

// ParseRange parses an npm style semver range. Whitespace is collapsed, so String is the same however it was spaced.
func ParseRange(text string) (*Range, error) {
	collapsed := strings.Join(strings.Fields(text), " ")
	if collapsed == "" {
		return nil, fmt.Errorf("a version range must not be empty")
	}
	constraints, err := semver.NewConstraint(collapsed)
	if err != nil {
		return nil, fmt.Errorf("%q is not a valid version range", collapsed)
	}
	prereleases := map[string]bool{}
	for _, match := range prereleaseVersion.FindAllStringSubmatch(collapsed, -1) {
		prereleases[match[1]+"."+match[2]+"."+match[3]] = true
	}
	return &Range{text: collapsed, constraints: constraints, prereleases: prereleases}, nil
}

// IsExactVersion reports whether text is an exact semver version, `1.2.3` or `1.2.3-beta.1` but not `v1.2.3` or `1.2`.
func IsExactVersion(text string) bool {
	_, err := semver.StrictNewVersion(text)
	return err == nil
}

// String is the range with its whitespace collapsed.
func (r *Range) String() string { return r.text }

// Matches reports whether version, an exact semver version, is in the range.
func (r *Range) Matches(version string) bool {
	v, err := semver.StrictNewVersion(version)
	if err != nil {
		return false
	}
	return r.matches(v)
}

func (r *Range) matches(v *semver.Version) bool {
	if v.Prerelease() != "" && !r.prereleases[fmt.Sprintf("%d.%d.%d", v.Major(), v.Minor(), v.Patch())] {
		return false
	}
	return r.constraints.Check(v)
}

// HighestMatchingTag picks the highest tag that is an exact semver version in the range, ignoring every other tag (eg:
// `latest` or `v1.2.3`). It returns false when no tag matches.
func (r *Range) HighestMatchingTag(tags []string) (string, bool) {
	var best *semver.Version
	var bestTag string
	for _, tag := range tags {
		v, err := semver.StrictNewVersion(tag)
		if err != nil || !r.matches(v) {
			continue
		}
		if best == nil || v.GreaterThan(best) {
			best, bestTag = v, tag
		}
	}
	return bestTag, best != nil
}
