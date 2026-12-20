package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	// Plugins are the ecosystem plugins to add, each as a plugin's `use` is written, eg: `go` or `go@^0.2`.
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
	// AddPresent is a plugin the config already had, by name or image, so it was left alone.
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
	// addedBy is the index of the plugin asked for that added it, -1 when the config already had it. ref &
	// noVersionTags are only set for a plugin being added.
	addedBy       int
	ref           doupconfig.PluginRef
	noVersionTags bool
}

// Add adds ecosystem plugins to the repo config found from opts.StartDir, like `cargo add`, then locks the whole edited
// config into the doup.lock beside it, as Lock does. A plugin given without a tag, range or digest is pinned to a caret
// range on its image's highest released version, eg: `go` is added as `go@^0.1.7`. A plugin whose name or image the
// config already has is left alone. Everything is resolved before anything is written, so any failure leaves both files
// as they were. The config is read as written, ignoring env overrides, & a YAML config keeps its comments.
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

	// Each plugin asked for is present, by name or image, or new. Nothing reaches a registry yet.
	byName, byImage := map[string]*addEntry{}, map[string]*addEntry{}
	for i := range config.Ecosystems {
		plugin := &config.Ecosystems[i]
		entry := &addEntry{name: plugin.Name(), use: plugin.Use, addedBy: -1}
		byName[entry.name] = entry
		if image := plugin.Reference().Image; image != nil {
			byImage[image.Repository] = entry
		}
	}
	platformName := config.Platform.Name()
	entries := make([]*addEntry, len(opts.Plugins))
	var added []*addEntry
	for i, requested := range opts.Plugins {
		ref, err := addable(requested)
		if err != nil {
			return nil, err
		}
		name := ref.Name()
		entry := byName[name]
		if entry == nil {
			entry = byImage[ref.Image.Repository]
		}
		if entry == nil {
			if name == platformName {
				return nil, &UnsupportedPluginError{Plugin: requested, Reason: fmt.Sprintf(
					"its name, %q, is the platform's, add it to the config by hand with an `id`", name)}
			}
			entry = &addEntry{name: name, use: requested, addedBy: i, ref: ref}
			byName[name], byImage[ref.Image.Repository] = entry, entry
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

// addable parses a plugin asked for as an ecosystem, rejecting scripts & the official platform plugins.
func addable(requested string) (doupconfig.PluginRef, error) {
	ref, err := doupconfig.ParsePluginRef(requested, doupconfig.RoleEcosystem)
	if err != nil {
		return doupconfig.PluginRef{}, err
	}
	switch {
	case ref.Script != nil:
		return doupconfig.PluginRef{}, &UnsupportedPluginError{
			Plugin: requested, Reason: "script plugins are not supported yet, add it to the config by hand",
		}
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
// noVersionTags set. Entries with a version are left alone. A registry failure is a PluginLockError naming the plugin.
func pinUnversioned(ctx context.Context, registry *doupregistry.Client, entries []*addEntry) error {
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(lockConcurrency)
	for _, entry := range entries {
		if !entry.ref.Image.DefaultTag {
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
