package tests

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// served is a remote served over HTTP, as only an http(s) origin can be matched to a pull request's URL, with a bot
// config of it & a world whose pull request URLs are under its origin.
type served struct {
	*remote
	w   *world
	bot *doupconfig.DoupBotConfigFile
	tmp string
}

func serve(t *testing.T, opts repoOptions, deps ...string) *served {
	t.Helper()
	tmp := scratch(t)
	return serveRemote(t, tmp, newRemote(t, opts, deps...), newWorld())
}

func serveRemote(t *testing.T, tmp string, r *remote, w *world) *served {
	t.Helper()
	origin := r.serveHTTP("x-access-token", "hunter2")
	w.prBase = strings.TrimSuffix(origin, ".git")
	auth := &doupconfig.DoupBotRepoAuth{HTTPS: &doupconfig.HTTPSAuth{User: "x-access-token", Pass: "hunter2"}}
	return &served{remote: r, w: w, tmp: tmp, bot: &doupconfig.DoupBotConfigFile{
		Repos: []doupconfig.DoupBotRepo{{Origin: origin, Auth: auth}},
	}}
}

// update runs an update of the served remote, failing the test unless it succeeds.
func (s *served) update(t *testing.T) *doupcore.RepoReport {
	t.Helper()
	report := update(t, options(s.w, s.bot, s.tmp, nil))
	requireSuccess(t, report)
	return report.Repos[0]
}

// rebase rebases the pull request on branch.
func (s *served) rebase(t *testing.T, branch string, mutate ...func(*doupcore.Options)) *doupcore.RepoReport {
	t.Helper()
	pr := s.w.pr(s.bare, branch)
	require.NotNil(t, pr, "no pull request on %s", branch)
	report, err := s.rebaseURL(t, pr.URL, mutate...)
	require.NoError(t, err)
	require.Len(t, report.Repos, 1)
	return report.Repos[0]
}

func (s *served) rebaseURL(t *testing.T, url string, mutate ...func(*doupcore.Options),
) (*doupcore.UpdateReport, error) {
	t.Helper()
	opts := options(s.w, s.bot, s.tmp, nil)
	for _, m := range mutate {
		m(&opts)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	return doupcore.Rebase(ctx, url, opts)
}

// lookups records the dependencies whose versions are looked up.
func lookups(w *world) func() []string {
	var mu sync.Mutex
	var names []string
	w.beforeLookup = func(_ context.Context, dep string) error {
		mu.Lock()
		defer mu.Unlock()
		names = append(names, dep)
		return nil
	}
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Sorted(slices.Values(names))
	}
}

func success(t *testing.T, repo *doupcore.RepoReport) {
	t.Helper()
	requireSuccess(t, &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{repo}})
}

// Scenarios: "Found" & "Behind".
func TestRebaseRebuildsABehindPullRequest(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.commitOn("main", "news.txt")

	repo := s.rebase(t, branch)
	success(t, repo)
	require.Equal(t, []doupcore.ActionKind{doupcore.ActionUpdatePr}, kinds(repo))
	assert.Equal(t, doupcore.UpdateBehind, repo.Actions[0].Action.Reason.(doupcore.UpdateReason).Kind)
	assert.Equal(t, doupcore.OutcomeDone, repo.Actions[0].Outcome.Kind)
	assert.Equal(t, "main", s.file(branch, "news.txt"), "rebuilt on the latest main")
	assert.Contains(t, s.w.pr(s.bare, branch).Body, "doup rebuilt this pull request")
	assertEmpty(t, s.tmp)
}

// Scenario: "Up to date".
func TestRebaseSkipsAnUpToDatePullRequest(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	tip := s.tip(branch)

	repo := s.rebase(t, branch)
	success(t, repo)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionSkip}, kinds(repo))
	assert.Equal(t, doupcore.SkipUpToDate, repo.Actions[0].Action.Reason.(doupcore.SkipReason).Kind)
	assert.Equal(t, tip, s.tip(branch), "nothing is pushed")
}

