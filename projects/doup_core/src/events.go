package src

import (
	"strconv"
	"sync"
)

// Event is the progress of a run, see ADR-0030. It is one of RunStarted, RepoStarted, StageEntered, UpdateAvailable,
// BranchInspecting, BranchInspected, TaskStarted, TaskProgress, TaskFinished, ActionPlanned, ActionStarted,
// ActionStep, ToolStarted, ActionOutput, ToolFinished, ActionFinished, RepoFinished or RunFinished. No event holds a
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

// ActionID identifies an action within its repo, the same in every event about it: its index in the repo's plan.
type ActionID int

// ActionPlanned is an action decided on, with its reason.
type ActionPlanned struct {
	Repo   RepoID
	ID     ActionID
	Action Action
}

// ActionStarted is an action starting to be carried out, once it no longer waits its turn: an update once it holds
// its `concurrency.apply_updates` slot, before its worktree is added. An action skipped or not attempted, or any in a
// dry run, never starts. See ADR-0044.
type ActionStarted struct {
	Repo   RepoID
	ID     ActionID
	Action Action
}

// Step is a step of carrying out an update.
type Step int

const (
	// StepWorktree is adding the update's worktree.
	StepWorktree Step = iota + 1
	// StepStart is starting the plugin's writable container, which may pull its image.
	StepStart
	// StepApply is the plugin applying the update, running its tools.
	StepApply
	StepCommit
	StepPush
	// StepNotes is fetching the dependency's release notes.
	StepNotes
	// StepPullRequest is creating or updating the pull request.
	StepPullRequest
)

func (s Step) String() string {
	switch s {
	case StepWorktree:
		return "worktree"
	case StepStart:
		return "start"
	case StepApply:
		return "apply"
	case StepCommit:
		return "commit"
	case StepPush:
		return "push"
	case StepNotes:
		return "notes"
	case StepPullRequest:
		return "pr"
	default:
		return "step(" + strconv.Itoa(int(s)) + ")"
	}
}

// ActionStep is an update entering a step, in order. A close or a deletion has none.
type ActionStep struct {
	Repo RepoID
	ID   ActionID
	Step Step
}

// ToolStarted is a tool its plugin runs while applying an update, starting. Tool numbers the action's tools from 1.
type ToolStarted struct {
	Repo    RepoID
	Action  ActionID
	Tool    int
	Image   string
	Command string
	// Dir is the working dir the tool runs in, inside its container, eg: /workspace/lib.
	Dir string
}

// ToolFinished is the end of a tool, after the action's output lines of it.
type ToolFinished struct {
	Repo   RepoID
	Action ActionID
	Tool   int
	// ExitCode is the tool's exit code, nil when it couldn't be run or was killed.
	ExitCode *int
	// Err is why it couldn't be run or was killed, nil when it exited.
	Err error
}

// OutputSource says where an output line came from.
type OutputSource int

const (
	// OutputTool is a line a tool wrote, to its standard output or error.
	OutputTool OutputSource = iota + 1
	// OutputPlugin is a message the plugin logged.
	OutputPlugin
)

func (s OutputSource) String() string {
	if s == OutputPlugin {
		return "plugin"
	}
	return "tool"
}

// ActionOutput is the latest line of an applying update's tools or plugin: plain text, never blank, at most
// maxOutputLine runes. Lines are throttled, so some are skipped for a newer one, but a tool's last line comes before
// its ToolFinished. It is a raw diagnostic, so never a label or a failure reason (ADR-0044).
type ActionOutput struct {
	Repo   RepoID
	ID     ActionID
	Source OutputSource
	Line   string
}

// ActionFinished is an action carried out, or skipped. A dry run never finishes actions.
type ActionFinished struct {
	Repo    RepoID
	ID      ActionID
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
func (ActionStarted) isEvent()    {}
func (ActionStep) isEvent()       {}
func (ToolStarted) isEvent()      {}
func (ToolFinished) isEvent()     {}
func (ActionOutput) isEvent()     {}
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
