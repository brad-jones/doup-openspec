package main

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/pelletier/go-toml/v2"
)

type lockPackage struct {
	Name    string `toml:"name"`
	Version string `toml:"version"`
	Source  string `toml:"source"`
	// Dependencies are `name`, `name version` or `name version (source)`.
	Dependencies []string `toml:"dependencies"`
}

type lockFile struct {
	Packages []lockPackage `toml:"package"`
}

// belongsTo is whether a locked package's source is the registry, nil being crates.io.
func belongsTo(source string, registry *string) bool {
	if registry == nil {
		return strings.HasPrefix(source, "registry+https://github.com/rust-lang/crates.io-index") ||
			normalizeIndex(source) == "https://index.crates.io/" && strings.HasPrefix(source, "sparse+")
	}
	return strings.HasPrefix(source, "sparse+") && normalizeIndex(source) == *registry
}

type manifestFile struct {
	path  string
	src   []byte
	doc   *manifestDoc
	decls []declaration
	// lock is the lock file beside the workspace root of the manifest, "" without one.
	lock string
}

type span struct{ start, end int }

type occurrence struct {
	manifest string
	lock     string
	requires string
	locked   string
	// root is the workspace root of the manifest, where Cargo runs.
	root string
	// spans are where the requirement is written in the manifest, one per declaration.
	spans []span
}

type group struct {
	name     string
	registry *string
	occs     []occurrence
}

type scan struct {
	manifests map[string]*manifestFile
	locks     map[string]*lockFile
	groups    []*group
}

func (g *group) dependency() sdk.Dependency {
	dep := sdk.Dependency{Name: g.name, Registry: g.registry, Occurrences: []sdk.Occurrence{}}
	var current *version
	consider := func(v version) {
		if current == nil || compareVersions(v, *current) < 0 {
			current = &v
		}
	}
	var lowest *version
	for _, o := range g.occs {
		occ := sdk.Occurrence{ManifestPath: o.manifest, CurrentVersion: o.requires}
		if o.lock != "" {
			lock := o.lock
			occ.LockPath = &lock
		}
		if o.locked != "" {
			locked := o.locked
			occ.LockedVersion = &locked
			if v, err := parseVersion(locked); err == nil {
				consider(v)
			}
		}
		if req, err := parseRequirement(o.requires); err == nil {
			low := req.lowest()
			if lowest == nil || compareVersions(low, *lowest) < 0 {
				lowest = &low
			}
		}
		dep.Occurrences = append(dep.Occurrences, occ)
	}
	if current == nil {
		current = lowest
	}
	if current != nil {
		dep.CurrentVersion = current.String()
	}
	return dep
}

func skipDir(name, dir string) bool {
	switch name {
	case ".git", "vendor", "node_modules":
		return true
	case "target":
		_, err := os.Stat(filepath.Join(dir, "Cargo.toml"))
		return err == nil
	}
	return false
}

func ioError(rel string, err error) error {
	return sdk.NewError(sdk.ErrIo, "failed to read "+rel, err)
}

func (p *plugin) scan(ctx context.Context) (*scan, error) {
	s := &scan{manifests: map[string]*manifestFile{}, locks: map[string]*lockFile{}}
	var manifests []string
	err := filepath.WalkDir(workspace, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if file != workspace && skipDir(d.Name(), filepath.Dir(file)) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "Cargo.toml" {
			rel, err := filepath.Rel(workspace, file)
			if err != nil {
				return err
			}
			manifests = append(manifests, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return nil, sdk.NewError(sdk.ErrIo, "failed to walk the workspace", err)
	}
	slices.Sort(manifests)
	for _, rel := range manifests {
		src, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(rel)))
		if err != nil {
			return nil, ioError(rel, err)
		}
		doc, err := parseManifest(src)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse "+rel, err)
		}
		decls, err := doc.declarations()
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "invalid dependency in "+rel, err)
		}
		s.manifests[rel] = &manifestFile{path: rel, src: src, doc: doc, decls: decls}
	}
	for _, m := range s.manifests {
		root := s.workspaceRoot(m.path)
		lock := path.Join(root, "Cargo.lock")
		if _, err := os.Stat(filepath.Join(workspace, filepath.FromSlash(lock))); err == nil {
			m.lock = lock
			if _, done := s.locks[lock]; !done {
				data, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(lock)))
				if err != nil {
					return nil, ioError(lock, err)
				}
				var lf lockFile
				if err := toml.Unmarshal(data, &lf); err != nil {
					return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse "+lock, err)
				}
				s.locks[lock] = &lf
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, ioError(lock, err)
		}
	}
	if err := p.group(ctx, s); err != nil {
		return nil, err
	}
	return s, nil
}

