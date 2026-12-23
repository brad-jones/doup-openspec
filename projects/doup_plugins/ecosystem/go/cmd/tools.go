package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"maps"
	"path"
	"runtime"
	"slices"
	"strings"

	rpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

func (p *plugin) compiler(u *update) (string, string) {
	want := runtime.Version()
	if language(u.group.Name) {
		want = "go" + u.target.Version
	}
	for _, f := range slices.Concat(u.mods, u.works) {
		if version.Compare(floor(f.minimum), want) > 0 {
			want = floor(f.minimum)
		}
		if t := f.preference; t != nil && version.Compare(t.Name, want) > 0 {
			want = t.Name
		}
	}
	tag := strings.TrimPrefix(want, "go")
	if version.Lang(want) == want && version.Compare(want, "go1.21") >= 0 {
		tag += ".0"
	}
	if p.image != "" {
		return p.image, want
	}
	return "docker.io/library/golang:" + tag, want
}

func (p *plugin) run(ctx context.Context, image, dir, work string, args ...string) (string, error) {
	cwd := path.Join("/workspace", dir)
	req := sdk.RunRequest{
		Image:      image,
		WorkingDir: &cwd,
		Command:    append([]string{"go"}, args...),
		Env: map[string]string{
			"HOME":        "/container-cache",
			"GOMODCACHE":  "/container-cache/mod",
			"GOCACHE":     "/container-cache/build",
			"GOWORK":      work,
			"GOPROXY":     p.proxy,
			"GOTOOLCHAIN": "local",
			"GOENV":       "off",
			"GONOPROXY":   "none",
			"GOFLAGS":     "-modcacherw",
		},
	}
	out, err := p.host.HostRun(ctx, sdk.HostRunParams{Request: req})
	if err != nil {
		var remote *rpc.Error
		var data sdk.RunExitedData
		if errors.Is(err, sdk.ErrRunExited) && errors.As(err, &remote) && json.Unmarshal(remote.Data, &data) == nil {
			code := "unknown"
			if data.Code != nil {
				code = fmt.Sprint(*data.Code)
			}
			err = fmt.Errorf("exit %s: %s %s", code, data.Stderr, data.Stdout)
		}
		return "", sdk.NewError(sdk.ErrContainer, "go "+strings.Join(args, " ")+" in "+cwd, err)
	}
	return out.Stdout, nil
}

func (p *plugin) maintain(ctx context.Context, u *update) error {
	image, want := p.compiler(u)
	compiler, err := p.run(ctx, image, ".", "off", "env", "GOVERSION")
	if err != nil {
		return err
	}
	if version.Compare(strings.TrimSpace(compiler), want) < 0 {
		return sdk.NewError(sdk.ErrContainer, "Go image requires "+want+" or newer", nil)
	}
	run := func(f *manifest, args ...string) error {
		work := "off"
		if f.work != nil {
			work = path.Join("/workspace", f.name)
		}
		_, err := p.run(ctx, image, path.Dir(f.name), work, args...)
		return err
	}
	for _, m := range u.mods {
		if m.workspaceOnly {
			continue
		}
		if !language(u.group.Name) && slices.ContainsFunc(u.group.decls, func(d declaration) bool {
			return d.file == m && d.require != nil && (d.direct || u.target.Path == u.group.Name)
		}) {
			if err := run(m, "get", u.target.Path+"@"+u.target.Version); err != nil {
				return err
			}
		}
		if err := run(m, "mod", "tidy"); err != nil {
			return err
		}
	}
	for _, w := range u.works {
		// Listing "all" expands the graph of shadowed member versions, even
		// unpublished local ones. Load those workspaces through their packages.
		args := []string{"list", "-mod=readonly", "-m", "all"}
		for _, member := range w.members {
			if member.workspaceOnly {
				args = args[:3]
				break
			}
		}
		if err := run(w, args...); err != nil {
			return err
		}
	}
	for _, f := range slices.Concat(u.mods, u.works) {
		if f.workspaceOnly {
			continue
		}
		if f.mod != nil {
			if err := run(f, "mod", "tidy", "-diff"); err != nil {
				return err
			}
		}
		mode := "-mod=readonly"
		if u.vendors[path.Join(path.Dir(f.name), "vendor")] {
			kind := "mod"
			if f.work != nil {
				kind = "work"
			}
			if f.work != nil ||
				!slices.ContainsFunc(f.works, func(w *manifest) bool { return path.Dir(w.name) == path.Dir(f.name) }) {
				if err := run(f, kind, "vendor"); err != nil {
					return err
				}
				mode = "-mod=vendor"
			}
		}
		members := []*manifest{f}
		work := "off"
		if f.work != nil {
			work = path.Join("/workspace", f.name)
			members = nil
			for _, name := range slices.Sorted(maps.Keys(f.members)) {
				members = append(members, f.members[name])
			}
		}
		// Every member of a workspace shares its one build list, so the target it selects is checked once, in the
		// first member that declares it.
		selectionChecked := false
		for _, m := range members {
			dir := path.Dir(m.name)
			if _, err := p.run(ctx, image, dir, work, "list", mode, "-deps", "-test", "./..."); err != nil {
				return err
			}
			if !selectionChecked && !language(u.group.Name) && slices.ContainsFunc(u.group.decls, func(d declaration) bool {
				return d.file == m && d.require != nil && (d.direct || u.target.Path == u.group.Name)
			}) {
				selectionChecked = f.work != nil
				selected, err := p.run(
					ctx,
					image,
					dir,
					work,
					"list",
					"-mod=readonly",
					"-m",
					"-f",
					"{{.Version}}",
					u.target.Path,
				)
				if err != nil {
					return err
				}
				if strings.TrimSpace(selected) != u.target.Version {
					where := m.name
					if f.work != nil {
						where = f.name
					}
					return sdk.NewError(sdk.ErrInvalidWorkspace, "target not selected in "+where, nil)
				}
			}
			for _, pkg := range u.imports[m] {
				src, err := p.run(
					ctx,
					image,
					dir,
					work,
					"list",
					"-mod=readonly",
					"-e",
					"-find",
					"-f",
					`{{if .Module}}{{.Module.Path}}@{{.Module.Version}}{{end}}`,
					pkg,
				)
				if err != nil {
					return err
				}
				if strings.TrimSpace(src) != u.target.String() {
					return sdk.NewError(sdk.ErrInvalidWorkspace, "missing migrated package "+pkg+" in "+m.name, nil)
				}
			}
		}
	}
	return nil
}
