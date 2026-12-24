package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"golang.org/x/sync/errgroup"
)

// repoJob is a repo to update.
type repoJob struct {
	id       RepoID
	cloneURL string
	auth     *doupconfig.DoupBotRepoAuth
	// envScope is the repo's env override scope, eg: `DOUP_REPO_0`, empty for none.
	envScope string
	// envAllow limits the env vars the repo config may reference, nil to allow any.
	envAllow func(name string) bool
	// preloaded is the repo's config, already loaded (local mode), nil to load it from the clone.
	preloaded *repoConfig
	// target is the pull request a rebase brings up to date, nil for an update of the whole repo. See Rebase.
	target *pullRequestURL
}

// repoConfig is a repo's config & lock file.
type repoConfig struct {
	// merged is the resolved view, which plugins are loaded from.
	merged *doupconfig.DoupRepoConfigFile
	// literal is the file as written, for fingerprints, nil when there is no file.
	literal *doupconfig.DoupRepoConfigFile
	lock    *doupconfig.DoupLockFile
}

// ecosystem is one of a repo's loaded ecosystem plugins, & its read-only container on the clone.
type ecosystem struct {
	name string
	// implicit is whether doup added it, see implicitDoupEcosystem.
	implicit    bool
	plugin      Ecosystem
	container   EcosystemContainer
	fingerprint Fingerprint
}

// repo is one repo's update.
type repo struct {
	r      *run
	job    repoJob
	report *RepoReport
	logger *slog.Logger

	pluginCalls semaphore
	gitOps      semaphore
	// cloneMu serialises the git operations that write to the clone, as git fails rather than waits on its locks.
	cloneMu sync.Mutex

	dir      string
	clone    *doupgit.ClonedRepo
	config   *repoConfig
	platform Platform
	pc       PlatformContainer
	// defaultBranch is the remote's default branch, which pull requests merge into, learnt while observing.
	defaultBranch string
	// ecosystems are in config order.
	ecosystems   []*ecosystem
	dependencies []DependencyState
	failed       []DependencyState
	// skipped are the names of the ecosystems that couldn't be loaded & were skipped.
	skipped   []string
	skippedMu sync.Mutex
	state     *RepoState
	actions   []Action
	// target is the open pull request a rebase targets, once found.
	target *doupplugin.PullRequest
}

// notStarted reports on a repo that never started, as the run was cancelled first.
func (r *run) notStarted(job repoJob, err error) *RepoReport {
	report := &RepoReport{Repo: job.id, Err: &RepoError{Stage: StageClone, Err: err}}
	r.events.emit(RepoStarted{Repo: job.id})
	r.events.emit(RepoFinished{Repo: job.id, Report: report})
	return report
}

// updateRepo updates one repo & reports on it.
func (r *run) updateRepo(ctx context.Context, job repoJob) *RepoReport {
	report := &RepoReport{Repo: job.id}

	ctx, end := startSpan(ctx, "repo", attrRepoIndex.Int(job.id.Index), attrRepo.String(job.id.Origin))
	p := &repo{
		r: r, job: job, report: report,
		logger:      r.logger.With("repo", job.id.Origin, "repo_index", job.id.Index),
		pluginCalls: newSemaphore(r.limits.PluginCalls), gitOps: newSemaphore(r.limits.GitOperations),
	}
	r.events.emit(RepoStarted{Repo: job.id})
	p.run(ctx)
	p.cleanup(context.WithoutCancel(ctx))
	var err error
	if report.Err != nil {
		err = report.Err
		p.logger.ErrorContext(ctx, "the repo couldn't be updated", "error", report.Err)
	}
	end(&err)
	r.events.emit(RepoFinished{Repo: job.id, Report: report})
	return report
}

// run takes the repo through every stage, stopping at the first that fails or once ctx is done.
func (p *repo) run(ctx context.Context) {
	type stage struct {
		stage Stage
		do    func(context.Context) error
	}
	stages := []stage{{StageClone, p.doClone}, {StageConfig, p.loadConfig}, {StagePlugins, p.loadPlugins}}
	// Only a rebase finds its pull request.
	if p.job.target != nil {
		stages = append(stages, stage{StageFind, p.find})
	}
	stages = append(stages, []stage{
		{StageDiscover, p.discover},
		{StageLookup, p.lookup},
		{StageObserve, p.observe},
		{StageReconcile, p.reconcile},
		{StageExecute, p.execute},
	}...)
	for _, s := range stages {
		if err := ctx.Err(); err != nil {
			p.fail(s.stage, err)
			return
		}
		p.r.events.emit(StageEntered{Repo: p.job.id, Stage: s.stage})
		stageCtx, end := startSpan(ctx, s.stage.String())
		err := s.do(stageCtx)
		end(&err)
		if err != nil {
			p.fail(s.stage, err)
			return
		}
	}
	if err := ctx.Err(); err != nil {
		p.fail(StageExecute, err)
	}
}

