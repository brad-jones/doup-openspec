package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

var createSync = doupcore.Action{
	Kind: doupcore.ActionCreatePr,
	Update: &doupcore.PlannedUpdate{
		Plugin:     "go",
		Dependency: doupplugin.Dependency{Name: "golang.org/x/sync", CurrentVersion: "0.7.0"},
		Kind:       doupcore.Next,
		To:         "0.8.0",
		Branch:     "doup/go/golang.org-x-sync-next",
	},
	Reason: doupcore.CreateReason{},
}

func renderLines(profile colorprofile.Profile, local bool, events ...doupcore.Event) string {
	var buf bytes.Buffer
	p := newProgress(&buf, profile, &secrets{}, local)
	for _, e := range events {
		p.observe(e)
	}
	return buf.String()
}

// Scenario: "Branch inspection".
func TestEveryEventIsRenderedAsALine(t *testing.T) {
	done := doupcore.Outcome{Kind: doupcore.OutcomeDone, URL: "https://github.com/acme/app/pull/12"}
	report := &doupcore.RepoReport{Repo: testRepo, Actions: []doupcore.ActionResult{
		{Action: createSync, Outcome: done},
		{
			Action:  doupcore.Action{Kind: doupcore.ActionSkip, Update: createSync.Update},
			Outcome: doupcore.Outcome{Kind: doupcore.OutcomeSkipped},
		},
	}}
	got := renderLines(colorprofile.NoTTY, true,
		doupcore.RunStarted{Repos: 1, DryRun: true},
		doupcore.RepoStarted{Repo: testRepo},
		doupcore.StageEntered{Repo: testRepo, Stage: doupcore.StageClone},
		doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: "ghcr.io/acme/go:1"},
		doupcore.TaskFinished{ID: "pull:1"},
		doupcore.UpdateAvailable{
			Repo: testRepo, Plugin: "go", Dependency: "golang.org/x/sync", Current: "0.7.0",
			Next: "0.8.0", Latest: "0.9.0",
		},
		doupcore.BranchInspecting{Repo: testRepo, Branch: "doup/go/a"},
		doupcore.BranchInspected{Repo: testRepo, Branch: "doup/go/a", Done: 3, Total: 5},
		doupcore.BranchInspected{Repo: testRepo, Branch: "doup/go/b", Done: 4, Total: 5, Err: errors.New("no merge base")},
		doupcore.ActionPlanned{Repo: testRepo, Action: createSync},
		doupcore.ActionFinished{Repo: testRepo, Action: createSync, Outcome: done},
		doupcore.ActionFinished{
			Repo: testRepo, Action: createSync,
			Outcome: doupcore.Outcome{Kind: doupcore.OutcomeFailed, Err: errors.New("push rejected")},
		},
		doupcore.RepoFinished{Repo: testRepo, Report: report},
		doupcore.RepoFinished{Repo: testRepo, Report: &doupcore.RepoReport{}},
		doupcore.RunFinished{Report: &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{report}}},
	)
	origin := testRepo.Origin
	assert.Equal(t, strings.Join([]string{
		"doup " + version + ": updating 1 repo (local, dry run)",
		origin + ": started",
		origin + ": clone",
		"ghcr.io/acme/go:1: started",
		"ghcr.io/acme/go:1: finished",
		origin + ": update available: go golang.org/x/sync 0.7.0 -> next 0.8.0 -> latest 0.9.0",
		origin + ": inspected doup/go/a (3/5)",
		origin + ": inspected doup/go/b (4/5): no merge base",
		origin + ": planned: create PR: go golang.org/x/sync 0.7.0 -> 0.8.0 (next)",
		origin + ": done: create PR: go golang.org/x/sync 0.7.0 -> 0.8.0 (next) https://github.com/acme/app/pull/12",
		origin + ": failed: create PR: go golang.org/x/sync 0.7.0 -> 0.8.0 (next): push rejected",
		origin + ": finished: 1 done, 1 skipped",
		origin + ": finished: nothing to do",
		"doup: finished 1 repo, 0 not successful",
	}, "\n")+"\n", got)
}

