package tests

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const golangXRules = `[{ match: { names: ["golang.org/x/*"] }, group: golang-x }]`

var (
	golangXNext   = doupgit.GroupBranch{Group: "golang-x"}.String()
	golangXLatest = doupgit.GroupBranch{Group: "golang-x", Latest: true}.String()
)

// commits counts the commits branch has on top of main.
func (r *remote) commits(branch string) int {
	r.t.Helper()
	out := git(r.t, r.src, "--git-dir="+r.bare, "rev-list", "--count", "main.."+branch)
	return atoi(r.t, out)
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n := 0
	for _, c := range strings.TrimSpace(s) {
		require.True(t, c >= '0' && c <= '9', s)
		n = n*10 + int(c-'0')
	}
	return n
}

// actionOn is the report's action on branch.
func actionOn(t *testing.T, repo *doupcore.RepoReport, branch string) doupcore.ActionResult {
	t.Helper()
	for _, a := range repo.Actions {
		if a.Action.Branch == branch {
			return a
		}
	}
	t.Fatalf("no action on %s", branch)
	return doupcore.ActionResult{}
}

// Scenarios: "Applied in one commit" & "Grouped update applied", & core/progress's "Grouped update" for one plugin.
func TestGroupAppliedInOneCommit(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{rules: golangXRules}, "golang.org/x/net v0.29.0", "golang.org/x/text v0.19.0",
		"tokio 1.0.0")
	w := newWorld()
	w.versions["golang.org/x/net"] = &doupplugin.Versions{Next: "v0.30.0"}
	w.versions["golang.org/x/text"] = &doupplugin.Versions{Next: "v0.20.0"}
	events := &recorder{}

	report := update(t, options(w, bot(r), tmp, events))
	requireSuccess(t, report)
	repo := report.Repos[0]
	require.Len(t, repo.Actions, 1, "tokio is up to date & no update stands alone")
	assert.Equal(t, golangXNext, repo.Actions[0].Action.Branch)
	assert.Equal(
		t,
		"golang.org/x/net v0.30.0\ngolang.org/x/text v0.20.0\ntokio 1.0.0",
		r.file(golangXNext, "deps/cargo.txt"),
	)
	assert.Equal(t, 1, r.commits(golangXNext), "one commit")
	assert.Equal(t, "chore(doup): update group golang-x\n\nupdate golang.org/x/net from v0.29.0 to v0.30.0\n"+
		"update golang.org/x/text from v0.19.0 to v0.20.0",
		git(t, r.src, "--git-dir="+r.bare, "log", "-1", "--format=%B", golangXNext))
	pr := w.pr(r.bare, golangXNext)
	require.NotNil(t, pr)
	assert.Equal(t, "chore(doup): update group golang-x", pr.Title)
	assert.True(t, strings.HasPrefix(pr.Version, "group-"))
	writable := slices.DeleteFunc(slices.Clone(w.starts), func(s start) bool { return s.ReadOnly })
	assert.Len(t, writable, 1, "one container for the plugin's updates")

	var steps []doupcore.Step
	for _, e := range events.all() {
		if step, ok := e.(doupcore.ActionStep); ok {
			steps = append(steps, step.Step)
		}
	}
	assert.Equal(t, []doupcore.Step{
		doupcore.StepWorktree, doupcore.StepStart, doupcore.StepApply, doupcore.StepApply, doupcore.StepCommit,
		doupcore.StepPush, doupcore.StepNotes, doupcore.StepPullRequest,
	}, steps)
}

