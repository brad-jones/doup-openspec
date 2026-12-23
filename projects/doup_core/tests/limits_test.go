package tests

import (
	"testing"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: "Listing new pull requests fails".
func TestListingNewPullRequestsFails(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{pullRequests: "{ max_new_per_hour: 2 }"}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.listNewErr = doupplugin.NewError(doupplugin.ErrHTTP, "503", nil)

	report := update(t, options(w, bot(r), tmp, nil))
	assert.Equal(t, doupcore.StageObserve, repoErr(t, report.Repos[0]).Stage)
	assert.Empty(t, report.Repos[0].Actions)
	assert.Empty(t, r.branches())
}

// Scenario: "Hourly limit off": the hour's pull requests aren't listed, so failing to list them doesn't fail the repo.
func TestListingNewPullRequestsIsSkippedWithoutAnHourlyLimit(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.listNewErr = doupplugin.NewError(doupplugin.ErrHTTP, "503", nil)

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionCreatePr}, kinds(report.Repos[0]))
}

// Scenario: "Deferred updates": updates held back by a limit are skipped with their reason, & the run succeeds. A dry
// run plans the same.
func TestDeferredUpdates(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{pullRequests: "{ max_open: 1 }"}, "anyhow 1.0.0", "serde 1.2.3", "tokio 1.0.0")
	w := newWorld()
	for _, dep := range []string{"anyhow", "serde", "tokio"} {
		w.versions[dep] = &doupplugin.Versions{Next: "9.0.0"}
	}

	opts := options(w, bot(r), tmp, nil)
	opts.DryRun = true
	planned := update(t, opts)
	requireSuccess(t, planned)
	assert.Equal(t, []doupcore.ActionKind{doupcore.ActionCreatePr, doupcore.ActionSkip, doupcore.ActionSkip},
		kinds(planned.Repos[0]))
	assert.Empty(t, r.branches(), "a dry run changes nothing")

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	actions := report.Repos[0].Actions
	require.Len(t, actions, 3)
	assert.Equal(t, doupcore.ActionCreatePr, actions[0].Action.Kind)
	assert.Equal(t, "anyhow", actions[0].Action.Update.Dependency.Name)
	for _, a := range actions[1:] {
		assert.Equal(t, doupcore.ActionSkip, a.Action.Kind)
		reason, ok := a.Action.Reason.(doupcore.SkipReason)
		require.True(t, ok)
		assert.Equal(t, doupcore.SkipDeferred, reason.Kind)
		assert.Contains(t, reason.String(), "`pull_requests.max_open` allows 1")
		assert.Equal(t, doupcore.OutcomeSkipped, a.Outcome.Kind)
	}
	assert.Equal(t, "serde", actions[1].Action.Update.Dependency.Name)
	assert.Equal(t, "tokio", actions[2].Action.Update.Dependency.Name)
	assert.Len(t, r.branches(), 1)
}