func TestARepoFailureIsShownWhenItFinishes(t *testing.T) {
	got := renderLines(colorprofile.NoTTY, false, doupcore.RepoFinished{Repo: testRepo, Report: &doupcore.RepoReport{
		Err:              &doupcore.RepoError{Stage: doupcore.StageClone, Err: errors.New("not found")},
		DependencyErrors: []*doupcore.DependencyError{{}},
	}})
	assert.Equal(t, testRepo.Origin+": failed: failed to clone the repo: not found\n", got)

	got = renderLines(colorprofile.NoTTY, false, doupcore.RepoFinished{Repo: testRepo, Report: &doupcore.RepoReport{
		DependencyErrors: []*doupcore.DependencyError{{}, {}},
	}})
	assert.Equal(t, testRepo.Origin+": finished: 2 dependency errors\n", got)
}

func TestProgressIsStyledOnlyForATerminal(t *testing.T) {
	event := doupcore.StageEntered{Repo: testRepo, Stage: doupcore.StageClone}
	assert.NotContains(t, renderLines(colorprofile.NoTTY, false, event), "\x1b[")
	assert.Contains(t, renderLines(colorprofile.TrueColor, false, event), "\x1b[")
	assert.Equal(t, colorprofile.NoTTY, detectProfile(&bytes.Buffer{}, nil))
	assert.Equal(t, colorprofile.NoTTY, detectProfile(&bytes.Buffer{}, []string{"NO_COLOR=1"}))
	// Only the env given is read, so forcing colour in it is enough, whatever the process env.
	assert.NotEqual(t, colorprofile.NoTTY, detectProfile(&bytes.Buffer{}, []string{"CLICOLOR_FORCE=1"}))
	assert.Equal(t, colorprofile.NoTTY, detectProfile(&bytes.Buffer{}, []string{"CLICOLOR_FORCE=1", "NO_COLOR=1"}))
}

// emitUpdate is a local run reporting an update opened.
var emitUpdate = fakes{local: func(_ context.Context, _ string, opts doupcore.Options) (*doupcore.UpdateReport, error) {
	done := doupcore.Outcome{Kind: doupcore.OutcomeDone, URL: "https://github.com/acme/app/pull/12"}
	report := &doupcore.RepoReport{Repo: testRepo, Actions: []doupcore.ActionResult{{Action: createSync, Outcome: done}}}
	run := &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{report}}
	if opts.Observer != nil {
		for _, e := range []doupcore.Event{
			doupcore.RunStarted{Repos: 1},
			doupcore.RepoStarted{Repo: testRepo},
			doupcore.StageEntered{Repo: testRepo, Stage: doupcore.StageClone},
			doupcore.UpdateAvailable{
				Repo: testRepo, Plugin: "go", Dependency: "golang.org/x/sync", Current: "0.7.0",
				Next: "0.8.0", Latest: "0.8.0",
			},
			doupcore.ActionPlanned{Repo: testRepo, Action: createSync},
			doupcore.ActionFinished{Repo: testRepo, Action: createSync, Outcome: done},
			doupcore.RepoFinished{Repo: testRepo, Report: report},
			doupcore.RunFinished{Report: run},
		} {
			opts.Observer(e)
		}
	}
	return run, nil
}}

// Scenario: "Update found & opened".
func TestProgressIsWrittenToStandardErrorAsItHappens(t *testing.T) {
	r := runDoup(t, nil, emitUpdate, "update", "--local")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, testRepo.Origin+": clone\n")
	assert.Contains(t, r.stderr, testRepo.Origin+": update available: go golang.org/x/sync 0.7.0 -> next 0.8.0\n")
	assert.Contains(t, r.stderr, testRepo.Origin+": planned: create PR: go golang.org/x/sync")
	assert.Contains(t, r.stderr, "https://github.com/acme/app/pull/12\n")
	assert.NotContains(t, r.stdout, ": clone", "progress never goes to stdout")
}

