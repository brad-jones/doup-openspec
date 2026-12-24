package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"path/filepath"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"
	"golang.org/x/sync/errgroup"
)

// AddOptions configure adding.
type AddOptions struct {
	// StartDir is where the repo config is looked for, then in each parent up to the repo's root. The current dir
	// when empty.
	StartDir string
	// Plugins are the ecosystem plugins to add, each as a plugin's `use` is written, eg: `go`, `go@^0.2` or
	// `./.doup/ecosystems/apm.ts`. A script is read from the repo config's dir, as a `use` is, not from StartDir.
	Plugins []string
	// DryRun resolves everything but writes nothing.
	DryRun bool
	// Version is doup's version, see LockOptions.
	Version string
	// Registry lists tags & resolves digests. A new client, with the docker config's credentials, when nil.
	Registry *doupregistry.Client
	// Logger gets the registry's debug logs & warnings. Discarded when nil.
	Logger *slog.Logger
}

// AddStatus is what adding did with a plugin.
type AddStatus int

const (
	// AddAdded is a plugin that is new to the config, or would be in a dry run.
	AddAdded AddStatus = iota
	// AddPresent is a plugin the config already had, by name, image or script file, so it was left alone.
	AddPresent
)

func (s AddStatus) String() string {
	if s == AddPresent {
		return "present"
	}
	return "added"
}

// AddedPlugin is a plugin adding was asked for, & what came of it.
type AddedPlugin struct {
	// Requested is the plugin as it was asked for, eg: `go`.
	Requested string
	// Name is the plugin's name in the config. For a present plugin it's the existing one's.
	Name string
	// Use is its `use` in the config, eg: `go@^0.1.7`. For a present plugin it's the existing one's.
	Use    string
	Status AddStatus
	// NoVersionTags is whether its image has no tag that is a released version, so it was added as `latest`.
	NoVersionTags bool
}

// AddReport is what adding did.
type AddReport struct {
	// ConfigPath is the repo config's.
	ConfigPath string
	// Plugins are every plugin asked for, in the order asked.
	Plugins []AddedPlugin
	// Written is whether the repo config was written. It isn't in a dry run, or when every plugin was present.
	Written bool
	// DryRun is whether nothing was written because it was a dry run.
	DryRun bool
	// Lock is the report of locking the edited config, nil when nothing was added. Its Written is false in a dry run.
	Lock *LockReport
}

// ErrNoPluginsToAdd is returned by Add when it is given no plugins.
var ErrNoPluginsToAdd = errors.New("no plugins to add were given")

// UnsupportedPluginError is returned by Add for a plugin it can't add.
type UnsupportedPluginError struct {
	Plugin string
	Reason string
}

func (e *UnsupportedPluginError) Error() string {
	return fmt.Sprintf("cannot add plugin %q: %s", e.Plugin, e.Reason)
}

// ConfigWrittenError is returned by Add & Remove when they wrote the repo config but then failed to write its lock.
type ConfigWrittenError struct {
	ConfigPath string
	LockPath   string
	Err        error
}

func (e *ConfigWrittenError) Error() string {
	return fmt.Sprintf("wrote %s but failed to write %s, `doup lock` retries: %v", e.ConfigPath, e.LockPath, e.Err)
}

func (e *ConfigWrittenError) Unwrap() error { return e.Err }

// anyRelease matches every released version, & no pre-release.
var anyRelease = mustParseRange("*")

func mustParseRange(text string) *doupconfig.Range {
	r, err := doupconfig.ParseRange(text)
	if err != nil {
		panic(err)
	}
	return r
}

// addEntry is a plugin of the config, already there or being added, as the plugins asked for are matched against it.
type addEntry struct {
	name string
	use  string
	// script is the absolute, symlink-resolved path of a script plugin, empty for an image.
	script string
	// addedBy is the index of the plugin asked for that added it, -1 when the config already had it. ref &
	// noVersionTags are only set for a plugin being added.
	addedBy       int
	ref           doupconfig.PluginRef
	noVersionTags bool
}

