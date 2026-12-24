package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"
)

// RemoveOptions configure removing.
type RemoveOptions struct {
	// StartDir is where the repo config is looked for, then in each parent up to the repo's root. The current dir
	// when empty.
	StartDir string
	// Plugins are the ecosystem plugins to remove, each as its name in the config (eg: `go`), or a plugin reference
	// without a version, matched by image (eg: `ghcr.io/brad-jones/doup-openspec/ecosystem-go`) or script path.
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

// RemoveStatus is what removing did with a plugin.
type RemoveStatus int

const (
	// RemoveRemoved is a plugin that was taken out of the config, or would be in a dry run.
	RemoveRemoved RemoveStatus = iota
	// RemoveNotPresent is a plugin that matched no ecosystem of the config, so it was skipped.
	RemoveNotPresent
)

func (s RemoveStatus) String() string {
	if s == RemoveNotPresent {
		return "not present"
	}
	return "removed"
}

// RemovedPlugin is a plugin removing was asked for, & what came of it.
type RemovedPlugin struct {
	// Requested is the plugin as it was asked for, eg: `go`.
	Requested string
	// Name is the removed ecosystem's name in the config. For a plugin not present it's the name the request gives.
	Name string
	// Use is the removed ecosystem's `use`, eg: `go@^0.1`. Empty for a plugin not present.
	Use string
	// Entry is the lock entry its Use matched, as LockRemoved.Ref gives it, when locking the edited config removed that
	// entry. Empty for a plugin not present, a script, a plugin pinned to a digest, a plugin that wasn't locked, or an
	// entry another ecosystem still uses.
	Entry  string
	Status RemoveStatus
}

// RemoveReport is what removing did.
type RemoveReport struct {
	// ConfigPath is the repo config's.
	ConfigPath string
	// Plugins are every plugin asked for, in the order asked.
	Plugins []RemovedPlugin
	// Written is whether the repo config was written. It isn't in a dry run, or when no plugin was present.
	Written bool
	// DryRun is whether nothing was written because it was a dry run.
	DryRun bool
	// Lock is the report of locking the edited config, nil when nothing was removed. Its Written is false in a dry
	// run.
	Lock *LockReport
}

// ErrNoPluginsToRemove is returned by Remove when it is given no plugins.
var ErrNoPluginsToRemove = errors.New("no plugins to remove were given")

// UnremovablePluginError is returned by Remove for a plugin it can't remove.
type UnremovablePluginError struct {
	Plugin string
	Reason string
}

func (e *UnremovablePluginError) Error() string {
	return fmt.Sprintf("cannot remove plugin %q: %s", e.Plugin, e.Reason)
}

// LastEcosystemError is returned by Remove when removing the plugins would leave the repo config without an ecosystem.
type LastEcosystemError struct {
	ConfigPath string
}

func (e *LastEcosystemError) Error() string {
	return fmt.Sprintf("removing the plugins would leave %s without an ecosystem, it needs at least one", e.ConfigPath)
}

// RuleNamesEcosystemError is returned by Remove for an ecosystem a dependency rule names in its `match.ecosystems`, as
// the config would then name an ecosystem it no longer has & fail to load.
type RuleNamesEcosystemError struct {
	// Ecosystem is the ecosystem's name.
	Ecosystem string
	// Rules are the indexes in `dependency_rules` of every rule that names it.
	Rules []int
}

func (e *RuleNamesEcosystemError) Error() string {
	rules := make([]string, len(e.Rules))
	for i, rule := range e.Rules {
		rules[i] = strconv.Itoa(rule)
	}
	return fmt.Sprintf("cannot remove ecosystem %q: dependency rule %s names it in `match.ecosystems`, change the "+
		"rule first", e.Ecosystem, strings.Join(rules, ", "))
}

const platformReason = "it is the platform, only ecosystem plugins can be removed"

// Remove removes ecosystem plugins from the repo config found from opts.StartDir, like `cargo remove`, then locks the
// whole edited config into the doup.lock beside it, as Lock does. Each plugin matches the ecosystem with its name, or
// else the one with its image or script path (read from the config's dir, as a `use` is). A plugin that matches none
// is reported as not present. A plugin with a version, the platform, an image more than one ecosystem uses & removing
// the last ecosystem are rejected. Everything is checked & resolved before anything is written, so any failure leaves
// both files as they were. The config is read as written, ignoring env overrides, & a YAML config keeps its comments.
func Remove(ctx context.Context, opts RemoveOptions) (report *RemoveReport, err error) {
	ctx, end := startSpan(ctx, "remove")
	defer end(&err)
	if len(opts.Plugins) == 0 {
		return nil, ErrNoPluginsToRemove
	}
	config, err := loadRepoConfigFile(opts.StartDir)
	if err != nil {
		return nil, err
	}

	// Each plugin asked for matches an ecosystem, isn't present or is rejected. Nothing reaches a registry yet.
	report = &RemoveReport{ConfigPath: config.Source(), DryRun: opts.DryRun}
	removed := map[int]bool{}
	for _, requested := range opts.Plugins {
		index, name, err := removable(config, requested)
		if err != nil {
			return nil, err
		}
		plugin := RemovedPlugin{Requested: requested, Name: name, Status: RemoveNotPresent}
		if index >= 0 {
			removed[index] = true
			plugin.Use, plugin.Status = config.Ecosystems[index].Use, RemoveRemoved
		}
		report.Plugins = append(report.Plugins, plugin)
	}
	if len(removed) == 0 {
		return report, nil
	}
	if len(removed) == len(config.Ecosystems) {
		return nil, &LastEcosystemError{ConfigPath: report.ConfigPath}
	}
	for i := range config.Ecosystems {
		if removed[i] {
			if err := namedByRules(config, config.Ecosystems[i].Name()); err != nil {
				return nil, err
			}
		}
	}

	// The lock as it is now, to find the entry each removed plugin's `use` matched.
	before, err := doupconfig.LoadLock(config.LockPath())
	if err != nil {
		return nil, err
	}
	refs := map[int]doupconfig.PluginRef{}
	for index := range removed {
		refs[index] = config.Ecosystems[index].Reference()
	}

	kept := make([]doupconfig.DoupRepoPlugin, 0, len(config.Ecosystems)-len(removed))
	for i, ecosystem := range config.Ecosystems {
		if !removed[i] {
			kept = append(kept, ecosystem)
		}
	}
	config.Ecosystems = kept
	plan, err := planLock(
		ctx,
		config,
		config.LockPath(),
		LockOptions{Version: opts.Version, Registry: opts.Registry, Logger: opts.Logger},
	)
	if err != nil {
		return nil, err
	}
	report.Lock = plan.report
	setRemovedEntries(report, refs, before)
	if opts.DryRun {
		return report, nil
	}

	// An interrupt that lands once the lock is resolved still writes nothing. Once saving starts, the writes finish.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := config.Save(); err != nil {
		return nil, err
	}
	report.Written = true
	if err := plan.write(); err != nil {
		return nil, &ConfigWrittenError{ConfigPath: report.ConfigPath, LockPath: plan.report.Path, Err: err}
	}
	return report, nil
}

