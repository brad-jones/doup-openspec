package tests

import (
	"context"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	platformDigest  = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	ecosystemDigest = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	// dev is who the tests commit as, someone other than doup.
	dev = "dev@acme.test"
)

// TestMain isolates every git, doup's included, from the developer's & the system's git config.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "doup-core-tests-")
	if err != nil {
		panic(err)
	}
	global := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(global, nil, 0o600); err != nil {
		panic(err)
	}
	_ = os.Setenv("GIT_CONFIG_GLOBAL", global)
	_ = os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// git runs git in dir as dev & returns its trimmed output, failing the test if git fails.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=dev", "GIT_AUTHOR_EMAIL="+dev, "GIT_COMMITTER_NAME=dev",
		"GIT_COMMITTER_EMAIL="+dev)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

// remote is a bare repo on disk, cloned from over `file://`, & a working copy of it the test commits through.
type remote struct {
	t    *testing.T
	bare string
	src  string
	url  string
}

// repoOptions shape a remote's doup config.
type repoOptions struct {
	// ecosystems are the ecosystem plugins, by id, `cargo` when empty.
	ecosystems []string
	// platformWith is added to the platform's `with`.
	platformWith string
	// unlocked makes the first ecosystem an unlocked tag, rather than pinned to a digest.
	unlocked bool
	// noConfig leaves the doup config out.
	noConfig bool
	// pullRequests is the doup config's `pull_requests`, as YAML, left out when empty.
	pullRequests string
	// rules is the doup config's `dependency_rules`, as YAML, left out when empty.
	rules string
}

// newRemote is a remote whose `main` holds a doup config & a `deps/<plugin>.txt` per ecosystem, from deps (a
// `name version` per line, the same for every ecosystem).
func newRemote(t *testing.T, opts repoOptions, deps ...string) *remote {
	t.Helper()
	dir := t.TempDir()
	r := &remote{t: t, bare: filepath.Join(dir, "origin.git"), src: filepath.Join(dir, "src")}
	r.url = "file://" + r.bare
	require.NoError(t, os.Mkdir(r.src, 0o755))
	git(t, r.src, "init", "-q", "-b", "main")
	if len(opts.ecosystems) == 0 {
		opts.ecosystems = []string{"cargo"}
	}
	if !opts.noConfig {
		r.write("doup.yaml", doupYAML(r.bare, opts))
	}
	for _, e := range opts.ecosystems {
		r.write(filepath.Join("deps", e+".txt"), strings.Join(deps, "\n")+"\n")
	}
	git(t, r.src, "add", "-A")
	git(t, r.src, "commit", "-q", "-m", "init")
	git(t, dir, "clone", "-q", "--bare", "src", "origin.git")
	git(t, dir, "--git-dir="+r.bare, "config", "uploadpack.allowFilter", "true")
	git(t, r.src, "remote", "add", "origin", r.bare)
	return r
}

// serveHTTP serves the remote over smart HTTP on loopback with `git http-backend`, only to requests with basic auth
// user:pass, & returns its URL, eg: `http://127.0.0.1:<port>/origin.git`.
func (r *remote) serveHTTP(user, pass string) string {
	r.t.Helper()
	execPath := git(r.t, r.src, "--exec-path")
	git(r.t, r.src, "--git-dir="+r.bare, "config", "http.receivepack", "true")
	backend := &cgi.Handler{
		Path:       filepath.Join(execPath, "git-http-backend"),
		Env:        []string{"GIT_PROJECT_ROOT=" + filepath.Dir(r.bare), "GIT_HTTP_EXPORT_ALL=1"},
		InheritEnv: []string{"PATH", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "SYSTEMROOT"},
		Stderr:     io.Discard,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if u, p, ok := req.BasicAuth(); !ok || u != user || p != pass {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, req)
	}))
	r.t.Cleanup(server.Close)
	return server.URL + "/" + filepath.Base(r.bare)
}

