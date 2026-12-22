package src

import (
	"context"
	"log/slog"
	"strings"

	"github.com/Masterminds/semver/v3"
	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"
	"golang.org/x/sync/errgroup"
)

// UpgradeOptions configure upgrading.
type UpgradeOptions struct {
	// StartDir is where the repo config is looked for, then in each parent up to the repo's root. The current dir
	// when empty.
	StartDir string
	// Latest raises each range that doesn't reach its image's newest release to a caret range on that release.
	Latest bool
	// Version is doup's version, see LockOptions.
	Version string
	// Registry lists tags & resolves digests. A new client, with the docker config's credentials, when nil.
	Registry *doupregistry.Client
	// Logger gets the registry's debug logs & warnings. Discarded when nil.
	Logger *slog.Logger
}

// UpgradedPlugin is a plugin as upgraded.
type UpgradedPlugin struct {
	// Name is the plugin's name in the repo config.
	Name string
	// Image is its repository, eg: `ghcr.io/brad-jones/doup-openspec/ecosystem-go`.
	Image string
	// FromUse is its `use` as it was, & Use as it is: they only differ when Latest raised its range.
	FromUse, Use string
	// FromTag is the tag it was locked to, "" when it had no lock entry.
	FromTag string
	// Tag & Digest are what it is locked to now.
	Tag, Digest string
	Status      LockStatus
	// NewerRelease is its image's newest release when that is outside its range, "" when there is none or the range
	// was raised to it.
	NewerRelease string
}

// UpgradeReport is what upgrading does, or did once applied.
type UpgradeReport struct {
	// ConfigPath is the repo config's, & LockPath the lock file's.
	ConfigPath, LockPath string
	// Plugins are every upgraded plugin, in config order. Plugins pinned to a digest & scripts aren't upgraded.
	Plugins []UpgradedPlugin
	// Removed are the lock entries no plugin uses any more, as `<image>@<range>` or `<image>:<tag>`.
	Removed []string
	// ConfigChanged & LockChanged are whether applying writes each file.
	ConfigChanged, LockChanged bool
	// ConfigWritten & LockWritten are whether applying wrote each file.
	ConfigWritten, LockWritten bool
}

// UpgradePlan is an upgrade worked out but not yet written: what it reports is exactly what applying it writes.
type UpgradePlan struct {
	config *doupconfig.DoupRepoConfigFile
	lock   *lockPlan
	report *UpgradeReport
}

// upgradeCheck is a plugin with a range, & what its image's tags say about it.
type upgradeCheck struct {
	plugin *doupconfig.DoupRepoPlugin
	name   string
	image  *doupconfig.ImageRef
	// newest is the image's newest release when it's newer than the range reaches, "" otherwise.
	newest string
}

