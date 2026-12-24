package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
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

// emit is a local run reporting events, then report.
func emit(report *doupcore.UpdateReport, events ...doupcore.Event) fakes {
	return fakes{local: func(_ context.Context, _ string, opts doupcore.Options) (*doupcore.UpdateReport, error) {
		if opts.Observer != nil {
			for _, e := range events {
				opts.Observer(e)
			}
		}
		return report, nil
	}}
}

var (
	leadingTime = regexp.MustCompile(`(?m)^\S+ `)
	tookMS      = regexp.MustCompile(`took_ms=\d+`)
)

// untimed is stderr's records without their times & durations, which change from run to run.
func untimed(stderr string) string {
	return tookMS.ReplaceAllString(leadingTime.ReplaceAllString(stderr, ""), "took_ms=N")
}

const pulledImage = "ghcr.io/acme/go:1"

// everyEvent is a local dry run reporting one of every event, & its report.
func everyEvent() (*doupcore.UpdateReport, []doupcore.Event) {
	done := doupcore.Outcome{Kind: doupcore.OutcomeDone, URL: "https://github.com/acme/app/pull/12"}
	repo := &doupcore.RepoReport{Repo: testRepo, Actions: []doupcore.ActionResult{
		{Action: createSync, Outcome: done},
		{
			Action:  doupcore.Action{Kind: doupcore.ActionSkip, Update: createSync.Update},
			Outcome: doupcore.Outcome{Kind: doupcore.OutcomeSkipped},
		},
	}}
	report := &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{repo}}
	return report, []doupcore.Event{
		doupcore.RunStarted{Repos: 1, DryRun: true},
		doupcore.RepoStarted{Repo: testRepo},
		doupcore.StageEntered{Repo: testRepo, Stage: doupcore.StageClone},
		doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: pulledImage},
		doupcore.TaskStarted{
			ID: "pull:1:1", Parent: "pull:1", Kind: doupcore.TaskPullPart, Label: "1", Unit: doupcore.UnitBytes,
			Total: 2048,
		},
		doupcore.TaskProgress{ID: "pull:1:1", Done: 1024, Total: 2048},
		doupcore.TaskFinished{ID: "pull:1:1"},
		doupcore.TaskFinished{ID: "pull:1"},
		doupcore.UpdateAvailable{
			Repo: testRepo, Plugin: "go", Dependency: "golang.org/x/sync", Current: "0.7.0",
			Next: "0.8.0", Latest: "0.9.0",
		},
		doupcore.BranchInspecting{Repo: testRepo, Branch: "doup/go/a"},
		doupcore.BranchInspected{Repo: testRepo, Branch: "doup/go/a", Done: 1, Total: 2},
		doupcore.BranchInspected{Repo: testRepo, Branch: "doup/go/b", Done: 2, Total: 2, Err: errors.New("no merge base")},
		doupcore.ActionPlanned{Repo: testRepo, Action: createSync},
		doupcore.ActionFinished{Repo: testRepo, Action: createSync, Outcome: done},
		doupcore.ActionFinished{
			Repo: testRepo, Action: createSync,
			Outcome: doupcore.Outcome{Kind: doupcore.OutcomeFailed, Err: errors.New("push rejected")},
		},
		doupcore.RepoFinished{Repo: testRepo, Report: repo},
		doupcore.RunFinished{Report: report},
	}
}

