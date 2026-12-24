//go:build preview

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

const (
	previewGoImage     = "ghcr.io/brad-jones/doup-openspec/go:1.0.0"
	previewGitHubImage = "ghcr.io/brad-jones/doup-openspec/github:1.0.0"
	previewToolImage   = "docker.io/library/golang:1.27"
	previewMiB         = int64(1 << 20)
	previewTick        = 100
)

// step is an event & when, from the start of the scenario, it is reported.
type step struct {
	at    time.Duration
	event doupcore.Event
}

// scenario is a scripted run: its events with their timing, & the report that follows them. Scripts are data, with no
// randomness, so every playing is the same.
type scenario struct {
	name        string
	description string
	build       func() ([]step, *doupcore.UpdateReport)
	// interruptAt, when set, is when the run is interrupted, as a first Ctrl+C would, from the start of the scenario.
	interruptAt time.Duration
}

// scenarios are the scripts preview-progress can play, the first being the default.
var scenarios = []scenario{
	{
		name:        "typical",
		description: "One repo with a few updates: a plugin image pulled, 14 lookups, 3 pull requests.",
		build:       previewTypical,
	},
	{
		name:        "many-repos",
		description: "Eight repos at once with interleaved events, sharing two image pulls.",
		build:       previewManyRepos,
	},
	{
		name:        "pulls",
		description: "Images with many parts shared by three repos, & a tool image pulled while a repo runs.",
		build:       previewPulls,
	},
	{
		name:        "long-lookup",
		description: "One repo looking up 150 dependencies.",
		build:       previewLongLookup,
	},
	{
		name:        "failed-pull",
		description: "Two repos waiting on a pull that is denied part way.",
		build:       previewFailedPull,
	},
	{
		name:        "failed-repo",
		description: "One repo failing to clone while another succeeds.",
		build:       previewFailedRepo,
	},
	{
		name:        "nothing-to-do",
		description: "A repo whose dependencies are all up to date.",
		build:       previewNothingToDo,
	},
	{
		name:        "unknown-total",
		description: "Pull parts of unknown size.",
		build:       previewUnknownTotal,
	},
	{
		name: "execute",
		description: "One repo carrying out 14 updates, 2 at a time, their tools writing output, one failing, then a " +
			"close & a delete.",
		build: previewExecute,
	},
	{
		name:        "interrupted",
		description: "Three repos interrupted part way through their lookups, stopping & ending cancelled.",
		build:       previewInterrupted,
		interruptAt: previewInterruptAt * time.Millisecond,
	},
}

// timeline collects events as they are scripted, & puts them in time order.
type timeline struct {
	steps []step
}

func (t *timeline) emit(ms int, event doupcore.Event) {
	t.steps = append(t.steps, step{at: time.Duration(ms) * time.Millisecond, event: event})
}

// sorted is the steps in time order, those at the same time keeping the order they were scripted in.
func (t *timeline) sorted() []step {
	slices.SortStableFunc(t.steps, func(a, b step) int { return int(a.at - b.at) })
	return t.steps
}

// part is one downloaded part of an image: its size in bytes (0 when unknown) & how long it takes to download.
type part struct {
	bytes int64
	ms    int
}

// pull scripts an image pull starting at start ms, its parts downloading at once, & returns when it ends. A failed
// pull fails at 60% of its longest part.
func (t *timeline) pull(id string, image string, start int, parts []part, failure error) int {
	pullID := doupcore.TaskID("pull:" + id)
	t.emit(start, doupcore.TaskStarted{ID: pullID, Kind: doupcore.TaskPull, Label: image})
	longest := 0
	for _, p := range parts {
		longest = max(longest, p.ms)
	}
	end := start + longest + 50
	if failure != nil {
		end = start + longest*6/10
	}
	for i, p := range parts {
		partID := doupcore.TaskID(fmt.Sprintf("%s:%d", pullID, i+1))
		from := start + 50*(i+1)
		t.emit(from, doupcore.TaskStarted{
			ID: partID, Parent: pullID, Kind: doupcore.TaskPullPart, Label: fmt.Sprintf("part %d", i+1),
			Unit: doupcore.UnitBytes, Total: p.bytes,
		})
		finish := from + p.ms
		var partErr error
		if failure != nil && finish > end {
			finish, partErr = end, failure
		}
		for ms := from + previewTick; ms < finish; ms += previewTick {
			done := p.bytes * int64(ms-from) / int64(p.ms)
			if p.bytes == 0 {
				done = 1_000_000 * int64(ms-from) / int64(p.ms)
			}
			t.emit(ms, doupcore.TaskProgress{ID: partID, Done: done, Total: p.bytes})
		}
		if partErr == nil && p.bytes > 0 {
			t.emit(finish, doupcore.TaskProgress{ID: partID, Done: p.bytes, Total: p.bytes})
		}
		t.emit(finish, doupcore.TaskFinished{ID: partID, Err: partErr})
	}
	t.emit(end, doupcore.TaskFinished{ID: pullID, Err: failure})
	return end
}

