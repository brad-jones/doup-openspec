package src

import (
	"fmt"
	"strings"
)

// Reason is why an action was decided, written for a repo's maintainers. It is a CreateReason, UpdateReason,
// SkipReason, CloseReason or DeleteReason.
type Reason interface {
	// String is the reason as sentences, eg: posted as a comment on a pull request being closed.
	String() string
	isReason()
}

// ClosedPR is a pull request closed without being merged, at a version.
type ClosedPR struct {
	Number  int64
	Version string
}

// CreateReason is why an update gets a new pull request.
type CreateReason struct {
	// Closed are its branch's pull requests closed without merging, at other versions. Empty when there are none.
	Closed []ClosedPR
	// Group is set for a grouped update.
	Group bool
}

func (CreateReason) isReason() {}

func (r CreateReason) String() string {
	if len(r.Closed) == 0 {
		if r.Group {
			return "No pull request proposes these updates yet."
		}
		return "No pull request proposes this update yet."
	}
	last := r.Closed[len(r.Closed)-1]
	if r.Group {
		return fmt.Sprintf("Pull request #%d, which proposed an earlier set of these updates, was closed without being "+
			"merged, but the updates have changed since, so doup proposes them.", last.Number)
	}
	return fmt.Sprintf("Pull request #%d, which proposed %s, was closed without being merged, but this version is "+
		"different, so doup proposes it.", last.Number, last.Version)
}

// UpdateKindReason is why an open pull request is rebuilt.
type UpdateKindReason int

const (
	// UpdateNewVersion is a newer version than the pull request proposes.
	UpdateNewVersion UpdateKindReason = iota
	// UpdateDoupChanged is a pull request built by a different doup, see Changes.
	UpdateDoupChanged
	// UpdateBehind is a pull request whose branch is behind the default branch.
	UpdateBehind
	// UpdatePairChanged is a pull request whose dependency's other pull request was created, recreated or is gone,
	// so the link to it is out of date.
	UpdatePairChanged
	// UpdateGroupChanged is a grouped pull request whose updates changed: one joined or left the group, or one's
	// version changed.
	UpdateGroupChanged
)

// UpdateReason is why an open pull request is rebuilt.
type UpdateReason struct {
	Kind UpdateKindReason
	// Number is the pull request's.
	Number int64
	// From is the version the pull request proposed, To the one it is rebuilt with.
	From, To string
	// Changes are what changed in doup since the pull request was built, for UpdateDoupChanged.
	Changes []DoupChange
	// Group is set for a grouped update.
	Group bool
}

func (UpdateReason) isReason() {}

func (r UpdateReason) String() string {
	switch r.Kind {
	case UpdateNewVersion:
		return fmt.Sprintf("Pull request #%d proposed %s, but a newer version, %s, is available.", r.Number, r.From, r.To)
	case UpdateDoupChanged:
		changes := make([]string, len(r.Changes))
		for i, change := range r.Changes {
			changes[i] = change.describe(r.Group)
		}
		return fmt.Sprintf("Pull request #%d was built by a different doup (%s), so it is rebuilt to pick up "+
			"doup's changes.", r.Number, strings.Join(changes, ", "))
	case UpdatePairChanged:
		whose := "The dependency's"
		if r.Group {
			whose = "The group's"
		}
		return fmt.Sprintf("%s other pull request changed, so pull request #%d is rebuilt to update its link to it.",
			whose, r.Number)
	case UpdateGroupChanged:
		return fmt.Sprintf("The updates pull request #%d groups changed, so it is rebuilt with them.", r.Number)
	default:
		return fmt.Sprintf("Pull request #%d is behind the default branch, so it is rebuilt on the latest default "+
			"branch to re-run its checks.", r.Number)
	}
}

// SkipKind is why an update is left as it is.
type SkipKind int

const (
	// SkipForeign is an update whose branch someone other than doup has pushed to, or that can't be compared.
	SkipForeign SkipKind = iota
	// SkipClosed is an update whose version a maintainer declined, by closing its pull request.
	SkipClosed
	// SkipUpToDate is an update whose open pull request needs nothing doing.
	SkipUpToDate
	// SkipDeferred is an update that would be created, held back by a limit on new pull requests (see Limit) for a
	// later run.
	SkipDeferred
	// SkipHeldBack is a grouped update that can't be built in full, as the versions of a dependency its rules would
	// put in it couldn't be looked up (HeldBackDependency), or a plugin they could match was skipped (HeldBackPlugin).
	SkipHeldBack
)

// DeferLimit is the limit on new pull requests that deferred an update.
type DeferLimit int

const (
	// DeferMaxOpen is `pull_requests.max_open`, the most pull requests from doup branches open at once.
	DeferMaxOpen DeferLimit = iota
	// DeferMaxNewPerHour is `pull_requests.max_new_per_hour`, the most new pull requests in each UTC clock hour.
	DeferMaxNewPerHour
)

// String is the limit's setting in the repo config, eg: `pull_requests.max_open`.
func (l DeferLimit) String() string {
	if l == DeferMaxNewPerHour {
		return "pull_requests.max_new_per_hour"
	}
	return "pull_requests.max_open"
}