// Scenario: "Not a doup pull request".
func TestRebaseOfAPullRequestFromAnotherBranch(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.prs[s.bare] = []*fakePR{{Open: true, PullRequest: doupplugin.PullRequest{
		Number: 7, URL: s.w.prBase + "/pull/7", HeadBranch: "fix-login",
	}}}

	report, err := s.rebaseURL(t, s.w.prBase+"/pull/7")
	require.NoError(t, err)
	repoError := repoErr(t, report.Repos[0])
	assert.Equal(t, doupcore.StageFind, repoError.Stage)
	var notFound *doupcore.PullRequestNotFoundError
	require.ErrorAs(t, repoError, &notFound)
	assert.Empty(t, report.Repos[0].Actions)
	assert.Empty(t, s.branches())
	assertEmpty(t, s.tmp)
}

// Scenario: "Already merged".
func TestRebaseOfAMergedPullRequest(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	pr := s.w.pr(s.bare, branch)
	s.w.closePR(s.bare, pr.Number, true)
	tip := s.tip(branch)

	report, err := s.rebaseURL(t, pr.URL)
	require.NoError(t, err)
	var notFound *doupcore.PullRequestNotFoundError
	require.ErrorAs(t, repoErr(t, report.Repos[0]), &notFound)
	assert.Equal(t, tip, s.tip(branch))
	assert.Empty(t, s.w.openPRs(s.bare))
}

// Scenarios: "One lookup" & "Other work pending".
func TestRebaseOnlyTouchesItsPullRequest(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	s.w.versions["tokio"] = &doupplugin.Versions{Next: "1.1.0"}
	first := s.update(t)
	serdeBranch, tokioBranch := branchOf(t, first, "serde", doupcore.Next), branchOf(t, first, "tokio", doupcore.Next)

	// tokio's pull request is now stale, rand has an update without a pull request & an orphan branch is left over.
	s.setDeps("cargo", "serde 1.2.3", "tokio 1.0.0", "rand 0.8.0")
	delete(s.w.versions, "tokio")
	s.w.versions["rand"] = &doupplugin.Versions{Next: "0.9.0"}
	git(t, s.src, "push", "-q", "origin", "main:refs/heads/doup/cargo/next/orphan-00000000")
	looked := lookups(s.w)

	repo := s.rebase(t, serdeBranch)
	success(t, repo)
	assert.Equal(t, []string{"serde"}, looked(), "only the pull request's dependency is looked up")
	require.Equal(t, []doupcore.ActionKind{doupcore.ActionUpdatePr}, kinds(repo))
	assert.Equal(t, serdeBranch, repo.Actions[0].Action.Branch)
	assert.Len(t, s.w.openPRs(s.bare), 2, "tokio's stale pull request isn't closed & rand's isn't created")
	assert.NotNil(t, s.w.pr(s.bare, tokioBranch))
	assert.Contains(t, s.branches(), "doup/cargo/next/orphan-00000000", "the orphan branch is kept")
}

// Scenario: "Dependency removed".
func TestRebaseClosesAPullRequestWhoseDependencyIsGone(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.setDeps("cargo", "tokio 1.0.0")
	looked := lookups(s.w)

	repo := s.rebase(t, branch)
	success(t, repo)
	assert.Empty(t, looked())
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionClosePr, doupcore.ActionDeleteBranch}, kinds(repo))
	assert.Equal(t, doupcore.CloseNoLongerUsed, repo.Actions[0].Action.Reason.(doupcore.CloseReason).Kind)
	assert.Empty(t, s.w.openPRs(s.bare))
	assert.Empty(t, s.tip(branch), "its branch is deleted")
}

// Scenario: "Someone else pushed".
func TestRebaseSkipsAPullRequestSomeoneElsePushedTo(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.commitOn(branch, "fix.txt")
	s.commitOn("main", "news.txt")
	tip := s.tip(branch)

	repo := s.rebase(t, branch)
	success(t, repo)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionSkip}, kinds(repo))
	assert.Equal(t, doupcore.SkipForeign, repo.Actions[0].Action.Reason.(doupcore.SkipReason).Kind)
	assert.Equal(t, tip, s.tip(branch))
}

