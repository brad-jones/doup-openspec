package src

import (
	"errors"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func botOf(origins ...string) *doupconfig.DoupBotConfigFile {
	bot := &doupconfig.DoupBotConfigFile{}
	for _, origin := range origins {
		bot.Repos = append(bot.Repos, doupconfig.DoupBotRepo{Origin: origin})
	}
	return bot
}

func mustParse(t *testing.T, raw string) pullRequestURL {
	t.Helper()
	u, err := parsePullRequestURL(raw)
	require.NoError(t, err)
	return u
}

func TestPickRepoForPullRequest(t *testing.T) {
	for _, tc := range []struct {
		name    string
		origins []string
		url     string
		want    int
	}{
		// Scenario: "Pull request of a repo".
		{
			"pull request of a repo",
			[]string{"https://github.com/acme/app.git", "git@github.com:acme/api.git"},
			"https://github.com/acme/api/pull/42", 1,
		},
		// Scenario: "Nested path".
		{
			"nested path",
			[]string{"https://gitlab.com/acme/app.git", "https://gitlab.com/acme/app/web.git"},
			"https://gitlab.com/acme/app/web/-/merge_requests/7", 1,
		},
		// Scenario: "Partial segment".
		{"partial segment", []string{"https://github.com/acme/app.git"}, "https://github.com/acme/application/pull/1", -1},
		// Scenario: "Same repo listed twice".
		{
			"same repo listed twice",
			[]string{"https://github.com/acme/app.git", "https://github.com/acme/app.git"},
			"https://github.com/acme/app/pull/42", 0,
		},
		// Scenario: "Different case".
		{"different case", []string{"https://github.com/Acme/app.git"}, "https://github.com/acme/app/pull/42", -1},
		{"host ignores case & port", []string{"ssh://git@GitHub.com:22/acme/app"}, "https://github.com/acme/app/pull/1", 0},
		{"another host", []string{"https://gitlab.com/acme/app.git"}, "https://github.com/acme/app/pull/1", -1},
		{
			"credentials in origin",
			[]string{"https://x-access-token:secret@github.com/acme/app.git"},
			"https://github.com/acme/app/pull/1", 0,
		},
		{"local path never matches", []string{"/srv/git/app.git"}, "https://github.com/srv/git/app/pull/1", -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := pickRepoForPullRequest(botOf(tc.origins...), mustParse(t, tc.url))
			assert.Equal(t, tc.want >= 0, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}

// Scenario: "Not a URL".
func TestParsePullRequestURLRejectsNonURLs(t *testing.T) {
	for _, raw := range []string{"42", "github.com/acme/app/pull/42", "ftp://github.com/acme/app/pull/42", "https://"} {
		_, err := parsePullRequestURL(raw)
		var notURL *NotAPullRequestURLError
		require.ErrorAs(t, err, &notURL, raw)
		assert.Equal(t, raw, notURL.URL)
	}
}

func TestParsePullRequestURLRedactsItsPassword(t *testing.T) {
	u := mustParse(t, "https://user:hunter2@github.com/acme/app/pull/1")
	assert.NotContains(t, u.display, "hunter2")
	_, err := parsePullRequestURL("https://user:hunter2@/x")
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "hunter2")
}

// Requirement: "URLs are compared without their decoration".
func TestSamePullRequestURL(t *testing.T) {
	u := mustParse(t, "https://GitHub.com/acme/app/pull/42/?notification_referrer_id=1#issuecomment-9")
	assert.True(t, u.same("https://github.com/acme/app/pull/42"), "copied from the browser")
	assert.True(t, u.same("http://user@github.com:443/acme/app/pull/42"), "scheme, user info & port are ignored")
	assert.False(t, u.same("https://github.com/acme/app/pull/42/files"), "another page of the pull request")
	assert.False(t, u.same("https://github.com/acme/app/pull/4"))
	assert.False(t, u.same("https://github.com/Acme/app/pull/42"), "paths are compared exactly")
	assert.False(t, u.same("not a url"))
}

func TestRebaseErrorsNameTheURL(t *testing.T) {
	for _, err := range []error{
		&NotAPullRequestURLError{URL: "42"},
		&NoRepoForPullRequestError{URL: "https://github.com/acme/app/pull/42"},
		&PullRequestNotFoundError{URL: "https://github.com/acme/app/pull/42"},
		&PullRequestUndecidedError{URL: "https://github.com/acme/app/pull/42"},
	} {
		assert.Regexp(t, `42`, err.Error())
		assert.ErrorIs(t, &RepoError{Stage: StageFind, Err: err}, err)
	}
	assert.Equal(t, "find", StageFind.String())
	assert.Contains(t, (&RepoError{Stage: StageFind, Err: errors.New("x")}).Error(), "failed to find the pull request")
}

// rebaseOf reconciles s & narrows its actions to the open pull request numbered number.
func rebaseOf(t *testing.T, s *RepoState, number int64, explained bool) ([]Action, error) {
	t.Helper()
	var target *doupplugin.PullRequest
	for i := range s.OpenPRs {
		if s.OpenPRs[i].Number == number {
			target = &s.OpenPRs[i]
		}
	}
	require.NotNil(t, target)
	pr := *target
	return narrowToTarget(s, reconcile(targetState(s, &pr)), &pr, "https://example.com/pull/1", explained)
}

// Scenario: "Other work pending".
func TestNarrowKeepsOnlyTheTargetsBranch(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "a", Behind: true}
	s.Branches["doup/cargo/next/orphan-1"] = BranchState{Tip: "o"}
	s.OpenPRs = []doupplugin.PullRequest{
		openPR(5, nextBranch(d), "1.4.0", currentFingerprint),
		openPR(9, "doup/cargo/next/stale-1", "1.0.0", currentFingerprint),
	}
	full := reconcile(s)
	require.Greater(t, len(full), 1, "the narrowed state wants to close & delete the rest")

	actions, err := narrowToTarget(s, full, &s.OpenPRs[0], "u", false)
	require.NoError(t, err)
	require.Equal(t, []ActionKind{ActionUpdatePr}, kinds(actions))
	assert.Equal(t, UpdateBehind, actions[0].Reason.(UpdateReason).Kind)
	for _, a := range actions {
		assert.Equal(t, nextBranch(d), a.Branch)
	}
}

// Scenario: "Pair kept linked".
func TestNarrowKeepsThePairLink(t *testing.T) {
	d := serde("1.4.0", "2.0.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "a", Behind: true}
	s.Branches[latestBranch(d)] = BranchState{Tip: "b", Behind: true}
	s.OpenPRs = []doupplugin.PullRequest{
		openPR(5, nextBranch(d), "1.4.0", currentFingerprint.WithPair(6)),
		openPR(6, latestBranch(d), "2.0.0", currentFingerprint.WithPair(5)),
	}
	actions, err := rebaseOf(t, s, 5, false)
	require.NoError(t, err)
	require.Equal(t, []ActionKind{ActionUpdatePr}, kinds(actions))
	require.NotNil(t, actions[0].Update.OtherPR)
	assert.Equal(t, int64(6), actions[0].Update.OtherPR.Number)
}

// Scenario: "Closed while rebasing".
func TestNarrowFailsWhenThePullRequestIsNoLongerOpen(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	gone := openPR(5, nextBranch(d), "1.4.0", currentFingerprint)
	actions, err := narrowToTarget(s, reconcile(s), &gone, "https://example.com/pull/5", false)
	var notFound *PullRequestNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Empty(t, actions)
}

func TestNarrowNeverKeepsACreate(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	target := openPR(5, nextBranch(d), "1.4.0", currentFingerprint)
	s.OpenPRs = []doupplugin.PullRequest{target}
	create := Action{Kind: ActionCreatePr, Branch: nextBranch(d)}
	actions, err := narrowToTarget(s, []Action{create}, &target, "u", true)
	require.NoError(t, err)
	assert.Empty(t, actions)
}

// Scenario: "Pair's other update not yet opened".
func TestNarrowSkipsARebuildOnlyForAPairBeingCreated(t *testing.T) {
	d := serde("1.4.0", "2.0.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "a"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint)}
	require.Equal(t, []ActionKind{ActionUpdatePr, ActionCreatePr}, kinds(reconcile(s)), "an update would rebuild it")

	actions, err := rebaseOf(t, s, 5, false)
	require.NoError(t, err)
	require.Equal(t, []ActionKind{ActionSkip}, kinds(actions))
	assert.Equal(t, SkipReason{Kind: SkipUpToDate, Number: 5}, actions[0].Reason)
}

// Scenario: "Pair's other pull request no longer needed".
func TestNarrowKeepsARebuildForAStalePair(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "a"}
	s.Branches[latestBranch(d)] = BranchState{Tip: "b"}
	s.OpenPRs = []doupplugin.PullRequest{
		openPR(5, nextBranch(d), "1.4.0", currentFingerprint.WithPair(6)),
		openPR(6, latestBranch(d), "2.0.0", currentFingerprint.WithPair(5)),
	}
	actions, err := rebaseOf(t, s, 5, false)
	require.NoError(t, err)
	require.Equal(t, []ActionKind{ActionUpdatePr}, kinds(actions), "the other pull request's close is dropped")
	assert.Equal(t, UpdatePairChanged, actions[0].Reason.(UpdateReason).Kind)
}

// Scenario: "Plugin skipped".
func TestNarrowFailsWhenThePullRequestIsUndecided(t *testing.T) {
	s := state()
	s.Skipped = []string{"doup"}
	s.Branches["doup/doup/next/x-1"] = BranchState{Tip: "a"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, "doup/doup/next/x-1", "1.0.0", currentFingerprint)}
	_, err := rebaseOf(t, s, 5, false)
	var undecided *PullRequestUndecidedError
	require.ErrorAs(t, err, &undecided)
}

// Scenario: "Lookup failed": the dependency error already explains why the pull request is left alone.
func TestNarrowLeavesAPullRequestAloneWhenALookupFailed(t *testing.T) {
	d := serde("")
	s := state()
	s.Failed = []DependencyState{d}
	s.Branches[nextBranch(d)] = BranchState{Tip: "a"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint)}
	actions, err := rebaseOf(t, s, 5, true)
	require.NoError(t, err)
	assert.Empty(t, actions)
}

// Scenario: "Dependency removed".
func TestNarrowClosesAnUnclaimedPullRequest(t *testing.T) {
	s := state()
	s.Branches["doup/cargo/next/gone-1"] = BranchState{Tip: "a"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, "doup/cargo/next/gone-1", "1.0.0", currentFingerprint)}
	actions, err := rebaseOf(t, s, 5, false)
	require.NoError(t, err)
	assert.Equal(t, []ActionKind{ActionClosePr, ActionDeleteBranch}, kinds(actions))
}

