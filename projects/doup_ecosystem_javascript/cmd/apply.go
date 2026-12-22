package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Masterminds/semver/v3"
	rpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

func (p *plugin) abs(rel string) string { return filepath.Join(p.root, filepath.FromSlash(rel)) }

func (p *plugin) apply(ctx context.Context, dep sdk.Dependency, to string) error {
	target, err := semver.StrictNewVersion(to)
	if err != nil {
		return sdk.NewError(sdk.ErrInvalidInput, to+" isn't a version", err)
	}
	ix, err := p.index(true)
	if err != nil {
		return err
	}
	all, err := ix.decls()
	if err != nil {
		return err
	}
	var mine []located
	for _, l := range all {
		if l.d.name == dep.Name && registryEqual(l.reg, dep.Registry) {
			mine = append(mine, l)
		}
	}
	// Each occurrence needs a declaration of its own, so a removed duplicate isn't covered by the one that remains.
	used := make([]bool, len(mine))
	for _, o := range dep.Occurrences {
		found := false
		for i, l := range mine {
			if !used[i] && l.d.file == o.ManifestPath && l.d.rng == o.CurrentVersion {
				used[i], found = true, true
				break
			}
		}
		if !found {
			return sdk.NewError(
				sdk.ErrInvalidWorkspace,
				"the declaration of "+dep.Name+" in "+o.ManifestPath+" has changed",
				nil,
			)
		}
	}
	files := map[string]bool{}
	for _, o := range dep.Occurrences {
		files[o.ManifestPath] = true
	}

	// Every edit is worked out before anything is written.
	type pending struct {
		yaml []yamlEdit
		data []byte
	}
	edits := map[string]*pending{}
	var inRange []located
	for _, l := range mine {
		if !files[l.d.file] {
			continue
		}
		var next string
		switch {
		case l.d.peer:
			next = widen(l.d.rng, target)
		case l.p.lock != "" && allows(l.d.rng, target):
			next = l.d.rng
			inRange = append(inRange, l)
		default:
			next = bump(l.d.rng, target)
		}
		if next == l.d.rng {
			continue
		}
		e := edits[l.d.file]
		if e == nil {
			e = &pending{data: append([]byte(nil), ix.files[l.d.file]...)}
			edits[l.d.file] = e
		}
		if l.d.at != nil {
			e.yaml = append(e.yaml, yamlEdit{pos: *l.d.at, to: l.d.prefix + next})
			continue
		}
		if e.data, err = setJSON(e.data, l.d.path, l.d.prefix+next); err != nil {
			return sdk.NewError(sdk.ErrInvalidWorkspace, "failed to edit "+l.d.file, err)
		}
	}
	names := make([]string, 0, len(edits))
	for f := range edits {
		names = append(names, f)
	}
	sort.Strings(names)
	for _, f := range names {
		e := edits[f]
		if len(e.yaml) > 0 {
			if e.data, err = editYAML(f, e.data, e.yaml); err != nil {
				return sdk.NewError(sdk.ErrInvalidWorkspace, "failed to edit "+f, err)
			}
		}
	}
	for _, f := range names {
		info, err := os.Stat(p.abs(f))
		if err != nil {
			return sdk.NewError(sdk.ErrIo, "failed to write "+f, err)
		}
		if err := os.WriteFile(p.abs(f), edits[f].data, info.Mode().Perm()); err != nil {
			return sdk.NewError(sdk.ErrIo, "failed to write "+f, err)
		}
	}

	projects := map[*project]bool{}
	var order []*project
	for _, l := range mine {
		if files[l.d.file] && l.p.lock != "" && !projects[l.p] {
			projects[l.p] = true
			order = append(order, l.p)
		}
	}
	for _, proj := range order {
		var stale []located
		for _, l := range inRange {
			if l.p == proj {
				stale = append(stale, l)
			}
		}
		if err := p.refresh(ctx, ix, proj, target, stale); err != nil {
			return err
		}
	}
	return nil
}

