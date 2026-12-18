package src

import (
	"testing"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	digestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	digestB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func ptr[T any](v T) *T { return &v }

func serde(next string, latest ...string) DependencyState {
	d := DependencyState{Plugin: "cargo", Dependency: doupplugin.Dependency{Name: "serde", CurrentVersion: "1.2.3"}}
	if next != "" {
		d.Versions = &doupplugin.Versions{Next: next}
		if len(latest) > 0 {
			d.Versions.Latest = &latest[0]
		}
	}
	return d
}

var currentFingerprint = NewFingerprint(digestA, nil, digestA, nil)

// state is a RepoState with the current fingerprint for cargo.
func state(deps ...DependencyState) *RepoState {
	return &RepoState{
		Dependencies: deps, Branches: map[string]BranchState{},
		Fingerprints: map[string]Fingerprint{"cargo": currentFingerprint},
	}
}

func nextBranch(d DependencyState) string   { return branchOf(d.Plugin, &d.Dependency, Next) }
func latestBranch(d DependencyState) string { return branchOf(d.Plugin, &d.Dependency, Latest) }

func openPR(number int64, branch, version string, fingerprint Fingerprint) doupplugin.PullRequest {
	return doupplugin.PullRequest{
		Number: number, HeadBranch: branch, BaseBranch: "main", Version: version, Fingerprint: fingerprint.String(),
	}
}

func kinds(actions []Action) []ActionKind {
	out := make([]ActionKind, len(actions))
	for i, a := range actions {
		out[i] = a.Kind
	}
	return out
}

// Scenario: "Deterministic".
func TestReconcileIsDeterministic(t *testing.T) {
	tokio := DependencyState{
		Plugin: "cargo", Dependency: doupplugin.Dependency{Name: "tokio", CurrentVersion: "1.0.0"},
		Versions: &doupplugin.Versions{Next: "1.1.0"},
	}
	s := state(tokio, serde("1.4.0", "2.0.0"))
	s.OpenPRs = []doupplugin.PullRequest{
		openPR(9, "doup/x/next/gone-1", "1", currentFingerprint),
		openPR(3, "doup/x/next/old-1", "1", currentFingerprint),
	}
	s.Branches["doup/z"] = BranchState{Tip: "1"}
	s.Branches["doup/a"] = BranchState{Tip: "2"}

	first, second := reconcile(s), reconcile(s)
	assert.Equal(t, first, second)
	require.Len(t, first, 7)
	assert.Equal(t, "serde", first[0].Update.Dependency.Name, "dependencies in name order")
	assert.Equal(t, Next, first[0].Update.Kind)
	assert.Equal(t, Latest, first[1].Update.Kind)
	assert.Equal(t, "tokio", first[2].Update.Dependency.Name)
	assert.Equal(t, int64(3), first[3].PullRequest.Number, "closes by number")
	assert.Equal(t, int64(9), first[4].PullRequest.Number)
	assert.Equal(t, "doup/a", first[5].Branch, "deletes by name")
	assert.Equal(t, "doup/z", first[6].Branch)
}

// Scenario: "Next & latest".
func TestNextAndLatest(t *testing.T) {
	d := serde("1.4.0", "2.0.0")
	actions := reconcile(state(d))
	require.Len(t, actions, 2)
	assert.Equal(t, []ActionKind{ActionCreatePr, ActionCreatePr}, kinds(actions))
	assert.Equal(t, "1.4.0", actions[0].Update.To)
	assert.Equal(t, nextBranch(d), actions[0].Branch)
	assert.Regexp(t, `^doup/cargo/next/serde-[0-9a-f]{8}$`, actions[0].Branch)
	assert.Equal(t, "2.0.0", actions[0].Update.Other)
	assert.Equal(t, "2.0.0", actions[1].Update.To)
	assert.Regexp(t, `^doup/cargo/latest/serde-[0-9a-f]{8}$`, actions[1].Branch)
	assert.Equal(t, "1.4.0", actions[1].Update.Other)
}

// Scenario: "No latest".
func TestNoLatest(t *testing.T) {
	actions := reconcile(state(serde("1.4.0")))
	require.Len(t, actions, 1)
	assert.Equal(t, Next, actions[0].Update.Kind)
	assert.Empty(t, actions[0].Update.Other)
}

func TestLatestEqualToNextOrCurrentIsDropped(t *testing.T) {
	assert.Len(t, reconcile(state(serde("1.4.0", "1.4.0"))), 1)
	only := reconcile(state(serde("1.2.3", "2.0.0")))
	require.Len(t, only, 1, "next is the current version")
	assert.Equal(t, Latest, only[0].Update.Kind)
}

// Scenario: "Up to date".
func TestUpToDate(t *testing.T) {
	assert.Empty(t, reconcile(state(serde(""))))
}

// Scenario: "Maintainer pushed a fix".
func TestForeignBranchIsSkippedAndKept(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "abc", Foreign: true}
	s.OpenPRs = []doupplugin.PullRequest{openPR(4, nextBranch(d), "1.3.0", currentFingerprint)}

	actions := reconcile(s)
	require.Len(t, actions, 1)
	assert.Equal(t, ActionSkip, actions[0].Kind)
	assert.Equal(t, SkipReason{Kind: SkipForeign, Number: 4}, actions[0].Reason)
	assert.Contains(t, actions[0].Reason.String(), "Someone other than doup has pushed")
}

