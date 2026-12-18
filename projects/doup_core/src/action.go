package src

import (
	"fmt"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// UpdateKind is which of a dependency's (up to) two updates an update is.
type UpdateKind int

const (
	// Next is the newest version within the dependency's declared constraints.
	Next UpdateKind = iota
	// Latest is the newest version of all, likely with breaking changes.
	Latest
)

func (k UpdateKind) String() string {
	if k == Latest {
		return "latest"
	}
	return "next"
}

// PlannedUpdate is one update of a dependency to one version, on a branch & pull request of its own.
type PlannedUpdate struct {
	// Plugin is the name of the ecosystem plugin that found the dependency.
	Plugin string
	// Dependency is the dependency as its plugin discovered it.
	Dependency doupplugin.Dependency
	// Kind says whether it's the next or the latest version.
	Kind UpdateKind
	// To is the version it updates to.
	To string
	// Branch is where the update is pushed, see doupgit.UpdateBranch.
	Branch string
	// Other is the version of the dependency's other update, empty when it has none.
	Other string
	// OtherPR is the dependency's other update's open pull request, linked from the body. Nil when it has none, or
	// it isn't known yet.
	OtherPR *doupplugin.PullRequest
}

// From is the dependency's current version.
func (u *PlannedUpdate) From() string { return u.Dependency.CurrentVersion }

// Registry is the dependency's registry, empty for its ecosystem's default.
func (u *PlannedUpdate) Registry() string {
	if u.Dependency.Registry == nil {
		return ""
	}
	return *u.Dependency.Registry
}

// ActionKind is what an action does.
type ActionKind int

const (
	// ActionCreatePr builds an update, pushes its branch & opens its pull request.
	ActionCreatePr ActionKind = iota
	// ActionUpdatePr rebuilds an update, pushes its branch & updates its open pull request.
	ActionUpdatePr
	// ActionClosePr closes a pull request no update claims, with a comment saying why.
	ActionClosePr
	// ActionDeleteBranch deletes a doup branch nothing uses any more.
	ActionDeleteBranch
	// ActionSkip leaves an update as it is.
	ActionSkip
)

func (k ActionKind) String() string {
	switch k {
	case ActionCreatePr:
		return "create PR"
	case ActionUpdatePr:
		return "update PR"
	case ActionClosePr:
		return "close PR"
	case ActionDeleteBranch:
		return "delete branch"
	default:
		return "skip"
	}
}

// Action is something reconciliation decided to do in a repo, & why.
type Action struct {
	Kind ActionKind
	// Update is the update a create, update or skip is about.
	Update *PlannedUpdate
	// PullRequest is the pull request an update or close acts on, & the one a skip is about, if any.
	PullRequest *doupplugin.PullRequest
	// Branch is the branch acted on: the update's, the closed pull request's head, or the deleted branch.
	Branch string
	// Lease is the tip Branch was observed at, empty when it didn't exist. A push or deletion only goes ahead while
	// the branch is still there.
	Lease string
	// Reason is why it was decided: a CreateReason, UpdateReason, SkipReason, CloseReason or DeleteReason.
	Reason Reason
}

// Describe is a one line summary of the action, eg: `create PR: cargo serde 1.2.3 -> 2.0.0 (latest)`.
func (a *Action) Describe() string {
	switch a.Kind {
	case ActionCreatePr:
		return "create PR: " + a.Update.describe()
	case ActionUpdatePr:
		return fmt.Sprintf("update PR #%d: %s", a.PullRequest.Number, a.Update.describe())
	case ActionClosePr:
		return fmt.Sprintf("close PR #%d: %s", a.PullRequest.Number, a.Branch)
	case ActionDeleteBranch:
		return "delete branch: " + a.Branch
	default:
		if a.PullRequest != nil {
			return fmt.Sprintf("skip PR #%d: %s", a.PullRequest.Number, a.Update.describe())
		}
		return "skip: " + a.Update.describe()
	}
}

func (u *PlannedUpdate) describe() string {
	return fmt.Sprintf("%s %s %s -> %s (%s)", u.Plugin, u.Dependency.Name, u.From(), u.To, u.Kind)
}