// Add adds ecosystem plugins to the repo config found from opts.StartDir, like `cargo add`, then locks the whole edited
// config into the doup.lock beside it, as Lock does. A plugin given without a tag, range or digest is pinned to a caret
// range on its image's highest released version, eg: `go` is added as `go@^0.1.7`. A TypeScript script (`./` or `../`)
// is read from the config's dir, as a `use` is, & added as its path, cleaned, never locked. A plugin whose name, image
// or script file the config already has is left alone, but a script & another plugin of the same name are rejected.
// Everything is resolved before anything is written, so any failure leaves both files as they were. The config is read
// as written, ignoring env overrides, & a YAML config keeps its comments.
func Add(ctx context.Context, opts AddOptions) (report *AddReport, err error) {
	ctx, end := startSpan(ctx, "add")
	defer end(&err)
	if len(opts.Plugins) == 0 {
		return nil, ErrNoPluginsToAdd
	}
	config, err := loadRepoConfigFile(opts.StartDir)
	if err != nil {
		return nil, err
	}

	// Each plugin asked for is present, by name, image or script file, or new, or its name is taken. Nothing reaches a
	// registry yet.
	m := newAddMatcher(config, opts.Plugins)
	entries := make([]*addEntry, len(opts.Plugins))
	var added []*addEntry
	for i := range opts.Plugins {
		entry, isNew, err := m.match(i)
		if err != nil {
			return nil, err
		}
		if isNew {
			added = append(added, entry)
		}
		entries[i] = entry
	}

	report = &AddReport{ConfigPath: config.Source(), DryRun: opts.DryRun}
	if len(added) > 0 {
		if err := addPlugins(ctx, config, added, opts, report); err != nil {
			return nil, err
		}
	}
	for i, requested := range opts.Plugins {
		entry := entries[i]
		status := AddPresent
		if entry.addedBy == i {
			status = AddAdded
		}
		report.Plugins = append(report.Plugins, AddedPlugin{
			Requested: requested, Name: entry.name, Use: entry.use, Status: status, NoVersionTags: entry.noVersionTags,
		})
	}
	return report, nil
}

// addMatcher matches the plugins asked for against the config's ecosystems & the plugins asked for before them.
type addMatcher struct {
	requested []string
	configDir string
	platform  string
	// byName, byImage & byScript are every entry by name, by image repository & by script path.
	byName, byImage, byScript map[string]*addEntry
}

func newAddMatcher(config *doupconfig.DoupRepoConfigFile, requested []string) *addMatcher {
	m := &addMatcher{
		requested: requested,
		configDir: filepath.Dir(config.Source()),
		platform:  config.Platform.Name(),
		byName:    map[string]*addEntry{},
		byImage:   map[string]*addEntry{},
		byScript:  map[string]*addEntry{},
	}
	for i := range config.Ecosystems {
		plugin := &config.Ecosystems[i]
		entry := &addEntry{name: plugin.Name(), use: plugin.Use, addedBy: -1}
		ref := plugin.Reference()
		switch {
		case ref.Image != nil:
			m.byImage[ref.Image.Repository] = entry
		case ref.Script != nil:
			entry.script = ref.Script.Path
			m.byScript[entry.script] = entry
		}
		m.byName[entry.name] = entry
	}
	return m
}

// match matches the plugin asked for at index i, giving its entry & whether it is new, so to be added. A plugin that
// can't be added fails.
func (m *addMatcher) match(i int) (*addEntry, bool, error) {
	requested := m.requested[i]
	ref, err := addable(requested)
	if err != nil {
		return nil, false, err
	}
	entry := &addEntry{name: ref.Name(), use: requested, addedBy: i, ref: ref}
	if ref.Script != nil {
		if entry.script, err = doupconfig.ResolveScript(m.configDir, requested); err != nil {
			return nil, false, err
		}
		entry.use = cleanScriptUse(requested)
	}

	// A script's name is its own: no other plugin may have it, & it may have no other script's or image's.
	existing := m.byName[entry.name]
	if existing != nil && (entry.script != "" || existing.script != "") && existing.script != entry.script {
		return nil, false, m.nameTaken(requested, entry.name, existing)
	}

	// A plugin is present by name, image or script file.
	switch {
	case existing != nil:
		return existing, false, nil
	case ref.Image != nil && m.byImage[ref.Image.Repository] != nil:
		return m.byImage[ref.Image.Repository], false, nil
	case entry.script != "" && m.byScript[entry.script] != nil:
		return m.byScript[entry.script], false, nil
	case entry.name == m.platform:
		return nil, false, &UnsupportedPluginError{Plugin: requested, Reason: fmt.Sprintf(
			"its name, %q, is the platform's, add it to the config by hand with an `id`", entry.name)}
	}

	m.byName[entry.name] = entry
	if ref.Image != nil {
		m.byImage[ref.Image.Repository] = entry
	} else {
		m.byScript[entry.script] = entry
	}
	return entry, true, nil
}

