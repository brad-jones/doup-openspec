package tests

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSmoke(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	require.Len(t, report.Repos, 1)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionCreatePr}, kinds(report.Repos[0]))
	branch := branchOf(t, report.Repos[0], "serde", doupcore.Next)
	pr := w.pr(r.bare, branch)
	require.NotNil(t, pr)
	assert.True(t, pr.Open)
	assert.Equal(t, "chore(doup): update serde from 1.2.3 to 1.4.0", pr.Title)
	assert.Equal(t, "main", pr.BaseBranch)
	assert.Equal(t, "1.4.0", pr.Version)
	assert.Equal(t, "serde 1.4.0", r.file(branch, "deps/cargo.txt"))
	assert.Equal(t, "doup[bot]@users.noreply.github.com", r.author(branch))
	assertEmpty(t, tmp)
}

// Scenario: "Two repos".
func TestTwoRepos(t *testing.T) {
	tmp := scratch(t)
	a := newRemote(t, repoOptions{}, "serde 1.2.3")
	b := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}

	report := update(t, options(w, bot(a, b), tmp, nil))
	requireSuccess(t, report)
	require.Len(t, report.Repos, 2)
	assert.Equal(t, doupcore.RepoID{Index: 0, Origin: a.url}, report.Repos[0].Repo)
	assert.Equal(t, doupcore.RepoID{Index: 1, Origin: b.url}, report.Repos[1].Repo)
	assert.Len(t, w.openPRs(a.bare), 1)
	assert.Len(t, w.openPRs(b.bare), 1)
	assertEmpty(t, tmp)
}

// Scenario: "Shared proxy": every repo's plugins are loaded through the run's one loader (one plugin host).
func TestOneLoaderServesTheRun(t *testing.T) {
	tmp := scratch(t)
	a := newRemote(t, repoOptions{}, "serde 1.2.3")
	b := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()

	requireSuccess(t, update(t, options(w, bot(a, b), tmp, nil)))
	assert.Len(t, w.platformLoads, 2)
	assert.Len(t, w.ecosystemLoads, 2)
}

// Scenario: "Repo limit".
func TestRepoLimit(t *testing.T) {
	tmp := scratch(t)
	var remotes []*remote
	for range 5 {
		remotes = append(remotes, newRemote(t, repoOptions{}, "serde 1.2.3"))
	}
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	b := bot(remotes...)
	b.Concurrency.Repos = 2
	events := &recorder{}

	requireSuccess(t, update(t, options(w, b, tmp, events)))
	active, most := 0, 0
	for _, e := range events.all() {
		switch e.(type) {
		case doupcore.RepoStarted:
			active++
			most = max(most, active)
		case doupcore.RepoFinished:
			active--
		}
	}
	assert.Equal(t, 2, most)
	for _, r := range remotes {
		assert.Len(t, w.openPRs(r.bare), 1)
	}
}

