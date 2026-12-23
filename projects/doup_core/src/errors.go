package src

import (
	"errors"
	"fmt"
)

// Stage is a stage of a repo's update, in pipeline order.
type Stage int

const (
	StageClone Stage = iota
	StageConfig
	StagePlugins
	// StageFind finds the pull request a rebase targets, see Rebase. Only a rebase's repo goes through it.
	StageFind
	StageDiscover
	StageLookup
	StageObserve
	StageReconcile
	StageExecute
)

func (s Stage) String() string {
	switch s {
	case StageClone:
		return "clone"
	case StageConfig:
		return "config"
	case StagePlugins:
		return "plugins"
	case StageFind:
		return "find"
	case StageDiscover:
		return "discover"
	case StageLookup:
		return "lookup"
	case StageObserve:
		return "observe"
	case StageReconcile:
		return "reconcile"
	default:
		return "execute"
	}
}

// failure says what failing a stage means, for messages.
func (s Stage) failure() string {
	switch s {
	case StageClone:
		return "failed to clone the repo"
	case StageConfig:
		return "failed to load the repo's config"
	case StagePlugins:
		return "failed to load the repo's plugins"
	case StageFind:
		return "failed to find the pull request"
	case StageDiscover:
		return "failed to discover the repo's dependencies"
	case StageLookup:
		return "failed to look up the repo's versions"
	case StageObserve:
		return "failed to observe the repo's branches & pull requests"
	case StageReconcile:
		return "failed to reconcile the repo"
	default:
		return "failed to execute the repo's actions"
	}
}

var (
	// ErrNothingChanged fails an update whose plugin changed no file, so nothing is pushed.
	ErrNothingChanged = errors.New("applying the update changed nothing")
	// ErrNoRepoConfig fails a repo that has no doup.json, doup.yaml or doup.yml.
	ErrNoRepoConfig = errors.New("the repo has no doup.json, doup.yaml or doup.yml")
)

// RepoError is why a repo couldn't be updated: the stage it failed at, & the plugin, when one was to blame.
type RepoError struct {
	Stage Stage
	// Plugin is the plugin that failed, empty when no plugin was to blame.
	Plugin string
	Err    error
}

func (e *RepoError) Error() string {
	if e.Plugin != "" {
		return fmt.Sprintf("%s, with plugin %q: %v", e.Stage.failure(), e.Plugin, e.Err)
	}
	return fmt.Sprintf("%s: %v", e.Stage.failure(), e.Err)
}

func (e *RepoError) Unwrap() error { return e.Err }

// DependencyError is why a dependency's versions couldn't be looked up. Its branches & pull requests are left alone.
type DependencyError struct {
	Plugin     string
	Dependency string
	// Registry is the dependency's registry, empty for its ecosystem's default.
	Registry string
	Err      error
}

func (e *DependencyError) Error() string {
	return fmt.Sprintf("failed to look up the versions of %q, with plugin %q: %v", e.Dependency, e.Plugin, e.Err)
}

func (e *DependencyError) Unwrap() error { return e.Err }

// ActionOp is the step of an action that failed.
type ActionOp string

const (
	OpWorktree     ActionOp = "worktree"
	OpApply        ActionOp = "apply"
	OpCommit       ActionOp = "commit"
	OpPush         ActionOp = "push"
	OpCreatePr     ActionOp = "create_pr"
	OpUpdatePr     ActionOp = "update_pr"
	OpClosePr      ActionOp = "close_pr"
	OpDeleteBranch ActionOp = "delete_branch"
)

// failure says what failing an op means, for messages.
func (op ActionOp) failure() string {
	switch op {
	case OpWorktree:
		return "failed to check out the branch"
	case OpApply:
		return "failed to apply the update"
	case OpCommit:
		return "failed to commit the update"
	case OpPush:
		return "failed to push the branch"
	case OpCreatePr:
		return "failed to create the pull request"
	case OpUpdatePr:
		return "failed to update the pull request"
	case OpClosePr:
		return "failed to close the pull request"
	default:
		return "failed to delete the branch"
	}
}

// ActionError is why an action failed: the step it failed at.
type ActionError struct {
	// Action is a one line summary of the action, see Action.Describe.
	Action string
	Op     ActionOp
	Err    error
}

func (e *ActionError) Error() string {
	return fmt.Sprintf("%s (%s): %v", e.Op.failure(), e.Action, e.Err)
}

func (e *ActionError) Unwrap() error { return e.Err }
