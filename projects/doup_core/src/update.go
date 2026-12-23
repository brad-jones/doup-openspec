package src

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// Options configure an update run. A zero value of every field is a sensible default.
type Options struct {
	// Bot is the merged bot config: its repos, concurrency, repo env, secrets, network & proxy. An empty config when
	// nil. Load it with doup_config's Load, or LoadBotOrDefault for local mode.
	Bot *doupconfig.DoupBotConfigFile
	// Runtime runs every container. When nil, the Docker daemon is opened, & closed after the run.
	Runtime *doupsandbox.Runtime
	// Version is doup's version, given to the plugin host (`host.version` & the default proxy image's tag).
	Version string
	// DryRun works out every action without carrying any out: nothing is pushed & no pull request is touched.
	DryRun bool
	// AllowUnlocked runs a plugin with an exact tag missing from doup.lock as the image the runtime already has under
	// that tag, pinned to its local image ID, eg: a plugin built locally to try it out. It is never pulled.
	AllowUnlocked bool
	// Observer is told of the run's progress, never concurrently, see Event.
	Observer func(Event)
	// Logger gets the logs of the run, the plugin host, its plugins & the proxy. Discarded when nil.
	Logger *slog.Logger
	// CacheDir is doup's cache dir, see CacheDir; CacheDir(os.Getenv) when empty. The plugin host gets its `proxy`
	// subdir.
	CacheDir string
	// TempDir & IDToken are handed to the plugin host, see douphost.Options. TempDir is also where repos are cloned,
	// os.TempDir() when empty.
	TempDir string
	IDToken func(ctx context.Context, audience string) (string, error)
	// Plugins loads every repo's plugins instead of the plugin host, eg: fakes in tests. Runtime, Version, CacheDir,
	// IDToken & AllowUnlocked are then unused, & nothing is opened or closed for it.
	Plugins PluginLoader
}

// run is one update run, over one or more repos.
type run struct {
	opts   Options
	bot    *doupconfig.DoupBotConfigFile
	limits doupconfig.Concurrency
	logger *slog.Logger
	events *observer
	// tasks reports slow work through events, & safe holds what keeps it free of secrets.
	tasks *tasks
	safe  *safeText
	// openRuntime opens the container runtime when Options.Runtime isn't given.
	openRuntime runtimeOpener
	loader      PluginLoader
	// apply bounds how many updates are applied at once across every repo.
	apply semaphore
	// now is the time, time.Now except in tests.
	now func() time.Time
}

func newRun(opts Options) *run {
	bot := opts.Bot
	if bot == nil {
		bot = &doupconfig.DoupBotConfigFile{}
	}
	if opts.TempDir == "" {
		opts.TempDir = os.TempDir()
	}
	limits, defaults := bot.Concurrency, doupconfig.DefaultConcurrency()
	limits.Repos = cmpOr(limits.Repos, defaults.Repos)
	limits.PluginCalls = cmpOr(limits.PluginCalls, defaults.PluginCalls)
	limits.ApplyUpdates = cmpOr(limits.ApplyUpdates, defaults.ApplyUpdates)
	limits.GitOperations = cmpOr(limits.GitOperations, defaults.GitOperations)
	events, safe := newObserver(opts.Observer), newSafeText(bot)
	return &run{
		opts: opts, bot: bot, limits: limits, logger: discardLogger(opts.Logger), events: events,
		tasks: newTasks(events, safe), safe: safe, openRuntime: doupsandbox.OpenDocker,
		apply: newSemaphore(limits.ApplyUpdates), now: time.Now,
	}
}

// runtimeOpener opens a container runtime, doupsandbox.OpenDocker in a run.
type runtimeOpener func(ctx context.Context, options doupsandbox.DockerOptions) (*doupsandbox.Runtime, error)

// cmpOr is v, or fallback when v isn't positive.
func cmpOr(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}

// Update updates every repo of the bot config, up to `concurrency.repos` at once. It never fails as a whole: every
// error is confined to the repo, dependency or action it hit, & recorded in the report.
func Update(ctx context.Context, opts Options) *UpdateReport {
	r := newRun(opts)
	jobs := make([]repoJob, len(r.bot.Repos))
	for i := range r.bot.Repos {
		jobs[i] = botJob(r.bot, i)
	}
	return r.update(ctx, jobs)
}