func doupYAML(bare string, opts repoOptions) string {
	var b strings.Builder
	b.WriteString("platform:\n  id: github\n  use: ghcr.io/acme/platform@" + platformDigest + "\n")
	// Single quoted, as a double quoted YAML scalar would read a Windows path's backslashes as escapes.
	b.WriteString("  with: { remote: '" + bare + "'" + opts.platformWith + " }\n")
	b.WriteString("ecosystems:\n")
	for i, e := range opts.ecosystems {
		use := "ghcr.io/acme/ecosystem@" + ecosystemDigest
		if i == 0 && opts.unlocked {
			use = "ghcr.io/acme/ecosystem:dev"
		}
		b.WriteString("  - id: " + e + "\n    use: " + use + "\n")
	}
	if opts.pullRequests != "" {
		b.WriteString("pull_requests: " + opts.pullRequests + "\n")
	}
	if opts.rules != "" {
		b.WriteString("dependency_rules: " + opts.rules + "\n")
	}
	return b.String()
}

func (r *remote) write(path, content string) {
	r.t.Helper()
	full := filepath.Join(r.src, path)
	require.NoError(r.t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(r.t, os.WriteFile(full, []byte(content), 0o644))
}

// commitOn commits a file on branch as dev & pushes it to the remote.
func (r *remote) commitOn(branch, file string) {
	r.t.Helper()
	git(r.t, r.src, "fetch", "-q", "origin", "+refs/heads/*:refs/remotes/origin/*")
	git(r.t, r.src, "checkout", "-q", "-B", branch, "origin/"+branch)
	r.write(file, branch+"\n")
	git(r.t, r.src, "add", "-A")
	git(r.t, r.src, "commit", "-q", "-m", "on "+branch)
	git(r.t, r.src, "push", "-q", "origin", "HEAD:refs/heads/"+branch)
	git(r.t, r.src, "checkout", "-q", "main")
}

// tip is the commit branch points at on the remote, empty when it doesn't exist.
func (r *remote) tip(branch string) string {
	r.t.Helper()
	out, err := exec.Command("git", "--git-dir="+r.bare, "rev-parse", "--verify", "-q",
		"refs/heads/"+branch).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// file is a file's content on a branch of the remote.
func (r *remote) file(branch, path string) string {
	r.t.Helper()
	return git(r.t, r.src, "--git-dir="+r.bare, "show", branch+":"+path)
}

// branches are the remote's doup branches.
func (r *remote) branches() []string {
	r.t.Helper()
	out := git(r.t, r.src, "--git-dir="+r.bare, "for-each-ref", "--format=%(refname:short)", "refs/heads/doup/")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// author is the author email of a branch's tip on the remote.
func (r *remote) author(branch string) string {
	r.t.Helper()
	return git(r.t, r.src, "--git-dir="+r.bare, "log", "-1", "--format=%ae", branch)
}

// bot is a bot config of remotes.
func bot(remotes ...*remote) *doupconfig.DoupBotConfigFile {
	b := &doupconfig.DoupBotConfigFile{}
	for _, r := range remotes {
		b.Repos = append(b.Repos, doupconfig.DoupBotRepo{Origin: r.url})
	}
	return b
}

// recorder records every event a run reports.
type recorder struct {
	mu     sync.Mutex
	events []doupcore.Event
}

func (r *recorder) observe(e doupcore.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}

func (r *recorder) all() []doupcore.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]doupcore.Event(nil), r.events...)
}

// scratch points TMPDIR at a dir of the test's, where the run makes its clones, worktrees & throwaway repos, &
// returns it, so the test can check nothing is left behind.
func scratch(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "scratch")
	require.NoError(t, os.Mkdir(dir, 0o755))
	t.Setenv("TMPDIR", dir)
	return dir
}

// assertEmpty checks the run left nothing in dir.
func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries, "left behind in %s", dir)
}

