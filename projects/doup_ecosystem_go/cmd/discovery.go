package main

import (
	"context"
	"errors"
	"fmt"
	"go/version"
	"io/fs"
	"maps"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

type manifest struct {
	name          string
	data          []byte
	mod           *modfile.File
	work          *modfile.WorkFile
	minimum       *modfile.Go
	preference    *modfile.Toolchain
	replacements  []*modfile.Replace
	members       map[string]*manifest
	works         []*manifest
	dependants    []*manifest
	workspaceOnly bool
	sums          map[string]bool
	sumPath       string
}

type declaration struct {
	file    *manifest
	require *modfile.Require
	fork    *modfile.Replace
	line    *modfile.Line
	value   string
	direct  bool
}

type dependency struct {
	sdk.Dependency
	decls []declaration
}

type index struct {
	files  map[string]*manifest
	groups map[string]*dependency
}

func language(name string) bool { return name == "go" || name == "toolchain" }

func compare(name, a, b string) int {
	if language(name) {
		return version.Compare("go"+strings.TrimPrefix(a, "go"), "go"+strings.TrimPrefix(b, "go"))
	}
	return semver.Compare(a, b)
}

func (p *plugin) scan(ctx context.Context) (*index, error) {
	return discover(ctx, os.DirFS(workspace), p.proxy)
}

func discover(ctx context.Context, root fs.FS, proxy string) (*index, error) {
	idx := &index{files: map[string]*manifest{}, groups: map[string]*dependency{}}
	err := fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			if err == nil {
				err = ctx.Err()
			}
			return sdk.NewError(sdk.ErrIo, "walking "+name, err)
		}
		if d.IsDir() && (d.Name() == "vendor" || d.Name() == ".git") {
			return fs.SkipDir
		}
		if !d.Type().IsRegular() || (d.Name() != "go.mod" && d.Name() != "go.work") {
			return nil
		}
		data, err := fs.ReadFile(root, name)
		if err != nil {
			return sdk.NewError(sdk.ErrIo, "reading "+name, err)
		}
		f, err := parseManifest(name, data)
		if err != nil {
			return err
		}
		if f.mod != nil {
			sumPath := path.Join(path.Dir(name), "go.sum")
			info, err := fs.Lstat(root, sumPath)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return sdk.NewError(sdk.ErrIo, "checking "+sumPath, err)
			}
			if err == nil && info.Mode().IsRegular() {
				sum, err := fs.ReadFile(root, sumPath)
				if err != nil {
					return sdk.NewError(sdk.ErrIo, "reading "+sumPath, err)
				}
				f.sumPath, f.sums = sumPath, parseSums(sum)
			}
		}
		idx.files[name] = f
		return nil
	})
	if err != nil {
		return nil, err
	}
	names := slices.Sorted(maps.Keys(idx.files))
	for _, name := range names {
		f := idx.files[name]
		for _, r := range f.replacements {
			if r.New.Version == "" && idx.local(f, r.New.Path) == nil {
				return nil, sdk.NewError(sdk.ErrInvalidWorkspace, name+": invalid local replacement "+r.New.Path, nil)
			}
		}
		if f.work == nil {
			continue
		}
		for _, use := range f.work.Use {
			m := idx.local(f, use.Path)
			if m == nil || f.members[m.mod.Module.Mod.Path] != nil {
				return nil, sdk.NewError(sdk.ErrInvalidWorkspace, name+": invalid or duplicate member "+use.Path, nil)
			}
			f.members[m.mod.Module.Mod.Path] = m
			m.works = append(m.works, f)
		}
	}
	for _, name := range names {
		if err := idx.collect(idx.files[name], proxy); err != nil {
			return nil, err
		}
	}
	for name, g := range idx.groups {
		if !slices.ContainsFunc(g.decls, func(d declaration) bool { return d.direct }) {
			delete(idx.groups, name)
		}
	}
	return idx, nil
}