// Scenarios: "CI", "Failed action" & "Branch inspection".
func TestEveryEventIsAPlainRecord(t *testing.T) {
	report, events := everyEvent()
	r := runDoup(t, nil, emit(report, events...), "update", "--local")
	require.Equal(t, 0, r.code, r.stderr)
	origin := testRepo.Origin
	create := `action="create PR: go golang.org/x/sync 0.7.0 -> 0.8.0 (next)"`
	assert.Equal(t, strings.Join([]string{
		"INFO  run started version=" + version + " repos=1 dry_run=true local=true",
		"INFO  repo started repo=" + origin,
		"INFO  stage repo=" + origin + " stage=clone",
		"INFO  pull started image=" + pulledImage,
		"INFO  pull finished image=" + pulledImage + " bytes=2048 took_ms=N",
		"INFO  update available repo=" + origin + " plugin=go dependency=golang.org/x/sync current=0.7.0 next=0.8.0 " +
			"latest=0.9.0",
		"INFO  branch inspected repo=" + origin + " branch=doup/go/a done=1 total=2",
		"WARN  branch inspected repo=" + origin + ` branch=doup/go/b done=2 total=2 error="no merge base"`,
		"INFO  action planned repo=" + origin + " " + create,
		"INFO  action finished repo=" + origin + " " + create + " outcome=done url=https://github.com/acme/app/pull/12",
		"ERROR action finished repo=" + origin + " " + create + ` outcome=failed error="push rejected"`,
		"INFO  repo finished repo=" + origin + ` took_ms=N outcome="1 done, 1 skipped"`,
		"INFO  run finished repos=1 not_successful=0 took_ms=N",
	}, "\n")+"\n", untimed(r.stderr))
	assert.Regexp(t, startsWithTime, r.stderr, "every record is timestamped")
}

// Scenario: "JSON".
func TestPlainRecordsAreJSONWithJSONLogs(t *testing.T) {
	report, events := everyEvent()
	r := runDoup(t, nil, emit(report, events...), "update", "--local", "--log-format", "json")
	require.Equal(t, 0, r.code, r.stderr)
	records := map[string][]map[string]any{}
	for line := range strings.Lines(r.stderr) {
		var record map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &record), line)
		assert.Contains(t, record, "time")
		event, ok := record["event"].(string)
		require.True(t, ok, "every progress record names its event: %s", line)
		records[event] = append(records[event], record)
	}
	assert.Len(t, records, 11)
	update := records["update_available"][0]
	assert.Equal(t, "INFO", update["level"])
	assert.Equal(t, "update available", update["msg"])
	assert.Equal(t, testRepo.Origin, update["repo"])
	assert.Equal(t, "0.8.0", update["next"])
	pull := records["pull_finished"][0]
	assert.InDelta(t, 2048, pull["bytes"], 0, "sizes are integer bytes")
	assert.IsType(t, float64(0), pull["took_ms"], "durations are integer milliseconds")
	failed := records["action_finished"][1]
	assert.Equal(t, "ERROR", failed["level"])
	assert.Equal(t, "push rejected", failed["error"])
}

// Scenarios: "Image pulled", "Pull fails" & "Lookup task".
func TestPlainProgressSkipsTheNoise(t *testing.T) {
	repo := testRepo
	failure := errors.New("failed to pull " + pulledImage + ": access denied")
	r := runDoup(t, nil, emit(&doupcore.UpdateReport{},
		doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: pulledImage},
		doupcore.TaskStarted{
			ID: "pull:1:1", Parent: "pull:1", Kind: doupcore.TaskPullPart, Label: "1", Unit: doupcore.UnitBytes,
			Total: 10,
		},
		doupcore.TaskProgress{ID: "pull:1:1", Done: 5, Total: 10},
		doupcore.TaskStarted{
			ID: "lookup:0", Repo: &repo, Kind: doupcore.TaskLookup, Label: "lookup", Unit: doupcore.UnitCount, Total: 3,
		},
		doupcore.TaskProgress{ID: "lookup:0", Repo: &repo, Done: 1, Total: 3},
		doupcore.TaskFinished{ID: "lookup:0", Repo: &repo},
		doupcore.TaskFinished{ID: "pull:1:1", Err: failure},
		doupcore.TaskFinished{ID: "pull:1", Err: failure},
		doupcore.TaskFinished{ID: "unknown"},
		doupcore.BranchInspecting{Repo: testRepo, Branch: "doup/go/a"},
	), "update", "--local")
	assert.Equal(t, strings.Join([]string{
		"INFO  pull started image=" + pulledImage,
		"ERROR pull finished image=" + pulledImage + ` bytes=5 took_ms=N error="failed to pull ` + pulledImage +
			`: access denied"`,
	}, "\n")+"\n", untimed(r.stderr))
}