// refresh refreshes one project's lock file with its package manager.
func (p *plugin) refresh(
	ctx context.Context,
	ix *index,
	proj *project,
	target *semver.Version,
	inRange []located,
) error {
	image := p.cfg.imageFor(p.root, proj)
	lock := proj.lock
	migrate := strings.HasSuffix(lock, ".lockb")
	// Only Yarn Classic has to install, but any of them may leave a node_modules behind (eg: a package store).
	created := p.missingNodeModules(proj)
	// Package managers reformat, or even rewrite, the manifests (& pnpm's catalogs) they are run on. They were already as
	// wanted, so each
	// run is followed by putting them back & only the lock file is left changed.
	saved := map[string][]byte{}
	for _, f := range append(append([]string{}, proj.manifests...), proj.yamls...) {
		if data, err := os.ReadFile(p.abs(f)); err == nil {
			saved[f] = data
		}
	}
	runOnce := func(s step) error {
		if err := p.run(ctx, image, proj, s); err != nil {
			return err
		}
		for f, data := range saved {
			now, err := os.ReadFile(p.abs(f))
			if err != nil || string(now) == string(data) {
				continue
			}
			if err := os.WriteFile(p.abs(f), data, 0o644); err != nil {
				return sdk.NewError(sdk.ErrIo, "failed to write "+f, err)
			}
		}
		return nil
	}
	if err := runOnce(refreshStep(proj.kind, proj.pin, migrate)); err != nil {
		return err
	}
	if migrate {
		lock = join(proj.dir, "bun.lock")
		if err := os.Remove(p.abs(proj.lock)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return sdk.NewError(sdk.ErrIo, "failed to remove "+proj.lock, err)
		}
	}
	if len(inRange) > 0 {
		stale, err := p.staleAliases(proj, lock, target, inRange, true)
		if err != nil {
			return err
		}
		if len(stale) > 0 {
			if err := runOnce(updateStep(proj.kind, proj.pin, stale, proj.isWorkspace())); err != nil {
				return err
			}
			// Brings the lock file back in line with the manifests, keeping the versions that were just locked.
			if err := runOnce(refreshStep(proj.kind, proj.pin, false)); err != nil {
				return err
			}
			// The update takes each package to the newest version its ranges allow, which may be above the target
			// when this project's ranges are wider than the others'. Never below it.
			left, err := p.staleAliases(proj, lock, target, inRange, false)
			if err != nil {
				return err
			}
			if len(left) > 0 {
				return sdk.NewError(
					sdk.ErrInvalidWorkspace,
					proj.lock+" still locks "+strings.Join(left, ", ")+" below "+target.Original(),
					nil,
				)
			}
		}
	}
	for _, d := range created {
		_ = os.RemoveAll(p.abs(d))
	}
	return nil
}

// missingNodeModules lists the node_modules dirs of a project that don't exist yet.
func (p *plugin) missingNodeModules(proj *project) []string {
	dirs := map[string]bool{join(proj.dir, "node_modules"): true}
	for _, f := range proj.manifests {
		dirs[join(path.Dir(f), "node_modules")] = true
	}
	var out []string
	for d := range dirs {
		if _, err := os.Stat(p.abs(d)); err != nil {
			out = append(out, d)
		}
	}
	return out
}

// staleAliases are the dependencies whose ranges allow the target but which the lock file still locks lower.
func (p *plugin) staleAliases(
	proj *project,
	lock string,
	target *semver.Version,
	inRange []located,
	unknownIsStale bool,
) ([]string, error) {
	data, err := os.ReadFile(p.abs(lock))
	if err != nil {
		return nil, sdk.NewError(sdk.ErrIo, "failed to read "+lock, err)
	}
	parse := map[kind]func([]byte) (lockReader, error){
		kindBun: parseBunLock, kindNPM: parseNpmLock, kindPNPM: parsePnpmLock, kindYarn1: parseYarn1Lock, kindYarn2: parseYarnBerryLock,
	}[proj.kind]
	r, err := parse(data)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse "+lock, err)
	}
	seen := map[string]bool{}
	var out []string
	for _, l := range inRange {
		v, ok := lockedOf(r, l)
		// Yarn Berry updates by the package a descriptor resolves to, the others by the name it is declared under.
		id := l.d.alias
		// An override's key may be a selector such as `x@^1`, which no update command takes, so it is named by its package.
		switch {
		case isOverride(l):
			// The package the override is about, which an alias doesn't change: `foo` for `"foo": "npm:bar@^1"`.
			id = overrideName(l.d.alias)
		case proj.kind == kindYarn2:
			id = l.d.name
		}
		// An override of a package that is only a transitive dependency has no entry of its own to read, so it can't be
		// shown to be up to date, & is moved before the update, but not held to the target after it.
		stale := (ok && semver.MustParse(v).LessThan(target)) || (!ok && unknownIsStale && isOverride(l))
		if stale && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out, nil
}

var manifestProblem = regexp.MustCompile(
	`ETARGET|notarget|No matching version|ERR_PNPM_NO_MATCHING_VERSION|Couldn't find any versions|EJSONPARSE|Invalid package\.json`,
)

// run runs a package manager step in a container, in the project's directory.
func (p *plugin) run(ctx context.Context, image string, proj *project, s step) error {
	env := toolEnv(proj.kind)
	regs, err := p.idx.registries(proj)
	if err != nil {
		return err
	}
	for k, v := range regs.forwardedEnv() {
		env[k] = v
	}
	cwd := path.Join("/workspace", proj.dir)
	req := sdk.RunRequest{Image: image, Command: s.command, Env: env, WorkingDir: &cwd}
	_, err = p.host.HostRun(ctx, sdk.HostRunParams{Request: req})
	if err == nil {
		return nil
	}
	detail := err
	var remote *rpc.Error
	var data sdk.RunExitedData
	if errors.Is(err, sdk.ErrRunExited) && errors.As(err, &remote) && json.Unmarshal(remote.Data, &data) == nil {
		code := "unknown"
		if data.Code != nil {
			code = fmt.Sprint(*data.Code)
		}
		detail = fmt.Errorf("exit %s: %s", code, strings.TrimSpace(data.Stderr+"\n"+data.Stdout))
		if manifestProblem.MatchString(data.Stderr + data.Stdout) {
			return sdk.NewError(
				sdk.ErrInvalidWorkspace,
				strings.Join(s.command, " ")+" rejected the manifests in "+cwd,
				detail,
			)
		}
	}
	return sdk.NewError(sdk.ErrContainer, strings.Join(s.command, " ")+" in "+cwd, detail)
}
