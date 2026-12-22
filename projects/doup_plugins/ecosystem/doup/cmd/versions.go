package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"
)

// release is a stable version an image has a tag for.
type release struct {
	tag     string
	version *semver.Version
}

// declaration is what one occurrence of a dependency says, & so which versions it allows.
type declaration struct {
	occurrence sdk.Occurrence
	exact      bool
	rng        *doupconfig.Range
}

func declarations(dep sdk.Dependency) ([]declaration, error) {
	if dep.Name == "" || len(dep.Occurrences) == 0 {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "missing dependency or occurrences", nil)
	}
	out := make([]declaration, len(dep.Occurrences))
	for i, o := range dep.Occurrences {
		d := declaration{occurrence: o}
		var err error
		if doupconfig.IsExactVersion(o.CurrentVersion) {
			// An exact tag is held to the versions compatible with it, as a caret range says.
			d.exact = true
			d.rng, err = doupconfig.ParseRange("^" + o.CurrentVersion)
		} else {
			d.rng, err = doupconfig.ParseRange(o.CurrentVersion)
		}
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid version "+o.CurrentVersion, err)
		}
		out[i] = d
	}
	return out, nil
}

func (d declaration) allows(r release) bool { return d.rng.Matches(r.tag) }

// behind is whether moving to r changes the occurrence: an exact tag below it, a range locked below it, or a range
// whose lock file doesn't lock it yet. A range with no lock file has nothing to change.
func (d declaration) behind(r release) bool {
	switch {
	case d.exact:
		current, err := semver.StrictNewVersion(d.occurrence.CurrentVersion)
		return err != nil || r.version.GreaterThan(current)
	case d.occurrence.LockedVersion != nil:
		locked, err := semver.StrictNewVersion(*d.occurrence.LockedVersion)
		return err != nil || r.version.GreaterThan(locked)
	default:
		return d.occurrence.LockPath != nil
	}
}

// releases are the stable versions among an image's tags, lowest first.
func (p *plugin) releases(ctx context.Context, image string) ([]release, error) {
	tags, err := p.registry.ListTags(ctx, image)
	if err != nil {
		return nil, registryError("failed to list the tags of "+image, err)
	}
	var out []release
	for _, tag := range tags {
		if v, err := semver.StrictNewVersion(tag); err == nil && v.Prerelease() == "" {
			out = append(out, release{tag: tag, version: v})
		}
	}
	slices.SortFunc(out, func(a, b release) int { return a.version.Compare(b.version) })
	return out, nil
}

// registryError maps a registry's failure onto a plugin error.
func registryError(message string, err error) error {
	var notFound *doupregistry.NotFoundError
	if errors.As(err, &notFound) {
		return sdk.NewError(sdk.ErrNotFound, message, err)
	}
	return sdk.NewError(sdk.ErrHTTP, message, err)
}

// lookup is the dependency's next & latest versions, see the ecosystem-doup/versions spec. When only a latest is
// offered, next is the current version, which the host takes to mean there is none.
func (p *plugin) lookup(ctx context.Context, dep sdk.Dependency) (*sdk.Versions, error) {
	decls, err := declarations(dep)
	if err != nil {
		return nil, err
	}
	releases, err := p.releases(ctx, dep.Name)
	if err != nil {
		return nil, err
	}
	return versionsOf(dep, decls, releases), nil
}

func versionsOf(dep sdk.Dependency, decls []declaration, releases []release) *sdk.Versions {
	if len(releases) == 0 {
		return nil
	}
	allowedByAll := func(r release) bool {
		return slices.IndexFunc(decls, func(d declaration) bool { return !d.allows(r) }) < 0
	}
	var next *release
	for i := len(releases) - 1; i >= 0; i-- {
		if allowedByAll(releases[i]) {
			next = &releases[i]
			break
		}
	}
	nextTag := ""
	// The host takes a next equal to the current version to mean none, so a lock repair of it can't be offered.
	if next != nil && next.tag != dep.CurrentVersion &&
		slices.IndexFunc(decls, func(d declaration) bool { return d.behind(*next) }) >= 0 {
		nextTag = next.tag
	}

	newest := releases[len(releases)-1]
	latestTag := ""
	current, _ := lenientVersion(dep.CurrentVersion)
	if !allowedByAll(newest) && newest.version.GreaterThan(current) {
		latestTag = newest.tag
	}
	switch {
	case nextTag == "" && latestTag == "":
		return nil
	case nextTag == "":
		return &sdk.Versions{Next: dep.CurrentVersion, Latest: &latestTag}
	case latestTag == "":
		return &sdk.Versions{Next: nextTag}
	}
	return &sdk.Versions{Next: nextTag, Latest: &latestTag}
}

// offers is whether lookup offers to, as its next or its latest.
func offers(versions *sdk.Versions, current, to string) bool {
	if versions == nil {
		return false
	}
	return (versions.Next == to && to != current) || (versions.Latest != nil && *versions.Latest == to)
}

// notes are a note without a body for every release above the dependency's current version, up to & including `to`,
// which makes the host ask where the notes are, see sources.
func (p *plugin) notes(ctx context.Context, dep sdk.Dependency, to string) ([]sdk.EcosystemReleaseNote, error) {
	if dep.Name == "" {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "missing dependency", nil)
	}
	last, err := semver.StrictNewVersion(to)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidInput, fmt.Sprintf("%q isn't a version", to), err)
	}
	releases, err := p.releases(ctx, dep.Name)
	if err != nil {
		return nil, err
	}
	current, _ := lenientVersion(dep.CurrentVersion)
	notes := []sdk.EcosystemReleaseNote{}
	for _, r := range releases {
		if r.version.GreaterThan(current) && !r.version.GreaterThan(last) {
			notes = append(notes, sdk.EcosystemReleaseNote{Version: r.tag, URL: "https://" + dep.Name})
		}
	}
	return notes, nil
}

// repositoryURL is a `https://github.com/<owner>/<name>` URL as notes-github takes it, without a `.git` suffix or
// trailing slash, or "" for any other.
func repositoryURL(source string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(source), "https://github.com/")
	if !ok {
		return ""
	}
	rest = strings.TrimSuffix(strings.TrimSuffix(rest, "/"), ".git")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return "https://github.com/" + rest
}

// sources says the notes of the versions are in the GitHub repository the newest one's image names as its source, for
// the `github` notes plugin. An image without such a label has none.
func (p *plugin) sources(ctx context.Context, dep sdk.Dependency, versions []string) ([]sdk.ReleaseSource, error) {
	if dep.Name == "" || len(versions) == 0 {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "missing dependency or versions", nil)
	}
	newest := ""
	var best *semver.Version
	for _, version := range versions {
		v, err := semver.StrictNewVersion(version)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidInput, fmt.Sprintf("%q isn't a version", version), err)
		}
		if best == nil || v.GreaterThan(best) {
			best, newest = v, version
		}
	}
	labels, err := p.registry.Labels(ctx, dep.Name, newest)
	if err != nil {
		return nil, registryError(fmt.Sprintf("failed to read the labels of %s:%s", dep.Name, newest), err)
	}
	repository := repositoryURL(labels[sourceLabel])
	if repository == "" {
		p.log.DebugContext(ctx, "the image has no GitHub source", "image", dep.Name)
		return []sdk.ReleaseSource{}, nil
	}
	name := dep.Name[strings.LastIndex(dep.Name, "/")+1:]
	return []sdk.ReleaseSource{{
		Notes:    "github",
		Source:   map[string]any{"repository": repository, "tagPrefixes": []any{name, ""}},
		Versions: versions,
	}}, nil
}
