package tests

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	cerrdefs "github.com/containerd/errdefs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repoOf is the repo an event is about, false for a run's events.
func repoOf(e doupcore.Event) (doupcore.RepoID, bool) {
	switch e := e.(type) {
	case doupcore.RepoStarted:
		return e.Repo, true
	case doupcore.StageEntered:
		return e.Repo, true
	case doupcore.UpdateAvailable:
		return e.Repo, true
	case doupcore.BranchInspecting:
		return e.Repo, true
	case doupcore.BranchInspected:
		return e.Repo, true
	case doupcore.ActionPlanned:
		return e.Repo, true
	case doupcore.ActionFinished:
		return e.Repo, true
	case doupcore.RepoFinished:
		return e.Repo, true
	case doupcore.TaskStarted:
		return taskRepo(e.Repo)
	case doupcore.TaskProgress:
		return taskRepo(e.Repo)
	case doupcore.TaskFinished:
		return taskRepo(e.Repo)
	default:
		return doupcore.RepoID{}, false
	}
}

// taskRepo is the repo of a task, false for a task not done for one repo.
func taskRepo(repo *doupcore.RepoID) (doupcore.RepoID, bool) {
	if repo == nil {
		return doupcore.RepoID{}, false
	}
	return *repo, true
}

func typeNames(events []doupcore.Event) []string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = typeName(e)
	}
	return out
}

// Scenario: "No observer".
func TestNoObserver(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	requireSuccess(t, update(t, options(w, bot(r), tmp, nil)))
	assert.Len(t, w.openPRs(r.bare), 1)
}

// Scenario: "One update".
func TestEventsOfOneUpdate(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0", Latest: new("2.0.0")}
	w.versions["serde"].Latest = nil
	events := &recorder{}

	report := update(t, options(w, bot(r), tmp, events))
	requireSuccess(t, report)
	all := events.all()
	assert.Equal(t, []string{
		"RunStarted", "RepoStarted",
		"StageEntered", "StageEntered", "StageEntered", "StageEntered", "StageEntered",
		"TaskStarted", "UpdateAvailable", "TaskProgress", "TaskFinished",
		"StageEntered", "StageEntered", "ActionPlanned", "StageEntered", "ActionFinished",
		"RepoFinished", "RunFinished",
	}, typeNames(all))
	assert.Equal(t, doupcore.RunStarted{Repos: 1}, all[0])
	assert.Equal(t, doupcore.UpdateAvailable{
		Repo: report.Repos[0].Repo, Plugin: "cargo", Dependency: "serde", Current: "1.2.3", Next: "1.4.0",
	}, all[8])
	planned := all[13].(doupcore.ActionPlanned)
	assert.Equal(t, doupcore.ActionCreatePr, planned.Action.Kind)
	assert.NotNil(t, planned.Action.Reason)
	finished := all[15].(doupcore.ActionFinished)
	assert.Equal(t, doupcore.OutcomeDone, finished.Outcome.Kind)
	assert.NotEmpty(t, finished.Outcome.URL)
	assert.Same(t, report.Repos[0], all[16].(doupcore.RepoFinished).Report)
	assert.Same(t, report, all[17].(doupcore.RunFinished).Report)
}