// Scenario: "Unrelated histories".
func TestUncomparableBranchIsSkippedAndKept(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "abc", Foreign: true, Uncomparable: true}

	actions := reconcile(s)
	require.Len(t, actions, 1)
	assert.Equal(t, ActionSkip, actions[0].Kind)
	assert.Contains(t, actions[0].Reason.String(), "can't tell who")
}

func TestForeignBranchWithoutAnUpdateIsNeverDeleted(t *testing.T) {
	s := state()
	s.Branches["doup/cargo/next/gone-12345678"] = BranchState{Tip: "abc", Foreign: true}
	assert.Empty(t, reconcile(s))
}

// Scenario: "First time".
func TestFirstTime(t *testing.T) {
	actions := reconcile(state(serde("1.4.0")))
	require.Len(t, actions, 1)
	assert.Equal(t, ActionCreatePr, actions[0].Kind)
	assert.Empty(t, actions[0].Lease)
	assert.Equal(t, CreateReason{}, actions[0].Reason)
}

// Scenario: "Closed at an older version".
func TestClosedAtAnOlderVersion(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.ClosedPRs = []doupplugin.PullRequest{{Number: 2, HeadBranch: nextBranch(d), Version: "1.3.0"}}

	actions := reconcile(s)
	require.Len(t, actions, 1)
	assert.Equal(t, ActionCreatePr, actions[0].Kind)
	assert.Equal(t, CreateReason{Closed: []ClosedPR{{Number: 2, Version: "1.3.0"}}}, actions[0].Reason)
}

func TestCreateLeasesAnExistingBranch(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "abc"}
	actions := reconcile(s)
	require.Len(t, actions, 1)
	assert.Equal(t, ActionCreatePr, actions[0].Kind)
	assert.Equal(t, "abc", actions[0].Lease)
}

// Scenario: "Declined version".
func TestDeclinedVersion(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "abc"}
	s.ClosedPRs = []doupplugin.PullRequest{{Number: 7, HeadBranch: nextBranch(d), Version: "1.4.0"}}

	actions := reconcile(s)
	require.Len(t, actions, 2)
	assert.Equal(t, ActionSkip, actions[0].Kind)
	assert.Equal(t, SkipReason{Kind: SkipClosed, Number: 7}, actions[0].Reason)
	assert.Equal(t, "Pull request #7, which proposed this version, was closed without being merged, so doup won't "+
		"propose it again.", actions[0].Reason.String())
	assert.Equal(t, ActionDeleteBranch, actions[1].Kind, "the declined pull request's branch")
	assert.Equal(t, DeleteReason{Kind: DeleteClosed, Number: 7}, actions[1].Reason)
}

// Scenario: "New version".
func TestNewVersion(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "abc"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.3.0", currentFingerprint)}

	actions := reconcile(s)
	require.Len(t, actions, 1)
	assert.Equal(t, ActionUpdatePr, actions[0].Kind)
	assert.Equal(t, "abc", actions[0].Lease)
	assert.Equal(t, UpdateReason{Kind: UpdateNewVersion, Number: 5, From: "1.3.0", To: "1.4.0"}, actions[0].Reason)
	assert.Contains(t, actions[0].Reason.String(), "a newer version, 1.4.0, is available")
}