// update is a dependency with a new version found during lookup.
type update struct {
	dependency, current, next string
}

// repoScript is how a scripted repo goes.
type repoScript struct {
	// pluginsUntil is when its plugins are loaded, ms from the start of the scenario.
	pluginsUntil int
	// deps is how many dependencies are looked up, each taking lookupMs, & updates are the ones with new versions.
	deps, lookupMs int
	updates        []update
	// prs are the pull requests updates update, by index, those without one being created.
	prs      []int64
	branches int
	// failStage & failure, when set, fail the repo at that stage.
	failStage doupcore.Stage
	failure   error
	// extra are actions planned after the updates', eg: closes & deletes.
	extra []doupcore.Action
	// execute, when set, scripts carrying out the planned actions from ms, returning their results & when it ends.
	// By default each is carried out in turn, quickly.
	execute func(t *timeline, id doupcore.RepoID, ms int, actions []doupcore.Action) ([]doupcore.ActionResult, int)
}

// repo scripts a repo starting at start ms & returns its report & when it ends.
func (t *timeline) repo(id doupcore.RepoID, start int, s repoScript) (*doupcore.RepoReport, int) {
	report := &doupcore.RepoReport{Repo: id}
	ms := start
	t.emit(ms, doupcore.RepoStarted{Repo: id})
	enter := func(stage doupcore.Stage, duration int) bool {
		t.emit(ms, doupcore.StageEntered{Repo: id, Stage: stage})
		ms += duration
		if s.failure != nil && s.failStage == stage {
			report.Err = &doupcore.RepoError{Stage: stage, Plugin: pluginOf(stage), Err: s.failure}
			t.emit(ms, doupcore.RepoFinished{Repo: id, Report: report})
			return false
		}
		return true
	}
	if !enter(doupcore.StageClone, 700) || !enter(doupcore.StageConfig, 100) {
		return report, ms
	}
	if !enter(doupcore.StagePlugins, max(100, s.pluginsUntil-ms)) || !enter(doupcore.StageDiscover, 200) {
		return report, ms
	}
	t.emit(ms, doupcore.StageEntered{Repo: id, Stage: doupcore.StageLookup})
	t.lookup(id, &ms, s)
	if !enter(doupcore.StageObserve, 100+150*s.branches) {
		return report, ms
	}
	for i := 1; i <= s.branches; i++ {
		branch := fmt.Sprintf("doup/go/branch-%d", i)
		t.emit(ms-150*(s.branches-i+1), doupcore.BranchInspecting{Repo: id, Branch: branch})
		t.emit(ms-150*(s.branches-i)-50, doupcore.BranchInspected{Repo: id, Branch: branch, Done: i, Total: s.branches})
	}
	t.emit(ms, doupcore.StageEntered{Repo: id, Stage: doupcore.StageReconcile})
	var actions []doupcore.Action
	for i, u := range s.updates {
		var pr int64
		if i < len(s.prs) {
			pr = s.prs[i]
		}
		actions = append(actions, updateAction(u, pr))
	}
	actions = append(actions, s.extra...)
	for i, action := range actions {
		t.emit(ms, doupcore.ActionPlanned{Repo: id, ID: doupcore.ActionID(i), Action: action})
	}
	ms += 100
	t.emit(ms, doupcore.StageEntered{Repo: id, Stage: doupcore.StageExecute})
	execute := s.execute
	if execute == nil {
		execute = (*timeline).executeInTurn
	}
	report.Actions, ms = execute(t, id, ms, actions)
	t.emit(ms, doupcore.RepoFinished{Repo: id, Report: report})
	return report, ms
}

