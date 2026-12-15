package src

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepoSuccess(t *testing.T) {
	ok := &RepoReport{Actions: []ActionResult{
		{Outcome: Outcome{Kind: OutcomeDone}},
		{Outcome: Outcome{Kind: OutcomeSkipped}},
		{Outcome: Outcome{Kind: OutcomePlanned}},
		{Outcome: Outcome{Kind: OutcomeNotAttempted}},
	}}
	assert.True(t, ok.Success())
	assert.False(t, (&RepoReport{Err: &RepoError{}}).Success())
	assert.False(t, (&RepoReport{DependencyErrors: []*DependencyError{{}}}).Success())
	assert.False(t, (&RepoReport{Actions: []ActionResult{{Outcome: Outcome{Kind: OutcomeFailed}}}}).Success())
}

// Scenario: "One failed action".
func TestRunSuccessListsFailedRepos(t *testing.T) {
	failed := &RepoReport{Repo: RepoID{Index: 1}, Actions: []ActionResult{{Outcome: Outcome{Kind: OutcomeFailed}}}}
	report := &UpdateReport{Repos: []*RepoReport{{}, failed}}
	assert.False(t, report.Success())
	assert.Equal(t, []*RepoReport{failed}, report.FailedRepos())
	assert.True(t, (&UpdateReport{Repos: []*RepoReport{{}}}).Success())
}

// Scenario: "Clone error chain".
func TestErrorsDescribeTheirContextAndKeepTheirCause(t *testing.T) {
	cause := &doupgit.RepositoryNotFoundError{URL: doupgit.RedactURL("https://user:secret@github.com/acme/app.git")}
	err := error(&RepoError{Stage: StageClone, Err: cause})
	assert.Contains(t, err.Error(), "failed to clone the repo: ")
	assert.NotContains(t, err.Error(), "secret")
	var notFound *doupgit.RepositoryNotFoundError
	require.ErrorAs(t, err, &notFound)

	plugin := &RepoError{Stage: StageDiscover, Plugin: "cargo", Err: errors.New("boom")}
	assert.Equal(t, `failed to discover the repo's dependencies, with plugin "cargo": boom`, plugin.Error())

	dep := &DependencyError{Plugin: "cargo", Dependency: "serde", Err: errors.New("boom")}
	assert.Equal(t, `failed to look up the versions of "serde", with plugin "cargo": boom`, dep.Error())

	action := &ActionError{Action: "create PR: x", Op: OpPush, Err: ErrNothingChanged}
	assert.Equal(t, "failed to push the branch (create PR: x): applying the update changed nothing", action.Error())
	assert.ErrorIs(t, action, ErrNothingChanged)
}

func TestACancelledStageIsTheContextsError(t *testing.T) {
	err := error(&RepoError{Stage: StageExecute, Err: fmt.Errorf("stopped: %w", context.Canceled)})
	assert.ErrorIs(t, err, context.Canceled)
}

func TestTheObserverIsNeverCalledConcurrently(t *testing.T) {
	var inside, calls atomic.Int32
	o := newObserver(func(Event) {
		if inside.Add(1) != 1 {
			t.Error("called concurrently")
		}
		calls.Add(1)
		inside.Add(-1)
	})
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			for range 20 {
				o.emit(RunStarted{})
			}
		})
	}
	wg.Wait()
	assert.Equal(t, int32(1000), calls.Load())
}

func TestANilObserverIgnoresEvents(t *testing.T) {
	newObserver(nil).emit(RunStarted{})
	var o *observer
	o.emit(RunStarted{})
}

func TestStagesAreInPipelineOrder(t *testing.T) {
	assert.Equal(t, []string{"clone", "config", "plugins", "discover", "lookup", "observe", "reconcile", "execute"},
		[]string{
			StageClone.String(), StageConfig.String(), StagePlugins.String(), StageDiscover.String(),
			StageLookup.String(), StageObserve.String(), StageReconcile.String(), StageExecute.String(),
		})
}
