package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

type update struct {
	group       *dependency
	target      module.Version
	mods, works []*manifest
	edits       map[string][]byte
	vendors     map[string]bool
	imports     map[*manifest][]string
}

func (p *plugin) apply(ctx context.Context, g *dependency, to string) error {
	if !g.advances(to) || (!language(g.Name) && module.CanonicalVersion(to) != to) {
		return sdk.NewError(sdk.ErrInvalidInput, "invalid target for "+g.Name, nil)
	}
	eligible, err := p.lookup(ctx, g, to)
	if err != nil {
		return err
	}
	if eligible == nil {
		return sdk.NewError(sdk.ErrInvalidInput, "ineligible target for "+g.Name, nil)
	}
	dest := g.Name
	if eligible.Latest != nil {
		base, _, _ := module.SplitPathVersion(g.Name)
		dest = base + "/" + semver.Major(to)
		if strings.HasPrefix(base, "gopkg.in/") {
			dest = base + "." + semver.Major(to)
		}
	}
	u, err := plan(g, module.Version{Path: dest, Version: to})
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return sdk.NewError(sdk.ErrIo, "opening workspace", err)
	}
	defer func() { _ = root.Close() }()
	for _, f := range slices.Concat(u.mods, u.works) {
		v := path.Join(path.Dir(f.name), "vendor")
		if info, err := root.Lstat(v); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return sdk.NewError(sdk.ErrInvalidWorkspace, "unsafe vendor tree "+v, nil)
		}
		info, err := root.Lstat(v + "/modules.txt")
		if err == nil && info.Mode().IsRegular() {
			u.vendors[v] = true
		} else if err != nil && !os.IsNotExist(err) {
			return sdk.NewError(sdk.ErrIo, "checking "+v, err)
		}
	}
	before, err := u.snapshot(root.FS())
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(u.edits)) {
		if err := root.WriteFile(name, u.edits[name], 0o644); err != nil {
			return sdk.NewError(sdk.ErrIo, "editing "+name, err)
		}
	}
	p.log.InfoContext(ctx, "updating Go dependency", "module", g.Name, "target", to)
	if err := p.maintain(ctx, u); err != nil {
		return err
	}
	after, err := u.snapshot(root.FS())
	if err != nil {
		return err
	}
	if !maps.Equal(before, after) {
		return sdk.NewError(sdk.ErrInvalidWorkspace, "tool modified files outside the update", nil)
	}
	return u.verify(root.FS())
}

type edit struct {
	start, end int
	value      string
}

func replaceToken(line *modfile.Line, value string) edit {
	end := line.End.Byte
	return edit{end - len(line.Token[len(line.Token)-1]), end, value}
}

// Remove a whole line with its suffix comment, & the blank line separating it from the previous block if
// nothing follows it within that block.
func dropLine(data []byte, line *modfile.Line) edit {
	start := bytes.LastIndexByte(data[:line.Start.Byte], '\n') + 1
	end := len(data)
	if i := bytes.IndexByte(data[line.End.Byte:], '\n'); i >= 0 {
		end = line.End.Byte + i + 1
	}
	if start >= 2 && data[start-1] == '\n' && data[start-2] == '\n' && (end == len(data) || data[end] == '\n') {
		start--
	}
	return edit{start, end, ""}
}

func edited(data []byte, changes []edit) []byte {
	slices.SortFunc(changes, func(a, b edit) int { return b.start - a.start })
	out := slices.Clone(data)
	for _, e := range changes {
		out = slices.Replace(out, e.start, e.end, []byte(e.value)...)
	}
	return out
}

func plan(g *dependency, target module.Version) (*update, error) {
	mods, works := g.affected()
	u := &update{
		group:   g,
		target:  target,
		mods:    mods,
		works:   works,
		edits:   map[string][]byte{},
		vendors: map[string]bool{},
		imports: map[*manifest][]string{},
	}
	changes := map[*manifest][]edit{}
	for _, d := range g.decls {
		f := d.file
		if target.Path != g.Name {
			if d.direct {
				if err := u.migrate(f); err != nil {
					return nil, err
				}
			}
			continue
		}
		value := target.Version
		if g.Name == "toolchain" {
			value = "go" + value
		}
		changes[f] = append(changes[f], replaceToken(d.line, value))
		// Raised to the new minimum, a preference only repeats it & Go's own tidy removes it.
		if t := f.preference; g.Name == "go" && t != nil && t.Name != "default" && compare("go", t.Name, value) <= 0 {
			changes[f] = append(changes[f], dropLine(f.data, t.Syntax))
		}
	}
	for f, list := range changes {
		u.edits[f.name] = edited(f.data, list)
	}
	for name, data := range u.edits {
		if strings.HasSuffix(name, ".go") {
			continue
		}
		if _, err := parseManifest(name, data); err != nil {
			return nil, err
		}
	}
	return u, nil
}