// Scenario: "Apply limit across repos".
func TestApplyLimitAcrossRepos(t *testing.T) {
	tmp := scratch(t)
	a := newRemote(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	b := newRemote(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.versions["tokio"] = &doupplugin.Versions{Next: "1.1.0"}
	config := bot(a, b)
	config.Concurrency.ApplyUpdates = 1

	requireSuccess(t, update(t, options(w, config, tmp, nil)))
	assert.Equal(t, 1, w.maxApplying)
	assert.Len(t, w.applied, 4)
}

// Scenario: "Clone fails".
func TestCloneFails(t *testing.T) {
	tmp := scratch(t)
	good := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	config := bot(good)
	config.Repos = append([]doupconfig.DoupBotRepo{{Origin: "file://" + t.TempDir() + "/missing.git"}}, config.Repos...)

	report := update(t, options(w, config, tmp, nil))
	assert.Equal(t, doupcore.StageClone, repoErr(t, report.Repos[0]).Stage)
	assert.True(t, report.Repos[1].Success())
	assert.Len(t, w.openPRs(good.bare), 1)
	assertEmpty(t, tmp)
}

// Scenario: "Shared https auth", over plain HTTP on loopback, from a server that only accepts that auth.
func TestSharedHTTPSAuth(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	url := r.serveHTTP("x-access-token", "hunter2")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	config := &doupconfig.DoupBotConfigFile{
		Repos: []doupconfig.DoupBotRepo{{Origin: url}},
		Auth:  &doupconfig.DoupBotAuth{HTTPS: &doupconfig.HTTPSAuth{User: "x-access-token", Pass: "hunter2"}},
	}

	report := update(t, options(w, config, tmp, nil))
	requireSuccess(t, report)
	assert.Len(t, w.openPRs(r.bare), 1)
	assert.Len(t, r.branches(), 1, "pushed with the shared auth too")

	config.Auth = nil
	report = update(t, options(newWorld(), config, tmp, nil))
	err := repoErr(t, report.Repos[0])
	assert.Equal(t, doupcore.StageClone, err.Stage)
	var failed *doupgit.AuthenticationFailedError
	assert.ErrorAs(t, err, &failed, "the server refuses a clone without the auth")
	assertEmpty(t, tmp)
}

// Scenario: "Repo config missing".
func TestRepoConfigMissing(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{noConfig: true}, "serde 1.2.3")
	w := newWorld()

	report := update(t, options(w, bot(r), tmp, nil))
	assert.Equal(t, doupcore.StageConfig, repoErr(t, report.Repos[0]).Stage)
	assert.Empty(t, w.platformLoads, "no plugin is started")
	assert.Empty(t, w.ecosystemLoads)
}

// Scenario: "Per-repo override".
func TestPerRepoOverride(t *testing.T) {
	tmp := scratch(t)
	a := newRemote(t, repoOptions{}, "serde 1.2.3")
	b := newRemote(t, repoOptions{}, "serde 1.2.3")
	t.Setenv("DOUP_REPO_1_PLATFORM__WITH__DRAFT", "true")
	w := newWorld()

	requireSuccess(t, update(t, options(w, bot(a, b), tmp, nil)))
	require.Len(t, w.platformLoads, 2)
	for _, load := range w.platformLoads {
		if load.With["remote"] == b.bare {
			assert.Equal(t, "true", load.With["draft"])
		} else {
			assert.NotContains(t, load.With, "draft")
		}
	}
}

// Scenario: "Env var not allowed".
func TestEnvVarNotAllowed(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{platformWith: `, token: "${env:SOME_TOKEN}"`}, "serde 1.2.3")
	t.Setenv("SOME_TOKEN", "sekrit")
	w := newWorld()

	report := update(t, options(w, bot(r), tmp, nil))
	err := repoErr(t, report.Repos[0])
	assert.Equal(t, doupcore.StageConfig, err.Stage)
	assert.Contains(t, err.Error(), "SOME_TOKEN")
	assert.NotContains(t, err.Error(), "sekrit")

	allowed := bot(r)
	allowed.RepoEnv.Names = []string{"SOME_TOKEN"}
	requireSuccess(t, update(t, options(newWorld(), allowed, tmp, nil)))
}

// Scenario: "Unlocked plugin".
func TestUnlockedPlugin(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{unlocked: true}, "serde 1.2.3")
	w := newWorld()

	report := update(t, options(w, bot(r), tmp, nil))
	err := repoErr(t, report.Repos[0])
	assert.Equal(t, doupcore.StagePlugins, err.Stage)
	assert.Equal(t, "cargo", err.Plugin)
	var notLocked *douphost.NotLockedError
	require.ErrorAs(t, err, &notLocked)
	assert.Contains(t, err.Error(), "doup lock")
	assert.Empty(t, w.starts, "nothing is discovered")
}

// Scenario: "Two ecosystems".
func TestTwoEcosystems(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{ecosystems: []string{"cargo", "npm"}}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	var plugins []string
	for _, a := range report.Repos[0].Actions {
		plugins = append(plugins, a.Action.Update.Plugin)
	}
	assert.Equal(t, []string{"cargo", "npm"}, plugins)
	for _, s := range w.starts {
		if s.ReadOnly {
			assert.Contains(t, []string{"cargo", "npm"}, s.Plugin)
		}
	}
}

// Scenario: "Discovery fails".
func TestDiscoveryFails(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{ecosystems: []string{"cargo", "npm"}}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	requireSuccess(t, update(t, options(w, bot(r), tmp, nil)))
	before := r.branches()
	w.set(func(w *world) { w.discoverErr["npm"] = errors.New("bad manifest") })

	report := update(t, options(w, bot(r), tmp, nil))
	err := repoErr(t, report.Repos[0])
	assert.Equal(t, doupcore.StageDiscover, err.Stage)
	assert.Equal(t, "npm", err.Plugin)
	assert.Len(t, w.openPRs(r.bare), 2, "no pull request is closed")
	assert.Equal(t, before, r.branches())
}