// fail records why the repo failed at stage, keeping a *RepoError the stage made itself, eg: naming a plugin.
func (p *repo) fail(stage Stage, err error) {
	var repoErr *RepoError
	if !errors.As(err, &repoErr) {
		repoErr = &RepoError{Stage: stage, Err: err}
	}
	p.report.Err = repoErr
}

// cleanup closes every container & plugin, & removes the clone, whatever happened.
func (p *repo) cleanup(ctx context.Context) {
	for _, e := range p.ecosystems {
		if e.container != nil {
			p.warnOn(ctx, e.container.Close(ctx), "failed to close an ecosystem plugin's container", e.name)
		}
		p.warnOn(ctx, e.plugin.Close(ctx), "failed to close an ecosystem plugin", e.name)
	}
	if p.pc != nil {
		p.warnOn(ctx, p.pc.Close(ctx), "failed to close the platform plugin's container", "")
	}
	if p.platform != nil {
		p.warnOn(ctx, p.platform.Close(ctx), "failed to close the platform plugin", "")
	}
	if p.dir != "" {
		p.warnOn(ctx, os.RemoveAll(p.dir), "failed to remove the clone", "")
	}
}

func (p *repo) warnOn(ctx context.Context, err error, msg, plugin string) {
	if err == nil {
		return
	}
	if plugin != "" {
		p.logger.WarnContext(ctx, msg, "plugin", plugin, "error", err)
		return
	}
	p.logger.WarnContext(ctx, msg, "error", err)
}

// doClone clones the repo's default branch, with only its latest commit, into a temp dir of its own.
func (p *repo) doClone(ctx context.Context) error {
	dir, err := os.MkdirTemp(p.r.opts.TempDir, "doup-repo-")
	if err != nil {
		return err
	}
	p.dir = dir
	p.clone, err = doupgit.Clone(ctx, doupgit.CloneOptions{
		URL: p.job.cloneURL, Destination: filepath.Join(dir, "clone"), Depth: 1, Auth: gitAuth(p.job.auth),
	})
	return err
}

// loadConfig loads the repo config from the clone, as the bot allows, & its lock file. In local mode it is already
// loaded.
func (p *repo) loadConfig(_ context.Context) error {
	if p.job.preloaded != nil {
		p.config = p.job.preloaded
		return nil
	}
	options := []doupconfig.Option{doupconfig.WithStartDir(p.clone.Path()), doupconfig.WithBotConfig(p.r.bot)}
	if p.job.envScope != "" {
		options = append(options, doupconfig.WithEnvScope(p.job.envScope))
	}
	if p.job.envAllow != nil {
		options = append(options, doupconfig.WithEnvAllow(p.job.envAllow))
	}
	config, err := loadRepoConfig(options...)
	if err != nil {
		return err
	}
	p.config = config
	return nil
}

// loadRepoConfig loads a repo config from its file, with env overrides, & the lock file beside it.
func loadRepoConfig(options ...doupconfig.Option) (*repoConfig, error) {
	loaded, err := doupconfig.Load[doupconfig.DoupRepoConfigFile](options...)
	if err != nil {
		return nil, err
	}
	if loaded.File == nil {
		return nil, ErrNoRepoConfig
	}
	lock, err := doupconfig.LoadLock(loaded.File.LockPath())
	if err != nil {
		return nil, err
	}
	return &repoConfig{merged: loaded.Merged, literal: loaded.File, lock: lock}, nil
}

