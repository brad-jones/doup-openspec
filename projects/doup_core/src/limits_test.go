package src

import (
	"fmt"
	"slices"
	"testing"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dep is a cargo dependency at 1.0.0 with a next update to 1.1.0, & a latest update when latest isn't empty.
func dep(name string, latest ...string) DependencyState {
	d := DependencyState{
		Plugin: "cargo", Dependency: doupplugin.Dependency{Name: name, CurrentVersion: "1.0.0"},
		Versions: &doupplugin.Versions{Next: "1.1.0"},
	}
	if len(latest) > 0 {
		d.Versions.Latest = &latest[0]
	}
	return d
}

// deps are n dependencies, `dep00` to `dep<n-1>`, each with a next update.
func deps(n int) []DependencyState {
	out := make([]DependencyState, n)
	for i := range out {
		out[i] = dep(fmt.Sprintf("dep%02d", i))
	}
	return out
}

// openDoupPRs adds n open pull requests that stay open, as they are of an ecosystem plugin, `other`, that couldn't be
// loaded, so nothing says whether they are still wanted.
func openDoupPRs(s *RepoState, n int) {
	if !slices.Contains(s.Skipped, "other") {
		s.Skipped = append(s.Skipped, "other")
	}
	for i := range n {
		branch := fmt.Sprintf("doup/other/next/open%02d-1", i)
		s.OpenPRs = append(s.OpenPRs, openPR(int64(100+i), branch, "1", currentFingerprint))
		s.Branches[branch] = BranchState{Tip: "1"}
	}
}

// counts are how many of actions create, & are deferred.
func counts(actions []Action) (created, deferred int) {
	for _, a := range actions {
		switch {
		case a.Kind == ActionCreatePr:
			created++
		case a.Kind == ActionSkip && a.Reason.(SkipReason).Kind == SkipDeferred:
			deferred++
		}
	}
	return created, deferred
}

// deferredReasons are the reasons of every deferred update in actions.
func deferredReasons(actions []Action) []SkipReason {
	var out []SkipReason
	for _, a := range actions {
		if sk, ok := a.Reason.(SkipReason); ok && sk.Kind == SkipDeferred {
			out = append(out, sk)
		}
	}
	return out
}

// The scenarios of "New pull requests are kept within the limits".
func TestNewPullRequestsAreKeptWithinTheLimits(t *testing.T) {
	t.Run("Open limit", func(t *testing.T) {
		s := state(deps(5)...)
		s.Limits = Limits{MaxOpen: 10}
		openDoupPRs(s, 8)
		created, deferred := counts(reconcile(s))
		assert.Equal(t, 2, created)
		assert.Equal(t, 3, deferred)
	})

	t.Run("Hourly limit", func(t *testing.T) {
		s := state(deps(3)...)
		s.Limits, s.NewThisHour = Limits{MaxNewPerHour: 2}, 1
		created, deferred := counts(reconcile(s))
		assert.Equal(t, 1, created)
		assert.Equal(t, 2, deferred)
	})

	t.Run("Both limits", func(t *testing.T) {
		s := state(deps(3)...)
		s.Limits = Limits{MaxOpen: 10, MaxNewPerHour: 5}
		openDoupPRs(s, 9)
		created, deferred := counts(reconcile(s))
		assert.Equal(t, 1, created, "the tighter limit allows one")
		assert.Equal(t, 2, deferred)
	})

	t.Run("Limits off", func(t *testing.T) {
		s := state(deps(40)...)
		openDoupPRs(s, 30)
		s.NewThisHour = 30
		created, deferred := counts(reconcile(s))
		assert.Equal(t, 40, created)
		assert.Zero(t, deferred)
	})

	t.Run("Already over the limit", func(t *testing.T) {
		s := state(dep("anyhow"), dep("tokio"), serde("1.4.0"))
		s.Limits = Limits{MaxOpen: 5}
		openDoupPRs(s, 6)
		s.OpenPRs = append(s.OpenPRs, openPR(7, nextBranch(serde("1.4.0")), "1.3.0", currentFingerprint))
		actions := reconcile(s)
		created, deferred := counts(actions)
		assert.Zero(t, created)
		assert.Equal(t, 2, deferred)
		require.Contains(t, kinds(actions), ActionUpdatePr, "the pull request at an older version is still updated")
	})

	t.Run("Closing frees room", func(t *testing.T) {
		s := state(deps(3)...)
		s.Limits = Limits{MaxOpen: 10}
		openDoupPRs(s, 8)
		openDoupPRs2 := []doupplugin.PullRequest{
			openPR(200, "doup/cargo/next/gone1-1", "1", currentFingerprint),
			openPR(201, "doup/cargo/next/gone2-1", "1", currentFingerprint),
		}
		s.OpenPRs = append(s.OpenPRs, openDoupPRs2...)
		actions := reconcile(s)
		created, deferred := counts(actions)
		assert.Equal(t, 2, created)
		assert.Equal(t, 1, deferred)
		assert.Equal(t, 2, countKind(actions, ActionClosePr))
	})

	t.Run("Every open doup pull request counts", func(t *testing.T) {
		failed, pushed := dep("failed"), dep("pushed")
		s := state(dep("anyhow"), pushed)
		s.Failed = []DependencyState{failed}
		s.Limits = Limits{MaxOpen: 2}
		s.OpenPRs = append(s.OpenPRs, openPR(8, nextBranch(pushed), "1.1.0", currentFingerprint),
			openPR(9, nextBranch(failed), "1.1.0", currentFingerprint))
		s.Branches[nextBranch(pushed)] = BranchState{Tip: "1", Foreign: true}
		created, deferred := counts(reconcile(s))
		assert.Zero(t, created)
		assert.Equal(t, 1, deferred)
	})
}

func countKind(actions []Action, kind ActionKind) int {
	n := 0
	for _, a := range actions {
		if a.Kind == kind {
			n++
		}
	}
	return n
}

// Scenario: "First time" with the default limits, & that a zero RepoState has none.
func TestDefaultLimitsLeaveRoomForAFirstUpdate(t *testing.T) {
	s := state(dep("anyhow"))
	s.Limits = Limits{MaxOpen: 10}
	assert.Equal(t, []ActionKind{ActionCreatePr}, kinds(reconcile(s)))
}

// The scenarios of "Updates go in a fixed order".
func TestUpdatesGoInAFixedOrder(t *testing.T) {
	t.Run("Next first", func(t *testing.T) {
		s := state(dep("serde", "2.0.0"), dep("anyhow"), dep("tokio"))
		s.Dependencies[0].Versions.Next = "1.0.0" // serde only has its latest update.
		s.Limits = Limits{MaxOpen: 2}
		var created []string
		for _, a := range reconcile(s) {
			if a.Kind == ActionCreatePr {
				created = append(created, a.Update.Dependency.Name+" "+a.Update.Kind.String())
			}
		}
		assert.Equal(t, []string{"anyhow next", "tokio next"}, created)
	})

	t.Run("Same choice every time", func(t *testing.T) {
		s := state(dep("serde", "2.0.0"), dep("anyhow"), dep("tokio"))
		s.Limits = Limits{MaxOpen: 1}
		first, second := reconcile(s), reconcile(s)
		assert.Equal(t, first, second)
		created, _ := counts(first)
		assert.Equal(t, 1, created)
	})
}

// The scenarios of "A deferred update waits for a later run".
func TestDeferredUpdateWaitsForALaterRun(t *testing.T) {
	t.Run("Deferred reason", func(t *testing.T) {
		s := state(dep("anyhow"))
		s.Limits = Limits{MaxOpen: 10}
		openDoupPRs(s, 10)
		reasons := deferredReasons(reconcile(s))
		require.Len(t, reasons, 1)
		assert.Equal(t, SkipReason{Kind: SkipDeferred, Limit: DeferMaxOpen, Value: 10, Count: 10}, reasons[0])
		assert.Equal(t, "doup has 10 open pull requests, & `pull_requests.max_open` allows 10, so this update waits for "+
			"a later run. Merge or close some of them, or raise the limit.", reasons[0].String())
	})

	t.Run("Deferred after partial creates", func(t *testing.T) {
		s := state(deps(5)...)
		s.Limits = Limits{MaxOpen: 10}
		openDoupPRs(s, 8)
		reasons := deferredReasons(reconcile(s))
		require.Len(t, reasons, 3)
		for _, r := range reasons {
			assert.Equal(t, 10, r.Count)
			assert.Equal(t, 10, r.Value)
		}
	})

	t.Run("Over the limit reason", func(t *testing.T) {
		s := state(dep("anyhow"))
		s.Limits = Limits{MaxOpen: 5}
		openDoupPRs(s, 7)
		reasons := deferredReasons(reconcile(s))
		require.Len(t, reasons, 1)
		assert.Contains(t, reasons[0].String(), "doup has 7 open pull requests, & `pull_requests.max_open` allows 5")
	})

	t.Run("One pull request", func(t *testing.T) {
		assert.Contains(t, SkipReason{Kind: SkipDeferred, Limit: DeferMaxOpen, Value: 1, Count: 1}.String(),
			"doup has 1 open pull request, & `pull_requests.max_open` allows 1")
		assert.Contains(t, SkipReason{Kind: SkipDeferred, Limit: DeferMaxNewPerHour, Value: 1, Count: 1}.String(),
			"doup has opened 1 pull request this hour")
	})

	t.Run("Hourly reason", func(t *testing.T) {
		s := state(dep("anyhow"))
		s.Limits, s.NewThisHour = Limits{MaxNewPerHour: 2}, 2
		reasons := deferredReasons(reconcile(s))
		require.Len(t, reasons, 1)
		assert.Equal(t, SkipReason{Kind: SkipDeferred, Limit: DeferMaxNewPerHour, Value: 2, Count: 2}, reasons[0])
		assert.Equal(t, "doup has opened 2 pull requests this hour, & `pull_requests.max_new_per_hour` allows 2, so "+
			"this update waits for a later run. It goes out in a later hour, or raise the limit.", reasons[0].String())
	})

	t.Run("Both full", func(t *testing.T) {
		s := state(dep("anyhow"))
		s.Limits, s.NewThisHour = Limits{MaxOpen: 10, MaxNewPerHour: 2}, 2
		openDoupPRs(s, 10)
		reasons := deferredReasons(reconcile(s))
		require.Len(t, reasons, 1)
		assert.Equal(t, DeferMaxOpen, reasons[0].Limit)
	})

	t.Run("Branch kept", func(t *testing.T) {
		d := dep("anyhow")
		s := state(d)
		s.Limits = Limits{MaxOpen: 1}
		openDoupPRs(s, 1)
		s.Branches[nextBranch(d)] = BranchState{Tip: "abc"}
		actions := reconcile(s)
		assert.Zero(t, countKind(actions, ActionDeleteBranch))
		require.Len(t, deferredReasons(actions), 1)
	})

	t.Run("Room on a later run", func(t *testing.T) {
		s := state(dep("anyhow"))
		s.Limits = Limits{MaxOpen: 1}
		openDoupPRs(s, 1)
		_, deferred := counts(reconcile(s))
		require.Equal(t, 1, deferred)
		s.OpenPRs = nil // The open pull request merged since.
		created, _ := counts(reconcile(s))
		assert.Equal(t, 1, created)
	})

	t.Run("Paired update deferred", func(t *testing.T) {
		d := serde("1.4.0", "2.0.0")
		s := state(d)
		s.Limits = Limits{MaxOpen: 1}
		actions := reconcile(s)
		require.Equal(t, []ActionKind{ActionCreatePr, ActionSkip}, kinds(actions))
		assert.Nil(t, actions[0].Update.OtherPR, "the next pull request links to no latest one")
		assert.Equal(t, SkipDeferred, actions[1].Reason.(SkipReason).Kind)
	})
}