// updateAction is the action building u: a create, or an update of pull request pr when it isn't 0.
func updateAction(u update, pr int64) doupcore.Action {
	action := doupcore.Action{
		Kind: doupcore.ActionCreatePr,
		Update: &doupcore.PlannedUpdate{
			Plugin: "go", Dependency: doupplugin.Dependency{Name: u.dependency, CurrentVersion: u.current},
			Kind: doupcore.Next, To: u.next, Branch: "doup/go/" + u.dependency,
		},
		Reason: doupcore.CreateReason{},
	}
	if pr != 0 {
		action.Kind, action.PullRequest = doupcore.ActionUpdatePr, &doupplugin.PullRequest{Number: pr}
	}
	return action
}

// executeInTurn scripts carrying out each action in turn, its steps quickly, each succeeding.
func (t *timeline) executeInTurn(id doupcore.RepoID, ms int, actions []doupcore.Action) (
	[]doupcore.ActionResult, int,
) {
	var results []doupcore.ActionResult
	for i, action := range actions {
		actionID := doupcore.ActionID(i)
		t.emit(ms, doupcore.ActionStarted{Repo: id, ID: actionID, Action: action})
		for _, step := range []doupcore.Step{
			doupcore.StepWorktree, doupcore.StepStart, doupcore.StepApply, doupcore.StepCommit, doupcore.StepPush,
			doupcore.StepNotes, doupcore.StepPullRequest,
		} {
			t.emit(ms, doupcore.ActionStep{Repo: id, ID: actionID, Step: step})
			ms += 50
		}
		ms += 50
		outcome := doupcore.Outcome{
			Kind: doupcore.OutcomeDone, URL: fmt.Sprintf("https://github.com/acme/app/pull/%d", 10+i),
		}
		t.emit(ms, doupcore.ActionFinished{Repo: id, ID: actionID, Action: action, Outcome: outcome})
		results = append(results, doupcore.ActionResult{Action: action, Outcome: outcome})
	}
	return results, ms
}

// pluginOf is the plugin a stage failure names.
func pluginOf(stage doupcore.Stage) string {
	if stage == doupcore.StagePlugins {
		return "go"
	}
	return ""
}

// lookup scripts the counted lookup task of a repo, advancing ms.
func (t *timeline) lookup(id doupcore.RepoID, ms *int, s repoScript) {
	if s.deps == 0 {
		return
	}
	task := doupcore.TaskID(fmt.Sprintf("lookup:%d", id.Index))
	t.emit(*ms, doupcore.TaskStarted{
		ID: task, Repo: &id, Kind: doupcore.TaskLookup, Label: "lookup", Unit: doupcore.UnitCount, Total: int64(s.deps),
	})
	every := max(1, previewTick/max(1, s.lookupMs))
	for i := 1; i <= s.deps; i++ {
		*ms += s.lookupMs
		if i <= len(s.updates) {
			u := s.updates[i-1]
			t.emit(*ms, doupcore.UpdateAvailable{
				Repo: id, Plugin: "go", Dependency: u.dependency, Current: u.current, Next: u.next,
			})
		}
		if i%every == 0 || i == s.deps {
			t.emit(*ms, doupcore.TaskProgress{ID: task, Repo: &id, Done: int64(i), Total: int64(s.deps)})
		}
	}
	t.emit(*ms, doupcore.TaskFinished{ID: task, Repo: &id})
}

// finish ends a scripted run with its report.
func (t *timeline) finish(repos []int, reports []*doupcore.RepoReport) ([]step, *doupcore.UpdateReport) {
	report := &doupcore.UpdateReport{Repos: reports}
	t.emit(slices.Max(repos)+50, doupcore.RunFinished{Report: report})
	return t.sorted(), report
}

func repoID(index int, name string) doupcore.RepoID {
	return doupcore.RepoID{Index: index, Origin: "https://github.com/acme/" + name + ".git"}
}

var previewUpdates = []update{
	{"golang.org/x/sync", "0.7.0", "0.8.0"},
	{"github.com/spf13/cobra", "1.8.0", "1.9.1"},
	{"go.opentelemetry.io/otel", "1.30.0", "1.31.0"},
}

var previewGoParts = []part{{26 * previewMiB, 1800}, {8 * previewMiB, 900}, {3 * previewMiB, 500}, {previewMiB, 300}}

