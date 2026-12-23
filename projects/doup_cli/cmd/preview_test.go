//go:build preview

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// checkScenario fails the test unless the events are a valid stream, as the specs say a run's are.
func checkScenario(t *testing.T, steps []step) {
	t.Helper()
	require.NotEmpty(t, steps)
	assert.IsType(t, doupcore.RunStarted{}, steps[0].event, "the run starts first")
	assert.IsType(t, doupcore.RunFinished{}, steps[len(steps)-1].event, "the run ends last")
	started := map[doupcore.TaskID]doupcore.TaskStarted{}
	finished := map[doupcore.TaskID]bool{}
	repos := map[doupcore.RepoID]string{}
	type actionKey struct {
		repo doupcore.RepoID
		id   doupcore.ActionID
	}
	actions := map[actionKey]string{}
	tools := map[actionKey]int{}
	// carriedOut is that an action's step, tool or output comes between its start & its end.
	carriedOut := func(repo doupcore.RepoID, id doupcore.ActionID) {
		assert.Equal(t, "started", actions[actionKey{repo, id}], "action %d of %s is being carried out", id, repo.Origin)
	}
	for i, s := range steps {
		if i > 0 {
			assert.GreaterOrEqual(t, s.at, steps[i-1].at, "events are in time order")
		}
		switch e := s.event.(type) {
		case doupcore.RunStarted:
			assert.Zero(t, i, "one run start")
		case doupcore.RunFinished:
			assert.Equal(t, len(steps)-1, i, "one run end")
			for id := range started {
				assert.True(t, finished[id], "task %s ended before the run did", id)
			}
		case doupcore.RepoStarted:
			repos[e.Repo] = "started"
		case doupcore.RepoFinished:
			assert.Equal(t, "started", repos[e.Repo])
			repos[e.Repo] = "finished"
			for key, state := range actions {
				if key.repo == e.Repo {
					assert.NotEqual(t, "started", state, "action %d ended before its repo", key.id)
				}
			}
		case doupcore.ActionPlanned:
			assert.NotContains(t, actions, actionKey{e.Repo, e.ID}, "action ids are unique")
			actions[actionKey{e.Repo, e.ID}] = "planned"
		case doupcore.ActionStarted:
			assert.Equal(t, "planned", actions[actionKey{e.Repo, e.ID}], "an action starts once, after it is planned")
			actions[actionKey{e.Repo, e.ID}] = "started"
		case doupcore.ActionStep:
			carriedOut(e.Repo, e.ID)
		case doupcore.ActionOutput:
			carriedOut(e.Repo, e.ID)
			assert.NotEmpty(t, e.Line)
		case doupcore.ToolStarted:
			carriedOut(e.Repo, e.Action)
			assert.Zero(t, tools[actionKey{e.Repo, e.Action}], "a tool at a time")
			tools[actionKey{e.Repo, e.Action}] = e.Tool
		case doupcore.ToolFinished:
			carriedOut(e.Repo, e.Action)
			assert.Equal(t, e.Tool, tools[actionKey{e.Repo, e.Action}], "a tool ends after it starts")
			tools[actionKey{e.Repo, e.Action}] = 0
		case doupcore.ActionFinished:
			assert.Contains(t, []string{"planned", "started"}, actions[actionKey{e.Repo, e.ID}], "an action ends once")
			actions[actionKey{e.Repo, e.ID}] = "finished"
		case doupcore.StageEntered:
			assert.Equal(t, "started", repos[e.Repo], "stages come between a repo's start & end")
		case doupcore.TaskStarted:
			assert.NotContains(t, started, e.ID, "ids are unique")
			if e.Parent != "" {
				parent, ok := started[e.Parent]
				assert.True(t, ok, "a part starts after its parent")
				assert.False(t, finished[e.Parent], "a part starts inside its parent")
				assert.Equal(t, parent.Repo, e.Repo)
			}
			started[e.ID] = e
		case doupcore.TaskProgress:
			assert.Contains(t, started, e.ID, "a task starts before its updates")
			assert.False(t, finished[e.ID], "no update after a task's end")
		case doupcore.TaskFinished:
			assert.Contains(t, started, e.ID)
			assert.False(t, finished[e.ID], "one end")
			for id, task := range started {
				if task.Parent == e.ID {
					assert.True(t, finished[id], "part %s ends before its parent", id)
				}
			}
			finished[e.ID] = true
		}
	}
	for repo, state := range repos {
		assert.Equal(t, "finished", state, "repo %s ended", repo.Origin)
	}
}

// Scenarios: "Scenarios cover the cases a renderer must handle" & "Scenarios cover a large run & an interrupted run".
func TestEveryScenarioIsAValidEventStream(t *testing.T) {
	require.Equal(t, []string{
		"typical", "many-repos", "pulls", "long-lookup", "failed-pull", "failed-repo", "nothing-to-do",
		"unknown-total", "execute", "interrupted",
	}, scenarioNames())
	for _, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			steps, report := s.build()
			checkScenario(t, steps)
			assert.NotNil(t, report)
			again, _ := s.build()
			assert.Equal(t, len(steps), len(again), "a scenario is the same every time")
		})
	}
}