// options are the Options of a run of w's fake plugins, cloning into tmp, with events recorded.
func options(w *world, b *doupconfig.DoupBotConfigFile, tmp string, events *recorder) doupcore.Options {
	opts := doupcore.Options{Bot: b, Plugins: w.loader(), TempDir: tmp}
	if events != nil {
		opts.Observer = events.observe
	}
	return opts
}

// update runs an update of w's fake plugins with a time limit.
func update(t *testing.T, opts doupcore.Options) *doupcore.UpdateReport {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	return doupcore.Update(ctx, opts)
}

// requireSuccess fails the test unless every repo of report succeeded, showing why.
func requireSuccess(t *testing.T, report *doupcore.UpdateReport) {
	t.Helper()
	for _, repo := range report.Repos {
		if repo.Err != nil {
			t.Fatalf("repo %s failed: %v", repo.Repo.Origin, repo.Err)
		}
		for _, d := range repo.DependencyErrors {
			t.Fatalf("repo %s: %v", repo.Repo.Origin, d)
		}
		for _, a := range repo.Actions {
			if a.Outcome.Kind == doupcore.OutcomeFailed {
				t.Fatalf("repo %s: %v", repo.Repo.Origin, a.Outcome.Err)
			}
		}
	}
	require.True(t, report.Success())
}

// kinds are the kinds of a repo's actions.
func kinds(repo *doupcore.RepoReport) []doupcore.ActionKind {
	out := make([]doupcore.ActionKind, len(repo.Actions))
	for i, a := range repo.Actions {
		out[i] = a.Action.Kind
	}
	return out
}

// outcomes are the outcome kinds of a repo's actions.
func outcomes(repo *doupcore.RepoReport) []doupcore.OutcomeKind {
	out := make([]doupcore.OutcomeKind, len(repo.Actions))
	for i, a := range repo.Actions {
		out[i] = a.Outcome.Kind
	}
	return out
}

// branchOf is the update branch doup pushes a dependency's update of plugin to.
func branchOf(t *testing.T, report *doupcore.RepoReport, dep string, kind doupcore.UpdateKind) string {
	t.Helper()
	for _, a := range report.Actions {
		if a.Action.Update != nil && a.Action.Update.Dependency.Name == dep && a.Action.Update.Kind == kind {
			return a.Action.Branch
		}
	}
	t.Fatalf("no update of %s (%s)", dep, kind)
	return ""
}

// setDeps replaces every ecosystem's dependencies on the remote's main, as dev.
func (r *remote) setDeps(plugin string, deps ...string) {
	r.t.Helper()
	r.write(filepath.Join("deps", plugin+".txt"), strings.Join(deps, "\n")+"\n")
	git(r.t, r.src, "add", "-A")
	git(r.t, r.src, "commit", "-q", "-m", "deps")
	git(r.t, r.src, "push", "-q", "origin", "main")
}

// inspectFrom is a platform's branch inspection of the remote's doup branches, as by doup & not behind.
func inspectFrom(r *remote) func() (doupplugin.RemoteBranches, error) {
	return func() (doupplugin.RemoteBranches, error) {
		out := doupplugin.RemoteBranches{
			DefaultBranch: "main", DefaultTip: r.tip("main"),
			Branches: []doupplugin.RemoteBranch{},
		}
		for _, name := range r.branches() {
			out.Branches = append(out.Branches, doupplugin.RemoteBranch{
				Name: name, Tip: r.tip(name), Comparison: &doupplugin.BranchComparison{
					Authors: []string{"doup[bot]@users.noreply.github.com"},
				},
			})
		}
		return out, nil
	}
}

// repoErr is a repo's error, failing the test when it has none.
func repoErr(t *testing.T, repo *doupcore.RepoReport) *doupcore.RepoError {
	t.Helper()
	require.NotNil(t, repo.Err, "the repo should have failed")
	return repo.Err
}
