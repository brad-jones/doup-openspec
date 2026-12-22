package main

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	gitignore "github.com/sabhiram/go-gitignore"
	"go.yaml.in/yaml/v3"
)

type kind string

const (
	kindNone  kind = ""
	kindBun   kind = "bun"
	kindNPM   kind = "npm"
	kindPNPM  kind = "pnpm"
	kindYarn1 kind = "yarn1"
	kindYarn2 kind = "yarn"
)

var lockNames = []struct {
	file string
	tool string
}{
	{"bun.lock", "bun"},
	{"bun.lockb", "bun"},
	{"npm-shrinkwrap.json", "npm"},
	{"package-lock.json", "npm"},
	{"pnpm-lock.yaml", "pnpm"},
	{"yarn.lock", "yarn"},
}

// project is a package manager's unit of work: a root, the lock file beside it & the workspace members it locks.
type project struct {
	dir       string // relative to the workspace, "" for its root
	kind      kind
	lock      string // relative path of the lock file, "" without one
	manifests []string
	yamls     []string // pnpm-workspace.yaml & .yarnrc.yml of the root
	patterns  []string
	names     map[string]bool // the package names of the members, which aren't registry dependencies
	pin       string          // the root's packageManager, eg: `pnpm@9.15.0`
	regs      *registries
	reader    lockReader
	readerErr error
	readerSet bool
}

// isWorkspace is whether the project has members besides a root manifest of its own.
func (p *project) isWorkspace() bool {
	return len(p.patterns) > 0 || len(p.manifests) > 1 ||
		(len(p.manifests) == 1 && path.Dir(p.manifests[0]) != orDot(p.dir))
}

func orDot(dir string) string {
	if dir == "" {
		return "."
	}
	return dir
}

type dirInfo struct {
	manifest []byte
	hasPkg   bool
	locks    []string
	pnpmWs   []byte
	yarnrc   []byte
}

type index struct {
	root     string
	projects []*project
	files    map[string][]byte // every manifest & yaml file read, by relative path
	env      func(string) (string, bool)
}

func skipDir(name string) bool { return name == "node_modules" || name == ".git" }

type ignorer struct {
	base   string
	m      *gitignore.GitIgnore
	except *gitignore.GitIgnore // the `!` lines, as patterns of what they un-ignore
}

// scan reads the workspace into projects, offline.
func scan(root string, env func(string) (string, bool)) (*index, error) {
	dirs := map[string]*dirInfo{}
	get := func(d string) *dirInfo {
		if dirs[d] == nil {
			dirs[d] = &dirInfo{}
		}
		return dirs[d]
	}
	var ignorers []ignorer
	ignored := func(rel string, isDir bool) bool {
		result := false
		for _, ig := range ignorers {
			sub := rel
			if ig.base != "" {
				var ok bool
				if sub, ok = strings.CutPrefix(rel, ig.base+"/"); !ok {
					continue
				}
			}
			if isDir {
				sub += "/"
			}
			// Deeper files have the last word, & their `!` exceptions count as much as their ignores.
			if _, pattern := ig.m.MatchesPathHow(sub); pattern != nil {
				result = !pattern.Negate
			} else if ig.except != nil && ig.except.MatchesPath(sub) {
				// The library only sees an exception that undoes an ignore of the same file.
				result = false
			}
		}
		return result
	}
	fsys := os.DirFS(root)
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return sdk.NewError(sdk.ErrIo, "failed to read "+p, err)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		rel := p
		if d.IsDir() {
			if p != "." && (skipDir(d.Name()) || ignored(rel, true)) {
				return fs.SkipDir
			}
			base := p
			if base == "." {
				base = ""
			}
			if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path.Join(base, ".gitignore")))); err == nil {
				lines := strings.Split(string(data), "\n")
				ig := ignorer{base: base, m: gitignore.CompileIgnoreLines(lines...)}
				var exceptions []string
				for _, l := range lines {
					if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "!"); ok {
						exceptions = append(exceptions, rest)
					}
				}
				if len(exceptions) > 0 {
					ig.except = gitignore.CompileIgnoreLines(exceptions...)
				}
				ignorers = append(ignorers, ig)
			}
			return nil
		}
		dir := path.Dir(p)
		if dir == "." {
			dir = ""
		}
		name := d.Name()
		var isLock bool
		for _, l := range lockNames {
			isLock = isLock || l.file == name
		}
		if name != "package.json" && name != "pnpm-workspace.yaml" && name != ".yarnrc.yml" && !isLock {
			return nil
		}
		if ignored(rel, false) {
			return nil
		}
		info := get(dir)
		if isLock {
			info.locks = append(info.locks, name)
			return nil
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			return sdk.NewError(sdk.ErrIo, "failed to read "+p, err)
		}
		switch name {
		case "package.json":
			info.manifest, info.hasPkg = data, true
		case "pnpm-workspace.yaml":
			info.pnpmWs = data
		case ".yarnrc.yml":
			info.yarnrc = data
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	ix := &index{root: root, files: map[string][]byte{}, env: env}
	var order []string
	for d, info := range dirs {
		// A pnpm workspace root may have a lock file & a pnpm-workspace.yaml but no package.json.
		if info.hasPkg || len(info.locks) > 0 || info.pnpmWs != nil {
			order = append(order, d)
		}
	}
	sort.Slice(order, func(i, j int) bool {
		di, dj := strings.Count(order[i], "/")+btoi(order[i] != ""), strings.Count(order[j], "/")+btoi(order[j] != "")
		if di != dj {
			return di < dj
		}
		return order[i] < order[j]
	})
	byDir := map[string]*project{}
	for _, d := range order {
		info := dirs[d]
		manifestPath := join(d, "package.json")
		var manifests []string
		if info.hasPkg {
			if _, err := manifestDecls(manifestPath, info.manifest); err != nil {
				return nil, err
			}
			ix.files[manifestPath] = info.manifest
			manifests = []string{manifestPath}
		}
		if len(info.locks) == 0 && info.hasPkg {
			if owner := ownerOf(byDir, d); owner != nil {
				owner.manifests = append(owner.manifests, manifestPath)
				owner.names[jsonField(info.manifest, "name")] = true
				continue
			}
		}
		p := &project{
			dir:       d,
			manifests: manifests,
			names:     map[string]bool{jsonField(info.manifest, "name"): true},
		}
		p.pin = jsonField(info.manifest, "packageManager")
		p.patterns = workspacePatterns(info.manifest)
		if info.pnpmWs != nil {
			var ws struct {
				Packages []string `yaml:"packages"`
			}
			if err := yaml.Unmarshal(info.pnpmWs, &ws); err != nil {
				return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse "+join(d, "pnpm-workspace.yaml"), err)
			}
			p.patterns = append(p.patterns, ws.Packages...)
			f := join(d, "pnpm-workspace.yaml")
			ix.files[f] = info.pnpmWs
			p.yamls = append(p.yamls, f)
		}
		if info.yarnrc != nil {
			f := join(d, ".yarnrc.yml")
			ix.files[f] = info.yarnrc
			p.yamls = append(p.yamls, f)
		}
		if err := ix.detect(p, info); err != nil {
			return nil, err
		}
		byDir[d] = p
		ix.projects = append(ix.projects, p)
	}
	for _, p := range ix.projects {
		delete(p.names, "")
		sort.Strings(p.manifests)
	}
	return ix, nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func join(dir, file string) string { return path.Join(dir, file) }

// ownerOf finds the nearest project above dir whose workspace patterns match it.
func ownerOf(projects map[string]*project, dir string) *project {
	for anc := path.Dir(dir); ; anc = path.Dir(anc) {
		if anc == "." {
			anc = ""
		}
		if p := projects[anc]; p != nil && matches(p.patterns, relTo(anc, dir)) {
			return p
		}
		if anc == "" {
			return nil
		}
	}
}

func relTo(base, dir string) string {
	if base == "" {
		return dir
	}
	if dir == base {
		return ""
	}
	return strings.TrimPrefix(dir, base+"/")
}

func matches(patterns []string, rel string) bool {
	hit := false
	for _, pat := range patterns {
		neg := strings.HasPrefix(pat, "!")
		pat = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(pat, "!"), "./"), "/")
		if ok, _ := doublestar.Match(pat, rel); ok {
			hit = !neg
		}
	}
	return hit
}

