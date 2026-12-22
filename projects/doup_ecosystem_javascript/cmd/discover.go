package main

import (
	"path"
	"sort"
	"strings"

	"github.com/Masterminds/semver/v3"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// located is a declaration with the project it belongs to.
type located struct {
	d      decl
	p      *project
	member string  // the workspace member's dir relative to the project, "" for its root
	reg    *string // the registry key of the dependency, nil for npm's own
}

func registryEqual(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// decls lists every registry dependency declaration of the workspace.
func (ix *index) decls() ([]located, error) {
	var out []located
	for _, p := range ix.projects {
		regs, err := ix.registries(p)
		if err != nil {
			return nil, err
		}
		var ds []decl
		for _, f := range p.manifests {
			found, err := manifestDecls(f, ix.files[f])
			if err != nil {
				return nil, err
			}
			ds = append(ds, found...)
		}
		for _, f := range p.yamls {
			found, err := yamlDecls(f, ix.files[f], path.Base(f) == "pnpm-workspace.yaml")
			if err != nil {
				return nil, err
			}
			ds = append(ds, found...)
		}
		for _, d := range ds {
			if p.names[d.name] {
				continue
			}
			member := ""
			if strings.HasSuffix(d.file, "package.json") {
				member = relTo(p.dir, path.Dir(d.file))
				if member == "." {
					member = ""
				}
			}
			out = append(out, located{d: d, p: p, member: member, reg: registryKey(regs.registryFor(d.name))})
		}
	}
	return out, nil
}

func (ix *index) lockedVersion(l located) (*string, error) {
	r, err := ix.reader(l.p)
	if err != nil || r == nil {
		return nil, err
	}
	if v, ok := lockedOf(r, l); ok {
		return &v, nil
	}
	return nil, nil
}

// isOverride is whether a declaration overrides a package anywhere in the tree, which the lock file doesn't record
// among the dependencies of the project.
func isOverride(l located) bool {
	if len(l.d.path) == 0 {
		return false
	}
	switch l.d.path[0] {
	case "overrides", "resolutions":
		return true
	case "pnpm":
		return len(l.d.path) > 1 && l.d.path[1] == "overrides"
	}
	return false
}

// lockedOf reads the locked version of a declaration, a pnpm catalog entry from the lock file's catalogs.
func lockedOf(r lockReader, l located) (string, bool) {
	if pl, ok := r.(pnpmLock); ok && l.d.at != nil && path.Base(l.d.file) == "pnpm-workspace.yaml" && len(l.d.path) > 0 {
		switch l.d.path[0] {
		case "catalog":
			return pl.catalogLocked("default", l.d.alias)
		case "catalogs":
			if len(l.d.path) > 2 {
				return pl.catalogLocked(l.d.path[1], l.d.alias)
			}
		}
		return "", false
	}
	return r.locked(l.member, l.d.alias, l.d.name, l.d.spec())
}

// dependencies reports the workspace's dependencies, one per name & registry.
func (ix *index) dependencies() ([]sdk.Dependency, error) {
	ls, err := ix.decls()
	if err != nil {
		return nil, err
	}
	type group struct {
		dep    sdk.Dependency
		locked []*semver.Version
		low    []*semver.Version
	}
	groups := map[string]*group{}
	var keys []string
	for _, l := range ls {
		reg := ""
		if l.reg != nil {
			reg = *l.reg
		}
		key := l.d.name + "\x00" + reg
		g := groups[key]
		if g == nil {
			g = &group{dep: sdk.Dependency{Name: l.d.name, Registry: l.reg}}
			groups[key] = g
			keys = append(keys, key)
		}
		locked, err := ix.lockedVersion(l)
		if err != nil {
			return nil, err
		}
		occ := sdk.Occurrence{ManifestPath: l.d.file, CurrentVersion: l.d.rng, LockedVersion: locked}
		if l.p.lock != "" {
			lock := l.p.lock
			occ.LockPath = &lock
		}
		g.dep.Occurrences = append(g.dep.Occurrences, occ)
		if locked != nil {
			g.locked = append(g.locked, semver.MustParse(*locked))
		}
		if v := lowest(l.d.rng); v != nil {
			g.low = append(g.low, v)
		}
	}
	sort.Strings(keys)
	out := make([]sdk.Dependency, 0, len(keys))
	for _, k := range keys {
		g := groups[k]
		sort.SliceStable(g.dep.Occurrences, func(i, j int) bool {
			return g.dep.Occurrences[i].ManifestPath < g.dep.Occurrences[j].ManifestPath
		})
		pool := g.locked
		if len(pool) == 0 {
			pool = g.low
		}
		if len(pool) == 0 {
			continue
		}
		min := pool[0]
		for _, v := range pool[1:] {
			if v.LessThan(min) {
				min = v
			}
		}
		g.dep.CurrentVersion = min.Original()
		out = append(out, g.dep)
	}
	return out, nil
}
