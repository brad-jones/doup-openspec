package tests

import (
	"context"
	"errors"
	"fmt"
	"testing"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: "Update applied".
func TestUpdateApplied(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	branch := branchOf(t, report.Repos[0], "serde", doupcore.Next)
	assert.Equal(t, "serde 1.4.0", r.file(branch, "deps/cargo.txt"))
	assert.Equal(t, "doup[bot]@users.noreply.github.com", r.author(branch))
	assert.Equal(t, "serde 1.2.3", r.file("main", "deps/cargo.txt"), "main is untouched")

	require.Len(t, w.starts, 2)
	discovery, apply := w.starts[0], w.starts[1]
	assert.True(t, discovery.ReadOnly)
	assert.False(t, apply.ReadOnly, "a fresh writable container")
	assert.NotEqual(t, discovery.Dir, apply.Dir, "on a worktree of its own")
	assert.Equal(t, report.Repos[0].Actions[0].Outcome.URL, w.pr(r.bare, branch).URL)
}

// Scenario: "Nothing changed".
func TestNothingChanged(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.noChange = true

	report := update(t, options(w, bot(r), tmp, nil))
	outcome := report.Repos[0].Actions[0].Outcome
	assert.Equal(t, doupcore.OutcomeFailed, outcome.Kind)
	assert.ErrorIs(t, outcome.Err, doupcore.ErrNothingChanged)
	var actionErr *doupcore.ActionError
	require.ErrorAs(t, outcome.Err, &actionErr)
	assert.Equal(t, doupcore.OpCommit, actionErr.Op)
	assert.Empty(t, r.branches())
	assert.Empty(t, w.openPRs(r.bare))
	assertEmpty(t, tmp)
}

// Scenario: "Close fails".
func TestCloseFails(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	first := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, first)
	branch := branchOf(t, first.Repos[0], "serde", doupcore.Next)
	r.setDeps("cargo")
	w.set(func(w *world) { w.closeErr = errors.New("forbidden") })

	report := update(t, options(w, bot(r), tmp, nil))
	repo := report.Repos[0]
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionClosePr, doupcore.ActionDeleteBranch}, kinds(repo))
	assert.Equal(t, []doupcore.OutcomeKind{doupcore.OutcomeFailed, doupcore.OutcomeNotAttempted}, outcomes(repo))
	assert.NotEmpty(t, r.tip(branch), "the branch is left alone")
	assert.True(t, w.pr(r.bare, branch).Open)
}

func TestCloseAndDelete(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	first := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, first)
	branch := branchOf(t, first.Repos[0], "serde", doupcore.Next)
	r.setDeps("cargo")

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	pr := w.pr(r.bare, branch)
	assert.False(t, pr.Open)
	require.Len(t, pr.Comments, 1)
	assert.Contains(t, pr.Comments[0], "no longer used")
	assert.Empty(t, r.tip(branch), "deleted after its pull request was closed")
	assertEmpty(t, tmp)
}

// Scenario: "Pushed to since observed".
func TestPushedToSinceObserved(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	first := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, first)
	branch := branchOf(t, first.Repos[0], "serde", doupcore.Next)
	w.set(func(w *world) {
		w.versions["serde"] = &doupplugin.Versions{Next: "1.5.0"}
		w.beforeApply = func(context.Context, string, string) error {
			r.commitOn(branch, "fix.txt")
			return nil
		}
	})

	report := update(t, options(w, bot(r), tmp, nil))
	result := report.Repos[0].Actions[0]
	assert.Equal(t, doupcore.ActionUpdatePr, result.Action.Kind)
	assert.Equal(t, doupcore.OutcomeFailed, result.Outcome.Kind)
	var stale *doupgit.StaleLeaseError
	require.ErrorAs(t, result.Outcome.Err, &stale)
	assert.Equal(t, dev, r.author(branch), "the other person's commit is kept")
	assert.Equal(t, "1.4.0", w.pr(r.bare, branch).Version)
}

// Scenario: "Concurrent updates".
func TestConcurrentUpdates(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.versions["tokio"] = &doupplugin.Versions{Next: "1.1.0"}
	w.overlap = 2
	config := bot(r)
	config.Concurrency.ApplyUpdates = 2

	report := update(t, options(w, config, tmp, nil))
	requireSuccess(t, report)
	assert.Equal(t, 2, w.maxApplying)
	assert.Len(t, w.openPRs(r.bare), 2)
	assert.Equal(t, "serde 1.4.0\ntokio 1.0.0", r.file(branchOf(t, report.Repos[0], "serde", doupcore.Next),
		"deps/cargo.txt"))
	assert.Equal(t, "serde 1.2.3\ntokio 1.1.0", r.file(branchOf(t, report.Repos[0], "tokio", doupcore.Next),
		"deps/cargo.txt"))
	assertEmpty(t, tmp)
}

