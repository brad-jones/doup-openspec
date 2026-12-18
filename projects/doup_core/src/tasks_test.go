package src

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// taskLog records events & lets a test move the clock.
type taskLog struct {
	mu     sync.Mutex
	events []Event
	clock  time.Time
	tasks  *tasks
}

func newTaskLog(bot *doupconfig.DoupBotConfigFile) *taskLog {
	l := &taskLog{clock: time.Unix(1000, 0)}
	if bot == nil {
		bot = &doupconfig.DoupBotConfigFile{}
	}
	l.tasks = newTasks(newObserver(func(e Event) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.events = append(l.events, e)
	}), newSafeText(bot))
	l.tasks.now = func() time.Time { return l.clock }
	return l
}

func (l *taskLog) at(ms int) { l.clock = time.Unix(1000, 0).Add(time.Duration(ms) * time.Millisecond) }

// lines are the events, eg: `start pull:1`, `progress pull:1:1 5/10`, `finish pull:1 ok`.
func (l *taskLog) lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []string{}
	for _, e := range l.events {
		switch e := e.(type) {
		case TaskStarted:
			out = append(out, fmt.Sprintf("start %s", e.ID))
		case TaskProgress:
			out = append(out, fmt.Sprintf("progress %s %d/%d", e.ID, e.Done, e.Total))
		case TaskFinished:
			if e.Err != nil {
				out = append(out, fmt.Sprintf("finish %s %v", e.ID, e.Err))
			} else {
				out = append(out, fmt.Sprintf("finish %s ok", e.ID))
			}
		case RunFinished:
			out = append(out, "run finished")
		}
	}
	return out
}

func pull(kind doupsandbox.PullEventKind, part string, done, total int64) doupsandbox.PullEvent {
	return doupsandbox.PullEvent{Image: "ghcr.io/acme/go:1", Part: part, Kind: kind, Done: done, Total: total}
}

// Scenario: "Task updates are throttled".
func TestUpdatesAreThrottled(t *testing.T) {
	l := newTaskLog(nil)
	l.tasks.start(TaskStarted{ID: "t", Unit: UnitBytes, Total: 4})
	for _, step := range []struct {
		ms   int
		done int64
	}{{0, 1}, {50, 2}, {100, 3}, {105, 4}} {
		l.at(step.ms)
		l.tasks.progress(TaskProgress{ID: "t", Done: step.done, Total: 4})
	}
	l.at(106)
	l.tasks.progress(TaskProgress{ID: "t", Done: 4, Total: 4})
	l.tasks.finish(TaskFinished{ID: "t"})

	assert.Equal(t, []string{
		"start t", "progress t 1/4", "progress t 3/4", "progress t 4/4", "finish t ok",
	}, l.lines())
}

func TestTheThrottleBoundaryIsExactly100ms(t *testing.T) {
	l := newTaskLog(nil)
	l.tasks.start(TaskStarted{ID: "t"})
	for _, ms := range []int{0, 99, 100} {
		l.at(ms)
		l.tasks.progress(TaskProgress{ID: "t", Done: int64(ms)})
	}

	assert.Equal(t, []string{"start t", "progress t 0/0", "progress t 100/0"}, l.lines())
}

// Scenario: "Independent tasks with unknown totals".
func TestUnknownTotalsAreNotReplayedAtCompletion(t *testing.T) {
	l := newTaskLog(nil)
	l.tasks.pullEvent(pull(doupsandbox.PullStarted, "", 0, 0))
	for _, part := range []string{"1", "2"} {
		l.at(0)
		l.tasks.pullEvent(pull(doupsandbox.PullProgress, part, 0, 0))
		l.at(50)
		l.tasks.pullEvent(pull(doupsandbox.PullProgress, part, 10, 0))
		l.tasks.pullEvent(pull(doupsandbox.PullPartDone, part, 10, 0))
	}
	l.tasks.pullEvent(pull(doupsandbox.PullEnded, "", 0, 0))

	assert.Equal(t, []string{
		"start pull:1",
		"start pull:1:1", "progress pull:1:1 0/0", "finish pull:1:1 ok",
		"start pull:1:2", "progress pull:1:2 0/0", "finish pull:1:2 ok",
		"finish pull:1 ok",
	}, l.lines())
}