func previewTypical() ([]step, *doupcore.UpdateReport) {
	t := &timeline{}
	t.emit(0, doupcore.RunStarted{Repos: 1})
	pulled := t.pull("1", previewGoImage, 900, previewGoParts, nil)
	report, end := t.repo(repoID(0, "app"), 0, repoScript{
		pluginsUntil: pulled, deps: 14, lookupMs: 250, updates: previewUpdates, branches: 3,
	})
	return t.finish([]int{end}, []*doupcore.RepoReport{report})
}

func previewManyRepos() ([]step, *doupcore.UpdateReport) {
	t := &timeline{}
	t.emit(0, doupcore.RunStarted{Repos: 8})
	pulled := t.pull("1", previewGoImage, 800, previewGoParts, nil)
	pulled = max(
		pulled,
		t.pull("2", previewGitHubImage, 850, []part{{12 * previewMiB, 1200}, {2 * previewMiB, 400}}, nil),
	)
	names := []string{"app", "api", "web", "docs", "infra", "cli", "worker", "site"}
	var ends []int
	var reports []*doupcore.RepoReport
	for i, name := range names {
		start := 100 * i
		if i >= 4 {
			start = 3500 + 400*(i-4)
		}
		r, e := t.repo(repoID(i, name), start, repoScript{
			pluginsUntil: pulled, deps: 3 + 4*i, lookupMs: 120, updates: previewUpdates[:i%4], branches: i % 3,
		})
		reports, ends = append(reports, r), append(ends, e)
	}
	return t.finish(ends, reports)
}

func previewPulls() ([]step, *doupcore.UpdateReport) {
	t := &timeline{}
	t.emit(0, doupcore.RunStarted{Repos: 3})
	many := []part{
		{40 * previewMiB, 3000},
		{22 * previewMiB, 2200},
		{18 * previewMiB, 1900},
		{9 * previewMiB, 1200},
		{4 * previewMiB, 700},
		{previewMiB, 300},
	}
	pulled := t.pull("1", previewGoImage, 800, many, nil)
	pulled = max(pulled, t.pull("2", previewGitHubImage, 900, many[2:], nil))
	var ends []int
	var reports []*doupcore.RepoReport
	for i, name := range []string{"app", "api", "web"} {
		r, e := t.repo(repoID(i, name), 150*i, repoScript{
			pluginsUntil: pulled, deps: 6, lookupMs: 300, updates: previewUpdates[:1+i%2], branches: 1,
		})
		reports, ends = append(reports, r), append(ends, e)
	}
	// A plugin runs a tool whose image is missing while the repos are executing.
	ends = append(ends, t.pull("3", previewToolImage, ends[0]-1500, []part{{60 * previewMiB, 2500}}, nil))
	return t.finish(ends, reports)
}

func previewLongLookup() ([]step, *doupcore.UpdateReport) {
	t := &timeline{}
	t.emit(0, doupcore.RunStarted{Repos: 1})
	var updates []update
	for i := range 15 {
		updates = append(updates, update{fmt.Sprintf("example.com/dep%02d", i), "1.0.0", "1.1.0"})
	}
	report, end := t.repo(repoID(0, "monolith"), 0, repoScript{
		pluginsUntil: 1000, deps: 150, lookupMs: 60, updates: updates, branches: 2,
	})
	return t.finish([]int{end}, []*doupcore.RepoReport{report})
}

func previewFailedPull() ([]step, *doupcore.UpdateReport) {
	t := &timeline{}
	t.emit(0, doupcore.RunStarted{Repos: 2})
	failure := errors.New("failed to pull " + previewGoImage + ": access denied")
	pulled := t.pull("1", previewGoImage, 800, previewGoParts, failure)
	var ends []int
	var reports []*doupcore.RepoReport
	for i, name := range []string{"app", "api"} {
		r, e := t.repo(repoID(i, name), 100*i, repoScript{
			pluginsUntil: pulled, failStage: doupcore.StagePlugins, failure: failure,
		})
		reports, ends = append(reports, r), append(ends, e)
	}
	return t.finish(ends, reports)
}

