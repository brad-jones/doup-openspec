package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// configNames are the repo config's file names, in the order doup prefers them.
var configNames = []string{"doup.json", "doup.yaml", "doup.yml"}

// repo is the repo config of the workspace & the lock file beside it.
type repo struct {
	// name is the config's file name, relative to the workspace root.
	name   string
	config *doupconfig.DoupRepoConfigFile
	// lock is nil without a lock file.
	lock     *doupconfig.DoupLockFile
	lockPath string
}

// pin is one plugin of the repo config that is a dependency.
type pin struct {
	plugin *doupconfig.DoupRepoPlugin
	image  *doupconfig.ImageRef
	// declared is its version as written: its range, or its exact tag.
	declared string
	// locked is the tag its entry in the lock records, "" without one.
	locked string
}

// readRepo reads the workspace's repo config, as written, & its lock file. A workspace without a repo config gives nil.
func readRepo(dir string) (*repo, error) {
	for _, name := range configNames {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, sdk.NewError(sdk.ErrIo, "failed to check "+name, err)
		}
		config, err := doupconfig.FromFile[doupconfig.DoupRepoConfigFile](path)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to read "+name, err)
		}
		lockPath := filepath.Join(dir, doupconfig.LockFileName)
		lock, err := doupconfig.LoadLock(lockPath)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrInvalidWorkspace, "failed to read "+doupconfig.LockFileName, err)
		}
		return &repo{name: name, config: config, lock: lock, lockPath: lockPath}, nil
	}
	return nil, nil
}

// pins are the plugins that are dependencies: an image with a range, or an exact stable tag.
func (r *repo) pins() []pin {
	var pins []pin
	for _, plugin := range r.config.Plugins() {
		ref := plugin.Reference()
		if !ref.Lockable() {
			continue
		}
		p := pin{plugin: plugin, image: ref.Image}
		switch {
		case ref.Image.Range != nil:
			p.declared = ref.Image.Range.String()
		case !ref.Image.DefaultTag && isStable(ref.Image.Tag):
			p.declared = ref.Image.Tag
		default:
			continue
		}
		if r.lock != nil {
			if locked, ok := r.lock.Find(ref); ok {
				p.locked = locked.Tag
			}
		}
		pins = append(pins, p)
	}
	return pins
}

// dependencies are the pins, grouped by image in the order they first appear.
func (r *repo) dependencies() []sdk.Dependency {
	deps := []sdk.Dependency{}
	for _, p := range r.pins() {
		i := slices.IndexFunc(deps, func(d sdk.Dependency) bool { return d.Name == p.image.Repository })
		if i < 0 {
			deps = append(deps, sdk.Dependency{Name: p.image.Repository, Occurrences: []sdk.Occurrence{}})
			i = len(deps) - 1
		}
		occurrence := sdk.Occurrence{ManifestPath: r.name, CurrentVersion: p.declared}
		if r.lock != nil {
			occurrence.LockPath = new(doupconfig.LockFileName)
		}
		if p.locked != "" {
			occurrence.LockedVersion = new(p.locked)
		}
		deps[i].Occurrences = append(deps[i].Occurrences, occurrence)
	}
	for i := range deps {
		deps[i].CurrentVersion = currentVersion(deps[i].Occurrences)
	}
	return deps
}

// currentVersion is the lowest version of the occurrences: the one locked, or else the lowest the declaration names.
func currentVersion(occurrences []sdk.Occurrence) string {
	lowest, text := (*semver.Version)(nil), ""
	for _, o := range occurrences {
		candidate := o.CurrentVersion
		if o.LockedVersion != nil {
			candidate = *o.LockedVersion
		}
		v, normalized := lenientVersion(candidate)
		if lowest == nil || v.LessThan(lowest) {
			lowest, text = v, normalized
		}
	}
	return text
}

var versionToken = regexp.MustCompile(`(<=?)?\s*\d+(\.\d+){0,2}(-[0-9A-Za-z.-]+)?`)

// lenientVersion is the lowest version a declaration names, completed with zeros (`^0.1` names `0.1.0`), & its text:
// upper bounds (`<2`) don't count while any other version is named. A declaration with no number names 0.0.0.
func lenientVersion(declared string) (*semver.Version, string) {
	var lowest *semver.Version
	text := ""
	var upper *semver.Version
	upperText := ""
	for _, match := range versionToken.FindAllString(declared, -1) {
		isUpper := strings.HasPrefix(match, "<")
		v, t := completed(strings.TrimLeft(match, "<= \t"))
		switch {
		case isUpper && (upper == nil || v.LessThan(upper)):
			upper, upperText = v, t
		case !isUpper && (lowest == nil || v.LessThan(lowest)):
			lowest, text = v, t
		}
	}
	switch {
	case lowest != nil:
		return lowest, text
	case upper != nil:
		return upper, upperText
	}
	return completed("0")
}

// completed is a version token completed with zeros.
func completed(token string) (*semver.Version, string) {
	core, pre, _ := strings.Cut(token, "-")
	for strings.Count(core, ".") < 2 {
		core += ".0"
	}
	text := core
	if pre != "" {
		text += "-" + pre
	}
	v, err := semver.StrictNewVersion(text)
	if err != nil {
		v, text = semver.MustParse("0.0.0"), "0.0.0"
	}
	return v, text
}

// isStable is whether tag is an exact semver version without a pre-release.
func isStable(tag string) bool {
	v, err := semver.StrictNewVersion(tag)
	return err == nil && v.Prerelease() == ""
}
