package main

import (
	"context"
	"sort"

	"github.com/Masterminds/semver/v3"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// eligibleVersions are the published versions a dependency may be offered, ascending: not deprecated, not newer than
// the `latest` dist-tag (which keeps a `next` channel away), & not a pre-release unless one is in use.
func eligibleVersions(pack *packument, prereleaseInUse bool) []*semver.Version {
	var cap *semver.Version
	if tag, ok := pack.DistTags["latest"]; ok {
		cap, _ = semver.StrictNewVersion(tag)
	}
	var out []*semver.Version
	for raw, meta := range pack.Versions {
		v, err := semver.StrictNewVersion(raw)
		if err != nil || meta.deprecated() || (cap != nil && v.GreaterThan(cap)) {
			continue
		}
		if v.Prerelease() != "" && !prereleaseInUse {
			continue
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LessThan(out[j]) })
	return out
}

func prereleaseInUse(dep sdk.Dependency, current *semver.Version) bool {
	if current.Prerelease() != "" {
		return true
	}
	for _, o := range dep.Occurrences {
		if usesPrerelease(o.CurrentVersion) {
			return true
		}
	}
	return false
}

func currentOf(dep sdk.Dependency) (*semver.Version, error) {
	v, err := semver.StrictNewVersion(dep.CurrentVersion)
	if err != nil {
		return nil, sdk.NewError(
			sdk.ErrInvalidInput,
			"the current version "+dep.CurrentVersion+" of "+dep.Name+" isn't a version",
			err,
		)
	}
	return v, nil
}

// selectVersions picks `next`, the newest eligible version every range allows, & `latest`, the newest overall.
func selectVersions(dep sdk.Dependency, pack *packument) (*sdk.Versions, error) {
	current, err := currentOf(dep)
	if err != nil {
		return nil, err
	}
	eligible := eligibleVersions(pack, prereleaseInUse(dep, current))
	var next, latest *semver.Version
	for _, v := range eligible {
		if !v.GreaterThan(current) {
			continue
		}
		latest = v
		ok := true
		for _, o := range dep.Occurrences {
			if !allows(o.CurrentVersion, v) {
				ok = false
				break
			}
		}
		if ok {
			next = v
		}
	}
	if latest == nil {
		return nil, nil
	}
	out := &sdk.Versions{Next: current.Original()}
	if next != nil {
		out.Next = next.Original()
	}
	if next == nil || latest.GreaterThan(next) {
		l := latest.Original()
		out.Latest = &l
	}
	return out, nil
}

// registryOf is the registry a dependency is installed from & the credentials to reach it with.
func (p *plugin) registryOf(dep sdk.Dependency) (url, auth string, err error) {
	url = defaultRegistry
	if dep.Registry != nil {
		url = *dep.Registry
	}
	if len(dep.Occurrences) == 0 {
		return url, "", nil
	}
	ix, err := p.index(false)
	if err != nil {
		return "", "", err
	}
	proj := ix.projectOf(dep.Occurrences[0].ManifestPath)
	if proj == nil {
		return url, "", nil
	}
	regs, err := ix.registries(proj)
	if err != nil {
		return "", "", err
	}
	if registryEqual(registryKey(regs.registryFor(dep.Name)), dep.Registry) {
		auth = regs.authorizationFor(dep.Name, url)
	}
	return url, auth, nil
}

func (p *plugin) lookup(ctx context.Context, dep sdk.Dependency) (*sdk.Versions, error) {
	url, auth, err := p.registryOf(dep)
	if err != nil {
		return nil, err
	}
	pack, err := p.fetchPackument(ctx, url, auth, dep.Name, false)
	if err != nil {
		return nil, err
	}
	return selectVersions(dep, pack)
}