// Two open pull requests from one branch, eg: into different base branches: the requested one is the one decided.
func TestNarrowActsOnTheRequestedPullRequestOfASharedBranch(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "a", Behind: true}
	s.OpenPRs = []doupplugin.PullRequest{
		openPR(5, nextBranch(d), "1.4.0", currentFingerprint),
		openPR(7, nextBranch(d), "1.4.0", currentFingerprint),
	}
	// An update rebuilds #5 & closes #7.
	require.Equal(t, []ActionKind{ActionUpdatePr, ActionClosePr}, kinds(reconcile(s)))

	actions, err := rebaseOf(t, s, 7, false)
	require.NoError(t, err)
	require.Equal(t, []ActionKind{ActionUpdatePr}, kinds(actions))
	assert.Equal(t, int64(7), actions[0].PullRequest.Number, "#5 isn't touched")
}

// The branch of a closed pull request is kept while another open pull request is from it.
func TestNarrowKeepsABranchAnotherPullRequestUses(t *testing.T) {
	s := state()
	s.Branches["doup/cargo/next/gone-1"] = BranchState{Tip: "a"}
	s.OpenPRs = []doupplugin.PullRequest{
		openPR(5, "doup/cargo/next/gone-1", "1.0.0", currentFingerprint),
		openPR(7, "doup/cargo/next/gone-1", "1.0.0", currentFingerprint),
	}
	actions, err := rebaseOf(t, s, 7, false)
	require.NoError(t, err)
	require.Equal(t, []ActionKind{ActionClosePr}, kinds(actions))
	assert.Equal(t, int64(7), actions[0].PullRequest.Number)
}