func previewFailedRepo() ([]step, *doupcore.UpdateReport) {
	t := &timeline{}
	t.emit(0, doupcore.RunStarted{Repos: 2})
	pulled := t.pull("1", previewGoImage, 900, previewGoParts, nil)
	bad, badEnd := t.repo(repoID(0, "gone"), 0, repoScript{
		failStage: doupcore.StageClone, failure: errors.New("repository not found"),
	})
	good, goodEnd := t.repo(repoID(1, "app"), 100, repoScript{
		pluginsUntil: pulled, deps: 8, lookupMs: 200, updates: previewUpdates[:2], branches: 1,
	})
	return t.finish([]int{badEnd, goodEnd}, []*doupcore.RepoReport{bad, good})
}

func previewNothingToDo() ([]step, *doupcore.UpdateReport) {
	t := &timeline{}
	t.emit(0, doupcore.RunStarted{Repos: 1})
	report, end := t.repo(repoID(0, "app"), 0, repoScript{pluginsUntil: 1000, deps: 5, lookupMs: 200})
	return t.finish([]int{end}, []*doupcore.RepoReport{report})
}

func previewUnknownTotal() ([]step, *doupcore.UpdateReport) {
	t := &timeline{}
	t.emit(0, doupcore.RunStarted{Repos: 1})
	pulled := t.pull("1", previewGoImage, 900, []part{{0, 1500}, {0, 900}, {0, 400}}, nil)
	report, end := t.repo(repoID(0, "app"), 0, repoScript{
		pluginsUntil: pulled, deps: 6, lookupMs: 250, updates: previewUpdates[:1], branches: 1,
	})
	return t.finish([]int{end}, []*doupcore.RepoReport{report})
}

// previewInterruptAt is when, in ms, the interrupted scenario is interrupted.
const previewInterruptAt = 5000

func previewInterrupted() ([]step, *doupcore.UpdateReport) {
	t := &timeline{}
	t.emit(0, doupcore.RunStarted{Repos: 3})
	pulled := t.pull("1", previewGoImage, 800, previewGoParts, nil)
	var ends []int
	var reports []*doupcore.RepoReport
	for i, name := range []string{"app", "api", "web"} {
		id := repoID(i, name)
		ms := 100 * i
		t.emit(ms, doupcore.RepoStarted{Repo: id})
		for _, stage := range []struct {
			stage doupcore.Stage
			until int
		}{
			{doupcore.StageClone, ms + 700},
			{doupcore.StageConfig, ms + 800},
			{doupcore.StagePlugins, pulled + 10*i},
			{doupcore.StageDiscover, pulled + 10*i + 200},
		} {
			t.emit(ms, doupcore.StageEntered{Repo: id, Stage: stage.stage})
			ms = stage.until
		}
		t.emit(ms, doupcore.StageEntered{Repo: id, Stage: doupcore.StageLookup})
		task := doupcore.TaskID(fmt.Sprintf("lookup:%d", i))
		const deps = 60
		t.emit(ms, doupcore.TaskStarted{
			ID: task, Repo: &id, Kind: doupcore.TaskLookup, Label: "lookup", Unit: doupcore.UnitCount, Total: deps,
		})
		done := 0
		for ms+previewTick < previewInterruptAt {
			ms += previewTick
			done++
			t.emit(ms, doupcore.TaskProgress{ID: task, Repo: &id, Done: int64(done), Total: deps})
		}
		// Cancelled: the lookups waiting to start never do, & cleaning up the repo takes a while.
		t.emit(previewInterruptAt+50, doupcore.TaskFinished{ID: task, Repo: &id, Err: context.Canceled})
		end := previewInterruptAt + 1200 + 300*i
		report := &doupcore.RepoReport{
			Repo: id, Err: &doupcore.RepoError{Stage: doupcore.StageLookup, Err: context.Canceled},
		}
		t.emit(end, doupcore.RepoFinished{Repo: id, Report: report})
		reports, ends = append(reports, report), append(ends, end)
	}
	return t.finish(ends, reports)
}