// Scenarios: "A task's life", "A task with parts" & "Tool image with a cached part".
func TestAPullWithAPart(t *testing.T) {
	l := newTaskLog(nil)
	l.tasks.pullEvent(pull(doupsandbox.PullStarted, "", 0, 0))
	l.tasks.pullEvent(pull(doupsandbox.PullProgress, "1", 5, 10))
	l.at(200)
	l.tasks.pullEvent(pull(doupsandbox.PullPartDone, "1", 10, 10))
	l.tasks.pullEvent(pull(doupsandbox.PullEnded, "", 0, 0))

	assert.Equal(t, []string{
		"start pull:1", "start pull:1:1", "progress pull:1:1 5/10", "progress pull:1:1 10/10", "finish pull:1:1 ok",
		"finish pull:1 ok",
	}, l.lines())
	started := l.events[0].(TaskStarted)
	assert.Equal(t, TaskPull, started.Kind)
	assert.Equal(t, UnitNone, started.Unit)
	assert.Nil(t, started.Repo)
	assert.Equal(t, "ghcr.io/acme/go:1", started.Label)
	part := l.events[1].(TaskStarted)
	assert.Equal(t, TaskID("pull:1"), part.Parent)
	assert.Equal(t, UnitBytes, part.Unit)
	assert.Equal(t, int64(10), part.Total)
}

func TestAPartCompletedWithoutPriorProgress(t *testing.T) {
	l := newTaskLog(nil)
	l.tasks.pullEvent(pull(doupsandbox.PullStarted, "", 0, 0))
	l.tasks.pullEvent(pull(doupsandbox.PullPartDone, "1", 10, 10))
	l.tasks.pullEvent(pull(doupsandbox.PullPartDone, "2", 0, 0))
	l.tasks.pullEvent(pull(doupsandbox.PullEnded, "", 0, 0))

	assert.Equal(t, []string{
		"start pull:1", "start pull:1:1", "progress pull:1:1 10/10", "finish pull:1:1 ok",
		"start pull:1:2", "finish pull:1:2 ok", "finish pull:1 ok",
	}, l.lines())
}

// Scenarios: "Failed pull" & "Retry".
func TestAFailedPullEndsItsPartsThenItselfAndARetryHasFreshIDs(t *testing.T) {
	l := newTaskLog(nil)
	failure := &doupsandbox.ImagePullError{Image: "ghcr.io/acme/go:1", Err: errors.New("denied password=hunter2")}
	l.tasks.pullEvent(pull(doupsandbox.PullStarted, "", 0, 0))
	l.tasks.pullEvent(pull(doupsandbox.PullProgress, "1", 5, 10))
	end := pull(doupsandbox.PullEnded, "", 0, 0)
	end.Err = failure
	l.tasks.pullEvent(end)
	l.tasks.pullEvent(pull(doupsandbox.PullStarted, "", 0, 0))

	lines := l.lines()
	assert.Equal(t, "start pull:2", lines[len(lines)-1])
	require.Len(t, lines, 6)
	for _, line := range lines[3:5] {
		assert.NotContains(t, line, "hunter2")
		assert.Contains(t, line, "failed to pull ghcr.io/acme/go:1: registry request failed")
	}
	assert.Equal(t, "finish pull:1:1", lines[3][:15])
	assert.Equal(t, "finish pull:1 ", lines[4][:14])
}

// Scenario: "Run ends with a pull open".
func TestClosingEndsOpenTasksAsCancelledAndDropsTheRest(t *testing.T) {
	l := newTaskLog(nil)
	l.tasks.pullEvent(pull(doupsandbox.PullStarted, "", 0, 0))
	l.tasks.pullEvent(pull(doupsandbox.PullProgress, "1", 5, 10))
	l.tasks.close()
	l.tasks.events.emit(RunFinished{})
	l.tasks.pullEvent(pull(doupsandbox.PullProgress, "2", 5, 10))
	l.tasks.pullEvent(pull(doupsandbox.PullEnded, "", 0, 0))
	l.tasks.start(TaskStarted{ID: "late"})

	assert.Equal(t, []string{
		"start pull:1", "start pull:1:1", "progress pull:1:1 5/10",
		"finish pull:1:1 context canceled", "finish pull:1 context canceled", "run finished",
	}, l.lines())
}

// Scenario: "Sensitive pull failure" at the reporter: labels hold no credentials or configured secrets.
func TestLabelsHoldNoCredentialsOrSecrets(t *testing.T) {
	bot := &doupconfig.DoupBotConfigFile{Secrets: doupconfig.BotSecrets{"t": {Value: "s3cr3tvalue"}}}
	l := newTaskLog(bot)
	for _, image := range []string{"user:pw@ghcr.io/acme/go:1", "ghcr.io/acme/s3cr3tvalue:1", "has space"} {
		l.tasks.pullEvent(doupsandbox.PullEvent{Image: image, Kind: doupsandbox.PullStarted})
		l.tasks.pullEvent(doupsandbox.PullEvent{Image: image, Kind: doupsandbox.PullEnded})
	}

	for _, e := range l.events {
		if started, ok := e.(TaskStarted); ok {
			assert.Equal(t, "image", started.Label)
		}
	}
}