// Scenario: "doup changed".
func TestDoupChanged(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "abc"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", NewFingerprint(digestA, nil, digestB, nil))}

	actions := reconcile(s)
	require.Len(t, actions, 1)
	assert.Equal(t, ActionUpdatePr, actions[0].Kind)
	reason := actions[0].Reason.(UpdateReason)
	assert.Equal(t, UpdateDoupChanged, reason.Kind)
	assert.Equal(t, []DoupChange{ChangeEcosystem}, reason.Changes)
	assert.Contains(t, reason.String(), "the ecosystem plugin changed")
}

// Scenario: "Behind".
func TestBehind(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "abc", Behind: true}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint)}

	actions := reconcile(s)
	require.Len(t, actions, 1)
	assert.Equal(t, ActionUpdatePr, actions[0].Kind)
	assert.Equal(t, UpdateBehind, actions[0].Reason.(UpdateReason).Kind)
	assert.Contains(t, actions[0].Reason.String(), "rebuilt on the latest default branch")
}

// Scenario: "Up to date" (an open pull request).
func TestOpenPullRequestUpToDate(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "abc"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint)}

	actions := reconcile(s)
	require.Len(t, actions, 1)
	assert.Equal(t, ActionSkip, actions[0].Kind)
	assert.Equal(t, SkipReason{Kind: SkipUpToDate, Number: 5}, actions[0].Reason)
	assert.Equal(t, "Pull request #5 is up to date.", actions[0].Reason.String())
}

// Scenario: "Dependency removed".
func TestDependencyRemoved(t *testing.T) {
	d := serde("1.4.0")
	s := state()
	s.Branches[nextBranch(d)] = BranchState{Tip: "abc"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint)}

	actions := reconcile(s)
	require.Len(t, actions, 2)
	assert.Equal(t, ActionClosePr, actions[0].Kind)
	assert.Equal(t, "abc", actions[0].Lease)
	assert.Equal(t, CloseReason{Kind: CloseNoLongerUsed}, actions[0].Reason)
	assert.Contains(t, actions[0].Reason.String(), "no longer used")
	assert.Equal(t, ActionDeleteBranch, actions[1].Kind)
	assert.Equal(t, DeleteReason{Kind: DeleteClosing, Number: 5}, actions[1].Reason)
}

// Scenario: "Already up to date".
func TestAlreadyUpToDate(t *testing.T) {
	d := serde("")
	s := state(d)
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint)}

	actions := reconcile(s)
	require.Len(t, actions, 1)
	assert.Equal(t, CloseReason{Kind: CloseUpToDate}, actions[0].Reason)
	assert.Contains(t, actions[0].Reason.String(), "already up to date")
}

func TestLatestNoLongerNeeded(t *testing.T) {
	d := serde("2.0.0", "2.0.0")
	s := state(d)
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, latestBranch(d), "2.0.0", currentFingerprint)}

	actions := reconcile(s)
	require.Len(t, actions, 2)
	assert.Equal(t, ActionCreatePr, actions[0].Kind)
	assert.Equal(t, CloseReason{Kind: CloseNotNeeded}, actions[1].Reason)
}

// Scenario: "Merged".
func TestMergedBranchIsDeleted(t *testing.T) {
	s := state()
	s.Branches["doup/cargo/next/serde-12345678"] = BranchState{Tip: "abc"}

	actions := reconcile(s)
	require.Len(t, actions, 1)
	assert.Equal(t, ActionDeleteBranch, actions[0].Kind)
	assert.Equal(t, "abc", actions[0].Lease)
	assert.Equal(t, DeleteReason{Kind: DeleteUnused}, actions[0].Reason)
	assert.Contains(t, actions[0].Reason.String(), "merged")
}

// Scenario: "Branch of a closed pull request".
func TestBranchOfAPullRequestBeingClosedIsDeletedAfterIt(t *testing.T) {
	s := state()
	s.Branches["doup/cargo/next/gone-12345678"] = BranchState{Tip: "abc"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, "doup/cargo/next/gone-12345678", "1", currentFingerprint)}

	actions := reconcile(s)
	assert.Equal(t, []ActionKind{ActionClosePr, ActionDeleteBranch}, kinds(actions))
}

// Scenario: "Lookup failed".
func TestFailedLookupProtects(t *testing.T) {
	d := serde("")
	s := state()
	s.Failed = []DependencyState{d}
	s.Branches[nextBranch(d)] = BranchState{Tip: "abc"}
	s.Branches[latestBranch(d)] = BranchState{Tip: "def"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint)}

	assert.Empty(t, reconcile(s))
}