// The tool can write the checkout, but only manifests, sums & already vendored trees may change.
func (u *update) snapshot(root fs.FS) (map[string][32]byte, error) {
	out := map[string][32]byte{}
	allowed := map[string]bool{}
	for _, f := range slices.Concat(u.mods, u.works) {
		if f.mod != nil {
			allowed[f.name] = true
		}
		allowed[strings.TrimSuffix(f.name, ".mod")+".sum"] = true
	}
	err := fs.WalkDir(root, ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || u.vendors[file] {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if allowed[file] || u.edits[file] != nil {
				return fmt.Errorf("unsafe output %s", file)
			}
			return nil
		}
		if allowed[file] || !d.Type().IsRegular() {
			return nil
		}
		in, err := root.Open(file)
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		hash := sha256.New()
		if _, err = io.Copy(hash, in); err != nil {
			return err
		}
		out[file] = [32]byte(hash.Sum(nil))
		return nil
	})
	if err != nil {
		return nil, sdk.NewError(sdk.ErrIo, "checking update scope", err)
	}
	for file, data := range u.edits {
		if !allowed[file] {
			if _, ok := out[file]; !ok {
				return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "missing "+file, nil)
			}
			out[file] = sha256.Sum256(data)
		}
	}
	return out, nil
}

func directives(f *manifest) (string, string) {
	var min, pref string
	if f.minimum != nil {
		min = f.minimum.Version
	}
	if f.preference != nil {
		pref = f.preference.Name
	}
	return min, pref
}

func requirements(m *modfile.File) map[string]string {
	out := map[string]string{}
	for _, req := range m.Require {
		out[req.Mod.Path] = req.Mod.Version
	}
	return out
}

func (u *update) verify(root fs.FS) error {
	for file, planned := range u.edits {
		if path.Base(file) == "go.mod" {
			continue
		}
		actual, err := fs.ReadFile(root, file)
		if err != nil || !bytes.Equal(planned, actual) {
			return sdk.NewError(sdk.ErrInvalidWorkspace, "unexpected changes in "+file, err)
		}
	}
	for _, f := range u.mods {
		expected := f
		if data, ok := u.edits[f.name]; ok {
			var err error
			expected, err = parseManifest(f.name, data)
			if err != nil {
				return err
			}
		}
		data, err := fs.ReadFile(root, f.name)
		if err != nil {
			return sdk.NewError(sdk.ErrIo, "reading "+f.name, err)
		}
		actual, err := parseManifest(f.name, data)
		if err != nil {
			return err
		}
		min, pref := directives(expected)
		gotMin, gotPref := directives(actual)
		if min != gotMin || pref != gotPref || actual.mod.Module.Mod != expected.mod.Module.Mod {
			return sdk.NewError(sdk.ErrInvalidWorkspace, "unexpected module or Go directive in "+f.name, nil)
		}
		if len(actual.replacements) != len(expected.replacements) {
			return sdk.NewError(sdk.ErrInvalidWorkspace, "changed replacements in "+f.name, nil)
		}
		for _, r := range expected.replacements {
			got := actual.replacement(r.Old)
			if got == nil || got.Old != r.Old || got.New != r.New {
				return sdk.NewError(sdk.ErrInvalidWorkspace, "changed replacement in "+f.name, nil)
			}
		}
		got := requirements(actual.mod)
		want := requirements(expected.mod)
		for _, req := range actual.mod.Require {
			if !req.Indirect && want[req.Mod.Path] == "" {
				return sdk.NewError(sdk.ErrInvalidWorkspace, "unplanned direct requirement in "+f.name, nil)
			}
		}
		for _, req := range expected.mod.Require {
			if (!req.Indirect || req.Mod.Path == u.target.Path) && got[req.Mod.Path] != req.Mod.Version {
				return sdk.NewError(sdk.ErrInvalidWorkspace, "unexpected version for "+req.Mod.Path+" in "+f.name, nil)
			}
		}
	}
	return nil
}
