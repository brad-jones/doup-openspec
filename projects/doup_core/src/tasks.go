package src

import (
	"context"
	"strconv"
	"sync"
	"time"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// taskThrottle is the least time between two updates of one task.
const taskThrottle = 100 * time.Millisecond

// openTask is a task started & not yet finished.
type openTask struct {
	id      TaskID
	parent  TaskID
	repo    *RepoID
	last    time.Time
	sent    bool
	atTotal bool
}

// pullTask is the task of a pull in progress, & of its parts by their pull-local number.
type pullTask struct {
	id    TaskID
	parts map[string]TaskID
}

// tasks reports tasks to a run's observer: it keeps what is open, throttles updates, ends whatever is still open when
// the run does, & turns the sandbox's pull events into tasks, see ADR-0042. Its state & the emitting are under one
// lock, so an event either goes out before close or is dropped, & the observer is never called by two at once.
type tasks struct {
	events *observer
	safe   *safeText
	now    func() time.Time

	mu       sync.Mutex
	closed   bool
	nextPull int
	// order is the open tasks in the order they started, parents before their children.
	order []*openTask
	open  map[TaskID]*openTask
	pulls map[string]*pullTask
}

func newTasks(events *observer, safe *safeText) *tasks {
	return &tasks{
		events: events, safe: safe, now: time.Now, open: map[TaskID]*openTask{}, pulls: map[string]*pullTask{},
	}
}

// start reports a task starting.
func (t *tasks) start(e TaskStarted) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.startLocked(e)
}

func (t *tasks) startLocked(e TaskStarted) {
	if t.closed {
		return
	}
	task := &openTask{id: e.ID, parent: e.Parent, repo: e.Repo}
	t.open[e.ID] = task
	t.order = append(t.order, task)
	t.events.emit(e)
}

// progress reports a task's progress, unless the task isn't open or it is too soon after its last update. The first
// update & reaching a known total (once) are always reported.
func (t *tasks) progress(e TaskProgress) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.progressLocked(e)
}

func (t *tasks) progressLocked(e TaskProgress) {
	task := t.open[e.ID]
	if t.closed || task == nil {
		return
	}
	now := t.now()
	reachesTotal := e.Total > 0 && e.Done >= e.Total
	switch {
	case reachesTotal && task.atTotal:
		return
	case reachesTotal:
	case task.sent && now.Sub(task.last) < taskThrottle:
		return
	}
	task.sent, task.last = true, now
	task.atTotal = task.atTotal || reachesTotal
	t.events.emit(e)
}

// finish reports a task ending, after the end of any of its parts still open.
func (t *tasks) finish(e TaskFinished) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finishLocked(e.ID, e.Err)
}

func (t *tasks) finishLocked(id TaskID, err error) {
	task := t.open[id]
	if t.closed || task == nil {
		return
	}
	var parts []TaskID
	for _, child := range t.order {
		if child.parent == id {
			parts = append(parts, child.id)
		}
	}
	for _, part := range parts {
		t.finishLocked(part, err)
	}
	t.remove(task)
	t.events.emit(TaskFinished{ID: id, Repo: task.repo, Err: err})
}

func (t *tasks) remove(task *openTask) {
	delete(t.open, task.id)
	for i, o := range t.order {
		if o == task {
			t.order = append(t.order[:i], t.order[i+1:]...)
			return
		}
	}
}

// close ends every task still open as cancelled, parts before their parent, & drops every later event. Call it just
// before the run's end.
func (t *tasks) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for len(t.order) > 0 {
		// The newest task has no open part, as a part starts after its parent.
		last := t.order[len(t.order)-1]
		t.finishLocked(last.id, context.Canceled)
	}
	t.closed = true
}

// pullEvent turns the sandbox's report of a pull into tasks: a task per pull with a child per downloaded part.
func (t *tasks) pullEvent(e doupsandbox.PullEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	pull := t.pulls[e.Image]
	switch e.Kind {
	case doupsandbox.PullStarted:
		t.nextPull++
		pull = &pullTask{id: TaskID("pull:" + strconv.Itoa(t.nextPull)), parts: map[string]TaskID{}}
		t.pulls[e.Image] = pull
		t.startLocked(TaskStarted{ID: pull.id, Kind: TaskPull, Label: t.safe.imageLabel(e.Image), Unit: UnitNone})
	case doupsandbox.PullProgress, doupsandbox.PullPartDone:
		if pull == nil {
			return
		}
		t.pullPart(pull, e)
	case doupsandbox.PullEnded:
		if pull == nil {
			return
		}
		delete(t.pulls, e.Image)
		t.finishLocked(pull.id, t.safe.taskError(e.Err))
	}
}

// pullPart reports a part's bytes, & its end, starting its task when it is first heard of.
func (t *tasks) pullPart(pull *pullTask, e doupsandbox.PullEvent) {
	id, ok := pull.parts[e.Part]
	if !ok {
		id = TaskID(string(pull.id) + ":" + e.Part)
		pull.parts[e.Part] = id
		t.startLocked(TaskStarted{
			ID: id, Parent: pull.id, Kind: TaskPullPart, Label: "part " + e.Part, Unit: UnitBytes, Total: e.Total,
		})
	}
	if e.Kind == doupsandbox.PullProgress || e.Total > 0 {
		t.progressLocked(TaskProgress{ID: id, Done: e.Done, Total: e.Total})
	}
	if e.Kind == doupsandbox.PullPartDone {
		t.finishLocked(id, nil)
	}
}