// setRemovedEntries sets the Entry of each removed plugin whose lock entry, found in the lock as it was before, locking
// the edited config removed. refs are the removed plugins' references, by their ecosystem's index.
func setRemovedEntries(report *RemoveReport, refs map[int]doupconfig.PluginRef, before *doupconfig.DoupLockFile) {
	if before == nil {
		return
	}
	removedRefs := map[string]bool{}
	for _, entry := range report.Lock.Removed {
		removedRefs[entry.Ref()] = true
	}
	entries := map[string]string{}
	for _, ref := range refs {
		if !ref.Lockable() {
			continue
		}
		version, ok := before.Find(ref)
		if !ok {
			continue
		}
		entry := LockRemoved{Image: ref.Image.Repository, Requirement: version.Requirement, Tag: version.Tag}.Ref()
		if removedRefs[entry] {
			entries[ref.Use] = entry
		}
	}
	for i := range report.Plugins {
		if plugin := &report.Plugins[i]; plugin.Status == RemoveRemoved {
			plugin.Entry = entries[plugin.Use]
		}
	}
}

// namedByRules fails when any of config's dependency rules names the ecosystem in its `match.ecosystems`.
func namedByRules(config *doupconfig.DoupRepoConfigFile, ecosystem string) error {
	var rules []int
	for i, rule := range config.DependencyRules {
		if rule.Match != nil && slices.Contains(rule.Match.Ecosystems, ecosystem) {
			rules = append(rules, i)
		}
	}
	if len(rules) > 0 {
		return &RuleNamesEcosystemError{Ecosystem: ecosystem, Rules: rules}
	}
	return nil
}

// removable matches a plugin asked for against config's ecosystems, giving the index of the one it matches (-1 when it
// isn't present) & its name. A plugin that can't be removed fails.
func removable(config *doupconfig.DoupRepoConfigFile, requested string) (int, string, error) {
	if requested == config.Platform.Name() {
		return -1, "", &UnremovablePluginError{Plugin: requested, Reason: platformReason}
	}
	for i := range config.Ecosystems {
		if config.Ecosystems[i].Name() == requested {
			return i, requested, nil
		}
	}

	ref, err := doupconfig.ParsePluginRef(requested, doupconfig.RoleEcosystem)
	if err != nil {
		return -1, "", err
	}
	platform := config.Platform.Reference()
	if image := ref.Image; image != nil {
		switch {
		case !image.DefaultTag:
			return -1, "", &UnremovablePluginError{
				Plugin: requested, Reason: fmt.Sprintf("plugins are removed by name alone, eg: `%s`", ref.Name()),
			}
		case image.Official &&
			strings.HasPrefix(image.Repository, doupconfig.OfficialNamespace+"/"+string(doupconfig.RolePlatform)+"-"),
			platform.Image != nil && platform.Image.Repository == image.Repository:
			return -1, "", &UnremovablePluginError{Plugin: requested, Reason: platformReason}
		}
		var matches []int
		for i := range config.Ecosystems {
			if other := config.Ecosystems[i].Reference().Image; other != nil && other.Repository == image.Repository {
				matches = append(matches, i)
			}
		}
		switch len(matches) {
		case 0:
			return -1, ref.Name(), nil
		case 1:
			return matches[0], config.Ecosystems[matches[0]].Name(), nil
		}
		names := make([]string, len(matches))
		for i, index := range matches {
			names[i] = "`" + config.Ecosystems[index].Name() + "`"
		}
		return -1, "", &UnremovablePluginError{Plugin: requested, Reason: fmt.Sprintf(
			"it is ambiguous, more than one ecosystem uses its image: %s, remove one by its name",
			strings.Join(names, ", "))}
	}

	// A script is compared as written, relative to the config's dir, once cleaned.
	path := filepath.Clean(requested)
	if platform.Script != nil && filepath.Clean(config.Platform.Use) == path {
		return -1, "", &UnremovablePluginError{Plugin: requested, Reason: platformReason}
	}
	for i := range config.Ecosystems {
		if config.Ecosystems[i].Reference().Script != nil && filepath.Clean(config.Ecosystems[i].Use) == path {
			return i, config.Ecosystems[i].Name(), nil
		}
	}
	return -1, ref.Name(), nil
}