// botJob is the job of the bot config's repo at index i: its origin, auth & env scope.
func botJob(bot *doupconfig.DoupBotConfigFile, i int) repoJob {
	repo := &bot.Repos[i]
	return repoJob{
		id:       RepoID{Index: i, Origin: doupgit.RedactURL(repo.Origin)},
		cloneURL: repo.Origin,
		auth:     repoAuth(bot, repo),
		envScope: doupconfig.RepoEnvPrefix(i),
		envAllow: bot.RepoEnv.Allows,
	}
}

// update runs jobs & reports on them.
func (r *run) update(ctx context.Context, jobs []repoJob) *UpdateReport {
	ctx, end := startSpan(ctx, "update", attrRepos.Int(len(jobs)), attrDryRun.Bool(r.opts.DryRun))
	defer end(nil)
	report := &UpdateReport{DryRun: r.opts.DryRun, Repos: make([]*RepoReport, len(jobs))}
	r.events.emit(RunStarted{Repos: len(jobs), DryRun: r.opts.DryRun})

	loader, closeLoader, err := r.openLoader(ctx)
	if err != nil {
		r.logger.ErrorContext(ctx, "failed to start the plugin host", "error", err)
		for i, job := range jobs {
			report.Repos[i] = &RepoReport{Repo: job.id, Err: &RepoError{Stage: StagePlugins, Err: err}}
			r.events.emit(RepoStarted{Repo: job.id})
			r.events.emit(RepoFinished{Repo: job.id, Report: report.Repos[i]})
		}
	} else {
		r.loader = loader
		// Repos start in the order of `repos`, as slots free up.
		repos := newSemaphore(r.limits.Repos)
		var wg sync.WaitGroup
		for i, job := range jobs {
			if err := repos.acquire(ctx); err != nil {
				report.Repos[i] = r.notStarted(job, err)
				continue
			}
			wg.Go(func() {
				defer repos.release()
				report.Repos[i] = r.updateRepo(ctx, job)
			})
		}
		wg.Wait()
		closeLoader(context.WithoutCancel(ctx))
	}

	r.tasks.close()
	r.events.emit(RunFinished{Report: report})
	return report
}

// openLoader is Options.Plugins, or else one plugin host for the whole run, on the given runtime or the Docker
// daemon's. Only a runtime opened here reports its pulls as tasks, as the caller configures the one it gives. Call the
// returned func once every repo is done.
func (r *run) openLoader(ctx context.Context) (PluginLoader, func(context.Context), error) {
	if r.opts.Plugins != nil {
		return r.opts.Plugins, func(context.Context) {}, nil
	}
	cacheDir, err := proxyCacheDir(r.opts.CacheDir)
	if err != nil {
		return nil, nil, err
	}
	rt, owned := r.opts.Runtime, false
	if rt == nil {
		rt, err = r.openRuntime(ctx, doupsandbox.DockerOptions{Logger: r.logger, PullProgress: r.tasks.pullEvent})
		if err != nil {
			return nil, nil, err
		}
		owned = true
	}
	host, err := douphost.New(ctx, douphost.Options{
		Runtime: rt, Bot: r.bot, Version: r.opts.Version, CacheDir: cacheDir, TempDir: r.opts.TempDir,
		IDToken: r.opts.IDToken, Logger: r.logger,
	})
	if err != nil {
		if owned {
			err = errors.Join(err, rt.Close(context.WithoutCancel(ctx)))
		}
		return nil, nil, err
	}
	return newHostLoader(host, r.opts.AllowUnlocked), func(ctx context.Context) {
		if err := host.Close(ctx); err != nil {
			r.logger.WarnContext(ctx, "failed to close the plugin host", "error", err)
		}
		if owned {
			if err := rt.Close(ctx); err != nil {
				r.logger.WarnContext(ctx, "failed to close the container runtime", "error", err)
			}
		}
	}, nil
}

// gitAuth maps a bot config repo's auth onto doup_git's, nil when it has none.
func gitAuth(auth *doupconfig.DoupBotRepoAuth) doupgit.Auth {
	switch {
	case auth == nil:
		return nil
	case auth.HTTPS != nil:
		return doupgit.HTTPSAuth{User: auth.HTTPS.User, Pass: auth.HTTPS.Pass}
	case auth.SSH != nil:
		return doupgit.SSHAuth{Key: auth.SSH.Key}
	default:
		return nil
	}
}