// detect settles a project's package manager & lock file from the lock files beside its manifest.
func (ix *index) detect(p *project, info *dirInfo) error {
	if len(info.locks) == 0 {
		return nil
	}
	tools := map[string][]string{}
	for _, l := range lockNames {
		for _, f := range info.locks {
			if f == l.file {
				tools[l.tool] = append(tools[l.tool], f)
			}
		}
	}
	chosen := ""
	if len(tools) == 1 {
		for t := range tools {
			chosen = t
		}
	} else {
		pm, _, _ := strings.Cut(p.pin, "@")
		if _, ok := tools[pm]; !ok {
			sort.Strings(info.locks)
			return sdk.NewError(
				sdk.ErrInvalidWorkspace,
				"conflicting lock files in "+orRoot(
					p.dir,
				)+": "+strings.Join(
					info.locks,
					", ",
				)+", set packageManager to choose one",
				nil,
			)
		}
		chosen = pm
	}
	for _, l := range lockNames {
		if l.tool == chosen && contains(tools[chosen], l.file) {
			p.lock = join(p.dir, l.file)
			break
		}
	}
	p.kind = kind(chosen)
	if chosen == "yarn" {
		data, err := os.ReadFile(filepath.Join(ix.root, filepath.FromSlash(p.lock)))
		if err != nil {
			return sdk.NewError(sdk.ErrIo, "failed to read "+p.lock, err)
		}
		if !isBerryLock(data) {
			p.kind = kindYarn1
		}
	}
	return nil
}

func orRoot(dir string) string {
	if dir == "" {
		return "the workspace root"
	}
	return dir
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (ix *index) registries(p *project) (*registries, error) {
	if p.regs == nil {
		r, err := loadRegistries(filepath.Join(ix.root, filepath.FromSlash(p.dir)), ix.env)
		if err != nil {
			return nil, err
		}
		p.regs = r
	}
	return p.regs, nil
}

// reader is the project's lock file reader, nil for a lock file that can't be read (a binary bun.lockb) or none.
func (ix *index) reader(p *project) (lockReader, error) {
	if p.readerSet {
		return p.reader, p.readerErr
	}
	p.readerSet = true
	if p.lock == "" || strings.HasSuffix(p.lock, ".lockb") {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(ix.root, filepath.FromSlash(p.lock)))
	if err != nil {
		p.readerErr = sdk.NewError(sdk.ErrIo, "failed to read "+p.lock, err)
		return nil, p.readerErr
	}
	parse := map[kind]func([]byte) (lockReader, error){
		kindBun: parseBunLock, kindNPM: parseNpmLock, kindPNPM: parsePnpmLock, kindYarn1: parseYarn1Lock, kindYarn2: parseYarnBerryLock,
	}[p.kind]
	r, err := parse(data)
	if err != nil {
		p.readerErr = sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse "+p.lock, err)
		return nil, p.readerErr
	}
	p.reader = r
	return r, nil
}
