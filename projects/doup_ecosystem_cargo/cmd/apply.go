package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	rpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/pelletier/go-toml/v2"
)

// cargoScript runs Cargo with the image's own toolchain (a rust-toolchain file would make rustup download one, which
// resolving doesn't need), a Cargo home in the cache the host shares between tools (the image's isn't writable by the
// workspace's owner) & the CA of the proxy, which Cargo trusts through its own setting.
const cargoScript = `set -eu
if command -v rustup >/dev/null 2>&1; then
  RUSTUP_TOOLCHAIN="$(rustup default | cut -d ' ' -f 1)"
  export RUSTUP_TOOLCHAIN
fi
export CARGO_HOME=/container-cache/cargo-home
if [ -n "${SSL_CERT_FILE:-}" ] && [ -f "$SSL_CERT_FILE" ]; then
  export CARGO_HTTP_CAINFO="$SSL_CERT_FILE"
fi
exec cargo "$@"`

// cargo runs Cargo in dir, a path in the container: it finds .cargo/config.toml by walking up from its working
// directory, not from --manifest-path. With mirror, crates.io is replaced by crates_io_index, as it is for lookups.
func (p *plugin) cargo(ctx context.Context, dir string, mirror bool, args ...string) error {
	env := p.toolEnv()
	env["HOME"] = "/container-cache"
	if mirror {
		args = append(slices.Clone(args),
			"--config", `source.crates-io.replace-with="doup-mirror"`,
			"--config", `source.doup-mirror.registry="sparse+`+p.cratesIndex+`"`,
		)
	}
	req := sdk.RunRequest{
		Image:      p.image,
		Command:    append([]string{"sh", "-c", cargoScript, "cargo"}, args...),
		Env:        env,
		WorkingDir: &dir,
	}
	if _, err := p.host.HostRun(ctx, sdk.HostRunParams{Request: req}); err != nil {
		var remote *rpc.Error
		var data sdk.RunExitedData
		if errors.Is(err, sdk.ErrRunExited) && errors.As(err, &remote) && json.Unmarshal(remote.Data, &data) == nil {
			code := "unknown"
			if data.Code != nil {
				code = fmt.Sprint(*data.Code)
			}
			err = fmt.Errorf("exit %s: %s %s", code, data.Stderr, data.Stdout)
		}
		return sdk.NewError(sdk.ErrContainer, "cargo "+strings.Join(args, " "), p.redact(err))
	}
	return nil
}

