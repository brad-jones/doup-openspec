package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

var t0 = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

// at is ms after t0.
func at(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }

// timed is an event & when it happened, in ms after t0.
type timed struct {
	ms    int
	event doupcore.Event
}

// replay applies events to a fresh state, returning it & the permanent lines, unstyled.
func replay(local bool, events ...timed) (*progressState, []string) {
	s := newProgressState(local)
	var lines []string
	for _, e := range events {
		if line := s.apply(e.event, at(e.ms)); line != "" {
			lines = append(lines, ansi.Strip(line))
		}
	}
	return s, lines
}

// frame is s's frame at ms, unstyled.
func frame(s *progressState, ms, width, height int, stopping bool) []string {
	rows := view(s, at(ms), width, height, stopping)
	for i, row := range rows {
		rows[i] = ansi.Strip(row)
	}
	return rows
}

func untimedEvents(events []doupcore.Event) []timed {
	out := make([]timed, len(events))
	for i, e := range events {
		out[i] = timed{event: e}
	}
	return out
}

// Scenarios: "One update" & "Dry run".
func TestLiveProgressKeepsOnlyResults(t *testing.T) {
	_, events := everyEvent()
	_, lines := replay(true, untimedEvents(events)...)
	origin := testRepo.Origin
	create := "create PR: go golang.org/x/sync 0.7.0 -> 0.8.0 (next)"
	assert.Equal(t, []string{
		"doup " + version + ": updating 1 repo (local, dry run)",
		"◆ " + pulledImage + " pulled 2 KiB in 0.0s",
		"▲ " + origin + " go golang.org/x/sync 0.7.0 -> next 0.8.0 -> latest 0.9.0",
		"▲ " + origin + " left doup/go/b alone, as it couldn't be compared: no merge base",
		"● " + origin + " planned: " + create,
		"◆ " + origin + " done: " + create + " https://github.com/acme/app/pull/12",
		"■ " + origin + " failed: " + create + ": push rejected",
		"◆ " + origin + " finished: 1 done, 1 skipped in 0.0s",
		"doup: finished 1 repo in 0.0s, 0 not successful",
	}, lines)

	events[0] = doupcore.RunStarted{Repos: 1}
	_, lines = replay(false, untimedEvents(events)...)
	for _, line := range lines {
		assert.NotContains(t, line, "planned", "a real run's planned actions are shown in the region only")
	}
}

func TestLiveProgressShowsFailures(t *testing.T) {
	failure := errors.New("failed to pull " + pulledImage + ": access denied")
	_, lines := replay(false,
		timed{0, doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: pulledImage}},
		timed{0, doupcore.TaskFinished{ID: "pull:1", Err: failure}},
		timed{0, doupcore.RepoStarted{Repo: testRepo}},
		timed{0, doupcore.RepoFinished{Repo: testRepo, Report: &doupcore.RepoReport{
			Err: &doupcore.RepoError{Stage: doupcore.StageClone, Err: errors.New("not found")},
		}}},
	)
	assert.Equal(t, []string{
		"■ " + pulledImage + " failed: failed to pull " + pulledImage + ": access denied",
		"■ " + testRepo.Origin + " failed: failed to clone the repo: not found",
	}, lines)
}

// Scenario: "Token in origin" of cli/progress, live.
func TestLiveProgressIsMasked(t *testing.T) {
	f := emit(&doupcore.UpdateReport{},
		doupcore.RunStarted{Repos: 1},
		doupcore.RepoStarted{Repo: doupcore.RepoID{Origin: "https://github.com/acme/hunter2"}},
		doupcore.RepoFinished{
			Repo: doupcore.RepoID{Origin: "https://github.com/acme/hunter2"},
			Report: &doupcore.RepoReport{
				Err: &doupcore.RepoError{Stage: doupcore.StageClone, Err: errors.New("password=hunter2")},
			},
		},
	)
	f.configure = func(a *app) {
		onTerminal(a)
		a.secrets.add("hunter2")
	}
	r := runDoup(t, nil, f, "update", "--local")
	assert.True(t, r.app.liveProgress)
	assert.NotContains(t, r.stderr, "hunter2")
	assert.Contains(t, r.stderr, "password=<redacted>")
}

