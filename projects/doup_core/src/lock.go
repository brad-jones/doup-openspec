package src

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"
	"golang.org/x/sync/errgroup"
)

// lockConcurrency is how many plugins are resolved against their registries at once.
const lockConcurrency = 4

// LockOptions configure locking.
type LockOptions struct {
	// StartDir is where the repo config is looked for, then in each parent up to the repo's root. The current dir
	// when empty.
	StartDir string
	// Bot is the bot config whose proxy image is locked too, as `proxy`: the image it names (the official proxy image,
	// `latest`, when it names none) unless the proxy is disabled or the image is pinned to a digest, when the lock
	// has no proxy entry. When nil, the lock's proxy entry is left as it is.
	Bot *doupconfig.DoupBotConfigFile
	// Upgrade names the plugins to re-resolve, even when already locked. `proxy` is the proxy image.
	Upgrade []string
	// UpgradeAll re-resolves every plugin.
	UpgradeAll bool
	// Registry lists tags & resolves digests. A new client, with the docker config's credentials, when nil.
	Registry *doupregistry.Client
	// Logger gets the registry's debug logs & warnings. Discarded when nil.
	Logger *slog.Logger
}

// LockStatus is what locking did to a plugin.
type LockStatus int

const (
	// LockKept is a plugin whose entry was kept as it was.
	LockKept LockStatus = iota
	// LockAdded is a plugin that had no entry.
	LockAdded
	// LockUpgraded is a plugin whose entry was re-resolved to another tag or digest.
	LockUpgraded
)

func (s LockStatus) String() string {
	switch s {
	case LockAdded:
		return "added"
	case LockUpgraded:
		return "upgraded"
	default:
		return "kept"
	}
}

// LockedPlugin is a plugin as locked.
type LockedPlugin struct {
	// Name is the plugin's name in the repo config.
	Name string
	// Image is its repository, eg: `ghcr.io/brad-jones/doup-openspec/ecosystem-bun`.
	Image  string
	Tag    string
	Digest string
	Status LockStatus
}

// LockReport is what locking did.
type LockReport struct {
	// Path is the lock file's.
	Path string
	// Plugins are every locked plugin, in config order. Plugins pinned to a digest & scripts aren't locked.
	Plugins []LockedPlugin
	// Proxy is the locked proxy image, named `proxy`, nil when it isn't locked.
	Proxy *LockedPlugin
	// Removed are the entries no plugin uses any more, as `<image>@<range>` or `<image>:<tag>`.
	Removed []string
	// Written is whether the lock file was written, ie: it changed.
	Written bool
}

// NoConfigError is returned by Lock when there is no repo config to lock.
type NoConfigError struct {
	StartDir string
}

func (e *NoConfigError) Error() string {
	return fmt.Sprintf("no doup.json, doup.yaml or doup.yml was found in %s or any parent up to the repo's root",
		e.StartDir)
}

// UnknownPluginError is returned by Lock when asked to upgrade plugins the repo config doesn't have.
type UnknownPluginError struct {
	Names []string
}

func (e *UnknownPluginError) Error() string {
	return fmt.Sprintf("the repo config has no plugin named %s", strings.Join(quoted(e.Names), ", "))
}

// NoMatchingTagError is returned by Lock & PlanUpgrade when no tag of a plugin's image is a version in its range.
type NoMatchingTagError struct {
	Plugin string
	Image  string
	Range  string
	// Newest is the image's newest release, outside the range, which upgrading with latest raises it to. Only
	// PlanUpgrade sets it.
	Newest string
}

func (e *NoMatchingTagError) Error() string {
	msg := fmt.Sprintf("plugin %q: no tag of %s is a version in %s", e.Plugin, e.Image, e.Range)
	if e.Newest != "" {
		msg += fmt.Sprintf(", but its newest release %s is outside it: --latest upgrades to it", e.Newest)
	}
	return msg
}

// PluginLockError is returned by Lock when a plugin's registry fails.
type PluginLockError struct {
	Plugin string
	Err    error
}

func (e *PluginLockError) Error() string {
	return fmt.Sprintf("failed to lock plugin %q: %v", e.Plugin, e.Err)
}

func (e *PluginLockError) Unwrap() error { return e.Err }

// Lock pins every image plugin of the repo config to a tag & digest in the doup.lock beside it. It reads the config as
// written, ignoring env overrides, as the lock is for the file. Plugins already locked are kept as they are, without
// reaching their registry, unless upgraded. Entries no plugin uses are removed. The file is only written when it
// changed, & only once every plugin is locked: any failure leaves it as it was. It never changes the repo config.
func Lock(ctx context.Context, opts LockOptions) (report *LockReport, err error) {
	ctx, end := startSpan(ctx, "lock")
	defer end(&err)
	config, err := loadRepoConfigFile(opts.StartDir)
	if err != nil {
		return nil, err
	}
	plan, err := planLock(ctx, config, config.LockPath(), opts)
	if err != nil {
		return nil, err
	}
	if err := plan.write(); err != nil {
		return nil, err
	}
	return plan.report, nil
}