// Scenario: "Two ecosystems", & core/progress's "Grouped update".
func TestGroupAcrossTwoEcosystems(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{ecosystems: []string{"go", "bun"}, rules: `[{ group: all }]`})
	r.setDeps("go", "golang.org/x/net v0.29.0", "golang.org/x/text v0.19.0")
	r.setDeps("bun", "zod 3.0.0")
	w := newWorld()
	w.versions["golang.org/x/net"] = &doupplugin.Versions{Next: "v0.30.0"}
	w.versions["golang.org/x/text"] = &doupplugin.Versions{Next: "v0.20.0"}
	w.versions["zod"] = &doupplugin.Versions{Next: "3.1.0"}
	events := &recorder{}

	report := update(t, options(w, bot(r), tmp, events))
	requireSuccess(t, report)
	branch := doupgit.GroupBranch{Group: "all"}.String()
	assert.Equal(t, "zod 3.1.0", r.file(branch, "deps/bun.txt"))
	assert.Equal(t, "golang.org/x/net v0.30.0\ngolang.org/x/text v0.20.0", r.file(branch, "deps/go.txt"))
	assert.Equal(t, 1, r.commits(branch))
	var writable []string
	for _, s := range w.starts {
		if !s.ReadOnly {
			writable = append(writable, s.Plugin)
		}
	}
	assert.Equal(t, []string{"bun", "go"}, writable, "a container per plugin, in dependency order")
	assert.Equal(t, []string{"zod@3.1.0", "golang.org/x/net@v0.30.0", "golang.org/x/text@v0.20.0"}, w.applied)

	var steps []doupcore.Step
	for _, e := range events.all() {
		if step, ok := e.(doupcore.ActionStep); ok {
			steps = append(steps, step.Step)
		}
	}
	assert.Equal(t, []doupcore.Step{
		doupcore.StepWorktree, doupcore.StepStart, doupcore.StepApply, doupcore.StepStart, doupcore.StepApply,
		doupcore.StepApply, doupcore.StepCommit, doupcore.StepPush, doupcore.StepNotes, doupcore.StepPullRequest,
	}, steps)
}

// Scenario: "One update already applied".
func TestGroupWithAnUpdateAlreadyApplied(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{rules: golangXRules}, "golang.org/x/net v0.29.0", "golang.org/x/text v0.19.0")
	w := newWorld()
	w.versions["golang.org/x/net"] = &doupplugin.Versions{Next: "v0.30.0"}
	w.versions["golang.org/x/text"] = &doupplugin.Versions{Next: "v0.20.0"}
	w.noChangeFor = map[string]bool{"golang.org/x/text": true}

	report := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, report)
	assert.Equal(t, "golang.org/x/net v0.30.0\ngolang.org/x/text v0.19.0", r.file(golangXNext, "deps/cargo.txt"))
}

// Scenario: "Apply fails".
func TestGroupApplyFails(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{rules: `[{ group: all }]`}, "a 1", "b 1", "c 1")
	w := newWorld()
	for _, d := range []string{"a", "b", "c"} {
		w.versions[d] = &doupplugin.Versions{Next: "2"}
	}
	boom := errors.New("boom")
	w.beforeApply = func(_ context.Context, dep, _ string) error {
		if dep == "b" {
			return boom
		}
		return nil
	}

	report := update(t, options(w, bot(r), tmp, nil))
	outcome := report.Repos[0].Actions[0].Outcome
	assert.Equal(t, doupcore.OutcomeFailed, outcome.Kind)
	assert.ErrorIs(t, outcome.Err, boom)
	assert.Contains(t, outcome.Err.Error(), "applying b to 2")
	assert.Equal(t, []string{"a@2"}, w.applied, "c isn't applied")
	assert.Empty(t, r.branches())
	assert.Empty(t, w.openPRs(r.bare))
	assertEmpty(t, tmp)
}

// Scenario: "Members' own pull requests stay open".
func TestMembersOwnPullRequestsStayOpenWhenTheirGroupFails(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	first := update(t, options(w, bot(r), tmp, nil))
	requireSuccess(t, first)
	own := branchOf(t, first.Repos[0], "serde", doupcore.Next)
	require.NotNil(t, w.pr(r.bare, own))

	r.write("doup.yaml", doupYAML(r.bare, repoOptions{
		ecosystems: []string{"cargo"}, rules: `[{ match: { names: [serde] }, group: rust }]`,
	}))
	git(t, r.src, "commit", "-qam", "group serde")
	git(t, r.src, "push", "-q", "origin", "main")
	w.beforeApply = func(context.Context, string, string) error { return errors.New("boom") }

	repo := update(t, options(w, bot(r), tmp, nil)).Repos[0]
	assert.Equal(t, doupcore.OutcomeFailed, actionOn(t, repo, doupgit.GroupBranch{Group: "rust"}.String()).Outcome.Kind)
	var closes, deletes []doupcore.OutcomeKind
	for _, a := range repo.Actions {
		switch a.Action.Kind {
		case doupcore.ActionClosePr:
			closes = append(closes, a.Outcome.Kind)
		case doupcore.ActionDeleteBranch:
			deletes = append(deletes, a.Outcome.Kind)
		}
	}
	assert.Equal(t, []doupcore.OutcomeKind{doupcore.OutcomeNotAttempted}, closes)
	assert.Equal(t, []doupcore.OutcomeKind{doupcore.OutcomeNotAttempted}, deletes)
	assert.True(t, w.pr(r.bare, own).Open, "serde's own pull request is still open")
	assert.Contains(t, r.branches(), own)
}