// previewOpenspecUpdates are the updates of a real run against doup-openspec, with their pull requests (0 for none).
var previewOpenspecUpdates = []struct {
	update
	pr int64
}{
	{update{"charm.land/bubbles/v2", "v2.0.0", "v2.2.2"}, 2},
	{update{"github.com/moby/moby/api", "v1.55.0", "v1.57.1"}, 3},
	{update{"github.com/klauspost/compress", "v1.19.2", "v1.21.0"}, 4},
	{update{"github.com/Microsoft/go-winio", "v0.6.2", "v0.6.4"}, 5},
	{update{"golang.org/x/crypto", "v0.61.0", "v0.62.0"}, 6},
	{update{previewFailingDependency, "v1.49.1", "v1.51.1"}, 7},
	{update{"github.com/charmbracelet/x/ansi", "v0.12.0", "v0.12.1"}, 0},
	{update{"golang.org/x/sync", "v0.22.0", "v0.25.0"}, 9},
	{update{"golang.org/x/net", "v0.64.0", "v0.65.0"}, 10},
	{update{
		"golang.org/x/crypto/x509roots/fallback", "v0.0.0-20261211175646-6ecee1051c3c",
		"v0.0.0-20261216131220-24b868333c62",
	}, 11},
	{update{"golang.org/x/sys", "v0.50.0", "v0.51.0"}, 12},
	{update{"go.opentelemetry.io/proto/otlp", "v1.11.0", "v1.12.0"}, 13},
	{update{"google.golang.org/grpc", "v1.85.0", "v1.86.0"}, 15},
	{update{"golang.org/x/text", "v0.14.0", "v0.45.0"}, 0},
}

// previewFailingDependency's update fails, as its `go mod tidy` exits non-zero.
const previewFailingDependency = "github.com/aws/aws-sdk-go-v2"

// previewModules are what `go` says it downloads & finds, as a tool's output, cleaned as the host cleans it.
var previewModules = []string{
	"golang.org/x/mod v0.31.0", "golang.org/x/tools v0.40.0", "github.com/google/go-cmp v0.7.0",
	"go.opentelemetry.io/otel v1.40.0", "google.golang.org/protobuf v1.37.0", "github.com/stretchr/testify v1.11.1",
	"golang.org/x/term v0.49.0", "github.com/rivo/uniseg v0.4.7", "github.com/aws/smithy-go v1.24.0",
}

func previewExecute() ([]step, *doupcore.UpdateReport) {
	t := &timeline{}
	t.emit(0, doupcore.RunStarted{Repos: 1})
	var updates []update
	var prs []int64
	for _, u := range previewOpenspecUpdates {
		updates, prs = append(updates, u.update), append(prs, u.pr)
	}
	closed := doupcore.Action{
		Kind: doupcore.ActionClosePr, PullRequest: &doupplugin.PullRequest{Number: 8},
		Branch: "doup/go/github.com/acme/retired", Reason: doupcore.CloseReason{},
	}
	deleted := doupcore.Action{
		Kind: doupcore.ActionDeleteBranch, Branch: "doup/go/github.com/acme/retired", Reason: doupcore.DeleteReason{},
	}
	report, end := t.repo(doupcore.RepoID{Index: 0, Origin: "https://github.com/brad-jones/doup-openspec.git"}, 0,
		repoScript{
			pluginsUntil: 1000, deps: 40, lookupMs: 40, updates: updates, prs: prs, branches: 2,
			extra: []doupcore.Action{closed, deleted}, execute: (*timeline).executeTwoAtOnce,
		})
	return t.finish([]int{end}, []*doupcore.RepoReport{report})
}