// nameTaken is the error for a plugin asked for whose name, of or against a script, is already existing's.
func (m *addMatcher) nameTaken(requested, name string, existing *addEntry) error {
	if existing.addedBy >= 0 {
		return &UnsupportedPluginError{Plugin: requested, Reason: fmt.Sprintf(
			"its name, %q, is asked for twice, by %q & %q, add one of them to the config by hand with an `id`",
			name, m.requested[existing.addedBy], requested)}
	}
	return &UnsupportedPluginError{Plugin: requested, Reason: fmt.Sprintf(
		"its name, %q, is already the name of an ecosystem (`use: %s`), add it to the config by hand with an `id`",
		name, existing.use)}
}

// cleanScriptUse is a script's path as asked for, with `/` separators & cleaned of `.` & `..` parts, keeping a
// leading `./` or `../` so it is still read as a script, eg: `./.doup/../.doup/apm.ts` is `./.doup/apm.ts`.
func cleanScriptUse(requested string) string {
	cleaned := path.Clean(filepath.ToSlash(requested))
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return cleaned
	}
	return "./" + cleaned
}

// addable parses a plugin asked for as an ecosystem, rejecting Python scripts & the official platform plugins.
func addable(requested string) (doupconfig.PluginRef, error) {
	ref, err := doupconfig.ParsePluginRef(requested, doupconfig.RoleEcosystem)
	if err != nil {
		return doupconfig.PluginRef{}, err
	}
	switch {
	case ref.Script != nil && ref.Script.Language == doupconfig.LanguagePython:
		return doupconfig.PluginRef{}, &UnsupportedPluginError{
			Plugin: requested, Reason: "Python script plugins are not supported yet",
		}
	case ref.Script != nil:
		return ref, nil
	case ref.Image.Official &&
		strings.HasPrefix(ref.Image.Repository, doupconfig.OfficialNamespace+"/"+string(doupconfig.RolePlatform)+"-"):
		return doupconfig.PluginRef{}, &UnsupportedPluginError{
			Plugin: requested, Reason: "it is a platform plugin, only ecosystem plugins can be added",
		}
	}
	return ref, nil
}

// addPlugins pins the plugins being added, appends them to config & locks it, then writes both files unless it's a dry
// run: the config first, then the lock.
func addPlugins(ctx context.Context, config *doupconfig.DoupRepoConfigFile, added []*addEntry, opts AddOptions,
	report *AddReport,
) error {
	registry := opts.Registry
	if registry == nil {
		registry = doupregistry.New(doupregistry.Options{Logger: discardLogger(opts.Logger)})
	}

	if err := pinUnversioned(ctx, registry, added); err != nil {
		return err
	}

	for _, entry := range added {
		config.Ecosystems = append(config.Ecosystems, doupconfig.DoupRepoPlugin{Use: entry.use})
	}
	plan, err := planLock(
		ctx,
		config,
		config.LockPath(),
		LockOptions{Version: opts.Version, Registry: registry, Logger: opts.Logger},
	)
	if err != nil {
		return err
	}
	report.Lock = plan.report
	if opts.DryRun {
		return nil
	}

	if err := config.Save(); err != nil {
		return err
	}
	report.Written = true
	if err := plan.write(); err != nil {
		return &ConfigWrittenError{ConfigPath: report.ConfigPath, LockPath: plan.report.Path, Err: err}
	}
	return nil
}

// pinUnversioned pins each entry given without a tag, range or digest to a caret range on its image's highest released
// version, eg: `go` becomes `go@^0.1.7`, setting its use. An image with no released version is left as it is, with
// noVersionTags set. Entries with a version, & scripts, are left alone. A registry failure is a PluginLockError naming
// the plugin.
func pinUnversioned(ctx context.Context, registry *doupregistry.Client, entries []*addEntry) error {
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(lockConcurrency)
	for _, entry := range entries {
		if entry.ref.Image == nil || !entry.ref.Image.DefaultTag {
			continue
		}
		g.Go(func() error {
			tags, err := registry.ListTags(gctx, entry.ref.Image.Repository)
			if err != nil {
				return &PluginLockError{Plugin: entry.name, Err: err}
			}
			if tag, ok := anyRelease.HighestMatchingTag(tags); ok {
				entry.use = entry.ref.Use + "@^" + tag
			} else {
				entry.noVersionTags = true
			}
			return nil
		})
	}
	return g.Wait()
}
