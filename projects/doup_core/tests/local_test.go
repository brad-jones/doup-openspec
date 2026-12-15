package tests

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// local runs local mode from dir with w's fake plugins & a time limit.
func local(t *testing.T, dir string, opts doupcore.Options) (*doupcore.UpdateReport, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	return doupcore.UpdateLocal(ctx, dir, opts)
}

// Scenarios: "From a subdirectory" & "No bot config".
func TestLocalFromASubdirectory(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	sub := filepath.Join(r.src, "deps")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}

	report, err := local(t, sub, options(w, nil, tmp, nil))
	require.NoError(t, err)
	requireSuccess(t, report)
	require.Len(t, report.Repos, 1)
	assert.Equal(t, doupcore.RepoID{Index: -1, Origin: r.bare}, report.Repos[0].Repo)
	assert.Len(t, w.openPRs(r.bare), 1)
	assertEmpty(t, tmp)
}

// Scenario: "Not a repo".
func TestLocalNotARepo(t *testing.T) {
	tmp := scratch(t)
	w := newWorld()
	_, err := local(t, t.TempDir(), options(w, nil, tmp, nil))
	var notARepo *doupgit.NotARepoError
	require.ErrorAs(t, err, &notARepo)
	assert.Empty(t, w.platformLoads)
	assertEmpty(t, tmp)
}

// Scenario: "No origin".
func TestLocalNoOrigin(t *testing.T) {
	tmp := scratch(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	w := newWorld()
	_, err := local(t, dir, options(w, nil, tmp, nil))
	var noOrigin *doupgit.NoOriginError
	require.ErrorAs(t, err, &noOrigin)
	assert.Empty(t, w.platformLoads)
	assertEmpty(t, tmp)
}

// Scenario: "Uncommitted change".
func TestLocalUncommittedChange(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	r.setDeps("npm", "left-pad 1.0.0")
	npm := &doupconfig.DoupRepoPlugin{Use: "ghcr.io/acme/ecosystem:npm"}
	r.write("doup.yaml", doupYAML(r.bare, repoOptions{})+"  - id: npm\n    use: "+npm.Use+"\n")
	var lock doupconfig.DoupLockFile
	require.NoError(t, lock.Insert(npm.Reference(), doupconfig.LockedVersion{Tag: "npm", Digest: ecosystemDigest}))
	require.NoError(t, lock.Write(filepath.Join(r.src, "doup.lock")))
	w := newWorld()
	w.versions["left-pad"] = &doupplugin.Versions{Next: "1.1.0"}

	report, err := local(t, r.src, options(w, nil, tmp, nil))
	require.NoError(t, err)
	requireSuccess(t, report)
	require.Len(t, report.Repos[0].Actions, 1)
	update := report.Repos[0].Actions[0].Action.Update
	assert.Equal(t, "npm", update.Plugin)
	assert.Equal(t, "left-pad", update.Dependency.Name)
	assert.Len(t, w.openPRs(r.bare), 1)
}

// Scenario: "Broken config fails fast".
func TestLocalBrokenConfigFailsFast(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	r.write("doup.yaml", "platform: 3\n")
	w := newWorld()

	_, err := local(t, r.src, options(w, nil, tmp, nil))
	require.Error(t, err)
	assert.Empty(t, w.platformLoads)
	assertEmpty(t, tmp)
}

// Scenario: "Stray file".
func TestLocalWorksOnAFreshClone(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	r.write("unpushed.txt", "unpushed\n")
	git(t, r.src, "add", "unpushed.txt")
	git(t, r.src, "commit", "-q", "-m", "unpushed")
	r.write("stray.txt", "stray\n")
	head := git(t, r.src, "rev-parse", "HEAD")
	status := git(t, r.src, "status", "--porcelain")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}

	report, err := local(t, r.src, options(w, nil, tmp, nil))
	require.NoError(t, err)
	requireSuccess(t, report)
	branch := branchOf(t, report.Repos[0], "serde", doupcore.Next)
	files := git(t, r.src, "--git-dir="+r.bare, "ls-tree", "-r", "--name-only", branch)
	assert.NotContains(t, files, "unpushed.txt")
	assert.NotContains(t, files, "stray.txt")
	assert.Equal(t, head, git(t, r.src, "rev-parse", "HEAD"), "the checkout is unchanged")
	assert.Equal(t, status, git(t, r.src, "status", "--porcelain"))
	assert.Equal(t, "serde 1.2.3\n", readFile(t, filepath.Join(r.src, "deps", "cargo.txt")))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

// Scenario: "SSH checkout, HTTPS bot repo".
func TestLocalReusesTheMatchingBotRepo(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	// The bot repo is served over HTTP on loopback, only to its token, so the clone & pushes prove it was used. The
	// checkout's SSH origin is the same host & path, which is never reached.
	botOrigin := r.serveHTTP("x-access-token", "hunter2")
	git(t, r.src, "remote", "set-url", "origin", "git@127.0.0.1:"+filepath.Base(r.bare))
	t.Setenv("DOUP_REPO_2_PLATFORM__WITH__DRAFT", "true")
	other := newRemote(t, repoOptions{}, "serde 1.2.3")
	token := &doupconfig.DoupBotRepoAuth{HTTPS: &doupconfig.HTTPSAuth{User: "x-access-token", Pass: "hunter2"}}
	config := &doupconfig.DoupBotConfigFile{Repos: []doupconfig.DoupBotRepo{
		{Origin: other.url}, {Origin: other.url + "-too"}, {Origin: botOrigin, Auth: token},
	}}
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}

	report, err := local(t, r.src, options(w, config, tmp, nil))
	require.NoError(t, err)
	requireSuccess(t, report)
	assert.Equal(t, doupcore.RepoID{Index: 2, Origin: botOrigin}, report.Repos[0].Repo)
	require.Len(t, w.platformLoads, 1)
	assert.Equal(t, "true", w.platformLoads[0].With["draft"], "its DOUP_REPO_2_* overrides apply")
	assert.Len(t, w.openPRs(r.bare), 1)
	assert.Len(t, r.branches(), 1, "pushed through the bot repo's origin")
}

// Scenario: "No matching bot repo".
func TestLocalWithoutAMatchingBotRepo(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	other := newRemote(t, repoOptions{}, "serde 1.2.3")
	t.Setenv("DOUP_REPO_0_PLATFORM__WITH__DRAFT", "true")
	t.Setenv("DOUP_REPO_PLATFORM__WITH__LABEL", "deps")
	w := newWorld()

	report, err := local(t, r.src, options(w, bot(other), tmp, nil))
	require.NoError(t, err)
	requireSuccess(t, report)
	assert.Equal(t, doupcore.RepoID{Index: -1, Origin: r.bare}, report.Repos[0].Repo)
	require.Len(t, w.platformLoads, 1)
	assert.NotContains(t, w.platformLoads[0].With, "draft")
	assert.Equal(t, "deps", w.platformLoads[0].With["label"])
}

// Scenario: "Local dry run".
func TestLocalDryRun(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	opts := options(w, nil, tmp, nil)
	opts.DryRun = true

	report, err := local(t, r.src, opts)
	require.NoError(t, err)
	requireSuccess(t, report)
	assert.Equal(t, []doupcore.OutcomeKind{doupcore.OutcomePlanned}, outcomes(report.Repos[0]))
	assert.Empty(t, r.branches())
	assert.Empty(t, w.openPRs(r.bare))
	assertEmpty(t, tmp)
}