// Scenario: "Superseded".
func TestRebaseClosesASupersededPullRequest(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.setDeps("cargo", "serde 1.4.0")
	delete(s.w.versions, "serde")

	repo := s.rebase(t, branch)
	success(t, repo)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionClosePr, doupcore.ActionDeleteBranch}, kinds(repo))
	assert.Equal(t, doupcore.CloseUpToDate, repo.Actions[0].Action.Reason.(doupcore.CloseReason).Kind)
	assert.Empty(t, s.tip(branch))
}

// Scenario: "Newer version".
func TestRebaseRebuildsAtANewerVersion(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.3.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}

	repo := s.rebase(t, branch)
	success(t, repo)
	require.Equal(t, []doupcore.ActionKind{doupcore.ActionUpdatePr}, kinds(repo))
	assert.Equal(t, doupcore.UpdateNewVersion, repo.Actions[0].Action.Reason.(doupcore.UpdateReason).Kind)
	assert.Equal(t, "1.4.0", s.w.pr(s.bare, branch).Version)
}

// Scenario: "Pair kept linked".
func TestRebaseKeepsThePairLinked(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0", Latest: new("2.0.0")}
	first := s.update(t)
	nextBranch, latestBranch := branchOf(t, first, "serde", doupcore.Next), branchOf(t, first, "serde", doupcore.Latest)
	latest := s.w.pr(s.bare, latestBranch)
	s.commitOn("main", "news.txt")

	repo := s.rebase(t, nextBranch)
	success(t, repo)
	require.Equal(t, []doupcore.ActionKind{doupcore.ActionUpdatePr}, kinds(repo))
	next := s.w.pr(s.bare, nextBranch)
	assert.Contains(t, next.Body, fmt.Sprintf("in [pull request #%d]", latest.Number))
	assert.Contains(t, next.Fingerprint, fmt.Sprintf("pair=%d", latest.Number))
	assert.Equal(t, *latest, *s.w.pr(s.bare, latestBranch), "the other pull request isn't changed")
}

// Scenario: "Pair's other update not yet opened".
func TestRebaseDoesntRebuildForAPairItDoesntOpen(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0", Latest: new("2.0.0")}
	tip := s.tip(branch)

	repo := s.rebase(t, branch)
	success(t, repo)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionSkip}, kinds(repo))
	assert.Equal(t, tip, s.tip(branch), "nothing is pushed")
	assert.Len(t, s.w.openPRs(s.bare), 1, "no latest pull request is created")
}

// Scenario: "Pair's other pull request no longer needed".
func TestRebaseDropsAStalePairLink(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0", Latest: new("2.0.0")}
	first := s.update(t)
	nextBranch, latestBranch := branchOf(t, first, "serde", doupcore.Next), branchOf(t, first, "serde", doupcore.Latest)
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}

	repo := s.rebase(t, nextBranch)
	success(t, repo)
	require.Equal(t, []doupcore.ActionKind{doupcore.ActionUpdatePr}, kinds(repo))
	assert.Equal(t, doupcore.UpdatePairChanged, repo.Actions[0].Action.Reason.(doupcore.UpdateReason).Kind)
	assert.NotContains(t, s.w.pr(s.bare, nextBranch).Fingerprint, "pair=")
	assert.True(t, s.w.pr(s.bare, latestBranch).Open, "the latest pull request isn't closed")
}

// Scenario: "Closed while rebasing".
func TestRebaseOfAPullRequestMergedMidRun(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	pr := s.w.pr(s.bare, branch)
	s.commitOn("main", "news.txt")
	tip := s.tip(branch)
	// The pull request merges after it is found, while its dependency is looked up.
	s.w.beforeLookup = func(context.Context, string) error {
		s.w.closePR(s.bare, pr.Number, true)
		return nil
	}

	report, err := s.rebaseURL(t, pr.URL)
	require.NoError(t, err)
	var notFound *doupcore.PullRequestNotFoundError
	require.ErrorAs(t, repoErr(t, report.Repos[0]), &notFound)
	assert.Empty(t, s.w.openPRs(s.bare), "no pull request is created")
	assert.Equal(t, tip, s.tip(branch), "its branch isn't pushed to")
}

