package src

import "sync"

// Event is the progress of a run, see ADR-0030. It is one of RunStarted, RepoStarted, StageEntered, UpdateAvailable,
// BranchInspecting, BranchInspected, TaskStarted, TaskProgress, TaskFinished, ActionPlanned, ActionFinished,
// RepoFinished or RunFinished. No event holds a secret.
type Event interface {
	isEvent()
}

// RunStarted is the first event of a run.
type RunStarted struct {
	// Repos is how many repos the run updates.
	Repos  int
	DryRun bool
}

// RepoStarted is a repo starting to be updated, the first of its events.
type RepoStarted struct {
	Repo RepoID
}

// StageEntered is a repo entering a stage, in pipeline order.
type StageEntered struct {
	Repo  RepoID
	Stage Stage
}

// UpdateAvailable is a dependency with new versions.
type UpdateAvailable struct {
	Repo       RepoID
	Plugin     string
	Dependency string
	// Registry is the dependency's registry, empty for its ecosystem's default.
	Registry string
	Current  string
	// Next & Latest are its updates' versions, empty for an update it doesn't have.
	Next   string
	Latest string
}

// BranchInspecting is a branch starting to be inspected with git.
type BranchInspecting struct {
	Repo   RepoID
	Branch string
}

// BranchInspected is a branch inspected with git: Done of the repo's Total branches are done.
type BranchInspected struct {
	Repo   RepoID
	Branch string
	Done   int
	Total  int
	// Err is why it couldn't be compared with the default branch, which makes it foreign.
	Err error
}

// TaskID identifies a task within a run, see ADR-0042. It is opaque: use it to match a task's events.
type TaskID string

// TaskKind says what a task is, so a renderer can choose how to draw it.
type TaskKind int

const (
	// TaskPull is an image being pulled.
	TaskPull TaskKind = iota + 1
	// TaskPullPart is one downloaded part of an image, a child of its TaskPull, in bytes.
	TaskPullPart
	// TaskLookup is a repo's dependencies' versions being looked up, counted.
	TaskLookup
)

// TaskUnit is what a task's Done & Total count.
type TaskUnit int

const (
	// UnitNone is a task with no figures of its own, eg: a pull, whose parts carry the bytes.
	UnitNone TaskUnit = iota
	UnitBytes
	UnitCount
)

// TaskStarted is a task starting, before any of its updates. A task is long running work, usually over the network.
type TaskStarted struct {
	ID TaskID
	// Parent is the task this is a part of, empty for a top level task.
	Parent TaskID
	// Repo is the repo the task is done for, nil for one that isn't done for one repo, eg: a pull.
	Repo *RepoID
	Kind TaskKind
	// Label is what to print for it, eg: an image. It holds no secret.
	Label string
	Unit  TaskUnit
	// Total is how much there is to do when known at the start, 0 when unknown or UnitNone.
	Total int64
}

// TaskProgress is how much of a task is done. Updates of a task are throttled, & a count never goes down.
type TaskProgress struct {
	ID   TaskID
	Repo *RepoID
	Done int64
	// Total is how much there is to do, 0 when unknown.
	Total int64
}

// TaskFinished is the end of a task, after all its updates, & of its parts.
type TaskFinished struct {
	ID   TaskID
	Repo *RepoID
	// Err is why it failed, nil when it succeeded. It holds no secret & no raw runtime diagnostic.
	Err error
}

// ActionPlanned is an action decided on, with its reason.
type ActionPlanned struct {
	Repo   RepoID
	Action Action
}

// ActionFinished is an action carried out, or skipped. A dry run never finishes actions.
type ActionFinished struct {
	Repo    RepoID
	Action  Action
	Outcome Outcome
}

// RepoFinished is a repo done with, once everything of it is cleaned up, the last of its events.
type RepoFinished struct {
	Repo   RepoID
	Report *RepoReport
}

// RunFinished is the last event of a run.
type RunFinished struct {
	Report *UpdateReport
}

func (RunStarted) isEvent()       {}
func (RepoStarted) isEvent()      {}
func (StageEntered) isEvent()     {}
func (UpdateAvailable) isEvent()  {}
func (BranchInspecting) isEvent() {}
func (BranchInspected) isEvent()  {}
func (TaskStarted) isEvent()      {}
func (TaskProgress) isEvent()     {}
func (TaskFinished) isEvent()     {}
func (ActionPlanned) isEvent()    {}
func (ActionFinished) isEvent()   {}
func (RepoFinished) isEvent()     {}
func (RunFinished) isEvent()      {}

// observer calls a run's observer, never concurrently, so it needs no locking of its own. A nil one ignores events.
type observer struct {
	mu sync.Mutex
	fn func(Event)
}

func newObserver(fn func(Event)) *observer {
	return &observer{fn: fn}
}

// emit sends e, right after it happened.
func (o *observer) emit(e Event) {
	if o == nil || o.fn == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.fn(e)
}