// twoRepos is a run of 2 repos: one waiting on a pull with parts of known & unknown size, one looking up versions.
func twoRepos() *progressState {
	api := doupcore.RepoID{Index: 1, Origin: "https://github.com/acme/api.git"}
	s, _ := replay(false,
		timed{0, doupcore.RunStarted{Repos: 2}},
		timed{0, doupcore.RepoStarted{Repo: doupcore.RepoID{Origin: "https://x-access-token@github.com/acme/app.git"}}},
		timed{0, doupcore.StageEntered{Stage: doupcore.StagePlugins}},
		timed{100, doupcore.RepoStarted{Repo: api}},
		timed{100, doupcore.StageEntered{Repo: api, Stage: doupcore.StageLookup}},
		timed{100, doupcore.TaskStarted{
			ID: "lookup:1", Repo: &api, Kind: doupcore.TaskLookup, Unit: doupcore.UnitCount, Total: 40,
		}},
		timed{900, doupcore.TaskProgress{ID: "lookup:1", Repo: &api, Done: 23, Total: 40}},
		timed{900, doupcore.UpdateAvailable{Repo: api, Plugin: "go", Dependency: "x", Current: "1", Next: "2"}},
		timed{200, doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: pulledImage}},
		timed{250, pullPart("pull:1", 1, 20<<20)},
		timed{250, pullPart("pull:1", 2, 0)},
		timed{250, pullPart("pull:1", 3, 1<<20)},
		timed{900, doupcore.TaskProgress{ID: "pull:1:1", Done: 10 << 20, Total: 20 << 20}},
		timed{900, doupcore.TaskProgress{ID: "pull:1:2", Done: 300 << 10}},
		timed{900, doupcore.TaskFinished{ID: "pull:1:3"}},
	)
	return s
}

func pullPart(pull doupcore.TaskID, n int, total int64) doupcore.TaskStarted {
	label := string(rune('0' + n))
	return doupcore.TaskStarted{
		ID: pull + doupcore.TaskID(":"+label), Parent: pull, Kind: doupcore.TaskPullPart, Label: label,
		Unit: doupcore.UnitBytes, Total: total,
	}
}

// Scenarios: "Lookup" & "Pull with parts".
func TestASmallRunShowsARowPerRepoAndPull(t *testing.T) {
	assert.Equal(t, []string{
		"⠋ " + pulledImage + "  pulling 11.3 MiB",
		"    1   ▌▌▌▌▌▌▌▌▌▌▌▌░░░░░░░░░░░░ 10.0 MiB / 20.0 MiB",
		"    2   ░░░░░░░░░██████░░░░░░░░░ 300 KiB",
		"    1 complete",
		"⠹ github.com/acme/app  plugins   waiting on images  1.0s",
		"⠹ github.com/acme/api  lookup    ▌▌▌▌▌▌▌▌▌▌▌▌▌▌░░░░░░░░░░ 23/40  1 update  0.9s",
		"0/2 repos done · 1.0s",
	}, frame(twoRepos(), 1000, 80, 24, false))
}

// Scenario: "Many parts".
func TestAPullShowsSomeOfItsParts(t *testing.T) {
	events := []timed{
		{0, doupcore.RunStarted{Repos: 1}},
		{0, doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: pulledImage}},
	}
	for n := 1; n <= 7; n++ {
		events = append(events, timed{0, pullPart("pull:1", n, 1<<20)})
	}
	events = append(events, timed{0, doupcore.TaskFinished{ID: "pull:1:7"}})
	s, _ := replay(false, events...)
	rows := frame(s, 0, 80, 24, false)
	require.Len(t, rows, 7)
	assert.Equal(t, "⠋ "+pulledImage+"  pulling 1.0 MiB / 7.0 MiB", rows[0])
	assert.Equal(t, "    +2 more downloading, 1 complete", rows[5])
}

// Scenario: "More repos than fit".
func TestReposBeyondTheHeightAreCounted(t *testing.T) {
	events := []timed{{0, doupcore.RunStarted{Repos: 5}}}
	for i := range 5 {
		events = append(
			events,
			timed{0, doupcore.RepoStarted{Repo: doupcore.RepoID{Index: i, Origin: "o/" + string(rune('a'+i))}}},
		)
	}
	s, _ := replay(false, events...)
	assert.Equal(t, []string{
		"⠋ o/a  clone     0.0s",
		"⠋ o/b  clone     0.0s",
		"⠋ o/c  clone     0.0s",
		"  +2 more repos",
		"0/5 repos done · 0.0s",
	}, frame(s, 0, 80, 6, false), "6 lines tall: 5 for the region, the last being the summary")
}

