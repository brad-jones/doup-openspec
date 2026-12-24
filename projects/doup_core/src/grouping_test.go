package src

import (
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	golangXRule = rule("golang-x", &doupconfig.DependencyMatch{Names: []string{"golang.org/x/*"}})
	rustNext    = rule("rust", &doupconfig.DependencyMatch{Names: []string{"serde"}, Kinds: []string{"next"}})
)

// groupState is a RepoState with the current fingerprint for cargo & go, & rules.
func groupState(rules []doupconfig.DependencyRule, deps ...DependencyState) *RepoState {
	s := state(deps...)
	s.Fingerprints["go"] = currentFingerprint
	s.Rules = rules
	return s
}

func golangX(next ...string) []DependencyState {
	names := []string{"golang.org/x/net", "golang.org/x/text"}
	out := make([]DependencyState, len(next))
	for i, v := range next {
		out[i] = depOf("go", names[i], "v0.1.0", v)
	}
	return out
}

// plannedGroup is the grouped update of state's rules of kind for group.
func plannedGroup(t *testing.T, s *RepoState, group string, kind UpdateKind) PlannedUpdate {
	t.Helper()
	for _, u := range planUpdates(s.Dependencies, s.Rules).Grouped {
		if u.Group == group && u.Kind == kind {
			return u
		}
	}
	require.Failf(t, "no grouped update", "%s %s", group, kind)
	return PlannedUpdate{}
}

func actionOn(t *testing.T, actions []Action, branch string, kind ActionKind) Action {
	t.Helper()
	for _, a := range actions {
		if a.Branch == branch && a.Kind == kind {
			return a
		}
	}
	require.Failf(t, "no action", "%s on %s in %v", kind, branch, describeAll(actions))
	return Action{}
}

func describeAll(actions []Action) []string {
	out := make([]string, len(actions))
	for i, a := range actions {
		out[i] = a.Describe()
	}
	return out
}

func groupFP(plugins ...string) Fingerprint {
	return groupFingerprint(map[string]Fingerprint{"cargo": currentFingerprint, "go": currentFingerprint}, plugins)
}

// Scenarios of "Grouped updates are reconciled like a dependency's".
func TestReconcileGroupedUpdates(t *testing.T) {
	rules := []doupconfig.DependencyRule{golangXRule}
	branch := groupBranchOf("golang-x", Next)

	t.Run("New group", func(t *testing.T) {
		s := groupState(rules, golangX("v0.2.0", "v0.3.0")...)
		s.Limits = Limits{MaxOpen: 1}
		actions := reconcile(s)
		require.Len(t, actions, 1)
		assert.Equal(t, ActionCreatePr, actions[0].Kind)
		assert.Equal(t, branch, actions[0].Branch)
		assert.Equal(t, CreateReason{Group: true}, actions[0].Reason)
		assert.Equal(t, "No pull request proposes these updates yet.", actions[0].Reason.String())
	})

	t.Run("Declined group", func(t *testing.T) {
		s := groupState(rules, golangX("v0.2.0", "v0.3.0")...)
		u := plannedGroup(t, s, "golang-x", Next)
		s.ClosedPRs = []doupplugin.PullRequest{{Number: 7, HeadBranch: branch, Version: u.To}}
		a := actionOn(t, reconcile(s), branch, ActionSkip)
		assert.Equal(t, SkipReason{Kind: SkipClosed, Number: 7, Group: true}, a.Reason)
		assert.Equal(t, "Pull request #7, which proposed these updates, was closed without being merged, so doup "+
			"won't propose them again until one of them changes.", a.Reason.String())
	})

	t.Run("Declined, then a version changes", func(t *testing.T) {
		old := groupState(rules, golangX("v0.2.0", "v0.3.0")...)
		s := groupState(rules, golangX("v0.2.0", "v0.4.0")...)
		s.ClosedPRs = []doupplugin.PullRequest{
			{Number: 7, HeadBranch: branch, Version: plannedGroup(t, old, "golang-x", Next).To},
		}
		a := actionOn(t, reconcile(s), branch, ActionCreatePr)
		assert.Equal(t, CreateReason{Group: true, Closed: []ClosedPR{{Number: 7, Version: s.ClosedPRs[0].Version}}},
			a.Reason)
		assert.Equal(t, "Pull request #7, which proposed an earlier set of these updates, was closed without being "+
			"merged, but the updates have changed since, so doup proposes them.", a.Reason.String())
	})

	t.Run("A decline doesn't carry into a group", func(t *testing.T) {
		d := serde("1.4.0")
		s := groupState([]doupconfig.DependencyRule{rustNext}, d)
		s.ClosedPRs = []doupplugin.PullRequest{{Number: 7, HeadBranch: nextBranch(d), Version: "1.4.0"}}
		actionOn(t, reconcile(s), groupBranchOf("rust", Next), ActionCreatePr)
	})

	t.Run("Someone pushed", func(t *testing.T) {
		s := groupState(rules, golangX("v0.2.0")...)
		s.OpenPRs = []doupplugin.PullRequest{openPR(3, branch, "x", groupFP("go"))}
		s.Branches[branch] = BranchState{Tip: "1", Foreign: true}
		actions := reconcile(s)
		a := actionOn(t, actions, branch, ActionSkip)
		assert.Equal(t, SkipReason{Kind: SkipForeign, Number: 3, Group: true}, a.Reason)
		assert.Len(t, actions, 1, "the branch is kept")
	})

	t.Run("Up to date", func(t *testing.T) {
		s := groupState(rules, golangX("v0.2.0")...)
		u := plannedGroup(t, s, "golang-x", Next)
		s.OpenPRs = []doupplugin.PullRequest{openPR(3, branch, u.To, groupFP("go"))}
		s.Branches[branch] = BranchState{Tip: "1"}
		assert.Equal(t, SkipReason{Kind: SkipUpToDate, Number: 3, Group: true},
			actionOn(t, reconcile(s), branch, ActionSkip).Reason)
	})
}