// Scenario: "One lookup fails".
func TestOneLookupFails(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.versions["tokio"] = &doupplugin.Versions{Next: "1.1.0"}
	first := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, first)
	serde := branchOf(t, first.Repos[0], "serde", doupcore.Next)
	serdeTip := r.tip(serde)
	w.set(func(w *world) {
		w.lookupErr["serde"] = errors.New("registry down")
		w.versions["tokio"] = &doupplugin.Versions{Next: "1.2.0"}
	})

	report := update(t, options(w, bot(r), tmp, nil))
	repo := report.Repos[0]
	require.Len(t, repo.DependencyErrors, 1)
	assert.Equal(t, "serde", repo.DependencyErrors[0].Dependency)
	assert.False(t, report.Success())
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionUpdatePr}, kinds(repo), "tokio's update is still made")
	assert.Equal(t, "1.2.0", w.pr(r.bare, branchOf(t, repo, "tokio", doupcore.Next)).Version)
	assert.True(t, w.pr(r.bare, serde).Open)
	assert.Equal(t, serdeTip, r.tip(serde))
}

// Scenario: "Observed".
func TestObserved(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.versions["tokio"] = &doupplugin.Versions{Next: "1.1.0"}
	first := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, first)
	tokio := w.pr(r.bare, branchOf(t, first.Repos[0], "tokio", doupcore.Next))
	w.closePR(r.bare, tokio.Number, false)

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	repo := report.Repos[0]
	require.Len(t, repo.Actions, 3)
	serde := w.pr(r.bare, branchOf(t, first.Repos[0], "serde", doupcore.Next))
	assert.Equal(t, doupcore.SkipReason{Kind: doupcore.SkipUpToDate, Number: serde.Number}, repo.Actions[0].Action.Reason,
		"serde's branch & open pull request were seen")
	assert.Equal(t, doupcore.SkipReason{Kind: doupcore.SkipClosed, Number: tokio.Number}, repo.Actions[1].Action.Reason,
		"tokio's closed pull request was seen")
	assert.Equal(t, doupcore.ActionDeleteBranch, repo.Actions[2].Action.Kind, "the declined version's branch")
}

// Scenario: "Platform without branch inspection".
func TestBranchesInspectedWithGit(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	requireSuccess(t, update(t, options(w, bot(r), tmp, nil)))
	events := &recorder{}

	report := update(t, options(w, bot(r), tmp, events))
	requireSuccess(t, report)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionSkip}, kinds(report.Repos[0]))
	inspected := 0
	for _, e := range events.all() {
		if _, ok := e.(doupcore.BranchInspected); ok {
			inspected++
		}
	}
	assert.Equal(t, 1, inspected)
	assertEmpty(t, tmp)
}

func TestBranchesInspectedByThePlatform(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	requireSuccess(t, update(t, options(w, bot(r), tmp, nil)))
	w.set(func(w *world) { w.inspect = inspectFrom(r) })
	events := &recorder{}

	report := update(t, options(w, bot(r), tmp, events))
	requireSuccess(t, report)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionSkip}, kinds(report.Repos[0]))
	for _, e := range events.all() {
		assert.NotContains(t, []string{"BranchInspecting", "BranchInspected"}, typeName(e),
			"never inspected one by one")
	}
}

// Scenario: "Platform inspection fails".
func TestPlatformInspectionFails(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.inspect = func() (doupplugin.RemoteBranches, error) {
		return doupplugin.RemoteBranches{}, doupplugin.NewError(doupplugin.ErrHTTP, "503", nil)
	}

	report := update(t, options(w, bot(r), tmp, nil))
	assert.Equal(t, doupcore.StageObserve, repoErr(t, report.Repos[0]).Stage)
	assert.Empty(t, report.Repos[0].Actions)
	assert.Empty(t, r.branches())
}

// typeName is an event's type, without its package.
func typeName(e doupcore.Event) string {
	name := fmt.Sprintf("%T", e)
	return name[strings.LastIndex(name, ".")+1:]
}