func TestARepoRowSaysWhatItIsDoing(t *testing.T) {
	s, _ := replay(false,
		timed{0, doupcore.RunStarted{Repos: 1}},
		timed{0, doupcore.RepoStarted{Repo: testRepo}},
		timed{0, doupcore.StageEntered{Repo: testRepo, Stage: doupcore.StageObserve}},
		timed{0, doupcore.BranchInspected{Repo: testRepo, Branch: "doup/go/a", Done: 3, Total: 7}},
	)
	assert.Equal(t, "⠋ github.com/acme/app  observe   inspected 3/7 branches  0.0s", frame(s, 0, 80, 24, false)[0])
	s.apply(doupcore.ActionPlanned{Repo: testRepo, Action: createSync}, at(0))
	s.apply(doupcore.StageEntered{Repo: testRepo, Stage: doupcore.StageExecute}, at(0))
	assert.Equal(t, "⠋ github.com/acme/app  execute   0/1 actions · 1 queued  0.0s", frame(s, 0, 80, 24, false)[0],
		"the plan's last action isn't shown as being carried out")
}

// goUpdate is an update of dependency to version, in the go ecosystem.
func goUpdate(dependency, version string) doupcore.Action {
	return doupcore.Action{Kind: doupcore.ActionCreatePr, Update: &doupcore.PlannedUpdate{
		Plugin: "go", Dependency: doupplugin.Dependency{Name: dependency, CurrentVersion: "0.1.0"}, Kind: doupcore.Next,
		To: version,
	}}
}

// executing is a run of 1 repo in execute with 15 actions: 3 done, 1 failed, 9 waiting their turn, 1 applying with
// its tool running & 1 being pushed.
func executing() *progressState {
	events := []timed{
		{0, doupcore.RunStarted{Repos: 1}},
		{0, doupcore.RepoStarted{Repo: testRepo}},
	}
	for i := range 15 {
		events = append(events, timed{0, doupcore.ActionPlanned{
			Repo: testRepo, ID: doupcore.ActionID(i), Action: goUpdate(fmt.Sprintf("example.com/m%d", i), "v1.0.0"),
		}})
	}
	events = append(events, timed{0, doupcore.StageEntered{Repo: testRepo, Stage: doupcore.StageExecute}})
	text, sys := goUpdate("golang.org/x/text", "v0.45.0"), goUpdate("golang.org/x/sys", "v0.51.0")
	for i := range 4 {
		outcome := doupcore.Outcome{Kind: doupcore.OutcomeDone}
		if i == 3 {
			outcome = doupcore.Outcome{Kind: doupcore.OutcomeFailed, Err: errors.New("boom")}
		}
		events = append(events,
			timed{0, doupcore.ActionStarted{Repo: testRepo, ID: doupcore.ActionID(i), Action: goUpdate("m", "v1")}},
			timed{100, doupcore.ActionFinished{
				Repo: testRepo, ID: doupcore.ActionID(i), Action: goUpdate("m", "v1"), Outcome: outcome,
			}},
		)
	}
	return replayed(append(events,
		timed{1000, doupcore.ActionStarted{Repo: testRepo, ID: 4, Action: text}},
		timed{1000, doupcore.ActionStep{Repo: testRepo, ID: 4, Step: doupcore.StepApply}},
		timed{1500, doupcore.ToolStarted{Repo: testRepo, Action: 4, Tool: 1, Image: "golang", Command: "go mod tidy"}},
		timed{2000, doupcore.ActionOutput{
			Repo: testRepo, ID: 4, Source: doupcore.OutputTool, Line: "go: downloading golang.org/x/mod v0.31.0",
		}},
		timed{2100, doupcore.ActionOutput{Repo: testRepo, ID: 4, Source: doupcore.OutputPlugin, Line: "ignored"}},
		timed{2000, doupcore.ActionStarted{Repo: testRepo, ID: 5, Action: sys}},
		timed{2500, doupcore.ActionStep{Repo: testRepo, ID: 5, Step: doupcore.StepPush}},
	)...)
}

func replayed(events ...timed) *progressState {
	s, _ := replay(false, events...)
	return s
}

// Scenarios: "Execute", "Tool running", "Pushing" & "Queued".
func TestASmallRunShowsEachAction(t *testing.T) {
	assert.Equal(t, []string{
		"⠧ github.com/acme/app  execute   4/15 actions, 1 failed · 9 queued  3.0s",
		"    ⠴ golang.org/x/text v0.45.0  apply    2.0s",
		"      ╰ go mod tidy go: downloading golang.org/x/mod v0.31.0",
		"    ⠹ golang.org/x/sys v0.51.0   push     1.0s",
		"0/1 repos done · 3.0s",
	}, frame(executing(), 3000, 80, 24, false))

	s := executing()
	s.apply(doupcore.ToolFinished{Repo: testRepo, Action: 4, Tool: 1, ExitCode: new(0)}, at(3000))
	s.apply(doupcore.ActionOutput{Repo: testRepo, ID: 4, Source: doupcore.OutputPlugin, Line: "rewriting"}, at(3000))
	assert.Equal(t, "      ╰ rewriting", frame(s, 3000, 80, 24, false)[2], "a plugin message, while no tool runs")
	s.apply(doupcore.ActionStep{Repo: testRepo, ID: 4, Step: doupcore.StepCommit}, at(3000))
	assert.Equal(t, "    ⠴ golang.org/x/text v0.45.0  commit   2.0s", frame(s, 3000, 80, 24, false)[1],
		"a step clears the line")
	assert.Len(t, frame(s, 3000, 80, 24, false), 4)
}

