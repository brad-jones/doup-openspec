package main

import (
	"context"
	"errors"
	"go/version"
	"slices"
	"strconv"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

func successor(name string) string {
	base, suffix, ok := module.SplitPathVersion(name)
	if !ok {
		return ""
	}
	if suffix == "" {
		return base + "/v2"
	}
	n, err := strconv.ParseUint(strings.TrimSuffix(suffix[2:], "-unstable"), 10, 32)
	if err != nil {
		return ""
	}
	return base + suffix[:2] + strconv.FormatUint(n+1, 10) + strings.TrimPrefix(suffix[2:], strconv.FormatUint(n, 10))
}

func (g *dependency) canMigrate() bool {
	return !slices.ContainsFunc(g.decls, func(d declaration) bool { return d.fork != nil })
}

func (g *dependency) advances(v string) bool {
	return compare(g.Name, v, g.CurrentVersion) > 0 && !slices.ContainsFunc(g.decls, func(d declaration) bool {
		return compare(g.Name, v, d.value) < 0
	})
}

// A nonempty requested version is checked for eligibility during application, not necessarily freshness.
func (p *plugin) lookup(ctx context.Context, g *dependency, requested string) (*sdk.Versions, error) {
	if language(g.Name) {
		all, err := p.releases(ctx)
		if err != nil {
			return nil, err
		}
		for _, v := range slices.Backward(all) {
			if (requested == "" || requested == v) && g.advances(v) {
				return &sdk.Versions{Next: v}, nil
			}
		}
		return nil, nil
	}
	mods, works := g.affected()
	files := append(mods, works...)
	next := g.CurrentVersion
	var latest *string
	for name := g.Name; name != ""; name = successor(name) {
		tags, err := p.tags(ctx, name)
		if name != g.Name && errors.Is(err, sdk.ErrNotFound) {
			break
		}
		if err != nil {
			return nil, err
		}
		v, err := p.best(ctx, g, files, name, tags, requested)
		if err != nil {
			return nil, err
		}
		if v != "" {
			if name == g.Name {
				next = v
			} else if semver.Compare(v, next) > 0 {
				latest = &v
			}
			if requested != "" {
				break
			}
		}
		if !g.canMigrate() || (requested != "" && module.Check(name, requested) == nil) {
			break
		}
	}
	if next == g.CurrentVersion && latest == nil {
		return nil, nil
	}
	return &sdk.Versions{Next: next, Latest: latest}, nil
}

func (p *plugin) best(
	ctx context.Context,
	g *dependency,
	files []*manifest,
	name string,
	tags []string,
	requested string,
) (string, error) {
	// Retractions come from @latest BEFORE excluding retracted versions, even a self-retraction.
	head := tags[len(tags)-1]
	for _, v := range slices.Backward(tags) {
		if semver.Prerelease(v) == "" {
			head = v
			break
		}
	}
	top, err := p.manifestAt(ctx, name, head)
	if err != nil {
		return "", err
	}
	allowPre := slices.ContainsFunc(g.decls, func(d declaration) bool {
		return semver.Prerelease(d.value) != "" && !module.IsPseudoVersion(d.value)
	})
	for _, v := range slices.Backward(tags) {
		if requested != "" && requested != v || !g.advances(v) {
			continue
		}
		if !allowPre && semver.Prerelease(v) != "" && !module.IsPseudoVersion(v) {
			continue
		}
		if slices.ContainsFunc(top.Retract, func(r *modfile.Retract) bool {
			return semver.Compare(v, r.Low) >= 0 && semver.Compare(v, r.High) <= 0
		}) {
			continue
		}
		m := top
		if v != head {
			m, err = p.manifestAt(ctx, name, v)
			if err != nil {
				return "", err
			}
		}
		if !g.compatible(files, module.Version{Path: name, Version: v}, m) {
			continue
		}
		return v, nil
	}
	return "", nil
}

func floor(line *modfile.Go) string {
	if line == nil {
		return "go1.16"
	}
	return "go" + line.Version
}

func (g *dependency) compatible(files []*manifest, v module.Version, m *modfile.File) bool {
	// A replacement's go.mod can legitimately declare the original module path.
	for _, d := range g.decls {
		if m.Module.Mod.Path != v.Path && (d.fork == nil || d.fork.Old.Path != m.Module.Mod.Path) {
			return false
		}
	}
	for _, f := range files {
		minimum := floor(f.minimum)
		if f.work != nil && f.minimum == nil {
			minimum = "go1.18"
		}
		if version.Compare(floor(m.Go), minimum) > 0 {
			return false
		}
		if r := f.replacement(
			v,
		); r != nil &&
			!slices.ContainsFunc(g.decls, func(d declaration) bool { return d.fork == r }) {
			return false
		}
		if f.work != nil {
			if f.members[v.Path] != nil {
				return false
			}
			continue
		}
		for _, e := range f.mod.Exclude {
			if e.Mod == v {
				return false
			}
		}
		for _, r := range f.mod.Require {
			if r.Mod.Path == v.Path && semver.Compare(r.Mod.Version, v.Version) > 0 {
				return false
			}
		}
	}
	return true
}