func TestSafeTextMasksLongestSecretFirst(t *testing.T) {
	bot := &doupconfig.DoupBotConfigFile{Secrets: doupconfig.BotSecrets{
		"a": {Value: "abc"}, "b": {Value: "abcdef"},
	}}
	assert.Equal(t, "<redacted> & <redacted>", newSafeText(bot).mask("abcdef & abc"))
}

func TestSafeTaskErrors(t *testing.T) {
	safe := newSafeText(&doupconfig.DoupBotConfigFile{})
	assert.NoError(t, safe.taskError(nil))
	assert.Equal(t, context.Canceled, safe.taskError(fmt.Errorf("x password=hunter2: %w", context.Canceled)))
	assert.EqualError(t, safe.taskError(errors.New("password=hunter2")), "the task failed")
	cancelled := safe.pullError(fmt.Errorf("plugin: %w",
		&doupsandbox.ImagePullError{Image: "ghcr.io/acme/go:1", Err: context.Canceled}))
	assert.ErrorIs(t, cancelled, context.Canceled)
	assert.EqualError(t, cancelled, "failed to pull ghcr.io/acme/go:1: context canceled")
	other := errors.New("not a pull")
	assert.Same(t, other, safe.pullError(other))
}

// Scenarios: "Runtime given by the caller" & "Plugin image pulled": core opens Docker with the run's listener, & only
// then.
func TestOnlyAnOwnedRuntimeReportsPulls(t *testing.T) {
	opened := errors.New("stop here")
	var seen doupsandbox.DockerOptions
	opener := func(_ context.Context, options doupsandbox.DockerOptions) (*doupsandbox.Runtime, error) {
		seen = options
		return nil, opened
	}
	var events []Event
	r := newRun(Options{Observer: func(e Event) { events = append(events, e) }, CacheDir: t.TempDir()})
	r.openRuntime = opener

	_, _, err := r.openLoader(t.Context())

	require.ErrorIs(t, err, opened)
	require.NotNil(t, seen.PullProgress)
	seen.PullProgress(pull(doupsandbox.PullStarted, "", 0, 0))
	seen.PullProgress(pull(doupsandbox.PullEnded, "", 0, 0))
	require.Len(t, events, 2)
	assert.IsType(t, TaskStarted{}, events[0])
	assert.IsType(t, TaskFinished{}, events[1])

	given := newRun(Options{Runtime: &doupsandbox.Runtime{}, CacheDir: t.TempDir()})
	given.openRuntime = func(context.Context, doupsandbox.DockerOptions) (*doupsandbox.Runtime, error) {
		t.Fatal("the caller's runtime must be used as it is")
		return nil, nil
	}
	assert.NotPanics(t, func() { _, _, _ = given.openLoader(t.Context()) })
}

// Scenarios: "Shared task" & "Pull alongside repos": pulls from several goroutines are never concurrent calls of
// the observer, & nothing follows the run's end.
func TestPullsAndRepoEventsNeverOverlapOrFollowTheEnd(t *testing.T) {
	var inObserver, overlaps, afterEnd int
	var ended bool
	var mu sync.Mutex
	events := newObserver(func(e Event) {
		mu.Lock()
		inObserver++
		if inObserver > 1 {
			overlaps++
		}
		if ended {
			afterEnd++
		}
		mu.Unlock()
		time.Sleep(time.Microsecond)
		mu.Lock()
		inObserver--
		mu.Unlock()
	})
	tk := newTasks(events, newSafeText(&doupconfig.DoupBotConfigFile{}))
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			image := fmt.Sprintf("ghcr.io/acme/img%d:1", i)
			tk.pullEvent(doupsandbox.PullEvent{Image: image, Kind: doupsandbox.PullStarted})
			for done := int64(1); done <= 50; done++ {
				tk.pullEvent(
					doupsandbox.PullEvent{Image: image, Part: "1", Kind: doupsandbox.PullProgress, Done: done, Total: 100},
				)
			}
			tk.pullEvent(doupsandbox.PullEvent{Image: image, Kind: doupsandbox.PullEnded})
		})
	}
	var repos sync.WaitGroup
	repos.Go(func() {
		for range 20 {
			events.emit(RepoStarted{})
		}
	})
	repos.Wait()
	tk.close()
	events.emit(RunFinished{})
	mu.Lock()
	ended = true
	mu.Unlock()
	wg.Wait()

	assert.Zero(t, overlaps)
	assert.Zero(t, afterEnd)
}
