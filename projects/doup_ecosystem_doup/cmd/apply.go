package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// withVersion is use with its version, the part after its last `@` or else its tag, replaced.
func withVersion(use, version string) string {
	if i := strings.LastIndex(use, "@"); i >= 0 {
		return use[:i+1] + version
	}
	return use[:strings.LastIndex(use, ":")+1] + version
}

// raised is use, whose range doesn't allow a version, with its range raised to a caret range on the version.
func raised(use, version string) string {
	return use[:strings.LastIndex(use, "@")] + "@^" + version
}

// apply moves every occurrence of the dependency to `to`, in the repo config & the lock file, see the
// ecosystem-doup/updates spec. Everything is worked out before any file is written.
func (p *plugin) apply(ctx context.Context, dep sdk.Dependency, to string) error {
	decls, err := declarations(dep)
	if err != nil {
		return err
	}
	r, err := readRepo(workspace)
	if err != nil {
		return err
	}
	if r == nil {
		return sdk.NewError(sdk.ErrInvalidWorkspace, "the workspace has no repo config", nil)
	}
	var pins []pin
	for _, candidate := range r.pins() {
		if candidate.image.Repository == dep.Name {
			pins = append(pins, candidate)
		}
	}
	for _, d := range r.dependencies() {
		if d.Name == dep.Name && !reflect.DeepEqual(d.Occurrences, dep.Occurrences) {
			return sdk.NewError(sdk.ErrInvalidWorkspace, "stale declaration in "+r.name, nil)
		}
	}
	if len(pins) != len(decls) {
		return sdk.NewError(sdk.ErrInvalidWorkspace, fmt.Sprintf("%s no longer declares %s", r.name, dep.Name), nil)
	}

	versions, err := p.lookup(ctx, dep)
	if err != nil {
		return err
	}
	if !offers(versions, dep.CurrentVersion, to) {
		return sdk.NewError(sdk.ErrInvalidInput, fmt.Sprintf("%s isn't a version offered for %s", to, dep.Name), nil)
	}
	digest, err := p.registry.Resolve(ctx, dep.Name, to)
	if err != nil {
		return registryError(fmt.Sprintf("failed to resolve %s:%s", dep.Name, to), err)
	}

	var changes [][2]string
	var olds, news []doupconfig.PluginRef
	for i, pinned := range pins {
		use := pinned.plugin.Use
		switch {
		case decls[i].exact:
			use = withVersion(use, to)
		case !decls[i].rng.Matches(to):
			use = raised(use, to)
		}
		olds = append(olds, pinned.plugin.Reference())
		if use != pinned.plugin.Use {
			changes = append(changes, [2]string{pinned.plugin.Use, use})
			pinned.plugin.Use = use
		}
		news = append(news, pinned.plugin.Reference())
	}

	var lock []byte
	if r.lock != nil {
		for i, ref := range news {
			if ref.Image == nil {
				return sdk.NewError(sdk.ErrOther, "the new reference of "+dep.Name+" is invalid", nil)
			}
			if err := r.lock.Insert(ref, doupconfig.LockedVersion{Tag: to, Digest: digest}); err != nil {
				return sdk.NewError(sdk.ErrOther, "failed to lock "+dep.Name, err)
			}
			if olds[i].Image.String() != ref.Image.String() {
				r.lock.Remove(olds[i])
			}
		}
		if lock, err = r.lock.MarshalTOML(); err != nil {
			return sdk.NewError(sdk.ErrOther, "failed to write "+doupconfig.LockFileName, err)
		}
	}

	if len(changes) > 0 {
		if err := r.saveUses(changes); err != nil {
			return sdk.NewError(sdk.ErrIo, "failed to write "+r.name, err)
		}
	}
	if lock != nil {
		if before, _ := os.ReadFile(r.lockPath); !bytes.Equal(before, lock) {
			if err := r.lock.Write(r.lockPath); err != nil {
				return sdk.NewError(sdk.ErrIo, "failed to write "+doupconfig.LockFileName, err)
			}
		}
	}
	p.log.InfoContext(ctx, "updated a plugin pin", "image", dep.Name, "to", to)
	return nil
}

// saveUses writes the changed `use` values (old, new) to the config file. It replaces them in the file's text, so
// nothing else in it changes, & only when each is found where it should be & the result reads back as expected. Else
// it has the config serialized, which may reformat the file.
func (r *repo) saveUses(changes [][2]string) error {
	path := filepath.Join(filepath.Dir(r.lockPath), r.name)
	if text, ok := replaceUses(path, changes); ok && r.readsBackAs(path, text) {
		return os.WriteFile(path, text, 0o644)
	}
	return r.config.Save()
}

// readsBackAs is whether text, parsed as the config file at path, has exactly the plugins the config now has, which
// catches a replacement that landed somewhere else, eg: in a comment that looks like a pin.
func (r *repo) readsBackAs(path string, text []byte) bool {
	var parsed *doupconfig.DoupRepoConfigFile
	var err error
	if strings.EqualFold(filepath.Ext(path), ".json") {
		parsed, err = doupconfig.FromJSON[doupconfig.DoupRepoConfigFile](text)
	} else {
		parsed, err = doupconfig.FromYAML[doupconfig.DoupRepoConfigFile](text)
	}
	if err != nil {
		return false
	}
	want, got := r.config.Plugins(), parsed.Plugins()
	if len(want) != len(got) {
		return false
	}
	for i := range want {
		if want[i].Use != got[i].Use {
			return false
		}
	}
	return true
}

func replaceUses(path string, changes [][2]string) ([]byte, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	text := string(data)
	wanted := map[string]int{}
	for _, c := range changes {
		wanted[c[0]]++
	}
	for old, count := range wanted {
		var at []int
		for from := 0; ; {
			i := strings.Index(text[from:], old)
			if i < 0 {
				break
			}
			i += from
			from = i + len(old)
			if standsAlone(text, i, len(old)) {
				at = append(at, i)
			}
		}
		if len(at) != count {
			return nil, false
		}
	}
	for _, c := range changes {
		for from := 0; ; {
			i := strings.Index(text[from:], c[0])
			if i < 0 {
				return nil, false
			}
			i += from
			from = i + len(c[0])
			if standsAlone(text, i, len(c[0])) {
				text = text[:i] + c[1] + text[i+len(c[0]):]
				break
			}
		}
	}
	return []byte(text), true
}

// standsAlone is whether text[i:i+n] is a whole scalar: after `use:` (or `"use":`) & optionally a quote, & before a
// quote, a comment, a flow delimiter or the end of the line.
func standsAlone(text string, i, n int) bool {
	before := strings.TrimRight(text[:i], "\"'")
	before = strings.TrimRight(before, " \t")
	if !strings.HasSuffix(before, "use:") && !strings.HasSuffix(before, `"use":`) {
		return false
	}
	rest := text[i+n:]
	return rest == "" || strings.ContainsRune("\"' \t\r\n,}#", rune(rest[0]))
}
