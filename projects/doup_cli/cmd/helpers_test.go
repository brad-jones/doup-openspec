package main

import (
	"bytes"
	"context"
	"fmt"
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
	// rebase is the URL & options the fake rebase was called with, nil when it wasn't.
	rebase *rebaseCall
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

type rebaseCall struct {
	url  string
	opts doupcore.Options
}

// fakes replace the pipeline in a test run. Unset ones return an empty, successful report.
type fakes struct {
	update func(context.Context, doupcore.Options) *doupcore.UpdateReport
	local  func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error)
	rebase func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error)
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
	a.runRebase = func(ctx context.Context, url string, opts doupcore.Options) (*doupcore.UpdateReport, error) {
		r.rebase = &rebaseCall{url: url, opts: opts}
		if f.rebase != nil {
			return f.rebase(ctx, url, opts)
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
	// init asks nothing & reaches nothing real unless a test fakes it.
	a.newPrompter = func() prompter {
		t.Error("init made a prompter")
		return &fakePrompter{t: t}
	}
	a.runDiscoverInit = func(context.Context, string) (*doupcore.InitDiscovery, error) {
		t.Error("init discovered the repo")
		return nil, context.Canceled
	}
	a.runInit = func(context.Context, doupcore.InitOptions) (*doupcore.InitReport, error) {
		t.Error("init set up the repo")
		return nil, context.Canceled
	}
	a.latestRelease = func(context.Context) (string, error) {
		t.Error("init looked for the latest release")
		return "", context.Canceled
	}
	a.machineTimeZone = func() string { return "UTC" }
	a.ghAuthToken = func(context.Context, string) string { return "" }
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

// answer is the scripted answer to one question of a fakePrompter.
type answer struct {
	// kind is the kind of question expected: confirm, select, multiselect, input or password.
	kind string
	// title is expected in the question's title.
	title string
	// value is the answer: a bool, a string or a []string, as the kind of question takes.
	value any
	// err is returned instead of value, eg: errCancelled.
	err error
}

// question is a question a fakePrompter was asked.
type question struct {
	kind, title string
	// def is the default of a confirm (a bool), select or input (a string) or multiselect (a []string).
	def         any
	options     []choice
	placeholder string
}

// fakePrompter answers questions from a script, in order, recording every question & message. A question the script
// doesn't expect fails the test & is cancelled.
type fakePrompter struct {
	t         testing.TB
	script    []answer
	questions []question
	// messages are every message shown, as `<kind>: <text>`, eg: `warn: ...`. A note is `note: <title>\n<body>`.
	messages []string
	// interrupted is what spin reports, as if ctx was done by the time its function returned.
	interrupted bool
	// spun are the titles of every spin.
	spun []string
}

func (f *fakePrompter) next(q question) (any, error) {
	f.t.Helper()
	f.questions = append(f.questions, q)
	if len(f.script) == 0 {
		f.t.Errorf("unexpected %s question %q", q.kind, q.title)
		return nil, errCancelled
	}
	a := f.script[0]
	f.script = f.script[1:]
	if a.kind != q.kind || !strings.Contains(q.title, a.title) {
		f.t.Errorf("expected a %s question about %q, was asked the %s question %q", a.kind, a.title, q.kind, q.title)
		return nil, errCancelled
	}
	return a.value, a.err
}

func (f *fakePrompter) confirm(_ context.Context, title string, def bool) (bool, error) {
	value, err := f.next(question{kind: "confirm", title: title, def: def})
	if err != nil {
		return false, err
	}
	return value.(bool), nil
}

func (f *fakePrompter) selectOne(_ context.Context, title string, options []choice, def string) (string, error) {
	value, err := f.next(question{kind: "select", title: title, def: def, options: options})
	if err != nil {
		return "", err
	}
	return value.(string), nil
}

// selectMany asks again, as huh does, while the answer isn't valid, recording validate's error as an `invalid:`
// message.
func (f *fakePrompter) selectMany(_ context.Context, title string, options []choice, defs []string,
	validate func([]string) error,
) ([]string, error) {
	for {
		value, err := f.next(question{kind: "multiselect", title: title, def: defs, options: options})
		if err != nil {
			return nil, err
		}
		if validate != nil {
			if err := validate(value.([]string)); err != nil {
				f.messages = append(f.messages, "invalid: "+err.Error())
				continue
			}
		}
		return value.([]string), nil
	}
}

// input asks again, as huh does, while the answer isn't valid, recording validate's error as an `invalid:` message.
func (f *fakePrompter) input(_ context.Context, q inputQuestion) (string, error) {
	for {
		value, err := f.next(question{kind: "input", title: q.title, def: q.def, placeholder: q.placeholder})
		if err != nil {
			return "", err
		}
		if q.validate != nil {
			if err := q.validate(value.(string)); err != nil {
				f.messages = append(f.messages, "invalid: "+err.Error())
				continue
			}
		}
		return value.(string), nil
	}
}

func (f *fakePrompter) password(_ context.Context, title string) (string, error) {
	value, err := f.next(question{kind: "password", title: title})
	if err != nil {
		return "", err
	}
	return value.(string), nil
}

func (f *fakePrompter) note(title, body string) {
	f.messages = append(f.messages, "note: "+title+"\n"+body)
}

func (f *fakePrompter) info(message string) { f.messages = append(f.messages, "info: "+message) }

func (f *fakePrompter) warn(message string) { f.messages = append(f.messages, "warn: "+message) }

func (f *fakePrompter) success(message string) { f.messages = append(f.messages, "success: "+message) }

func (f *fakePrompter) errorf(format string, args ...any) {
	f.messages = append(f.messages, "error: "+fmt.Sprintf(format, args...))
}

func (f *fakePrompter) spin(ctx context.Context, title string, fn func(context.Context) error) (bool, error) {
	f.spun = append(f.spun, title)
	err := fn(ctx)
	return f.interrupted, err
}

// done fails the test when the script has answers left.
func (f *fakePrompter) done() {
	f.t.Helper()
	for _, a := range f.script {
		f.t.Errorf("the %s question about %q was never asked", a.kind, a.title)
	}
}

// shown is every message, one per line.
func (f *fakePrompter) shown() string { return strings.Join(f.messages, "\n") }