// Scenarios: "Play the default scenario", "No side effects" & "Instant".
func TestPlayingEveryScenarioChangesNothing(t *testing.T) {
	for _, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			r := runDoup(t, nil, fakes{}, "preview-progress", s.name, "--speed", "0")

			require.Equal(t, 0, r.code, r.stderr)
			assert.Contains(t, r.stderr, "run started version="+version)
			assert.Contains(t, r.stderr, "run finished repos=")
			assert.Contains(t, r.stdout, "not successful", "the mocked report is written")
			assert.Nil(t, r.update, "the real pipeline never runs")
			assert.Nil(t, r.local)
			entries, err := os.ReadDir(".")
			require.NoError(t, err)
			assert.Empty(t, entries, "no file is written")
		})
	}
}

func TestTheDefaultScenarioIsTypical(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "preview-progress", "--speed", "0")

	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, "run started version="+version+" repos=1")
	assert.Contains(t, r.stderr, "pull started image=ghcr.io/brad-jones/doup-openspec/go:1.0.0")
	assert.Equal(t, 1, strings.Count(r.stderr, "pull finished image=ghcr.io/brad-jones/doup-openspec/go:1.0.0"))
}

// Scenario: "List".
func TestListNamesEveryScenario(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "preview-progress", "--list")

	require.Equal(t, 0, r.code, r.stderr)
	for _, s := range scenarios {
		assert.Contains(t, r.stdout, s.name+" ")
		assert.Contains(t, r.stdout, s.description)
	}
	assert.Equal(t, len(scenarios), strings.Count(r.stdout, "\n"), "a line each")
}

// Scenario: "Unknown scenario".
func TestAnUnknownScenarioNamesTheOnesThereAre(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "preview-progress", "nope")

	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, `unknown scenario "nope"`)
	assert.Contains(t, r.stderr, strings.Join(scenarioNames(), ", "))
}

// Scenario: "Quiet".
func TestQuietPlaysWithoutProgress(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "preview-progress", "-q", "--speed", "0")

	require.Equal(t, 0, r.code, r.stderr)
	assert.Empty(t, r.stderr)
	assert.Contains(t, r.stdout, "not successful")
}

func TestASpeedCantBeNegative(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "preview-progress", "--speed", "-1")

	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "--speed")
}

// Every scenario plays live too, fast enough for a test but slow enough for frames to be drawn while events arrive.
func TestPlayingEveryScenarioLive(t *testing.T) {
	for _, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			r := runDoup(t, nil, fakes{configure: onTerminal}, "preview-progress", s.name, "--speed", "40")

			require.Equal(t, 0, r.code, r.stderr)
			assert.True(t, r.app.liveProgress)
			assert.Contains(t, r.stderr, "doup "+version+": updating ")
			assert.True(t, strings.HasSuffix(r.stderr, "not successful\n") || strings.HasSuffix(r.stderr, "\x1b[J"),
				"the region is gone by the end: %q", r.stderr[max(len(r.stderr)-80, 0):])
		})
	}
}

// Scenario: "Plain in a terminal".
func TestPlainProgressPlaysAsRecordsInATerminal(t *testing.T) {
	r := runDoup(t, nil, fakes{configure: onTerminal}, "preview-progress", "--progress", "plain", "--speed", "0")

	require.Equal(t, 0, r.code, r.stderr)
	assert.False(t, r.app.liveProgress)
	assert.Regexp(t, startsWithTime, r.stderr)
	assert.Contains(t, r.stderr, "INFO  run started version="+version)
	assert.NotContains(t, r.stderr, "\x1b[")
}

// Scenario: "Interrupted".
func TestTheInterruptedScenarioShowsTheRunStopping(t *testing.T) {
	r := runDoup(t, nil, fakes{configure: onTerminal}, "preview-progress", "interrupted", "--speed", "4")

	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, "stopping, cleaning up…")
	assert.Contains(t, r.stderr, "doup: finished 3 repos in ")
	assert.Equal(t, 3, strings.Count(r.stderr, "failed: failed to look up the repo's versions: context canceled"),
		"every repo ends cancelled")
}

// Scenario: "Execute".
func TestTheExecuteScenarioShowsEachAction(t *testing.T) {
	r := runDoup(t, nil, fakes{configure: onTerminal}, "preview-progress", "execute", "--speed", "20")

	require.Equal(t, 0, r.code, r.stderr)
	assert.Regexp(t, `execute +\d+/16 actions · \d+ queued`, ansi.Strip(r.stderr), "the repo's row counts the queued")
	assert.Regexp(t, `╰ go (get \S+|mod tidy) go: `, ansi.Strip(r.stderr), "a row below with the tool & its latest line")
	assert.Contains(t, ansi.Strip(r.stderr), "failed: update PR #7: go "+previewFailingDependency+
		" v1.49.1 -> v1.51.1 (next): failed to apply the update (update PR #7: go "+previewFailingDependency+
		" v1.49.1 -> v1.51.1 (next)): go mod tidy in /workspace: exit 1: go: ", "the failed update's line, with the error")
}

// Scenario: "Execute plain".
func TestTheExecuteScenarioPlaysAsRecords(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "preview-progress", "execute", "--progress", "plain", "--speed", "0")

	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, 16, strings.Count(r.stderr, "INFO  action started "), "each update, the close & the delete")
	assert.Equal(t, 1, strings.Count(r.stderr, " tool finished "), "only the tool that didn't exit with code 0")
	assert.Equal(t, 1, strings.Count(r.stderr, "WARN  tool finished "))
	assert.Contains(t, r.stderr, `command="go mod tidy" dir=/workspace exit_code=1 took_ms=`)
	assert.NotContains(t, r.stderr, "go: downloading", "no record per output line")
}