// Scenario: "Update joined", of "A grouped pull request is rebuilt when its updates change".
func TestReconcileRebuildsAGroupWhoseUpdatesChanged(t *testing.T) {
	types := []doupconfig.DependencyRule{rule("types", &doupconfig.DependencyMatch{Names: []string{"@types/*"}})}
	branch := groupBranchOf("types", Next)
	before := groupState(types, depOf("cargo", "@types/node", "1", "2"))
	s := groupState(types, depOf("cargo", "@types/node", "1", "2"), depOf("cargo", "@types/react", "1", "2"))
	s.OpenPRs = []doupplugin.PullRequest{
		openPR(3, branch, plannedGroup(t, before, "types", Next).To, groupFP("cargo")),
	}
	a := actionOn(t, reconcile(s), branch, ActionUpdatePr)
	reason, ok := a.Reason.(UpdateReason)
	require.True(t, ok)
	assert.Equal(t, UpdateGroupChanged, reason.Kind)
	assert.True(t, reason.Group)
	assert.Equal(t, "The updates pull request #3 groups changed, so it is rebuilt with them.", reason.String())
	assert.Len(t, a.Update.Members, 2)
}

// Scenario: "One of a group's plugins changed".
func TestReconcileRebuildsAGroupWhenOneOfItsPluginsChanged(t *testing.T) {
	all := []doupconfig.DependencyRule{rule("all", nil)}
	s := groupState(all, depOf("cargo", "serde", "1", "2"), depOf("go", "golang.org/x/net", "1", "2"))
	u := plannedGroup(t, s, "all", Next)
	s.OpenPRs = []doupplugin.PullRequest{openPR(3, u.Branch, u.To, groupFP("cargo", "go"))}
	s.Fingerprints["go"] = NewFingerprint(digestA, nil, digestB, nil)
	reason, ok := actionOn(t, reconcile(s), u.Branch, ActionUpdatePr).Reason.(UpdateReason)
	require.True(t, ok)
	assert.Equal(t, UpdateDoupChanged, reason.Kind)
	assert.Equal(t, []DoupChange{ChangeEcosystem}, reason.Changes)
	assert.Contains(t, reason.String(), "an ecosystem plugin changed")
}

// Scenario: "Next update grouped".
func TestReconcileGroupsOnlyTheKindARuleMatches(t *testing.T) {
	d := serde("1.4.0", "2.0.0")
	actions := reconcile(groupState([]doupconfig.DependencyRule{rustNext}, d))
	require.Len(t, actions, 2)
	assert.Equal(t, groupBranchOf("rust", Next), actions[0].Branch)
	assert.Equal(t, "serde", actions[0].Update.Members[0].Dependency.Name)
	assert.Equal(t, latestBranch(d), actions[1].Branch)
}

