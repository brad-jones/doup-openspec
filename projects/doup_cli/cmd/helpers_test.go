package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupselfupdate "github.com/brad-jones/doup-openspec/projects/doup_selfupdate"
)

// run is how one execution of doup turned out.
type run struct {
	code           int
	stdout, stderr string
	// update & local are the options & dir the fake pipeline was called with, nil when it wasn't.
	update *doupcore.Options
	local  *localCall
	// lock is the options fake locking was called with, nil when it wasn't.
	lock *doupcore.LockOptions
	// add is the options fake adding was called with, nil when it wasn't.
	add *doupcore.AddOptions
	// remove is the options fake removing was called with, nil when it wasn't.
	remove *doupcore.RemoveOptions
	// cacheRead & cacheClear are the options fake reading & clearing the caches were called with, nil when they
	// weren't.
	cacheRead, cacheClear *doupcore.CacheOptions
	app                   *app
}

type localCall struct {
	dir  string
	opts doupcore.Options
}

// fakes replace the pipeline in a test run. Unset ones return an empty, successful report.
type fakes struct {
	update func(context.Context, doupcore.Options) *doupcore.UpdateReport
	local  func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error)
	lock   func(context.Context, doupcore.LockOptions) (*doupcore.LockReport, error)
	add    func(context.Context, doupcore.AddOptions) (*doupcore.AddReport, error)
	remove func(context.Context, doupcore.RemoveOptions) (*doupcore.RemoveReport, error)
	// cacheRead & cacheClear, when unset, report every cache empty & cleared.
	cacheRead  func(context.Context, doupcore.CacheOptions) ([]doupcore.CacheStatus, error)
	cacheClear func(context.Context, doupcore.CacheOptions) ([]string, error)
	// configure changes the app before it runs, eg: its flush timeout.
	configure func(*app)
	// ctx is the context doup runs with, a background one when nil.
	ctx context.Context
}

// runDoup runs doup with args & env (in place of the process env), with the pipeline faked. It runs in a fresh temp
// dir, so no doupbot.* file is found.
func runDoup(t *testing.T, env map[string]string, f fakes, args ...string) run {
	t.Helper()
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	environ := make([]string, 0, len(env))
	for key, value := range env {
		environ = append(environ, key+"="+value)
	}
	a := newApp(&stdout, &stderr, environ)
	var r run
	a.runUpdate = func(ctx context.Context, opts doupcore.Options) *doupcore.UpdateReport {
		r.update = &opts
		if f.update != nil {
			return f.update(ctx, opts)
		}
		return &doupcore.UpdateReport{}
	}
	a.runLocal = func(ctx context.Context, dir string, opts doupcore.Options) (*doupcore.UpdateReport, error) {
		r.local = &localCall{dir: dir, opts: opts}
		if f.local != nil {
			return f.local(ctx, dir, opts)
		}
		return &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{Repo: testRepo}}}, nil
	}
	a.runLock = func(ctx context.Context, opts doupcore.LockOptions) (*doupcore.LockReport, error) {
		r.lock = &opts
		if f.lock != nil {
			return f.lock(ctx, opts)
		}
		return &doupcore.LockReport{Path: "/repo/doup.lock"}, nil
	}
	a.runAdd = func(ctx context.Context, opts doupcore.AddOptions) (*doupcore.AddReport, error) {
		r.add = &opts
		if f.add != nil {
			return f.add(ctx, opts)
		}
		return &doupcore.AddReport{ConfigPath: "/repo/doup.yaml"}, nil
	}
	a.runRemove = func(ctx context.Context, opts doupcore.RemoveOptions) (*doupcore.RemoveReport, error) {
		r.remove = &opts
		if f.remove != nil {
			return f.remove(ctx, opts)
		}
		return &doupcore.RemoveReport{ConfigPath: "/repo/doup.yaml"}, nil
	}
	a.runCacheRead = func(ctx context.Context, opts doupcore.CacheOptions) ([]doupcore.CacheStatus, error) {
		r.cacheRead = &opts
		if f.cacheRead != nil {
			return f.cacheRead(ctx, opts)
		}
		return []doupcore.CacheStatus{{Name: "proxy", Dir: opts.Dir + "/proxy"}}, nil
	}
	a.runCacheClear = func(ctx context.Context, opts doupcore.CacheOptions) ([]string, error) {
		r.cacheClear = &opts
		if f.cacheClear != nil {
			return f.cacheClear(ctx, opts)
		}
		return []string{"proxy"}, nil
	}
	// Nothing is read from the real stdin, & self-update reaches nothing real, unless a test fakes it.
	a.stdin = strings.NewReader("")
	a.terminal = func() bool { return false }
	a.newSelfUpdater = func(doupselfupdate.Options) selfUpdater {
		t.Error("self-update looked for a release")
		return nil
	}
	a.executable = func() (string, error) {
		t.Error("self-update looked for the running executable")
		return "", context.Canceled
	}
	a.probe = func(context.Context, string, []string) error {
		t.Error("self-update probed the new doup")
		return context.Canceled
	}
	a.handOver = func(string, []string) error {
		t.Error("self-update handed over")
		return context.Canceled
	}
	a.planUpgrade = func(context.Context, doupcore.UpgradeOptions) (upgradePlan, error) {
		t.Error("self-update planned upgrading the plugins")
		return nil, context.Canceled
	}
	if f.configure != nil {
		f.configure(a)
	}
	r.app = a
	ctx := f.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	r.code = a.execute(ctx, args)
	r.stdout, r.stderr = stdout.String(), stderr.String()
	return r
}

var testRepo = doupcore.RepoID{Index: -1, Origin: "https://github.com/acme/app.git"}