func TestARepoFailureIsAnErrorRecord(t *testing.T) {
	r := runDoup(t, nil, emit(&doupcore.UpdateReport{},
		doupcore.RepoFinished{Repo: testRepo, Report: &doupcore.RepoReport{
			Err: &doupcore.RepoError{Stage: doupcore.StageClone, Err: errors.New("not found")},
		}},
		doupcore.RepoFinished{Repo: testRepo, Report: &doupcore.RepoReport{
			DependencyErrors: []*doupcore.DependencyError{{}, {}},
		}},
	), "update", "--local")
	assert.Equal(t, strings.Join([]string{
		"ERROR repo finished repo=" + testRepo.Origin + ` outcome=failed error="failed to clone the repo: not found"`,
		"ERROR repo finished repo=" + testRepo.Origin + ` outcome="2 dependency errors"`,
	}, "\n")+"\n", untimed(r.stderr))
}

// Scenario: "Token in origin" of cli/progress.
func TestPlainRecordsAreMasked(t *testing.T) {
	f := emit(&doupcore.UpdateReport{},
		doupcore.RepoStarted{Repo: doupcore.RepoID{Origin: "https://x-access-token@github.com/acme/hunter2"}},
		doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: "image"},
		doupcore.TaskFinished{ID: "pull:1", Err: errors.New("password=hunter2")},
	)
	f.configure = func(a *app) { a.secrets.add("hunter2") }
	for _, format := range []string{"human", "json"} {
		r := runDoup(t, nil, f, "update", "--local", "--log-format", format)
		assert.NotContains(t, r.stderr, "hunter2")
		assert.Contains(t, r.stderr, "password=<redacted>")
	}
}

func TestProgressIsStyledOnlyForATerminal(t *testing.T) {
	assert.Equal(t, colorprofile.NoTTY, detectProfile(&bytes.Buffer{}, nil))
	assert.Equal(t, colorprofile.NoTTY, detectProfile(&bytes.Buffer{}, []string{"NO_COLOR=1"}))
	// Only the env given is read, so forcing colour in it is enough, whatever the process env.
	assert.NotEqual(t, colorprofile.NoTTY, detectProfile(&bytes.Buffer{}, []string{"CLICOLOR_FORCE=1"}))
	assert.Equal(t, colorprofile.NoTTY, detectProfile(&bytes.Buffer{}, []string{"CLICOLOR_FORCE=1", "NO_COLOR=1"}))
}

// emitUpdate is a local run reporting an update opened.
var emitUpdate = func() fakes {
	done := doupcore.Outcome{Kind: doupcore.OutcomeDone, URL: "https://github.com/acme/app/pull/12"}
	report := &doupcore.RepoReport{Repo: testRepo, Actions: []doupcore.ActionResult{{Action: createSync, Outcome: done}}}
	run := &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{report}}
	return emit(run,
		doupcore.RunStarted{Repos: 1},
		doupcore.RepoStarted{Repo: testRepo},
		doupcore.StageEntered{Repo: testRepo, Stage: doupcore.StageClone},
		doupcore.UpdateAvailable{
			Repo: testRepo, Plugin: "go", Dependency: "golang.org/x/sync", Current: "0.7.0", Next: "0.8.0",
			Latest: "0.8.0",
		},
		doupcore.ActionPlanned{Repo: testRepo, Action: createSync},
		doupcore.ActionFinished{Repo: testRepo, Action: createSync, Outcome: done},
		doupcore.RepoFinished{Repo: testRepo, Report: report},
		doupcore.RunFinished{Report: run},
	)
}()

// Scenarios: "Update found & opened" & "Piped report".
func TestProgressIsWrittenToStandardErrorAsItHappens(t *testing.T) {
	r := runDoup(t, nil, emitUpdate, "update", "--local")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, "update available repo="+testRepo.Origin+" plugin=go dependency=golang.org/x/sync "+
		"current=0.7.0 next=0.8.0 latest=0.8.0\n")
	assert.Contains(t, r.stderr, "url=https://github.com/acme/app/pull/12\n")
	assert.NotContains(t, r.stdout, "update available", "progress never goes to stdout")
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

