package src

import "sync"

// Event is the progress of a run, see ADR-0030. It is one of RunStarted, RepoStarted, StageEntered, UpdateAvailable,
// BranchInspecting, BranchInspected, ActionPlanned, ActionFinished, RepoFinished or RunFinished. No event holds a
// secret.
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