// Scenario: "More actions than fit", & a row wider than the terminal.
func TestActionsBeyondTheHeightAreCounted(t *testing.T) {
	assert.Equal(t, []string{
		"⠧ github.com/acme/app  execute   4/15 actions, 1 failed · 9 queued  3.0s",
		"    +2 more running",
		"0/1 repos done · 3.0s",
	}, frame(executing(), 3000, 80, 4, false), "4 lines tall: no room for the first action's two rows")
	assert.Equal(t, []string{
		"⠧ github.com/acme/app  execute   4/15 actions, 1 failed · 9 queued  3.0s",
		"    ⠴ golang.org/x/text v0.45.0  apply    2.0s",
		"      ╰ go mod tidy go: downloading golang.org/x/mod v0.31.0",
		"    ⠹ golang.org/x/sys v0.51.0   push     1.0s",
		"0/1 repos done · 3.0s",
	}, frame(executing(), 3000, 80, 6, false), "6 lines tall: the last action needs no room for a count")

	var b bytes.Buffer
	w := &stderrWriter{w: &b}
	w.attach(func() (int, int) { return 30, 24 })
	w.draw(frame(executing(), 3000, 30, 24, false))
	for _, line := range strings.Split(strings.TrimSuffix(ansi.Strip(b.String()), "\n"), "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 29, "cut to the width: %q", line)
	}
}

// Scenario: "Eight repos".
func TestALargeRunShowsASingleSummaryLine(t *testing.T) {
	events := []timed{
		{0, doupcore.RunStarted{Repos: 8}},
		{0, doupcore.TaskStarted{ID: "pull:1", Kind: doupcore.TaskPull, Label: pulledImage}},
		{0, pullPart("pull:1", 1, 4<<20)},
		{0, doupcore.TaskProgress{ID: "pull:1:1", Done: 1 << 20, Total: 4 << 20}},
	}
	for i, stage := range []doupcore.Stage{
		doupcore.StageClone, doupcore.StageClone, doupcore.StageLookup, doupcore.StageLookup, doupcore.StageClone,
	} {
		id := doupcore.RepoID{Index: i, Origin: "o/" + string(rune('a'+i))}
		events = append(
			events,
			timed{0, doupcore.RepoStarted{Repo: id}},
			timed{0, doupcore.StageEntered{Repo: id, Stage: stage}},
		)
	}
	events = append(events, timed{0, doupcore.RepoFinished{
		Repo: doupcore.RepoID{Index: 4}, Report: &doupcore.RepoReport{},
	}})
	s, _ := replay(false, events...)
	assert.Equal(t, []string{
		"⠴ ▌▌▌░░░░░░░░░░░░░░░░░░░░░ 1/8 repos · pulling 1 image 1.0 MiB/4.0 MiB · clone ×2 · lookup ×2  2.0s",
	}, frame(s, 2000, 200, 24, false))
}

// Scenario: "Eight repos executing".
func TestALargeRunCountsActions(t *testing.T) {
	events := []timed{{0, doupcore.RunStarted{Repos: 8}}}
	for i := range 4 {
		id := doupcore.RepoID{Index: i, Origin: "o/" + string(rune('a'+i))}
		events = append(events, timed{0, doupcore.RepoStarted{Repo: id}})
		for n := range 8 {
			events = append(events, timed{0, doupcore.ActionPlanned{
				Repo: id, ID: doupcore.ActionID(n), Action: goUpdate("m", "v1"),
			}})
		}
		events = append(events, timed{0, doupcore.StageEntered{Repo: id, Stage: doupcore.StageExecute}})
	}
	a := doupcore.RepoID{Index: 0, Origin: "o/a"}
	b := doupcore.RepoID{Index: 1, Origin: "o/b"}
	m, done := goUpdate("m", "v1"), doupcore.Outcome{Kind: doupcore.OutcomeDone}
	events = append(events,
		timed{0, doupcore.ActionStarted{Repo: a, ID: 0, Action: m}},
		timed{0, doupcore.ActionFinished{Repo: a, ID: 0, Action: m, Outcome: done}},
		timed{0, doupcore.ActionStarted{Repo: a, ID: 1, Action: m}},
		timed{0, doupcore.ActionFinished{Repo: a, ID: 1, Action: m, Outcome: done}},
		timed{0, doupcore.ActionStarted{Repo: a, ID: 2, Action: m}},
		timed{0, doupcore.ActionStep{Repo: a, ID: 2, Step: doupcore.StepApply}},
		timed{0, doupcore.ActionStarted{Repo: b, ID: 0, Action: m}},
		timed{0, doupcore.ActionStep{Repo: b, ID: 0, Step: doupcore.StepStart}},
		timed{0, doupcore.ActionStarted{Repo: b, ID: 1, Action: m}},
		timed{0, doupcore.ActionStep{Repo: b, ID: 1, Step: doupcore.StepPush}},
	)
	s, _ := replay(false, events...)
	assert.Equal(t, []string{
		"⠴ ░░░░░░░░░░░░░░░░░░░░░░░░ 0/8 repos · execute ×4 · 2/32 actions (2 applying, 1 other, 27 queued)  2.0s",
	}, frame(s, 2000, 200, 24, false))
}