func parseManifest(name string, data []byte) (*manifest, error) {
	f := &manifest{name: name, data: data}
	if path.Base(name) == "go.work" {
		w, err := modfile.ParseWork(name, data, nil)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "parsing "+name, err)
		}
		f.work, f.minimum, f.preference, f.replacements = w, w.Go, w.Toolchain, w.Replace
		f.members = map[string]*manifest{}
	} else {
		m, err := modfile.Parse(name, data, nil)
		if err != nil || m.Module == nil {
			return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "parsing module "+name, err)
		}
		f.mod, f.minimum, f.preference, f.replacements = m, m.Go, m.Toolchain, m.Replace
	}
	return f, nil
}

// Index every `module version` that go.sum records a hash for, whether of the module's content or only its go.mod.
func parseSums(data []byte) map[string]bool {
	sums := map[string]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && strings.HasPrefix(fields[2], "h1:") {
			sums[fields[0]+" "+strings.TrimSuffix(fields[1], "/go.mod")] = true
		}
	}
	return sums
}

// Only resolve against manifests reached by the physical walk, never through a symlink.
func (idx *index) local(f *manifest, dir string) *manifest {
	if path.IsAbs(dir) || strings.Contains(dir, `\`) {
		return nil
	}
	name := path.Join(path.Dir(f.name), dir, "go.mod")
	if !fs.ValidPath(name) {
		return nil
	}
	return idx.files[name]
}

func (f *manifest) replacement(v module.Version) *modfile.Replace {
	var wildcard *modfile.Replace
	for _, r := range f.replacements {
		if r.Old == v {
			return r
		}
		if r.Old.Path == v.Path && r.Old.Version == "" {
			wildcard = r
		}
	}
	return wildcard
}

func owner(m *modfile.File, pkg string) string {
	best := m.Module.Mod.Path
	if !within(pkg, best) {
		best = ""
	}
	for _, r := range m.Require {
		if len(r.Mod.Path) > len(best) && within(pkg, r.Mod.Path) {
			best = r.Mod.Path
		}
	}
	return best
}

func within(pkg, base string) bool { return pkg == base || strings.HasPrefix(pkg, base+"/") }

func (idx *index) collect(f *manifest, proxy string) error {
	add := func(name string, d declaration) {
		g := idx.groups[name]
		if g == nil {
			g = &dependency{Dependency: sdk.Dependency{Name: name}}
			if !language(name) && proxy != publicProxy {
				g.Registry = &proxy
			}
			idx.groups[name] = g
		}
		if g.CurrentVersion == "" || compare(name, d.value, g.CurrentVersion) < 0 {
			g.CurrentVersion = d.value
			if name == "toolchain" {
				g.CurrentVersion = strings.TrimPrefix(d.value, "go")
			}
		}
		d.file = f
		g.decls = append(g.decls, d)
		occ := sdk.Occurrence{ManifestPath: f.name, CurrentVersion: d.value}
		if f.sums[name+" "+d.value] && !language(name) {
			lock, locked := f.sumPath, d.value
			occ.LockPath, occ.LockedVersion = &lock, &locked
		}
		g.Occurrences = append(g.Occurrences, occ)
	}
	if f.minimum != nil {
		add("go", declaration{line: f.minimum.Syntax, value: f.minimum.Version, direct: true})
	}
	if t := f.preference; t != nil && t.Name != "default" {
		if !version.IsValid(t.Name) {
			return sdk.NewError(sdk.ErrUnsupported, f.name+": nonstandard toolchain", nil)
		}
		add("toolchain", declaration{line: t.Syntax, value: t.Name, direct: true})
	}
	for _, r := range f.replacements {
		if r.New.Version != "" {
			add(r.New.Path, declaration{fork: r, line: r.Syntax, value: r.New.Version, direct: true})
		}
	}
	if f.mod == nil {
		return nil
	}
	tools := map[string]bool{}
	for _, tool := range f.mod.Tool {
		tools[owner(f.mod, tool.Path)] = true
	}
	for _, req := range f.mod.Require {
		v := req.Mod
		repl := f.replacement(v)
		masked := repl != nil
		if repl != nil && repl.New.Version == "" {
			m := idx.local(f, repl.New.Path)
			m.dependants = append(m.dependants, f)
		}
		for n, w := range f.works {
			member := w.members[v.Path]
			override := w.replacement(v)
			hidden := member != nil || override != nil || repl != nil
			if n > 0 && hidden != masked {
				return sdk.NewError(sdk.ErrUnsupported, f.name+": conflicting workspaces for "+v.Path, nil)
			}
			masked = hidden
			if override != nil && override.New.Version == "" {
				member = idx.local(w, override.New.Path)
			}
			if member != nil {
				member.dependants = append(member.dependants, f)
				if repl == nil {
					f.workspaceOnly = true
				}
			}
		}
		if !masked {
			add(v.Path, declaration{require: req, line: req.Syntax, value: v.Version, direct: !req.Indirect || tools[v.Path]})
		}
	}
	return nil
}

func (idx *index) dependencies() []sdk.Dependency {
	out := make([]sdk.Dependency, 0, len(idx.groups))
	for _, name := range slices.Sorted(maps.Keys(idx.groups)) {
		out = append(out, idx.groups[name].Dependency)
	}
	return out
}

func (p *plugin) find(ctx context.Context, dep sdk.Dependency) (*dependency, error) {
	if dep.Name == "" || len(dep.Occurrences) == 0 {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "missing dependency or occurrences", nil)
	}
	for _, o := range dep.Occurrences {
		if !fs.ValidPath(o.ManifestPath) || strings.Contains(o.ManifestPath, `\`) {
			return nil, sdk.NewError(sdk.ErrInvalidInput, "invalid occurrence path", nil)
		}
		part := ""
		for _, s := range strings.Split(o.ManifestPath, "/") {
			part = path.Join(part, s)
			info, err := os.Lstat(path.Join(workspace, part))
			if os.IsNotExist(err) {
				return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "missing "+o.ManifestPath, nil)
			}
			if err != nil {
				return nil, sdk.NewError(sdk.ErrIo, "checking "+part, err)
			}
			if info.Mode()&fs.ModeSymlink != 0 {
				return nil, sdk.NewError(sdk.ErrInvalidInput, "symlink in "+part, nil)
			}
		}
	}
	idx, err := p.scan(ctx)
	if err != nil {
		return nil, err
	}
	g := idx.groups[dep.Name]
	if g == nil {
		return nil, sdk.NewError(
			sdk.ErrInvalidWorkspace,
			fmt.Sprintf("%s no longer declares %s", dep.Occurrences[0].ManifestPath, dep.Name),
			nil,
		)
	}
	if !reflect.DeepEqual(g.Registry, dep.Registry) {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "incorrect registry", nil)
	}
	for i, o := range dep.Occurrences {
		if i >= len(g.Occurrences) || !reflect.DeepEqual(o, g.Occurrences[i]) {
			return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "stale declaration in "+o.ManifestPath, nil)
		}
	}
	if len(g.Occurrences) > len(dep.Occurrences) {
		return nil, sdk.NewError(
			sdk.ErrInvalidWorkspace,
			"new declaration in "+g.Occurrences[len(dep.Occurrences)].ManifestPath,
			nil,
		)
	}
	if dep.CurrentVersion != g.CurrentVersion {
		return nil, sdk.NewError(sdk.ErrInvalidInput, "incorrect current version", nil)
	}
	return g, nil
}

// Keep dependants after the modules they consume, including shared or cyclic closures.
func (g *dependency) affected() ([]*manifest, []*manifest) {
	var mods, works []*manifest
	seen := map[*manifest]bool{}
	var visit func(*manifest)
	visit = func(f *manifest) {
		if seen[f] {
			return
		}
		seen[f] = true
		if f.work != nil {
			works = append(works, f)
			return
		}
		for _, w := range f.works {
			visit(w)
		}
		for _, consumer := range f.dependants {
			visit(consumer)
		}
		mods = append(mods, f)
	}
	for _, d := range g.decls {
		visit(d.file)
		if d.file.work != nil && d.fork != nil {
			for _, name := range slices.Sorted(maps.Keys(d.file.members)) {
				m := d.file.members[name]
				for _, r := range m.mod.Require {
					if d.file.replacement(r.Mod) == d.fork {
						visit(m)
					}
				}
			}
		}
	}
	slices.Reverse(mods)
	return mods, works
}