// Scenarios: "Interleaved repos" & "Ordered stages".
func TestEventsAreOrderedPerRepo(t *testing.T) {
	tmp := scratch(t)
	a := newRemote(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	b := newRemote(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.versions["tokio"] = &doupplugin.Versions{Next: "1.1.0"}
	events := &recorder{}

	requireSuccess(t, update(t, options(w, bot(a, b), tmp, events)))
	all := events.all()
	assert.IsType(t, doupcore.RunStarted{}, all[0])
	assert.IsType(t, doupcore.RunFinished{}, all[len(all)-1])
	byRepo := map[doupcore.RepoID][]doupcore.Event{}
	for _, e := range all {
		if repo, ok := repoOf(e); ok {
			byRepo[repo] = append(byRepo[repo], e)
		}
	}
	require.Equal(t, 2, len(byRepo), "every event names its repo")
	assert.Contains(t, byRepo, doupcore.RepoID{Index: 0, Origin: a.url})
	assert.Contains(t, byRepo, doupcore.RepoID{Index: 1, Origin: b.url})
	for _, events := range byRepo {
		assert.IsType(t, doupcore.RepoStarted{}, events[0])
		assert.IsType(t, doupcore.RepoFinished{}, events[len(events)-1])
		var stages []doupcore.Stage
		for _, e := range events {
			if s, ok := e.(doupcore.StageEntered); ok {
				stages = append(stages, s.Stage)
			}
		}
		assert.Equal(t, []doupcore.Stage{
			doupcore.StageClone, doupcore.StageConfig, doupcore.StagePlugins,
			doupcore.StageDiscover, doupcore.StageLookup, doupcore.StageObserve, doupcore.StageReconcile,
			doupcore.StageExecute,
		}, stages)
	}
}

// Scenario: "Three branches".
func TestGitBranchInspectionProgress(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "a 1.0.0", "b 1.0.0", "c 1.0.0")
	w := newWorld()
	for _, dep := range []string{"a", "b", "c"} {
		w.versions[dep] = &doupplugin.Versions{Next: "1.1.0"}
	}
	requireSuccess(t, update(t, options(w, bot(r), tmp, nil)))
	events := &recorder{}

	requireSuccess(t, update(t, options(w, bot(r), tmp, events)))
	var starting []string
	var done []string
	for _, e := range events.all() {
		switch e := e.(type) {
		case doupcore.BranchInspecting:
			starting = append(starting, e.Branch)
		case doupcore.BranchInspected:
			assert.NoError(t, e.Err)
			done = append(done, fmt.Sprintf("%d/%d", e.Done, e.Total))
		}
	}
	assert.Len(t, starting, 3)
	assert.Equal(t, []string{"1/3", "2/3", "3/3"}, done)
}

// Scenario: "Dry run" (progress).
func TestADryRunPlansButNeverFinishes(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	events := &recorder{}
	opts := options(w, bot(r), tmp, events)
	opts.DryRun = true

	requireSuccess(t, update(t, opts))
	names := typeNames(events.all())
	assert.Contains(t, names, "ActionPlanned")
	assert.NotContains(t, names, "ActionFinished")
	assert.Equal(t, doupcore.RunStarted{Repos: 1, DryRun: true}, events.all()[0])
}

// Scenario: "Origin with a token".
func TestEventsHoldNoSecrets(t *testing.T) {
	tmp := scratch(t)
	w := newWorld()
	events := &recorder{}
	config := &doupconfig.DoupBotConfigFile{Repos: []doupconfig.DoupBotRepo{
		{Origin: "https://user:sekrit@127.0.0.1:1/acme/app.git"},
	}}

	report := update(t, options(w, config, tmp, events))
	assert.Equal(t, doupcore.StageClone, repoErr(t, report.Repos[0]).Stage)
	assert.NotContains(t, report.Repos[0].Err.Error(), "sekrit")
	for _, e := range events.all() {
		if repo, ok := repoOf(e); ok {
			assert.Equal(t, "https://user@127.0.0.1:1/acme/app.git", repo.Origin)
		}
		assert.NotContains(t, fmt.Sprintf("%+v", e), "sekrit")
	}
	assertEmpty(t, tmp)
}

// Scenario: "Cancelled mid-run".
func TestCancelledMidRun(t *testing.T) {
	tmp := scratch(t)
	var remotes []*remote
	for range 5 {
		remotes = append(remotes, newRemote(t, repoOptions{}, "serde 1.2.3"))
	}
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	var once sync.Once
	w.beforeApply = func(applyCtx context.Context, _, _ string) error {
		once.Do(cancel)
		<-applyCtx.Done()
		return applyCtx.Err()
	}
	config := bot(remotes...)
	config.Concurrency.Repos = 1

	report := doupcore.Update(ctx, options(w, config, tmp, nil))
	require.Len(t, report.Repos, 5)
	first := report.Repos[0]
	assert.ErrorIs(t, repoErr(t, first), context.Canceled)
	require.Len(t, first.Actions, 1)
	assert.Equal(t, doupcore.OutcomeFailed, first.Actions[0].Outcome.Kind, "the update stopped")
	for _, repo := range report.Repos[1:] {
		assert.ErrorIs(t, repoErr(t, repo), context.Canceled)
	}
	assert.Empty(t, remotes[0].branches())
	assertEmpty(t, tmp)
}

// Scenario: "Failed repo cleaned up".
func TestFailedRepoCleanedUp(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.beforeApply = func(context.Context, string, string) error { return errors.New("cargo update failed") }

	report := update(t, options(w, bot(r), tmp, nil))
	outcome := report.Repos[0].Actions[0].Outcome
	assert.Equal(t, doupcore.OutcomeFailed, outcome.Kind)
	var actionErr *doupcore.ActionError
	require.ErrorAs(t, outcome.Err, &actionErr)
	assert.Equal(t, doupcore.OpApply, actionErr.Op)
	assert.Contains(t, outcome.Err.Error(), "cargo update failed")
	assertEmpty(t, tmp)
}

// Scenario: "Mixed outcomes".
func TestMixedOutcomes(t *testing.T) {
	tmp := scratch(t)
	good := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	config := bot(good)
	config.Repos = append([]doupconfig.DoupBotRepo{{Origin: "file://" + t.TempDir() + "/missing.git"}}, config.Repos...)

	report := update(t, options(w, config, tmp, nil))
	assert.Equal(t, doupcore.StageClone, repoErr(t, report.Repos[0]).Stage)
	created := report.Repos[1].Actions[0]
	assert.Equal(t, doupcore.ActionCreatePr, created.Action.Kind)
	assert.Equal(t, doupcore.OutcomeDone, created.Outcome.Kind)
	assert.True(t, strings.HasPrefix(created.Outcome.URL, "https://example.com/"))
	assert.False(t, report.Success())
	assert.Equal(t, []*doupcore.RepoReport{report.Repos[0]}, report.FailedRepos())
}

// Scenario: "One failed action".
func TestOneFailedAction(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3", "tokio 1.0.0")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.versions["tokio"] = &doupplugin.Versions{Next: "1.1.0"}
	w.beforeApply = func(_ context.Context, dep, _ string) error {
		if dep == "tokio" {
			return errors.New("boom")
		}
		return nil
	}

	report := update(t, options(w, bot(r), tmp, nil))
	assert.Equal(t, []doupcore.OutcomeKind{doupcore.OutcomeDone, doupcore.OutcomeFailed}, outcomes(report.Repos[0]))
	assert.False(t, report.Success())
	assert.Len(t, report.FailedRepos(), 1)
}

// Scenario: "Clone error chain".
func TestCloneErrorChain(t *testing.T) {
	tmp := scratch(t)
	config := &doupconfig.DoupBotConfigFile{Repos: []doupconfig.DoupBotRepo{
		{Origin: "file://" + t.TempDir() + "/missing.git"},
	}}
	report := update(t, options(newWorld(), config, tmp, nil))
	err := repoErr(t, report.Repos[0])
	assert.True(t, strings.HasPrefix(err.Error(), "failed to clone the repo: "), err.Error())
	assert.NotNil(t, errors.Unwrap(err), "the cause is kept")
}

// taskEvents are the task events of repo, in order, with their position among every event.
func taskEvents(
	events []doupcore.Event,
	id doupcore.TaskID,
) (started []doupcore.TaskStarted, progress []doupcore.TaskProgress, finished []doupcore.TaskFinished) {
	for _, e := range events {
		switch e := e.(type) {
		case doupcore.TaskStarted:
			if e.ID == id {
				started = append(started, e)
			}
		case doupcore.TaskProgress:
			if e.ID == id {
				progress = append(progress, e)
			}
		case doupcore.TaskFinished:
			if e.ID == id {
				finished = append(finished, e)
			}
		}
	}
	return started, progress, finished
}

// deps are n dependencies, each with a next version.
func deps(w *world, n int) []string {
	out := make([]string, n)
	for i := range out {
		name := fmt.Sprintf("dep%02d", i)
		out[i] = name + " 1.0.0"
		w.versions[name] = &doupplugin.Versions{Next: "1.1.0"}
	}
	return out
}

// Scenarios: "Forty dependencies", "Concurrent lookups" & "Lookup task".
func TestLookupIsReportedAsACountedTask(t *testing.T) {
	tmp := scratch(t)
	w := newWorld()
	r := newRemote(t, repoOptions{}, deps(w, 40)...)
	events := &recorder{}

	report := update(t, options(w, bot(r), tmp, events))
	requireSuccess(t, report)

	all := events.all()
	started, progress, finished := taskEvents(all, "lookup:0")
	require.Len(t, started, 1)
	assert.Equal(t, doupcore.TaskLookup, started[0].Kind)
	assert.Equal(t, doupcore.UnitCount, started[0].Unit)
	assert.Equal(t, int64(40), started[0].Total)
	require.NotNil(t, started[0].Repo)
	assert.Equal(t, report.Repos[0].Repo, *started[0].Repo)
	require.NotEmpty(t, progress)
	last := int64(0)
	for _, p := range progress {
		assert.GreaterOrEqual(t, p.Done, last, "the count never goes down")
		assert.Equal(t, report.Repos[0].Repo, *p.Repo)
		last = p.Done
	}
	assert.Equal(
		t,
		doupcore.TaskProgress{ID: "lookup:0", Repo: started[0].Repo, Done: 40, Total: 40},
		progress[len(progress)-1],
	)
	require.Len(t, finished, 1)
	assert.NoError(t, finished[0].Err)
	assert.Equal(t, report.Repos[0].Repo, *finished[0].Repo)

	positions := map[string]int{}
	for i, e := range all {
		switch e.(type) {
		case doupcore.TaskStarted:
			positions["started"] = i
		case doupcore.UpdateAvailable:
			if _, ok := positions["first"]; !ok {
				positions["first"] = i
			}
		}
	}
	assert.Less(t, positions["started"], positions["first"], "the total is known before any lookup returns")
}

// Scenario: "No dependencies".
func TestNoLookupTaskWithoutDependencies(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{})
	events := &recorder{}

	requireSuccess(t, update(t, options(newWorld(), bot(r), tmp, events)))

	for _, name := range typeNames(events.all()) {
		assert.NotContains(t, name, "Task")
	}
}