// Scenario: "Dry run".
func TestDryRun(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	requireSuccess(t, update(t, options(w, bot(r), tmp, nil)))
	stale := r.branches()
	r.setDeps("cargo", "tokio 1.0.0")
	w.set(func(w *world) { w.versions["tokio"] = &doupplugin.Versions{Next: "1.1.0"} })
	opts := options(w, bot(r), tmp, nil)
	opts.DryRun = true

	report := update(t, opts)
	requireSuccess(t, report)
	assert.True(t, report.DryRun)
	repo := report.Repos[0]
	assert.Equal(t, []doupcore.ActionKind{
		doupcore.ActionCreatePr, doupcore.ActionClosePr,
		doupcore.ActionDeleteBranch,
	}, kinds(repo))
	assert.Equal(t, []doupcore.OutcomeKind{
		doupcore.OutcomePlanned, doupcore.OutcomePlanned,
		doupcore.OutcomePlanned,
	}, outcomes(repo))
	assert.Equal(t, stale, r.branches())
	assert.Len(t, w.openPRs(r.bare), 1)
	assert.Equal(t, []string{"serde@1.4.0"}, w.applied, "nothing more was applied")
	assertEmpty(t, tmp)
}

// Scenario: "Notes unavailable".
func TestNotesUnavailable(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.notesErr = errors.New("no changelog")

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	pr := w.pr(r.bare, branchOf(t, report.Repos[0], "serde", doupcore.Next))
	assert.Contains(t, pr.Body, "The release notes couldn't be fetched.")
}

// Scenario: "Shared notes": fetched once per dependency, each pull request showing those up to its version.
func TestReleaseNotesAreFetchedOnce(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0", Latest: new("2.0.0")}
	for _, v := range []string{"1.3.0", "1.4.0", "2.0.0"} {
		w.notes["serde"] = append(w.notes["serde"], doupplugin.EcosystemReleaseNote{
			Version: v, URL: "https://example.com/" + v, Body: new("Notes of " + v),
		})
	}

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	assert.Equal(t, 1, w.notesFetched["serde"])
	next := w.pr(r.bare, branchOf(t, report.Repos[0], "serde", doupcore.Next))
	latest := w.pr(r.bare, branchOf(t, report.Repos[0], "serde", doupcore.Latest))
	assert.Contains(t, next.Body, "Notes of 1.4.0")
	assert.NotContains(t, next.Body, "Notes of 2.0.0")
	assert.Contains(t, latest.Body, "Notes of 2.0.0")
	assert.Contains(t, latest.Body, "Notes of 1.3.0")
	assert.Contains(t, latest.Body, "[!WARNING]")
}

func pairWorld() *world {
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0", Latest: new("2.0.0")}
	return w
}

func requirePaired(t *testing.T, w *world, r *remote, report *doupcore.RepoReport) {
	t.Helper()
	next := w.pr(r.bare, branchOf(t, report, "serde", doupcore.Next))
	latest := w.pr(r.bare, branchOf(t, report, "serde", doupcore.Latest))
	assert.Contains(t, next.Body, fmt.Sprintf("in [pull request #%d]", latest.Number))
	assert.Contains(t, latest.Body, fmt.Sprintf("in [pull request #%d]", next.Number))
	assert.Contains(t, next.Fingerprint, fmt.Sprintf("pair=%d", latest.Number))
	assert.Contains(t, latest.Fingerprint, fmt.Sprintf("pair=%d", next.Number))
}

// Scenario: "Both created": each body links to the other, & a further run changes nothing.
func TestPairedPullRequestsLinkToEachOther(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := pairWorld()

	first := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, first)
	requirePaired(t, w, r, first.Repos[0])
	for _, result := range first.Repos[0].Actions {
		assert.Contains(t, result.Outcome.PullRequest.Fingerprint, "pair=", "the report has the final metadata")
	}

	second := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, second)
	for _, result := range second.Repos[0].Actions {
		assert.Equal(t, doupcore.ActionSkip, result.Action.Kind)
	}
	requirePaired(t, w, r, second.Repos[0])
}

func TestPairedPullRequestsAreLinkedAfterAFailedLink(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := pairWorld()
	w.set(func(w *world) { w.updateErr = errors.New("update failed") })

	first := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, first)
	next := w.pr(r.bare, branchOf(t, first.Repos[0], "serde", doupcore.Next))
	assert.NotContains(t, next.Fingerprint, "pair=")

	w.set(func(w *world) { w.updateErr = nil })
	second := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, second)
	for _, result := range second.Repos[0].Actions {
		assert.Equal(t, doupcore.UpdatePairChanged, result.Action.Reason.(doupcore.UpdateReason).Kind)
	}
	requirePaired(t, w, r, second.Repos[0])
}

func TestABehindPullRequestIsRebuilt(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	first := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, first)
	branch := branchOf(t, first.Repos[0], "serde", doupcore.Next)
	r.commitOn("main", "news.txt")

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	result := report.Repos[0].Actions[0]
	assert.Equal(t, doupcore.ActionUpdatePr, result.Action.Kind)
	assert.Equal(t, doupcore.UpdateBehind, result.Action.Reason.(doupcore.UpdateReason).Kind)
	assert.Equal(t, "main\n", r.file(branch, "news.txt")+"\n", "rebuilt on the latest main")
	assert.Contains(t, w.pr(r.bare, branch).Body, "doup rebuilt this pull request")
}