// SkipReason is why an update is left as it is.
type SkipReason struct {
	Kind SkipKind
	// Number is the pull request the reason is about, 0 for none.
	Number int64
	// Uncomparable is set for SkipForeign when the branch couldn't be compared with the default branch, so doup
	// couldn't tell who pushed to it.
	Uncomparable bool
	// Limit is the limit that deferred a SkipDeferred update, Value its value, & Count what it counts once the run's
	// new pull requests are added: the open pull requests from doup branches for DeferMaxOpen, or those created this
	// UTC hour for DeferMaxNewPerHour.
	Limit        DeferLimit
	Value, Count int
	// Group is set for a grouped update.
	Group bool
	// HeldBackDependency is the dependency whose versions couldn't be looked up, & HeldBackPlugin the plugin that was
	// skipped, that held a SkipHeldBack grouped update back. One of them is set.
	HeldBackDependency, HeldBackPlugin string
}

func (SkipReason) isReason() {}

func (r SkipReason) String() string {
	switch r.Kind {
	case SkipForeign:
		who := "Someone other than doup has pushed to its branch"
		if r.Uncomparable {
			who = "doup can't tell who has pushed to its branch, as it can't be compared with the default branch"
		}
		return who + ", so doup won't overwrite their work. Delete the branch to let doup propose this update again."
	case SkipClosed:
		if r.Group {
			return fmt.Sprintf("Pull request #%d, which proposed these updates, was closed without being merged, so "+
				"doup won't propose them again until one of them changes.", r.Number)
		}
		return fmt.Sprintf("Pull request #%d, which proposed this version, was closed without being merged, so doup "+
			"won't propose it again.", r.Number)
	case SkipHeldBack:
		if r.HeldBackPlugin != "" {
			return fmt.Sprintf("The ecosystem plugin %s couldn't be loaded & was skipped, so this group is left as it "+
				"is until the plugin can be loaded. Run `doup lock` if its image isn't locked.", code(r.HeldBackPlugin))
		}
		return fmt.Sprintf("The versions of %s couldn't be looked up, so this group is left as it is until its "+
			"versions can be looked up.", code(r.HeldBackDependency))
	case SkipDeferred:
		prs := "pull requests"
		if r.Count == 1 {
			prs = "pull request"
		}
		if r.Limit == DeferMaxNewPerHour {
			return fmt.Sprintf("doup has opened %d %s this hour, & `%s` allows %d, so this update waits for a later "+
				"run. It goes out in a later hour, or raise the limit.", r.Count, prs, r.Limit, r.Value)
		}
		return fmt.Sprintf("doup has %d open %s, & `%s` allows %d, so this update waits for a later run. Merge or "+
			"close some of them, or raise the limit.", r.Count, prs, r.Limit, r.Value)
	default:
		return fmt.Sprintf("Pull request #%d is up to date.", r.Number)
	}
}

// CloseKind is why a pull request is closed.
type CloseKind int

const (
	// CloseNoLongerUsed is a pull request for a dependency no ecosystem found any more, or of a plugin that's gone.
	CloseNoLongerUsed CloseKind = iota
	// CloseUpToDate is a pull request for a dependency that is now at its newest version.
	CloseUpToDate
	// CloseNotNeeded is a pull request for an update the dependency no longer has, eg: its latest version is now
	// within its declared constraints, so its next update covers it.
	CloseNotNeeded
	// CloseGrouped is a pull request for an update a dependency rule now puts in a group (see Group), proposed by the
	// group's pull request.
	CloseGrouped
	// CloseGroupEmpty is a group's pull request whose group has no updates of its kind any more.
	CloseGroupEmpty
	// CloseGroupGone is a group's pull request whose group no dependency rule makes any more.
	CloseGroupGone
)

// CloseReason is why a pull request is closed, posted on it as a comment.
type CloseReason struct {
	Kind CloseKind
	// Group is the group a CloseGrouped update moved into.
	Group string
	// groupBranch is that group's branch, whose build failing leaves the pull request open, see repo.execute.
	groupBranch string
}

func (CloseReason) isReason() {}

func (r CloseReason) String() string {
	switch r.Kind {
	case CloseUpToDate:
		return "The dependency is already up to date, so this pull request isn't needed any more."
	case CloseNotNeeded:
		return "The dependency no longer needs this update, eg: it's already at this version or its other update " +
			"covers it, so this pull request isn't needed any more."
	case CloseGrouped:
		return fmt.Sprintf("A dependency rule now puts this update in the group %s, so it is proposed by that group's "+
			"pull request instead.", code(r.Group))
	case CloseGroupEmpty:
		return "The group has no updates of this kind any more, eg: they're merged or up to date, so this pull " +
			"request isn't needed any more."
	case CloseGroupGone:
		return "No dependency rule makes this group any more, so this pull request isn't needed any more."
	default:
		return "The dependency this pull request updates is no longer used, so this pull request isn't needed any more."
	}
}

// DeleteKind is why a branch is deleted.
type DeleteKind int

const (
	// DeleteClosing is the branch of a pull request being closed.
	DeleteClosing DeleteKind = iota
	// DeleteClosed is the branch of a pull request that was closed without being merged.
	DeleteClosed
	// DeleteUnused is a branch no pull request or update uses, eg: its pull request was merged.
	DeleteUnused
)

// DeleteReason is why a branch is deleted.
type DeleteReason struct {
	Kind DeleteKind
	// Number is the pull request the branch belonged to, 0 for none.
	Number int64
}

func (DeleteReason) isReason() {}

func (r DeleteReason) String() string {
	switch r.Kind {
	case DeleteClosing:
		return fmt.Sprintf("Its pull request, #%d, is being closed.", r.Number)
	case DeleteClosed:
		return fmt.Sprintf("Its pull request, #%d, was closed without being merged.", r.Number)
	default:
		return "No pull request or update uses it any more, eg: its pull request was merged."
	}
}