func TestGroupFingerprint(t *testing.T) {
	fps := map[string]Fingerprint{
		"cargo": NewFingerprint(digestA, nil, digestA, nil), "go": NewFingerprint(digestA, nil, digestB, nil),
	}
	f := groupFingerprint(fps, []string{"go", "cargo"})
	assert.Equal(t, f, groupFingerprint(fps, []string{"cargo", "go", "go"}), "stable for the same plugins")
	assert.Equal(t, fps["go"].Platform, f.Platform)
	assert.Equal(t, HostRevision, f.Host)
	assert.Empty(t, f.ChangesSince(f.String()))

	fps["go"] = NewFingerprint(digestA, nil, digestA, nil)
	assert.Equal(
		t,
		[]DoupChange{ChangeEcosystem},
		groupFingerprint(fps, []string{"cargo", "go"}).ChangesSince(f.String()),
	)
	fps["go"] = NewFingerprint(digestA, nil, digestB, map[string]any{"a": 1})
	assert.Equal(t, []DoupChange{ChangeEcosystemWith},
		groupFingerprint(fps, []string{"cargo", "go"}).ChangesSince(f.String()))
	assert.NotEqual(t, f, groupFingerprint(fps, []string{"cargo"}), "the plugins are part of it")
}

func TestGroupedReasonsRender(t *testing.T) {
	assert.Equal(t, "The group's other pull request changed, so pull request #4 is rebuilt to update its link to it.",
		UpdateReason{Kind: UpdatePairChanged, Number: 4, Group: true}.String())
	assert.Equal(t, "The dependency's other pull request changed, so pull request #4 is rebuilt to update its link "+
		"to it.", UpdateReason{Kind: UpdatePairChanged, Number: 4}.String())
	assert.Equal(t, "Pull request #4 was built by a different doup (the ecosystem plugin changed), so it is rebuilt "+
		"to pick up doup's changes.", UpdateReason{
		Kind: UpdateDoupChanged, Number: 4,
		Changes: []DoupChange{ChangeEcosystem},
	}.String(), "an ungrouped pull request's sentence is unchanged")
	assert.Equal(t, "the ecosystem plugin's config changed", ChangeEcosystemWith.String())
}

// Scenario: "Groups first", of "Updates go in a fixed order".
func TestLimitsChooseGroupsFirst(t *testing.T) {
	types := []doupconfig.DependencyRule{rule("types", &doupconfig.DependencyMatch{Names: []string{"@types/*"}})}
	s := groupState(types, depOf("cargo", "anyhow", "1", "2"), depOf("cargo", "@types/a", "1", "2"),
		depOf("cargo", "@types/b", "1", "2"))
	s.Limits = Limits{MaxOpen: 1}
	actions := reconcile(s)
	require.Len(t, actions, 2)
	assert.Equal(t, ActionCreatePr, actionOn(t, actions, groupBranchOf("types", Next), ActionCreatePr).Kind)
	deferred := actionOn(t, actions, nextBranch(depOf("cargo", "anyhow", "1", "2")), ActionSkip)
	assert.Equal(t, SkipDeferred, deferred.Reason.(SkipReason).Kind)
}