// Scenarios: "Next grouped, latest alone" (notes fetched once) & "Latest alone, next grouped".
func TestALoneLatestUpdateBesideItsGroupedNextOne(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{rules: `[{ match: { names: [serde], kinds: [next] }, group: rust }]`}, "serde 1.2.3")
	w := newWorld()
	latest := "2.0.0"
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0", Latest: &latest}
	w.notes["serde"] = []doupplugin.EcosystemReleaseNote{
		{Version: "2.0.0", URL: "https://x/2.0.0", Body: new("serde two")},
		{Version: "1.4.0", URL: "https://x/1.4.0", Body: new("serde one four")},
	}

	repo := update(t, options(w, bot(r), tmp, nil)).Repos[0]
	assert.Nil(t, repo.Err)
	assert.Empty(t, repo.DependencyErrors)
	assert.Equal(t, 1, w.notesFetched["serde"], "fetched once")
	group := w.pr(r.bare, doupgit.GroupBranch{Group: "rust"}.String())
	lone := w.pr(r.bare, branchOf(t, repo, "serde", doupcore.Latest))
	require.NotNil(t, group)
	require.NotNil(t, lone)
	assert.Contains(t, group.Body, "serde one four")
	assert.NotContains(t, group.Body, "serde two")
	assert.Contains(t, lone.Body, "serde two")
	assert.Contains(t, lone.Body, group.URL, "the lone pull request links to the group's")
	assert.Contains(t, lone.Fingerprint, fmt.Sprintf(",pair=%d", group.Number))
}

// Scenario: "Group's pair".
func TestAGroupsPullRequestsLinkToEachOther(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{rules: golangXRules}, "golang.org/x/net v0.29.0")
	w := newWorld()
	latest := "v1.0.0"
	w.versions["golang.org/x/net"] = &doupplugin.Versions{Next: "v0.30.0", Latest: &latest}

	requireSuccess(t, update(t, options(w, bot(r), tmp, nil)))
	next, last := w.pr(r.bare, golangXNext), w.pr(r.bare, golangXLatest)
	require.NotNil(t, next)
	require.NotNil(t, last)
	assert.Contains(t, next.Body, last.URL)
	assert.Contains(t, last.Body, next.URL)
	assert.Contains(t, next.Fingerprint, fmt.Sprintf(",pair=%d", last.Number))
	assert.Contains(t, last.Fingerprint, fmt.Sprintf(",pair=%d", next.Number))
}

// Scenario: "A grouped dependency's lookup fails".
func TestAGroupedDependencysLookupFails(t *testing.T) {
	tmp := scratch(t)
	r := newRemote(t, repoOptions{rules: golangXRules}, "golang.org/x/net v0.29.0", "golang.org/x/text v0.19.0",
		"tokio 1.0.0")
	w := newWorld()
	w.versions["golang.org/x/text"] = &doupplugin.Versions{Next: "v0.20.0"}
	w.versions["tokio"] = &doupplugin.Versions{Next: "1.1.0"}
	w.lookupErr["golang.org/x/net"] = errors.New("registry down")

	repo := update(t, options(w, bot(r), tmp, nil)).Repos[0]
	require.Len(t, repo.DependencyErrors, 1)
	assert.Equal(t, "golang.org/x/net", repo.DependencyErrors[0].Dependency)
	held := actionOn(t, repo, golangXNext)
	assert.Equal(t, doupcore.ActionSkip, held.Action.Kind)
	assert.Equal(t, doupcore.SkipHeldBack, held.Action.Reason.(doupcore.SkipReason).Kind)
	assert.Nil(t, w.pr(r.bare, golangXNext))
	assert.NotNil(t, w.pr(r.bare, branchOf(t, repo, "tokio", doupcore.Next)), "tokio's update is still made")
}