// Scenario: "A lookup fails".
func TestAFailedLookupStillCounts(t *testing.T) {
	tmp := scratch(t)
	w := newWorld()
	r := newRemote(t, repoOptions{}, "a 1.0.0", "b 1.0.0")
	w.versions["a"] = &doupplugin.Versions{Next: "1.1.0"}
	w.lookupErr["b"] = errors.New("registry down")
	events := &recorder{}

	update(t, options(w, bot(r), tmp, events))

	_, progress, finished := taskEvents(events.all(), "lookup:0")
	require.NotEmpty(t, progress)
	assert.Equal(t, int64(2), progress[len(progress)-1].Done)
	require.Len(t, finished, 1)
	assert.NoError(t, finished[0].Err)
}

// Scenario: "Lookup cancelled".
func TestACancelledLookupStageEndsItsTaskAsCancelled(t *testing.T) {
	tmp := scratch(t)
	w := newWorld()
	r := newRemote(t, repoOptions{}, "a 1.0.0", "b 1.0.0", "c 1.0.0")
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	// The first lookup to return cancels the stage as it frees its slot, so the other two may be started by it.
	var once sync.Once
	w.beforeLookup = func(context.Context, string) error {
		once.Do(cancel)
		return nil
	}
	config := bot(r)
	config.Concurrency.PluginCalls = 1
	events := &recorder{}

	report := doupcore.Update(ctx, options(w, config, tmp, events))

	all := events.all()
	_, progress, finished := taskEvents(all, "lookup:0")
	require.Len(t, finished, 1)
	assert.ErrorIs(t, finished[0].Err, context.Canceled)
	for _, p := range progress {
		assert.Equal(t, int64(1), p.Done, "work cancelled before it starts isn't counted")
	}
	assert.ErrorIs(t, repoErr(t, report.Repos[0]), context.Canceled)
	finishedAt, repoEnd := -1, -1
	for i, e := range all {
		switch e.(type) {
		case doupcore.TaskFinished:
			finishedAt = i
		case doupcore.RepoFinished:
			repoEnd = i
		}
	}
	assert.Less(t, finishedAt, repoEnd)
}

