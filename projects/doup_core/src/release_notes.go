package src

import (
	"slices"

	"github.com/Masterminds/semver/v3"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// parseVersion reads a version leniently: a leading `v` is ignored & a missing minor or patch is 0, eg: `v1.2` is
// `1.2.0`. Anything else that isn't semver gives false.
func parseVersion(version string) (*semver.Version, bool) {
	v, err := semver.NewVersion(version)
	return v, err == nil
}

// notesUpTo are the notes worth showing for an update to target, newest first. Notes for versions newer than target
// are dropped, as a dependency's notes are fetched once, up to its newest update, & shared by its updates. Notes whose
// version, or target, can't be read as a version are kept, after the rest, in the order they were given.
func notesUpTo(notes []doupplugin.EcosystemReleaseNote, target string) []doupplugin.EcosystemReleaseNote {
	targetVersion, targetOK := parseVersion(target)
	type parsed struct {
		note    doupplugin.EcosystemReleaseNote
		version *semver.Version
	}
	var known []parsed
	var unknown []doupplugin.EcosystemReleaseNote
	for _, note := range notes {
		version, ok := parseVersion(note.Version)
		if !ok || !targetOK {
			unknown = append(unknown, note)
			continue
		}
		if version.GreaterThan(targetVersion) {
			continue
		}
		known = append(known, parsed{note, version})
	}
	slices.SortStableFunc(known, func(a, b parsed) int { return b.version.Compare(a.version) })
	out := make([]doupplugin.EcosystemReleaseNote, 0, len(known)+len(unknown))
	for _, k := range known {
		out = append(out, k.note)
	}
	return append(out, unknown...)
}