// Scenario: "Denied pull".
func TestADeniedPullIsShownSafelyInTheProgressAndTheReport(t *testing.T) {
	failure := errors.New("failed to pull " + pulledImage + ": access denied")
	report := &doupcore.RepoReport{
		Repo: testRepo, Err: &doupcore.RepoError{Stage: doupcore.StagePlugins, Plugin: "go", Err: failure},
	}
	r := runDoup(t, nil, emit(&doupcore.UpdateReport{Repos: []*doupcore.RepoReport{report}},
		doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: pulledImage},
		doupcore.TaskFinished{ID: "pull:1", Err: failure},
		doupcore.RepoFinished{Repo: testRepo, Report: report},
	), "update", "--local")

	assert.Contains(t, r.stderr, "pull finished image="+pulledImage)
	assert.Contains(t, r.stderr, `error="failed to pull `+pulledImage+`: access denied"`)
	assert.Contains(t, r.stderr, "failed to load the repo's plugins")
	assert.Contains(t, r.stdout, "access denied")
}

// actionWithTools are an update started, applying with three tools: one writing 50 lines & exiting 0, one writing 50
// lines & exiting 1, & one whose image can't be pulled.
func actionWithTools() []doupcore.Event {
	events := []doupcore.Event{
		doupcore.ActionPlanned{Repo: testRepo, ID: 0, Action: createSync},
		doupcore.ActionStarted{Repo: testRepo, ID: 0, Action: createSync},
		doupcore.ActionStep{Repo: testRepo, ID: 0, Step: doupcore.StepApply},
	}
	for tool, exit := range []int{0, 1} {
		events = append(events, doupcore.ToolStarted{
			Repo: testRepo, Action: 0, Tool: tool + 1, Image: "golang:1.27", Command: "go mod tidy",
			Dir: "/workspace/projects/app",
		})
		for i := range 50 {
			events = append(events, doupcore.ActionOutput{
				Repo: testRepo, ID: 0, Source: doupcore.OutputTool, Line: fmt.Sprintf("line %d", i),
			})
		}
		events = append(events, doupcore.ToolFinished{Repo: testRepo, Action: 0, Tool: tool + 1, ExitCode: new(exit)})
	}
	return append(events,
		doupcore.ToolStarted{Repo: testRepo, Action: 0, Tool: 3, Image: "nope", Command: "true", Dir: "/workspace"},
		doupcore.ToolFinished{Repo: testRepo, Action: 0, Tool: 3, Err: errors.New("the image nope couldn't be pulled")},
	)
}

// Scenarios: "Tool finished", "Tool couldn't be run", "Action started" & "Tool output".
func TestPlainRecordsOfActionsAndTools(t *testing.T) {
	r := runDoup(t, nil, emit(&doupcore.UpdateReport{}, actionWithTools()...), "update", "--local")
	require.Equal(t, 0, r.code, r.stderr)
	origin := testRepo.Origin
	action := `action="create PR: go golang.org/x/sync 0.7.0 -> 0.8.0 (next)"`
	assert.Equal(t, strings.Join([]string{
		"INFO  action planned repo=" + origin + " " + action,
		"INFO  action started repo=" + origin + " " + action,
		"WARN  tool finished repo=" + origin + " " + action + ` image=golang:1.27 command="go mod tidy" ` +
			"dir=/workspace/projects/app exit_code=1 took_ms=N",
		"WARN  tool finished repo=" + origin + " " + action + " image=nope command=true dir=/workspace took_ms=N " +
			`error="the image nope couldn't be pulled"`,
	}, "\n")+"\n", untimed(r.stderr),
		"one record per tool that didn't exit with code 0, & none for a tool's start, steps or lines")

	r = runDoup(t, nil, emit(&doupcore.UpdateReport{}, actionWithTools()...), "update", "--local",
		"--log-format", "json")
	require.Equal(t, 0, r.code, r.stderr)
	var records []map[string]any
	for line := range strings.Lines(r.stderr) {
		var record map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &record), line)
		records = append(records, record)
	}
	require.Len(t, records, 4)
	assert.Equal(t, "action_started", records[1]["event"])
	tool := records[2]
	assert.Equal(t, "tool_finished", tool["event"])
	assert.Equal(t, "WARN", tool["level"])
	assert.Equal(t, "go mod tidy", tool["command"])
	assert.Equal(t, "/workspace/projects/app", tool["dir"])
	assert.InDelta(t, 1, tool["exit_code"], 0)
	assert.IsType(t, float64(0), tool["took_ms"])
	assert.NotContains(t, records[3], "exit_code")
}