// loadPlugins loads the platform & every ecosystem concurrently, & starts their containers: the platform's, & each
// ecosystem's read-only on the clone.
func (p *repo) loadPlugins(ctx context.Context) error {
	cfg := p.config.merged
	ecosystems := make([]*doupconfig.DoupRepoPlugin, len(cfg.Ecosystems), len(cfg.Ecosystems)+1)
	for i := range cfg.Ecosystems {
		ecosystems[i] = &cfg.Ecosystems[i]
	}
	implicit := implicitDoupEcosystem(p.r.opts.Version, cfg.Plugins())
	if implicit != nil {
		implicit.With = maps.Clone(cfg.With)
		ecosystems = append(ecosystems, implicit)
	}
	p.ecosystems = make([]*ecosystem, len(ecosystems))
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		platform, err := p.r.loader.LoadPlatform(gctx, &cfg.Platform, p.config.lock)
		if err != nil {
			return &RepoError{Stage: StagePlugins, Plugin: cfg.Platform.Name(), Err: p.r.safe.pullError(err)}
		}
		p.platform = platform
		if p.pc, err = platform.Start(gctx); err != nil {
			return &RepoError{Stage: StagePlugins, Plugin: cfg.Platform.Name(), Err: p.r.safe.pullError(err)}
		}
		return nil
	})
	for i, plugin := range ecosystems {
		isImplicit := plugin == implicit
		g.Go(func() error {
			// Only the implicit ecosystem may fail to load softly: doup added it, so a repo can't have meant to fix it.
			fail := func(err error) error {
				err = &RepoError{Stage: StagePlugins, Plugin: plugin.Name(), Err: p.r.safe.pullError(err)}
				if isImplicit {
					p.skippedMu.Lock()
					p.skipped = append(p.skipped, plugin.Name())
					p.skippedMu.Unlock()
					p.logger.WarnContext(gctx, "couldn't load the plugin doup adds to every repo, it is skipped, "+
						"run `doup lock` if its image isn't locked", "plugin", plugin.Name(), "error", err)
					return nil
				}
				return err
			}
			loaded, err := p.r.loader.LoadEcosystem(gctx, plugin, p.config.lock)
			if err != nil {
				return fail(err)
			}
			e := &ecosystem{name: plugin.Name(), implicit: isImplicit, plugin: loaded}
			if e.container, err = loaded.Start(gctx, Workspace{Dir: p.clone.Path(), ReadOnly: true}); err != nil {
				if isImplicit {
					p.warnOn(gctx, loaded.Close(gctx), "failed to close an ecosystem plugin", e.name)
					return fail(err)
				}
				p.ecosystems[i] = e
				return fail(err)
			}
			p.ecosystems[i] = e
			return nil
		})
	}
	err := g.Wait()
	// Only the plugins that loaded are kept, so cleanup closes exactly those.
	loaded := p.ecosystems[:0]
	for _, e := range p.ecosystems {
		if e != nil {
			loaded = append(loaded, e)
		}
	}
	p.ecosystems = loaded
	if err != nil {
		return err
	}
	for _, e := range p.ecosystems {
		with := literalWith(p.config.literal, e.name)
		if e.implicit && p.config.literal != nil {
			maps.Copy(with, p.config.literal.With)
		}
		e.fingerprint = NewFingerprint(p.platform.Digest(), literalWith(p.config.literal, cfg.Platform.Name()),
			e.plugin.Digest(), with)
	}
	return nil
}