// PlanUpgrade works out upgrading every image plugin of the repo config found from opts.StartDir: it re-resolves each
// one as `Lock` with UpgradeAll does, finds newer releases outside their ranges, & with opts.Latest raises those ranges
// to a caret range on that release. Nothing is written until the plan is applied. The config is read as written,
// ignoring env overrides. Without Latest, a range that matches no tag while its image has a release fails with a
// NoMatchingTagError naming that release.
func PlanUpgrade(ctx context.Context, opts UpgradeOptions) (plan *UpgradePlan, err error) {
	ctx, end := startSpan(ctx, "upgrade")
	defer end(&err)
	config, err := loadRepoConfigFile(opts.StartDir)
	if err != nil {
		return nil, err
	}
	lock, err := doupconfig.LoadLock(config.LockPath())
	if err != nil {
		return nil, err
	}
	registry := opts.Registry
	if registry == nil {
		registry = doupregistry.New(doupregistry.Options{Logger: discardLogger(opts.Logger)})
	}

	// What each lockable plugin was, before anything changes.
	fromUse, fromTag := map[string]string{}, map[string]string{}
	var checks []*upgradeCheck
	for _, plugin := range pluginsWithDoup(config, opts.Version) {
		ref := plugin.Reference()
		if !ref.Lockable() {
			continue
		}
		name := plugin.Name()
		fromUse[name] = plugin.Use
		if lock != nil {
			if existing, ok := lock.Find(ref); ok {
				fromTag[name] = existing.Tag
			}
		}
		if ref.Image.Range != nil {
			checks = append(checks, &upgradeCheck{plugin: plugin, name: name, image: ref.Image})
		}
	}

	// Every range's image's tags say whether a newer release is outside it.
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(lockConcurrency)
	for _, check := range checks {
		g.Go(func() error {
			tags, err := registry.ListTags(gctx, check.image.Repository)
			if err != nil {
				return &PluginLockError{Plugin: check.name, Err: err}
			}
			newest, ok := anyRelease.HighestMatchingTag(tags)
			if !ok || check.image.Range.Matches(newest) {
				return nil
			}
			inRange, matched := check.image.Range.HighestMatchingTag(tags)
			if matched && !semver.MustParse(newest).GreaterThan(semver.MustParse(inRange)) {
				return nil
			}
			if !matched && !opts.Latest {
				return &NoMatchingTagError{
					Plugin: check.name, Image: check.image.Repository, Range: check.image.Range.String(), Newest: newest,
				}
			}
			check.newest = newest
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}

	// With Latest, each such range is raised in the config, in memory only.
	raised := map[string]bool{}
	newer := map[string]string{}
	for _, check := range checks {
		if check.newest == "" {
			continue
		}
		if !opts.Latest {
			newer[check.name] = check.newest
			continue
		}
		at := strings.LastIndex(check.plugin.Use, "@")
		check.plugin.Use = check.plugin.Use[:at] + "@^" + check.newest
		raised[check.name] = true
	}

	lockPlan, err := planLock(
		ctx,
		config,
		config.LockPath(),
		LockOptions{UpgradeAll: true, Version: opts.Version, Registry: registry, Logger: opts.Logger},
	)
	if err != nil {
		return nil, err
	}

	report := &UpgradeReport{
		ConfigPath:    config.Source(),
		LockPath:      lockPlan.report.Path,
		Removed:       lockPlan.report.Removed,
		ConfigChanged: len(raised) > 0,
		LockChanged:   lockPlan.changed,
	}
	uses := map[string]string{}
	for _, plugin := range pluginsWithDoup(config, opts.Version) {
		uses[plugin.Name()] = plugin.Use
	}
	for _, locked := range lockPlan.report.Plugins {
		status := locked.Status
		// A raised range had no entry of its own, so the plan sees it added, but the plugin was upgraded from its old one.
		if raised[locked.Name] && status == LockAdded && fromTag[locked.Name] != "" {
			status = LockUpgraded
		}
		report.Plugins = append(report.Plugins, UpgradedPlugin{
			Name:         locked.Name,
			Image:        locked.Image,
			FromUse:      fromUse[locked.Name],
			Use:          uses[locked.Name],
			FromTag:      fromTag[locked.Name],
			Tag:          locked.Tag,
			Digest:       locked.Digest,
			Status:       status,
			NewerRelease: newer[locked.Name],
		})
	}
	return &UpgradePlan{config: config, lock: lockPlan, report: report}, nil
}

// Report is what applying the plan writes.
func (p *UpgradePlan) Report() *UpgradeReport { return p.report }

// Apply writes what the plan reports, without reaching any registry: the config first, when a range was raised, then
// the lock, when it changed. Failing to write the lock after the config is a ConfigWrittenError.
func (p *UpgradePlan) Apply() (*UpgradeReport, error) {
	if p.report.ConfigChanged && !p.report.ConfigWritten {
		if err := p.config.Save(); err != nil {
			return nil, err
		}
		p.report.ConfigWritten = true
	}
	if err := p.lock.write(); err != nil {
		if p.report.ConfigWritten {
			return nil, &ConfigWrittenError{ConfigPath: p.report.ConfigPath, LockPath: p.report.LockPath, Err: err}
		}
		return nil, err
	}
	p.report.LockWritten = p.lock.report.Written
	return p.report, nil
}
