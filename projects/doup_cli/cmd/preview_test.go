//go:build preview

package main

import (
	"os"
	"strings"
	"testing"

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

// Scenario: "Scenarios cover the cases a renderer must handle".
func TestEveryScenarioIsAValidEventStream(t *testing.T) {
	require.Equal(t, []string{
		"typical", "many-repos", "pulls", "long-lookup", "failed-pull", "failed-repo", "nothing-to-do",
		"unknown-total",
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
			assert.Contains(t, r.stderr, "doup "+version+": updating ")
			assert.Contains(t, r.stderr, "doup: finished ")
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
	assert.Contains(t, r.stderr, "updating 1 repo")
	assert.Contains(t, r.stderr, "ghcr.io/brad-jones/doup-openspec/go:1.0.0: started")
	assert.Contains(t, r.stderr, "ghcr.io/brad-jones/doup-openspec/go:1.0.0: finished")
	assert.Equal(t, 1, strings.Count(r.stderr, "go:1.0.0: finished"))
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