// checkPath fails with InvalidInput unless rel is a plain path inside the workspace to a regular file named base, not
// reached through a symlink.
func checkPath(rel, base string) error {
	invalid := func(why string) error {
		return sdk.NewError(sdk.ErrInvalidInput, "invalid path "+rel+": "+why, nil)
	}
	if rel == "" || path.IsAbs(rel) || filepath.IsAbs(rel) || strings.Contains(rel, `\`) || path.Clean(rel) != rel ||
		rel == ".." || strings.HasPrefix(rel, "../") {
		return invalid("not a relative path inside the workspace")
	}
	if path.Base(rel) != base {
		return invalid("not a " + base)
	}
	root, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return sdk.NewError(sdk.ErrIo, "failed to resolve the workspace", err)
	}
	full := filepath.Join(workspace, filepath.FromSlash(rel))
	resolved, err := filepath.EvalSymlinks(filepath.Dir(full))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return sdk.NewError(sdk.ErrIo, "failed to resolve "+rel, err)
	}
	if resolved != root && !strings.HasPrefix(resolved, root+string(filepath.Separator)) {
		return invalid("outside the workspace")
	}
	if info, err := os.Lstat(full); err == nil && !info.Mode().IsRegular() {
		return invalid("not a regular file")
	}
	return nil
}

func (p *plugin) apply(ctx context.Context, dep sdk.Dependency, to string) error {
	target, err := parseVersion(to)
	if err != nil {
		return sdk.NewError(sdk.ErrInvalidInput, "invalid version "+to, err)
	}
	current, err := parseVersion(dep.CurrentVersion)
	if err != nil {
		return sdk.NewError(sdk.ErrInvalidInput, "invalid current version "+dep.CurrentVersion, err)
	}
	if compareVersions(target, current) <= 0 {
		return sdk.NewError(sdk.ErrInvalidInput, "version "+to+" isn't higher than "+dep.CurrentVersion, nil)
	}
	if len(dep.Occurrences) == 0 {
		return sdk.NewError(sdk.ErrInvalidInput, "the dependency has no occurrences", nil)
	}
	for _, o := range dep.Occurrences {
		if err := checkPath(o.ManifestPath, "Cargo.toml"); err != nil {
			return err
		}
		if o.LockPath != nil {
			if err := checkPath(*o.LockPath, "Cargo.lock"); err != nil {
				return err
			}
		}
	}
	s, err := p.scan(ctx)
	if err != nil {
		return err
	}
	g := s.find(dep)
	if g == nil {
		return sdk.NewError(sdk.ErrInvalidWorkspace, "the workspace no longer declares "+dep.Name, nil)
	}
	edits := map[string][]edit{}
	locks := map[string][]occurrence{}
	changed := map[string]bool{}
	newReqs := map[string][]requirement{}
	for _, given := range dep.Occurrences {
		i := slices.IndexFunc(g.occs, func(o occurrence) bool {
			return o.manifest == given.ManifestPath && o.requires == given.CurrentVersion &&
				o.lock == ptrString(given.LockPath)
		})
		if i < 0 {
			return sdk.NewError(sdk.ErrInvalidWorkspace, "stale declaration of "+dep.Name+" in "+given.ManifestPath, nil)
		}
		occ := g.occs[i]
		next := bump(occ.requires, target)
		if req, err := parseRequirement(next); err == nil {
			newReqs[occ.lock] = append(newReqs[occ.lock], req)
		}
		if next != occ.requires {
			m := s.manifests[occ.manifest]
			for _, sp := range occ.spans {
				edits[occ.manifest] = append(edits[occ.manifest], edit{sp.start, sp.end, quoted(m.src[sp.start:sp.end], next)})
			}
			changed[occ.lock] = true
		}
		if occ.lock != "" {
			locks[occ.lock] = append(locks[occ.lock], occ)
		}
	}
	for _, rel := range slices.Sorted(mapsKeys(edits)) {
		file := filepath.Join(workspace, filepath.FromSlash(rel))
		info, err := os.Stat(file)
		if err != nil {
			return ioError(rel, err)
		}
		if err := os.WriteFile(file, applyEdits(s.manifests[rel].src, edits[rel]), info.Mode().Perm()); err != nil {
			return sdk.NewError(sdk.ErrIo, "failed to write "+rel, err)
		}
	}
	members := s.memberNames()
	for _, lock := range slices.Sorted(mapsKeys(locks)) {
		if err := p.updateLock(ctx, g, target, lock, locks[lock], changed[lock], newReqs[lock], members); err != nil {
			return err
		}
	}
	return nil
}

func mapsKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func readLock(lock string) (*lockFile, error) {
	data, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(lock)))
	if err != nil {
		return nil, ioError(lock, err)
	}
	var lf lockFile
	if err := toml.Unmarshal(data, &lf); err != nil {
		return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to parse "+lock, err)
	}
	return &lf, nil
}

// updateLock has Cargo bring a lock file to the target.
func (p *plugin) updateLock(
	ctx context.Context,
	g *group,
	target version,
	lock string,
	occs []occurrence,
	requirementsChanged bool,
	newReqs []requirement,
	members map[string]bool,
) error {
	dir := path.Join("/workspace", path.Dir(lock))
	manifest := path.Join(dir, "Cargo.toml")
	// A replacement of crates.io in the project's own Cargo config wins over crates_io_index, as it does for lookups.
	configs, err := p.cargoConfigs(path.Dir(lock))
	if err != nil {
		return err
	}
	mirror := p.cratesIndex != defaultCratesIdx && !replacesCratesIo(configs)
	if requirementsChanged {
		if err := p.cargo(ctx, dir, mirror, "update", "--workspace", "--manifest-path", manifest); err != nil {
			return err
		}
	}
	wasLocked := map[string]bool{}
	for _, o := range occs {
		if o.locked != "" {
			wasLocked[o.locked] = true
		}
	}
	// selected are the packages to move to the target: those below it that were locked for an occurrence or are allowed
	// by one's new requirement, & those above it that the resolver picked, as they are allowed by one's new requirement.
	// Another major of the crate, locked by something else, is neither.
	selected := func() ([]lockPackage, error) {
		lf, err := readLock(lock)
		if err != nil {
			return nil, err
		}
		var out []lockPackage
		for _, pkg := range lf.Packages {
			v, err := parseVersion(pkg.Version)
			if err != nil || !sameCrate(pkg.Name, g.name) || !belongsTo(pkg.Source, g.registry) {
				continue
			}
			// Only what a workspace member depends on directly is moved: a version kept for another package stays.
			allowed := slices.ContainsFunc(newReqs, func(r requirement) bool { return r.matches(v) }) &&
				lf.direct(pkg, members)
			switch c := compareVersions(v, target); {
			case c < 0 && allowed:
				out = append(out, pkg)
			// The resolver may lock a newer version than the target, eg: when another project's requirement allows it.
			case c > 0 && allowed && !wasLocked[pkg.Version]:
				out = append(out, pkg)
			}
		}
		return out, nil
	}
	tried := map[string]bool{}
	for {
		pending, err := selected()
		if err != nil {
			return err
		}
		locked, err := readLock(lock)
		if err != nil {
			return err
		}
		if len(pending) == 0 {
			break
		}
		pkg := pending[0]
		spec := pkg.Name + "@" + pkg.Version
		// A spec must identify one package: qualify it with the source when another source locks the same version.
		if g.registry != nil || lockedFrom(locked, pkg) > 1 {
			spec = pkg.Source + "#" + spec
		}
		if tried[spec] {
			return sdk.NewError(sdk.ErrInvalidWorkspace, lock+" still locks "+spec+" after updating it", nil)
		}
		tried[spec] = true
		if err := p.cargo(
			ctx,
			dir,
			mirror,
			"update",
			"--manifest-path",
			manifest,
			"--package",
			spec,
			"--precise",
			target.String(),
		); err != nil {
			return err
		}
	}
	if len(wasLocked) == 0 {
		return nil
	}
	lf, err := readLock(lock)
	if err != nil {
		return err
	}
	for _, pkg := range lf.Packages {
		if v, err := parseVersion(pkg.Version); err == nil && sameCrate(pkg.Name, g.name) &&
			belongsTo(pkg.Source, g.registry) && compareVersions(v, target) == 0 {
			return nil
		}
	}
	return sdk.NewError(sdk.ErrInvalidWorkspace, lock+" doesn't lock "+g.name+" "+target.String(), nil)
}

// lockedFrom is how many sources lock the version of the package's crate.
func lockedFrom(lf *lockFile, pkg lockPackage) int {
	n := 0
	for _, other := range lf.Packages {
		if sameCrate(other.Name, pkg.Name) && other.Version == pkg.Version {
			n++
		}
	}
	return n
}