// Scenario: "Lookup failed".
func TestRebaseLeavesAPullRequestAloneWhenItsLookupFails(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.commitOn("main", "news.txt")
	tip := s.tip(branch)
	s.w.lookupErr["serde"] = errors.New("registry down")

	repo := s.rebase(t, branch)
	assert.Nil(t, repo.Err)
	require.Len(t, repo.DependencyErrors, 1)
	assert.Equal(t, "serde", repo.DependencyErrors[0].Dependency)
	assert.False(t, repo.Success())
	assert.Empty(t, repo.Actions)
	assert.Equal(t, tip, s.tip(branch))
	assert.True(t, s.w.pr(s.bare, branch).Open)
}

// Scenario: "Plugin skipped".
func TestRebaseOfAPullRequestOfASkippedPlugin(t *testing.T) {
	w, rem := doupWorld(t, doupEcosystemLock)
	s := serveRemote(t, scratch(t), rem, w)
	version := func(o *doupcore.Options) { o.Version = "0.2.0" }
	opts := options(s.w, s.bot, s.tmp, nil)
	version(&opts)
	first := update(t, opts)
	requireSuccess(t, first)
	branch := branchOf(t, first.Repos[0], "acme", doupcore.Next)
	// doup's own plugin can't load once the lock no longer pins it.
	git(t, s.src, "rm", "-q", "doup.lock")
	git(t, s.src, "commit", "-q", "-m", "unlock")
	git(t, s.src, "push", "-q", "origin", "HEAD:refs/heads/main")

	repo := s.rebase(t, branch, version)
	var undecided *doupcore.PullRequestUndecidedError
	require.ErrorAs(t, repoErr(t, repo), &undecided)
	assert.True(t, s.w.pr(s.bare, branch).Open)
}

// Scenario: "Dry run".
func TestRebaseDryRun(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.commitOn("main", "news.txt")
	tip, pr := s.tip(branch), s.w.pr(s.bare, branch)

	repo := s.rebase(t, branch, func(o *doupcore.Options) { o.DryRun = true })
	success(t, repo)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionUpdatePr}, kinds(repo))
	assert.Equal(t, []doupcore.OutcomeKind{doupcore.OutcomePlanned}, outcomes(repo))
	assert.Equal(t, tip, s.tip(branch))
	assert.Equal(t, *pr, *s.w.pr(s.bare, branch))
}

// Scenario: "Cleaned up".
func TestRebaseCleansUpAfterAFailedUpdate(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.commitOn("main", "news.txt")
	s.w.beforeApply = func(context.Context, string, string) error { return errors.New("boom") }

	repo := s.rebase(t, branch)
	assert.Equal(t, []doupcore.OutcomeKind{doupcore.OutcomeFailed}, outcomes(repo))
	assert.False(t, repo.Success())
	assertEmpty(t, s.tmp)
}

// Scenarios: "Not a URL" & "Partial segment": both fail before anything runs.
func TestRebaseFailsFastWithoutARepo(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")

	_, err := s.rebaseURL(t, "42")
	var notURL *doupcore.NotAPullRequestURLError
	require.ErrorAs(t, err, &notURL)

	report, err := s.rebaseURL(t, s.w.prBase+"ology/pull/1")
	var noRepo *doupcore.NoRepoForPullRequestError
	require.ErrorAs(t, err, &noRepo)
	assert.Nil(t, report)
	assert.Empty(t, s.w.platformLoads, "nothing is cloned or loaded")
	assertEmpty(t, s.tmp)
}