// Scenario: "Denied plugin image".
func TestADeniedPluginImageIsReportedSafely(t *testing.T) {
	for _, observed := range []bool{true, false} {
		t.Run(fmt.Sprintf("observed=%t", observed), func(t *testing.T) {
			tmp := scratch(t)
			w := newWorld()
			w.loadErr["cargo"] = &doupsandbox.ImagePullError{
				Image: "ghcr.io/acme/ecosystem:1",
				Err:   fmt.Errorf("unauthorized: password=hunter2: %w", cerrdefs.ErrPermissionDenied),
			}
			r := newRemote(t, repoOptions{}, "serde 1.2.3")
			var events *recorder
			if observed {
				events = &recorder{}
			}

			report := update(t, options(w, bot(r), tmp, events))

			err := repoErr(t, report.Repos[0])
			assert.Equal(t, doupcore.StagePlugins, err.Stage)
			assert.Equal(t, "cargo", err.Plugin)
			assert.ErrorContains(t, err, "ghcr.io/acme/ecosystem:1")
			assert.ErrorContains(t, err, "access denied")
			assert.NotContains(t, err.Error(), "hunter2")
			var pullErr *doupsandbox.ImagePullError
			assert.False(t, errors.As(err, &pullErr), "no raw pull error is left in the chain")
			assert.NotContains(t, fmt.Sprintf("%#v", err.Err), "hunter2")
		})
	}
}