// loadRepoConfigFile locates the repo config from startDir (the current dir when empty) & reads it as written.
func loadRepoConfigFile(startDir string) (*doupconfig.DoupRepoConfigFile, error) {
	startDir = orDefault(startDir, ".")
	path, err := doupconfig.LocateFile[doupconfig.DoupRepoConfigFile](startDir)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, &NoConfigError{StartDir: startDir}
	}
	return doupconfig.FromFile[doupconfig.DoupRepoConfigFile](path)
}

// lockPlan is the lock of a repo config, worked out but not yet written.
type lockPlan struct {
	// report is what locking did, Written once write has written the file.
	report *LockReport
	lock   *doupconfig.DoupLockFile
	// changed is whether the file needs writing.
	changed bool
}

// planLock works out the lock of config, which may only exist in memory, against the lock file at lockPath (usually
// config.LockPath(), the doup.lock beside its file): it keeps, resolves & prunes entries as Lock does, but writes
// nothing.
func planLock(
	ctx context.Context, config *doupconfig.DoupRepoConfigFile, lockPath string, opts LockOptions,
) (*lockPlan, error) {
	before, err := os.ReadFile(lockPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	lock, err := doupconfig.LoadLock(lockPath)
	if err != nil {
		return nil, err
	}
	if lock == nil {
		lock = &doupconfig.DoupLockFile{}
	}

	plugins := config.Plugins()
	upgrade, err := upgrades(plugins, opts)
	if err != nil {
		return nil, err
	}
	proxy, err := proxyLock(lock, upgrade[proxyName], opts)
	if err != nil {
		return nil, err
	}
	registry := opts.Registry
	if registry == nil {
		registry = doupregistry.New(doupregistry.Options{Logger: discardLogger(opts.Logger)})
	}

	// Each lockable plugin keeps its entry, or is resolved, identical references only once.
	locked := make([]*LockedPlugin, len(plugins))
	resolving := map[string]*resolution{}
	var refs []doupconfig.PluginRef
	for i, plugin := range plugins {
		ref := plugin.Reference()
		if !ref.Lockable() {
			continue
		}
		refs = append(refs, ref)
		existing, ok := lock.Find(ref)
		if ok && !upgrade[plugin.Name()] {
			locked[i] = &LockedPlugin{Tag: existing.Tag, Digest: existing.Digest, Status: LockKept}
			continue
		}
		status := LockAdded
		if ok {
			status = LockUpgraded
		}
		locked[i] = &LockedPlugin{Status: status}
		key := ref.Image.String()
		if resolving[key] == nil {
			resolving[key] = &resolution{plugin: plugin.Name(), ref: ref, existing: existing}
		}
	}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(lockConcurrency)
	for _, res := range resolving {
		g.Go(func() error { return res.resolve(gctx, registry) })
	}
	if proxy.res != nil {
		g.Go(func() error { return proxy.res.resolve(gctx, registry) })
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}

	removed := removedEntries(lock, refs)
	report := &LockReport{Path: lockPath, Removed: removed}
	for i, plugin := range plugins {
		if locked[i] == nil {
			continue
		}
		ref := plugin.Reference()
		entry := locked[i]
		if res := resolving[ref.Image.String()]; res != nil && entry.Status != LockKept {
			entry.Tag, entry.Digest = res.tag, res.digest
			if entry.Status == LockUpgraded && res.existing.Tag == res.tag && res.existing.Digest == res.digest {
				entry.Status = LockKept
			}
			if err := lock.Insert(ref, doupconfig.LockedVersion{Tag: res.tag, Digest: res.digest}); err != nil {
				return nil, err
			}
		}
		entry.Name, entry.Image = plugin.Name(), ref.Image.Repository
		report.Plugins = append(report.Plugins, *entry)
	}
	lock.Retain(refs)
	if err := proxy.apply(lock, report); err != nil {
		return nil, err
	}

	after, err := lock.MarshalTOML()
	if err != nil {
		return nil, err
	}
	changed := !bytes.Equal(before, after) && (before != nil || !lock.IsEmpty())
	return &lockPlan{report: report, lock: lock, changed: changed}, nil
}

// write writes the planned lock when it changed, atomically.
func (p *lockPlan) write() error {
	if !p.changed {
		return nil
	}
	if err := p.lock.Write(p.report.Path); err != nil {
		return err
	}
	p.report.Written = true
	return nil
}

// proxyName is how the proxy image is named, as a plugin is, when reporting & upgrading.
const proxyName = "proxy"

// proxyPlan is what locking does about the proxy image.
type proxyPlan struct {
	// managed is whether locking decides the lock's proxy entry, or leaves it as it is.
	managed bool
	ref     doupconfig.PluginRef
	// entry is the proxy as locked, nil when it needs no entry: managed with the proxy disabled, or the image pinned.
	entry *LockedPlugin
	// res is the registry lookup for an entry that has to be resolved, nil when it is kept.
	res *resolution
}

// proxyLock works out what to do about the proxy image: keep its entry, resolve it or drop it.
func proxyLock(lock *doupconfig.DoupLockFile, upgrade bool, opts LockOptions) (*proxyPlan, error) {
	plan := &proxyPlan{managed: opts.Bot != nil}
	if !plan.managed || opts.Bot.Proxy.Disabled {
		return plan, nil
	}
	ref, err := doupconfig.ParseProxyRef(opts.Bot.Proxy.Image)
	if err != nil {
		return nil, fmt.Errorf("the bot config's proxy image: %w", err)
	}
	if !ref.Lockable() {
		return plan, nil
	}
	plan.ref = ref
	existing, ok := lock.FindProxy(ref)
	if ok && !upgrade {
		plan.entry = &LockedPlugin{Tag: existing.Tag, Digest: existing.Digest, Status: LockKept}
		return plan, nil
	}
	plan.entry = &LockedPlugin{Status: LockAdded}
	if ok {
		plan.entry.Status = LockUpgraded
	}
	plan.res = &resolution{plugin: proxyName, ref: ref, existing: existing}
	return plan, nil
}

// apply puts the planned proxy entry in lock & report, once it is resolved.
func (p *proxyPlan) apply(lock *doupconfig.DoupLockFile, report *LockReport) error {
	if !p.managed {
		return nil
	}
	if p.entry == nil {
		lock.ClearProxy()
		return nil
	}
	if p.res != nil {
		p.entry.Tag, p.entry.Digest = p.res.tag, p.res.digest
		if p.entry.Status == LockUpgraded && p.res.existing.Tag == p.res.tag && p.res.existing.Digest == p.res.digest {
			p.entry.Status = LockKept
		}
		if err := lock.SetProxy(p.ref, doupconfig.LockedVersion{Tag: p.res.tag, Digest: p.res.digest}); err != nil {
			return err
		}
	}
	p.entry.Name, p.entry.Image = proxyName, p.ref.Image.Repository
	report.Proxy = p.entry
	return nil
}

// upgrades are the names of the plugins to re-resolve, & of the proxy image when opts has a bot config. Naming a plugin
// the config doesn't have fails.
func upgrades(plugins []*doupconfig.DoupRepoPlugin, opts LockOptions) (map[string]bool, error) {
	names := map[string]bool{}
	for _, plugin := range plugins {
		names[plugin.Name()] = opts.UpgradeAll
	}
	if opts.Bot != nil {
		names[proxyName] = opts.UpgradeAll || names[proxyName]
	}
	var unknown []string
	for _, name := range opts.Upgrade {
		if _, ok := names[name]; !ok {
			unknown = append(unknown, name)
			continue
		}
		names[name] = true
	}
	if len(unknown) > 0 {
		return nil, &UnknownPluginError{Names: unknown}
	}
	return names, nil
}

// resolution is one plugin reference resolved against its registry.
type resolution struct {
	plugin   string
	ref      doupconfig.PluginRef
	existing doupconfig.LockedVersion

	tag, digest string
}

// resolve finds the tag a reference means (the highest in its range, or its exact tag) & that tag's digest.
func (r *resolution) resolve(ctx context.Context, registry *doupregistry.Client) error {
	image := r.ref.Image
	r.tag = image.Tag
	if image.Range != nil {
		tags, err := registry.ListTags(ctx, image.Repository)
		if err != nil {
			return &PluginLockError{Plugin: r.plugin, Err: err}
		}
		tag, ok := image.Range.HighestMatchingTag(tags)
		if !ok {
			return &NoMatchingTagError{Plugin: r.plugin, Image: image.Repository, Range: image.Range.String()}
		}
		r.tag = tag
	}
	digest, err := registry.Resolve(ctx, image.Repository, r.tag)
	if err != nil {
		return &PluginLockError{Plugin: r.plugin, Err: err}
	}
	r.digest = digest
	return nil
}

// removedEntries are the entries of lock that none of refs uses, without changing lock.
func removedEntries(lock *doupconfig.DoupLockFile, refs []doupconfig.PluginRef) []string {
	data, err := lock.MarshalTOML()
	if err != nil {
		return nil
	}
	kept, err := doupconfig.ParseLock(data)
	if err != nil {
		return nil
	}
	kept.Retain(refs)
	var removed []string
	for _, image := range lock.Images() {
		keptImage := slices.IndexFunc(kept.Images(), func(i doupconfig.LockedImage) bool { return i.Name == image.Name })
		for _, version := range image.Versions {
			if keptImage >= 0 && slices.Contains(kept.Images()[keptImage].Versions, version) {
				continue
			}
			if version.Requirement != "" {
				removed = append(removed, image.Name+"@"+version.Requirement)
			} else {
				removed = append(removed, image.Name+":"+version.Tag)
			}
		}
	}
	return removed
}

// orDefault is v, or fallback when v is empty.
func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func quoted(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = fmt.Sprintf("%q", name)
	}
	return out
}