// Scenario: "Grouped pull request".
func TestRebaseOfAGroupedPullRequest(t *testing.T) {
	s := serve(t, repoOptions{rules: golangXRules}, "golang.org/x/net v0.29.0", "golang.org/x/text v0.19.0",
		"github.com/spf13/cobra 1.0.0")
	s.w.versions["golang.org/x/net"] = &doupplugin.Versions{Next: "v0.30.0"}
	s.w.versions["golang.org/x/text"] = &doupplugin.Versions{Next: "v0.20.0"}
	s.update(t)
	s.commitOn("main", "news.txt")
	looked := lookups(s.w)

	repo := s.rebase(t, golangXNext)
	success(t, repo)
	assert.Equal(t, []string{"golang.org/x/net", "golang.org/x/text"}, looked())
	require.Equal(t, []doupcore.ActionKind{doupcore.ActionUpdatePr}, kinds(repo))
	assert.Equal(t, doupcore.UpdateBehind, repo.Actions[0].Action.Reason.(doupcore.UpdateReason).Kind)
	assert.Equal(t, "main", s.file(golangXNext, "news.txt"), "rebuilt on the latest main")
}

// Scenario: "Group held back by a failed lookup".
func TestRebaseOfAGroupHeldBackByAFailedLookup(t *testing.T) {
	s := serve(t, repoOptions{rules: golangXRules}, "golang.org/x/net v0.29.0", "golang.org/x/text v0.19.0")
	s.w.versions["golang.org/x/net"] = &doupplugin.Versions{Next: "v0.30.0"}
	s.w.versions["golang.org/x/text"] = &doupplugin.Versions{Next: "v0.20.0"}
	s.update(t)
	s.commitOn("main", "news.txt")
	tip := s.tip(golangXNext)
	s.w.lookupErr["golang.org/x/net"] = errors.New("registry down")

	repo := s.rebase(t, golangXNext)
	assert.Nil(t, repo.Err)
	require.Len(t, repo.DependencyErrors, 1)
	assert.Equal(t, "golang.org/x/net", repo.DependencyErrors[0].Dependency)
	assert.False(t, repo.Success())
	assert.Equal(t, tip, s.tip(golangXNext))
	assert.True(t, s.w.pr(s.bare, golangXNext).Open)
}

// groupSerdeAndTokio commits a rule putting serde's & tokio's next updates in group rust to the served remote's main.
func (s *served) groupSerdeAndTokio(t *testing.T) {
	t.Helper()
	s.write("doup.yaml", doupYAML(s.bare, repoOptions{
		ecosystems: []string{"cargo"}, rules: `[{ match: { names: [serde, tokio], kinds: [next] }, group: rust }]`,
	}))
	git(t, s.src, "commit", "-qam", "group serde")
	git(t, s.src, "push", "-q", "origin", "main")
}

// Scenario: "Moved into a group".
func TestRebaseOfAPullRequestWhoseUpdateMovedIntoAGroup(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.groupSerdeAndTokio(t)

	repo := s.rebase(t, branch)
	success(t, repo)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionClosePr, doupcore.ActionDeleteBranch}, kinds(repo))
	assert.Equal(t, doupcore.CloseGrouped, repo.Actions[0].Action.Reason.(doupcore.CloseReason).Kind)
	assert.False(t, s.w.pr(s.bare, branch).Open)
	assert.Nil(t, s.w.pr(s.bare, doupgit.GroupBranch{Group: "rust"}.String()), "a rebase creates no pull request")
}

// Scenario: "Moved into a held back group".
func TestRebaseOfAPullRequestWhoseUpdateMovedIntoAHeldBackGroup(t *testing.T) {
	s := serve(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	s.w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	branch := branchOf(t, s.update(t), "serde", doupcore.Next)
	s.groupSerdeAndTokio(t)
	s.w.lookupErr["tokio"] = errors.New("registry down")
	looked := lookups(s.w)

	repo := s.rebase(t, branch)
	assert.Equal(t, []string{"serde", "tokio"}, looked())
	require.Len(t, repo.DependencyErrors, 1)
	assert.Equal(t, "tokio", repo.DependencyErrors[0].Dependency)
	assert.Empty(t, repo.Actions)
	assert.True(t, s.w.pr(s.bare, branch).Open)
	assert.Contains(t, s.branches(), branch)
}