// Scenarios of "Unclaimed pull requests are closed".
func TestReconcileClosesPullRequestsGroupingMakesUnneeded(t *testing.T) {
	t.Run("Moved into a group", func(t *testing.T) {
		d := serde("1.4.0")
		s := groupState([]doupconfig.DependencyRule{rustNext}, d)
		s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint)}
		s.Branches[nextBranch(d)] = BranchState{Tip: "1"}
		actions := reconcile(s)
		closing := actionOn(t, actions, nextBranch(d), ActionClosePr)
		assert.Equal(t, CloseReason{Kind: CloseGrouped, Group: "rust", groupBranch: groupBranchOf("rust", Next)},
			closing.Reason)
		assert.Equal(t, "A dependency rule now puts this update in the group `rust`, so it is proposed by that "+
			"group's pull request instead.", closing.Reason.String())
		actionOn(t, actions, nextBranch(d), ActionDeleteBranch)
		actionOn(t, actions, groupBranchOf("rust", Next), ActionCreatePr)
	})

	t.Run("Group with nothing to update", func(t *testing.T) {
		types := []doupconfig.DependencyRule{rule("types", &doupconfig.DependencyMatch{Names: []string{"@types/*"}})}
		branch := groupBranchOf("types", Next)
		s := groupState(types, depOf("cargo", "@types/node", "1", ""))
		s.OpenPRs = []doupplugin.PullRequest{openPR(5, branch, "group-x", groupFP("cargo"))}
		closing := actionOn(t, reconcile(s), branch, ActionClosePr)
		assert.Equal(t, CloseReason{Kind: CloseGroupEmpty}, closing.Reason)
		assert.Contains(t, closing.Reason.String(), "The group has no updates of this kind any more")
	})

	t.Run("Group no longer made", func(t *testing.T) {
		branch := groupBranchOf("types", Next)
		s := groupState(nil, depOf("cargo", "@types/node", "1", "2"))
		s.OpenPRs = []doupplugin.PullRequest{openPR(5, branch, "group-x", groupFP("cargo"))}
		closing := actionOn(t, reconcile(s), branch, ActionClosePr)
		assert.Equal(t, CloseReason{Kind: CloseGroupGone}, closing.Reason)
		assert.Equal(t, "No dependency rule makes this group any more, so this pull request isn't needed any more.",
			closing.Reason.String())
	})

	t.Run("A plugin named group", func(t *testing.T) {
		branch := "doup/group/next/gone-12345678"
		s := groupState(nil)
		s.Fingerprints["group"] = currentFingerprint
		s.OpenPRs = []doupplugin.PullRequest{openPR(5, branch, "1", currentFingerprint)}
		assert.Equal(t, CloseReason{Kind: CloseNoLongerUsed}, actionOn(t, reconcile(s), branch, ActionClosePr).Reason)
	})
}

// Scenarios of "A failed lookup protects its dependency", "A group is held back while a plugin it could match is
// skipped" & "A held back group says why".
func TestReconcileHoldsBackGroups(t *testing.T) {
	branch := groupBranchOf("golang-x", Next)

	t.Run("Lookup of a group's dependency failed", func(t *testing.T) {
		deps := golangX("v0.2.0", "v0.3.0")
		s := groupState([]doupconfig.DependencyRule{golangXRule}, deps[1])
		s.Failed = []DependencyState{deps[0]}
		s.OpenPRs = []doupplugin.PullRequest{openPR(3, branch, "group-old", groupFP("go"))}
		s.Branches[branch] = BranchState{Tip: "1"}
		actions := reconcile(s)
		require.Len(t, actions, 1, "no close, rebuild or delete")
		a := actions[0]
		assert.Equal(t, ActionSkip, a.Kind)
		assert.Equal(t, SkipReason{Kind: SkipHeldBack, Number: 3, Group: true, HeldBackDependency: "golang.org/x/net"},
			a.Reason)
		assert.Equal(t, "The versions of `golang.org/x/net` couldn't be looked up, so this group is left as it is "+
			"until its versions can be looked up.", a.Reason.String())
	})

	t.Run("Lookup failed with no update left", func(t *testing.T) {
		s := groupState([]doupconfig.DependencyRule{golangXRule})
		s.Failed = golangX("v0.2.0")
		s.OpenPRs = []doupplugin.PullRequest{openPR(3, branch, "group-old", groupFP("go"))}
		s.Branches[branch] = BranchState{Tip: "1"}
		assert.Empty(t, reconcile(s))
	})

	t.Run("doup's ecosystem skipped", func(t *testing.T) {
		all := rule("all", &doupconfig.DependencyMatch{Kinds: []string{"next"}})
		allBranch := groupBranchOf("all", Next)
		s := groupState([]doupconfig.DependencyRule{all}, depOf("go", "a", "1", "2"))
		s.Skipped = []string{"doup"}
		s.OpenPRs = []doupplugin.PullRequest{openPR(3, allBranch, "group-old", groupFP("go"))}
		s.Branches[allBranch] = BranchState{Tip: "1"}
		actions := reconcile(s)
		require.Len(t, actions, 1)
		assert.Equal(t, SkipReason{Kind: SkipHeldBack, Number: 3, Group: true, HeldBackPlugin: "doup"}, actions[0].Reason)
		assert.Equal(t, "The ecosystem plugin `doup` couldn't be loaded & was skipped, so this group is left as it is "+
			"until the plugin can be loaded. Run `doup lock` if its image isn't locked.", actions[0].Reason.String())
	})

	t.Run("Plugin the rule can't match", func(t *testing.T) {
		goOnly := rule("golang-x", &doupconfig.DependencyMatch{Ecosystems: []string{"go"}})
		s := groupState([]doupconfig.DependencyRule{goOnly}, golangX("v0.2.0")...)
		s.Skipped = []string{"doup"}
		actionOn(t, reconcile(s), branch, ActionCreatePr)
	})

	t.Run("Moved into a held back group", func(t *testing.T) {
		rust := rule("rust", &doupconfig.DependencyMatch{Names: []string{"serde", "tokio"}, Kinds: []string{"next"}})
		d := serde("1.4.0")
		s := groupState([]doupconfig.DependencyRule{rust}, d)
		s.Failed = []DependencyState{depOf("cargo", "tokio", "1", "")}
		s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint)}
		s.Branches[nextBranch(d)] = BranchState{Tip: "1"}
		actions := reconcile(s)
		require.Len(t, actions, 1, "the dependency's own pull request isn't closed & its branch is kept")
		assert.Equal(t, SkipHeldBack, actions[0].Reason.(SkipReason).Kind)
	})
}