// workspaceRoot is the directory whose Cargo.lock the manifest uses: its own with a [workspace], else the nearest
// ancestor's that doesn't exclude it, else its own.
func (s *scan) workspaceRoot(manifest string) string {
	dir := path.Dir(manifest)
	if s.manifests[manifest].doc.hasWorkspace() {
		return dir
	}
	for up := dir; up != "."; {
		up = path.Dir(up)
		m, ok := s.manifests[path.Join(up, "Cargo.toml")]
		if !ok || !m.doc.hasWorkspace() {
			continue
		}
		rel := strings.TrimPrefix(dir, up+"/")
		if up == "." {
			rel = dir
		}
		excluded := slices.ContainsFunc(m.doc.workspaceExcludes(), func(ex string) bool {
			ex = path.Clean(ex)
			if ok, _ := path.Match(ex, rel); ok {
				return true
			}
			return rel == ex || strings.HasPrefix(rel, ex+"/")
		})
		if !excluded {
			return up
		}
		return dir
	}
	return dir
}

func (p *plugin) group(ctx context.Context, s *scan) error {
	index := map[string]*group{}
	configs := map[string][]cargoConfigFile{}
	for _, rel := range slices.Sorted(maps.Keys(s.manifests)) {
		m := s.manifests[rel]
		// Cargo runs in the workspace root, so it reads the Cargo config from there & above, never from a member.
		dir := s.workspaceRoot(rel)
		for _, decl := range m.decls {
			req, err := parseRequirement(decl.requires)
			if err != nil {
				return sdk.NewError(sdk.ErrInvalidWorkspace, "invalid requirement of "+decl.name+" in "+rel, err)
			}
			var registry *string
			if decl.registry != "" {
				if _, ok := configs[dir]; !ok {
					if configs[dir], err = p.cargoConfigs(dir); err != nil {
						return err
					}
				}
				idx, ok := p.aliasIndex(configs[dir], decl.registry)
				if !ok {
					p.log.WarnContext(ctx, "skipping a dependency of an unusable registry",
						"manifest", rel, "dependency", decl.name, "registry", decl.registry)
					continue
				}
				registry = &idx
			}
			key := strings.ToLower(strings.ReplaceAll(decl.name, "_", "-")) + "\x00"
			if registry != nil {
				key += *registry
			}
			g := index[key]
			if g == nil {
				g = &group{name: decl.name, registry: registry}
				index[key] = g
				s.groups = append(s.groups, g)
			}
			occ := occurrence{
				manifest: rel, root: dir, lock: m.lock, requires: decl.requires, spans: []span{{decl.start, decl.end}},
			}
			if lf := s.locks[m.lock]; lf != nil {
				occ.locked = lockedVersion(lf, decl.name, registry, req)
			}
			if i := slices.IndexFunc(g.occs, func(o occurrence) bool {
				return o.manifest == occ.manifest && o.requires == occ.requires
			}); i >= 0 {
				g.occs[i].spans = append(g.occs[i].spans, occ.spans...)
			} else {
				g.occs = append(g.occs, occ)
			}
		}
	}
	slices.SortFunc(s.groups, func(a, b *group) int {
		return cmp.Or(
			strings.Compare(ptrString(a.registry), ptrString(b.registry)),
			strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)),
		)
	})
	for _, g := range s.groups {
		slices.SortFunc(g.occs, func(a, b occurrence) int {
			return cmp.Or(strings.Compare(a.manifest, b.manifest), strings.Compare(a.requires, b.requires))
		})
	}
	return nil
}

func ptrString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// lockedVersion is the highest locked package of the crate & registry that satisfies req.
func lockedVersion(lf *lockFile, name string, registry *string, req requirement) string {
	var best *version
	for _, pkg := range lf.Packages {
		if !sameCrate(pkg.Name, name) || !belongsTo(pkg.Source, registry) {
			continue
		}
		v, err := parseVersion(pkg.Version)
		if err != nil || !req.matches(v) {
			continue
		}
		if best == nil || compareVersions(v, *best) > 0 {
			best = &v
		}
	}
	if best == nil {
		return ""
	}
	return best.String()
}

// find is the scanned dependency a request names.
func (s *scan) find(dep sdk.Dependency) *group {
	for _, g := range s.groups {
		if sameCrate(g.name, dep.Name) && ptrString(g.registry) == ptrString(dep.Registry) &&
			(g.registry == nil) == (dep.Registry == nil) {
			return g
		}
	}
	return nil
}

// direct is whether a workspace member (a source-less package that is one of the scanned manifests, not a path
// dependency) depends on the package, as opposed to only a dependency
// of another package, which keeps a version a member's requirement no longer needs.
func (lf *lockFile) direct(pkg lockPackage, members map[string]bool) bool {
	for _, member := range lf.Packages {
		if member.Source != "" || !members[member.Name] {
			continue
		}
		for _, dep := range member.Dependencies {
			name, rest, _ := strings.Cut(dep, " ")
			ver, src, _ := strings.Cut(rest, " ")
			src = strings.Trim(src, "()")
			if sameCrate(name, pkg.Name) && (ver == "" || ver == pkg.Version) && (src == "" || src == pkg.Source) {
				return true
			}
		}
	}
	return false
}

// memberNames are the package names of the scanned manifests.
func (s *scan) memberNames() map[string]bool {
	names := map[string]bool{}
	for _, m := range s.manifests {
		for _, l := range m.doc.leaves {
			if l.kind == leafString && len(l.path) == 2 && l.path[0] == "package" && l.path[1] == "name" {
				names[l.str] = true
			}
		}
	}
	return names
}