// Scenario: "Rendered reason".
func TestRenderedReasons(t *testing.T) {
	for _, reason := range []Reason{
		CreateReason{},
		CreateReason{Closed: []ClosedPR{{Number: 2, Version: "1.3.0"}}},
		UpdateReason{Kind: UpdateNewVersion, Number: 1, From: "1", To: "2"},
		UpdateReason{Kind: UpdateDoupChanged, Number: 1, Changes: []DoupChange{ChangeHost, ChangeUnrecorded}},
		UpdateReason{Kind: UpdateBehind, Number: 1},
		SkipReason{Kind: SkipForeign},
		SkipReason{Kind: SkipForeign, Uncomparable: true},
		SkipReason{Kind: SkipClosed, Number: 7},
		SkipReason{Kind: SkipUpToDate, Number: 7},
		CloseReason{Kind: CloseNoLongerUsed},
		CloseReason{Kind: CloseUpToDate},
		CloseReason{Kind: CloseNotNeeded},
		DeleteReason{Kind: DeleteClosing, Number: 1},
		DeleteReason{Kind: DeleteClosed, Number: 1},
		DeleteReason{Kind: DeleteUnused},
	} {
		text := reason.String()
		assert.NotEmpty(t, text)
		assert.Regexp(t, `^[A-Zd].*\.$`, text, "a sentence")
	}
	assert.Equal(t, "Pull request #2, which proposed 1.3.0, was closed without being merged, but this version is "+
		"different, so doup proposes it.", CreateReason{Closed: []ClosedPR{{Number: 2, Version: "1.3.0"}}}.String())
}

func TestDescribe(t *testing.T) {
	d := serde("1.4.0", "2.0.0")
	actions := reconcile(state(d))
	assert.Equal(t, "create PR: cargo serde 1.2.3 -> 2.0.0 (latest)", actions[1].Describe())

	pr := openPR(7, "doup/x", "1", currentFingerprint)
	update := actions[0]
	update.Kind, update.PullRequest = ActionUpdatePr, &pr
	assert.Equal(t, "update PR #7: cargo serde 1.2.3 -> 1.4.0 (next)", update.Describe())
	skip := actions[0]
	skip.Kind = ActionSkip
	assert.Equal(t, "skip: cargo serde 1.2.3 -> 1.4.0 (next)", skip.Describe())
	skip.PullRequest = &pr
	assert.Equal(t, "skip PR #7: cargo serde 1.2.3 -> 1.4.0 (next)", skip.Describe())
	assert.Equal(t, "close PR #7: doup/x", (&Action{Kind: ActionClosePr, PullRequest: &pr, Branch: "doup/x"}).Describe())
	assert.Equal(t, "delete branch: doup/x", (&Action{Kind: ActionDeleteBranch, Branch: "doup/x"}).Describe())
}

// Scenario: "Paired pull requests link to each other".
func TestPairedPullRequestsLinkToEachOther(t *testing.T) {
	d := serde("1.4.0", "2.0.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "a"}
	s.Branches[latestBranch(d)] = BranchState{Tip: "b"}
	s.OpenPRs = []doupplugin.PullRequest{
		openPR(5, nextBranch(d), "1.4.0", currentFingerprint.WithPair(6)),
		openPR(6, latestBranch(d), "2.0.0", currentFingerprint.WithPair(5)),
	}
	actions := reconcile(s)
	require.Equal(t, []ActionKind{ActionSkip, ActionSkip}, kinds(actions))
	assert.Equal(t, int64(6), actions[0].Update.OtherPR.Number)
	assert.Equal(t, int64(5), actions[1].Update.OtherPR.Number)
}

func TestPullRequestIsRebuiltWhenItsPairIsCreated(t *testing.T) {
	d := serde("1.4.0", "2.0.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "a"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint)}
	actions := reconcile(s)
	require.Equal(t, []ActionKind{ActionUpdatePr, ActionCreatePr}, kinds(actions))
	assert.Equal(t, UpdatePairChanged, actions[0].Reason.(UpdateReason).Kind)
}

func TestPullRequestIsRebuiltWhenItsPairIsGone(t *testing.T) {
	d := serde("1.4.0")
	s := state(d)
	s.Branches[nextBranch(d)] = BranchState{Tip: "a"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(5, nextBranch(d), "1.4.0", currentFingerprint.WithPair(6))}
	actions := reconcile(s)
	require.Equal(t, []ActionKind{ActionUpdatePr}, kinds(actions))
	assert.Equal(t, UpdatePairChanged, actions[0].Reason.(UpdateReason).Kind)
}