// Scenarios: "Quiet" & "DOUP_LOG silences progress".
func TestQuietLevelsSilenceProgress(t *testing.T) {
	for name, c := range map[string]struct {
		env  map[string]string
		args []string
	}{
		"-q":             {args: []string{"-q"}},
		"-qq":            {args: []string{"-qq"}},
		"DOUP_LOG=error": {env: map[string]string{"DOUP_LOG": "error"}},
		"DOUP_LOG=off":   {env: map[string]string{"DOUP_LOG": "off"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := runDoup(t, c.env, emitUpdate, append([]string{"update", "--local"}, c.args...)...)
			require.Equal(t, 0, r.code)
			assert.Nil(t, r.local.opts.Observer)
			assert.Empty(t, r.stderr)
			assert.Contains(t, r.stdout, "https://github.com/acme/app/pull/12", "the report is still written")
		})
	}
}

// Scenarios: "Image pulled", "Pull fails" & "Lookup task".
func TestTopLevelTasksOfNoRepoGetAStartAndAFinishLine(t *testing.T) {
	repo := testRepo
	const image = "ghcr.io/acme/go:1"
	got := renderLines(
		colorprofile.NoTTY,
		false,
		doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: image},
		doupcore.TaskStarted{
			ID:     "pull:1:1",
			Parent: "pull:1",
			Kind:   doupcore.TaskPullPart,
			Label:  "part 1",
			Unit:   doupcore.UnitBytes,
			Total:  10,
		},
		doupcore.TaskProgress{ID: "pull:1:1", Done: 5, Total: 10},
		doupcore.TaskFinished{ID: "pull:1:1"},
		doupcore.TaskStarted{
			ID:    "lookup:0",
			Repo:  &repo,
			Kind:  doupcore.TaskLookup,
			Label: "lookup",
			Unit:  doupcore.UnitCount,
			Total: 3,
		},
		doupcore.TaskProgress{ID: "lookup:0", Repo: &repo, Done: 1, Total: 3},
		doupcore.TaskFinished{ID: "lookup:0", Repo: &repo},
		doupcore.TaskFinished{ID: "pull:1"},
		doupcore.TaskStarted{ID: "pull:2", Kind: doupcore.TaskPull, Label: image},
		doupcore.TaskFinished{ID: "pull:2", Err: errors.New("failed to pull " + image + ": access denied")},
		doupcore.TaskFinished{ID: "unknown"},
	)

	assert.Equal(t, strings.Join([]string{
		image + ": started",
		image + ": finished",
		image + ": started",
		image + ": failed: failed to pull " + image + ": access denied",
	}, "\n")+"\n", got)
}

func TestTaskLinesAreMaskedAndQuietable(t *testing.T) {
	var buf bytes.Buffer
	s := &secrets{}
	s.add("hunter2")
	p := newProgress(&buf, colorprofile.NoTTY, s, false)
	p.observe(doupcore.TaskStarted{ID: "pull:1", Label: "image"})
	p.observe(doupcore.TaskFinished{ID: "pull:1", Err: errors.New("password=hunter2")})
	assert.NotContains(t, buf.String(), "hunter2")
	assert.Contains(t, buf.String(), "failed: password=<redacted>")
}

// Scenario: "Denied pull".
func TestADeniedPullIsShownSafelyInTheLineAndTheReport(t *testing.T) {
	const image = "ghcr.io/acme/go:1"
	failure := errors.New("failed to pull " + image + ": access denied")
	r := runDoup(
		t,
		nil,
		fakes{local: func(_ context.Context, _ string, opts doupcore.Options) (*doupcore.UpdateReport, error) {
			report := &doupcore.RepoReport{
				Repo: testRepo, Err: &doupcore.RepoError{Stage: doupcore.StagePlugins, Plugin: "go", Err: failure},
			}
			run := &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{report}}
			opts.Observer(doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: image})
			opts.Observer(doupcore.TaskFinished{ID: "pull:1", Err: failure})
			opts.Observer(doupcore.RepoFinished{Repo: testRepo, Report: report})
			return run, nil
		}},
		"update",
		"--local",
	)

	assert.Contains(t, r.stderr, image+": failed: failed to pull "+image+": access denied")
	assert.Contains(t, r.stderr, "failed to load the repo's plugins")
	assert.Contains(t, r.stdout+r.stderr, "access denied")
	assert.NotContains(t, r.stdout+r.stderr, "hunter2")
}