func TestOnBranch(t *testing.T) {
	d := serde("")
	assert.True(t, onBranch(&d, nextBranch(d)))
	assert.True(t, onBranch(&d, latestBranch(d)))
	assert.False(t, onBranch(&d, "doup/cargo/next/tokio-1"))
}

// Scenario: "Group held back by a skipped plugin".
func TestNarrowFailsWhenTheGroupIsHeldBack(t *testing.T) {
	all := []doupconfig.DependencyRule{rule("all", &doupconfig.DependencyMatch{Kinds: []string{"next"}})}
	s := groupState(all, serde("1.4.0"))
	s.Skipped = []string{"doup"}
	branch := groupBranchOf("all", Next)
	s.Branches[branch] = BranchState{Tip: "a"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, branch, "group-old", groupFP("cargo"))}
	_, err := rebaseOf(t, s, 5, false)
	var undecided *PullRequestUndecidedError
	require.ErrorAs(t, err, &undecided)
	assert.Contains(t, err.Error(), "as a plugin it depends on couldn't be loaded")
}

func TestOnTargetBranch(t *testing.T) {
	rules := []doupconfig.DependencyRule{golangXRule, rustNext}
	net, text := depOf("go", "golang.org/x/net", "1", ""), depOf("go", "golang.org/x/text", "1", "")
	cobra, serdeDep := depOf("go", "github.com/spf13/cobra", "1", ""), serde("")
	tokio := depOf("cargo", "tokio", "1", "")
	deps := []DependencyState{net, text, cobra, serdeDep, tokio}
	keep := func(branch string) []string {
		on := onTargetBranch(rules, deps, branch)
		var names []string
		for i := range deps {
			if on(&deps[i]) {
				names = append(names, deps[i].Dependency.Name)
			}
		}
		return names
	}
	// Scenario: "Grouped pull request".
	assert.Equal(t, []string{"golang.org/x/net", "golang.org/x/text"}, keep(groupBranchOf("golang-x", Latest)))
	assert.Equal(t, []string{"serde"}, keep(groupBranchOf("rust", Next)))
	// A dependency's own branch keeps the members of the groups its updates are in.
	assert.Equal(t, []string{"golang.org/x/net", "golang.org/x/text"}, keep(nextBranch(net)))
	assert.Equal(t, []string{"tokio"}, keep(nextBranch(tokio)))
	assert.Equal(t, []string{"serde"}, keep(latestBranch(serdeDep)))
}