// executeTwoAtOnce scripts updates applied 2 at once, as `concurrency.apply_updates: 2` has them: each starts once a
// slot frees, its plugin running `go env`, `go get` & `go mod tidy`, & frees the slot once applied. Closes & deletes
// follow once every update is done.
func (t *timeline) executeTwoAtOnce(id doupcore.RepoID, start int, actions []doupcore.Action) (
	[]doupcore.ActionResult, int,
) {
	results := make([]doupcore.ActionResult, len(actions))
	slots := []int{start, start}
	end := start
	for i, action := range actions {
		if action.Update == nil {
			continue
		}
		actionID := doupcore.ActionID(i)
		slot := 0
		if slots[1] < slots[0] {
			slot = 1
		}
		ms := slots[slot]
		step := func(s doupcore.Step, took int) {
			t.emit(ms, doupcore.ActionStep{Repo: id, ID: actionID, Step: s})
			ms += took
		}
		t.emit(ms, doupcore.ActionStarted{Repo: id, ID: actionID, Action: action})
		step(doupcore.StepWorktree, 150)
		step(doupcore.StepStart, 600+100*(i%3))
		step(doupcore.StepApply, 0)
		dep, to := action.Update.Dependency.Name, action.Update.To
		ms = t.tool(id, actionID, 1, "go env GOVERSION", ms, 300, []string{"go1.27.5"}, 0)
		t.emit(ms, doupcore.ActionOutput{
			Repo: id, ID: actionID, Source: doupcore.OutputPlugin, Line: "updating " + dep + " to " + to,
		})
		ms += 200
		get := []string{"go: downloading " + dep + " " + to}
		for n := range 1 + i%3 {
			get = append(get, "go: downloading "+previewModules[(i+n)%len(previewModules)])
		}
		get = append(get, fmt.Sprintf("go: upgraded %s %s => %s", dep, action.Update.From(), to))
		ms = t.tool(id, actionID, 2, "go get "+dep+"@"+to, ms, 1200+300*(i%4), get, 0)
		var tidy []string
		for n := range 4 + i%5 {
			module := previewModules[(i*3+n)%len(previewModules)]
			if n%2 == 0 {
				tidy = append(tidy, "go: downloading "+module)
			} else {
				tidy = append(tidy, "go: finding module for package "+strings.Fields(module)[0]+" 100%")
			}
		}
		exit := 0
		if dep == previewFailingDependency {
			exit = 1
			tidy = append(tidy, "go: github.com/aws/aws-sdk-go-v2/service/s3@v1.90.0: missing go.sum entry for go.mod file")
		}
		ms = t.tool(id, actionID, 3, "go mod tidy", ms, 1800+400*(i%3), tidy, exit)
		slots[slot] = ms
		outcome := doupcore.Outcome{Kind: doupcore.OutcomeDone}
		if exit != 0 {
			outcome = doupcore.Outcome{Kind: doupcore.OutcomeFailed, Err: &doupcore.ActionError{
				Action: action.Describe(), Op: doupcore.OpApply,
				Err: errors.New("go mod tidy in /workspace: exit 1: go: github.com/aws/aws-sdk-go-v2/service/s3@v1.90.0: " +
					"missing go.sum entry for go.mod file"),
			}}
		} else {
			step(doupcore.StepCommit, 150)
			step(doupcore.StepPush, 700+100*(i%2))
			step(doupcore.StepNotes, 300)
			step(doupcore.StepPullRequest, 500)
			pr := int64(16 + i)
			if action.PullRequest != nil {
				pr = action.PullRequest.Number
			}
			outcome.URL = fmt.Sprintf("https://github.com/brad-jones/doup-openspec/pull/%d", pr)
		}
		t.emit(ms, doupcore.ActionFinished{Repo: id, ID: actionID, Action: action, Outcome: outcome})
		results[i] = doupcore.ActionResult{Action: action, Outcome: outcome}
		end = max(end, ms)
	}
	for i, action := range actions {
		if action.Update != nil {
			continue
		}
		actionID := doupcore.ActionID(i)
		t.emit(end, doupcore.ActionStarted{Repo: id, ID: actionID, Action: action})
		end += 600
		outcome := doupcore.Outcome{Kind: doupcore.OutcomeDone}
		if action.PullRequest != nil {
			outcome.URL = fmt.Sprintf("https://github.com/brad-jones/doup-openspec/pull/%d", action.PullRequest.Number)
		}
		t.emit(end, doupcore.ActionFinished{Repo: id, ID: actionID, Action: action, Outcome: outcome})
		results[i] = doupcore.ActionResult{Action: action, Outcome: outcome}
	}
	return results, end
}

// tool scripts a tool of an action running from ms for took ms, writing lines evenly & exiting with exit, & returns
// when it ends.
func (t *timeline) tool(id doupcore.RepoID, action doupcore.ActionID, tool int, command string, ms, took int,
	lines []string, exit int,
) int {
	t.emit(ms, doupcore.ToolStarted{
		Repo: id, Action: action, Tool: tool, Image: previewToolImage, Command: command, Dir: "/workspace",
	})
	for n, line := range lines {
		t.emit(ms+took*(n+1)/(len(lines)+1), doupcore.ActionOutput{
			Repo: id, ID: action, Source: doupcore.OutputTool, Line: line,
		})
	}
	ms += took
	t.emit(ms, doupcore.ToolFinished{Repo: id, Action: action, Tool: tool, ExitCode: &exit})
	return ms
}