// Scenario: "Ctrl+C".
func TestBothViewsShowTheRunStopping(t *testing.T) {
	small := twoRepos()
	assert.Contains(t, frame(small, 1000, 80, 24, true)[6], "stopping, cleaning up…")
	small.total = 8
	assert.Contains(t, frame(small, 1000, 200, 24, true)[0], "stopping, cleaning up…")
}

func TestNoRegionBeforeTheRunStartsOrAfterItEnds(t *testing.T) {
	s := newProgressState(false)
	assert.Empty(t, view(s, t0, 80, 24, false))
	s.apply(doupcore.RunStarted{Repos: 1}, t0)
	assert.NotEmpty(t, view(s, t0, 80, 24, false))
	s.apply(doupcore.RunFinished{Report: &doupcore.UpdateReport{}}, t0)
	assert.Empty(t, view(s, t0, 80, 24, false))
}

// syncBuffer is a bytes.Buffer safe to read while it is written to.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// Scenario: "Ctrl+C" & "Run ends".
func TestTheRegionIsDrawnOnATickerUntilClosed(t *testing.T) {
	buf := &syncBuffer{}
	a := &app{stderr: &stderrWriter{w: buf}, errProfile: colorprofile.NoTTY, secrets: &secrets{}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // a first Ctrl+C
	p := a.newLiveProgress(ctx, false)
	p.observe(doupcore.RunStarted{Repos: 1})
	p.observe(doupcore.RepoStarted{Repo: testRepo})
	assert.Eventually(t, func() bool { return strings.Contains(buf.String(), "stopping, cleaning up…") },
		2*time.Second, 10*time.Millisecond, "the ticker draws the region, saying the run is stopping")

	p.close()
	p.close()
	assert.False(t, a.stderr.live, "closing detaches the region")
	assert.True(t, strings.HasSuffix(buf.String(), "\r\x1b[J"), "& clears it: %q", buf.String())
	written := buf.String()
	time.Sleep(3 * frameInterval)
	assert.Equal(t, written, buf.String(), "nothing is drawn once closed")
}

// Scenario: "Grouped update", of "A small run shows each action being carried out".
func TestAGroupedUpdatesRowNamesItsGroup(t *testing.T) {
	group := doupcore.Action{Kind: doupcore.ActionCreatePr, Update: &doupcore.PlannedUpdate{
		Group: "golang-x", Kind: doupcore.Next, To: "group-0123456789abcdef",
		Members: []doupcore.PlannedUpdate{{
			Plugin: "go", Dependency: doupplugin.Dependency{Name: "golang.org/x/net", CurrentVersion: "v0.1.0"},
			Kind: doupcore.Next, To: "v0.2.0",
		}},
	}}
	s := replayed(
		timed{0, doupcore.RunStarted{Repos: 1}},
		timed{0, doupcore.RepoStarted{Repo: testRepo}},
		timed{0, doupcore.ActionPlanned{Repo: testRepo, ID: 0, Action: group}},
		timed{0, doupcore.StageEntered{Repo: testRepo, Stage: doupcore.StageExecute}},
		timed{1000, doupcore.ActionStarted{Repo: testRepo, ID: 0, Action: group}},
		timed{1000, doupcore.ActionStep{Repo: testRepo, ID: 0, Step: doupcore.StepApply}},
	)
	assert.Contains(t, frame(s, 2000, 80, 24, false)[1], "group golang-x next")
	assert.Equal(t, "group golang-x next", actionLabel(group))
}