// Scenarios of "A group's pull requests link to each other" & "Latest alone, next grouped", as reconciled actions.
func TestReconcileLinksGroupedPairs(t *testing.T) {
	rules := []doupconfig.DependencyRule{golangXRule}
	next, latest := groupBranchOf("golang-x", Next), groupBranchOf("golang-x", Latest)
	deps := []DependencyState{depOf("go", "golang.org/x/net", "v0.1.0", "v0.2.0", "v1.0.0")}

	t.Run("Group's pair", func(t *testing.T) {
		actions := reconcile(groupState(rules, deps...))
		require.Len(t, actions, 2)
		assert.Equal(t, next, actions[0].Branch)
		assert.Equal(t, latest, actions[1].Branch)
		assert.Nil(t, actions[0].Update.OtherPR, "linked once both exist, when executed")
	})

	t.Run("Group's other merged", func(t *testing.T) {
		s := groupState(rules, depOf("go", "golang.org/x/net", "v0.2.0", "v1.0.0"))
		u := plannedGroup(t, s, "golang-x", Next)
		s.OpenPRs = []doupplugin.PullRequest{openPR(4, next, u.To, groupFP("go").WithPair(3))}
		a := actionOn(t, reconcile(s), next, ActionUpdatePr)
		assert.Equal(t, UpdatePairChanged, a.Reason.(UpdateReason).Kind)
		assert.Contains(t, a.Reason.String(), "The group's other pull request changed")
	})

	t.Run("Latest alone, next grouped", func(t *testing.T) {
		s := groupState([]doupconfig.DependencyRule{rustNext}, serde("1.4.0", "2.0.0"))
		group := plannedGroup(t, s, "rust", Next)
		s.OpenPRs = []doupplugin.PullRequest{
			openPR(8, group.Branch, group.To, groupFP("cargo")),
			openPR(9, latestBranch(serde("")), "2.0.0", currentFingerprint.WithPair(8)),
		}
		actions := reconcile(s)
		lone := actionOn(t, actions, latestBranch(serde("")), ActionSkip)
		require.NotNil(t, lone.Update.OtherPR)
		assert.Equal(t, int64(8), lone.Update.OtherPR.Number, "the lone update links to the group's pull request")
		assert.Equal(t, SkipUpToDate, lone.Reason.(SkipReason).Kind)
	})

	t.Run("Lone update's group recreated", func(t *testing.T) {
		s := groupState([]doupconfig.DependencyRule{rustNext}, serde("1.4.0", "2.0.0"))
		group := plannedGroup(t, s, "rust", Next)
		s.OpenPRs = []doupplugin.PullRequest{
			openPR(12, group.Branch, group.To, groupFP("cargo")),
			openPR(9, latestBranch(serde("")), "2.0.0", currentFingerprint.WithPair(8)),
		}
		lone := actionOn(t, reconcile(s), latestBranch(serde("")), ActionUpdatePr)
		assert.Equal(t, UpdatePairChanged, lone.Reason.(UpdateReason).Kind)
		assert.Equal(t, int64(12), lone.Update.OtherPR.Number)
	})
}