// discover discovers the dependencies of every ecosystem, concurrently, on the read-only clone.
func (p *repo) discover(ctx context.Context) error {
	found := make([][]doupplugin.Dependency, len(p.ecosystems))
	g, gctx := errgroup.WithContext(ctx)
	for i, e := range p.ecosystems {
		g.Go(func() error {
			deps, err := e.container.DiscoverDeps(gctx)
			if err != nil {
				return &RepoError{Stage: StageDiscover, Plugin: e.name, Err: err}
			}
			found[i] = deps
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}
	for i, e := range p.ecosystems {
		for _, dep := range found[i] {
			p.dependencies = append(p.dependencies, DependencyState{Plugin: e.name, Dependency: dep})
		}
	}
	return nil
}

// lookup looks up the versions of every dependency, at most `concurrency.plugin_calls` at once. A failed lookup is a
// dependency error, & protects the dependency's branches.
func (p *repo) lookup(ctx context.Context) error {
	// A rebase only looks up the dependency of its pull request's branch, both of its kinds so its pair is reconciled,
	// & every dependency of the groups involved, see onTargetBranch.
	if p.target != nil {
		onTarget := onTargetBranch(p.rules(), p.dependencies, p.target.HeadBranch)
		p.dependencies = slices.DeleteFunc(p.dependencies, func(d DependencyState) bool { return !onTarget(&d) })
	}
	errs := make([]error, len(p.dependencies))
	id, repoID := TaskID("lookup:"+strconv.Itoa(p.job.id.Index)), p.job.id
	counted := len(p.dependencies) > 0
	if counted {
		p.r.tasks.start(TaskStarted{
			ID: id, Repo: &repoID, Kind: TaskLookup, Label: "lookup", Unit: UnitCount, Total: int64(len(p.dependencies)),
		})
	}
	// done counts the lookups that returned, & is reported under the same lock so the count never goes back.
	var mu sync.Mutex
	done := 0
	var wg sync.WaitGroup
	for i := range p.dependencies {
		d := &p.dependencies[i]
		e := p.ecosystem(d.Plugin)
		wg.Go(func() {
			errs[i] = p.pluginCalls.with(ctx, func() (err error) {
				// A free slot & a cancellation can arrive together: work cancelled before it starts isn't counted.
				if err := ctx.Err(); err != nil {
					return err
				}
				d.Versions, err = e.container.LookupVersions(ctx, d.Dependency)
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					p.reportUpdate(ctx, d)
				}
				done++
				p.r.tasks.progress(TaskProgress{ID: id, Repo: &repoID, Done: int64(done), Total: int64(len(errs))})
				return err
			})
		})
	}
	wg.Wait()
	if counted {
		p.r.tasks.finish(TaskFinished{ID: id, Repo: &repoID, Err: ctx.Err()})
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	looked := p.dependencies[:0]
	for i, d := range p.dependencies {
		if errs[i] != nil {
			dependencyErr := &DependencyError{
				Plugin: d.Plugin, Dependency: d.Dependency.Name, Registry: registryOf(&d.Dependency), Err: errs[i],
			}
			p.report.DependencyErrors = append(p.report.DependencyErrors, dependencyErr)
			p.logger.ErrorContext(ctx, "failed to look up a dependency's versions", "plugin", d.Plugin,
				"dependency", d.Dependency.Name, "error", errs[i])
			p.failed = append(p.failed, d)
			continue
		}
		looked = append(looked, d)
	}
	p.dependencies = looked
	return nil
}

// reportUpdate reports d's new versions, if it has any, as soon as they are looked up, so a long lookup shows progress.
func (p *repo) reportUpdate(ctx context.Context, d *DependencyState) {
	updates := updatesOf(d)
	if len(updates) == 0 {
		return
	}
	event := UpdateAvailable{
		Repo: p.job.id, Plugin: d.Plugin, Dependency: d.Dependency.Name, Registry: registryOf(&d.Dependency),
		Current: d.Dependency.CurrentVersion,
	}
	for _, u := range updates {
		if u.Kind == Latest {
			event.Latest = u.To
		} else {
			event.Next = u.To
		}
	}
	p.logger.DebugContext(ctx, fmt.Sprintf("update available: %s %s -> %s", d.Dependency.Name,
		d.Dependency.CurrentVersion, d.Versions.Next), "plugin", d.Plugin, "dependency", d.Dependency.Name,
		"next", event.Next, "latest", event.Latest)
	p.r.events.emit(event)
}

// ecosystem is the loaded ecosystem plugin named name.
func (p *repo) ecosystem(name string) *ecosystem {
	for _, e := range p.ecosystems {
		if e.name == name {
			return e
		}
	}
	return nil
}

// reconcile decides the repo's actions, & reports each as planned.
func (p *repo) reconcile(ctx context.Context) error {
	// A rebase reconciles its pull request's whole dependency, so its pair links as an update's would, as the only open
	// pull request on its branch, but only acts on it: the narrowed state makes every other pull request & branch look
	// unwanted.
	state := p.state
	if p.target != nil {
		state = targetState(p.state, p.target)
	}
	p.actions = reconcile(state)
	if p.target != nil {
		actions, err := narrowToTarget(p.state, p.actions, p.target, p.job.target.display,
			len(p.report.DependencyErrors) > 0)
		if err != nil {
			return err
		}
		p.actions = actions
	}
	for i, action := range p.actions {
		p.logger.DebugContext(ctx, "planned "+action.Describe(), "action", action.Describe(),
			"reason", action.Reason.String())
		p.r.events.emit(ActionPlanned{Repo: p.job.id, ID: ActionID(i), Action: action})
	}
	return nil
}
