package src

import doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"

// RepoID identifies a repo in reports & events: its index in the bot config's `repos` (-1 in local mode without a
// matching bot repo) & its origin, with any password redacted.
type RepoID struct {
	Index  int
	Origin string
}

// OutcomeKind is how an action turned out.
type OutcomeKind int

const (
	// OutcomePlanned is an action a dry run decided on, without carrying it out.
	OutcomePlanned OutcomeKind = iota
	// OutcomeSkipped is a skip.
	OutcomeSkipped
	// OutcomeDone is an action carried out.
	OutcomeDone
	// OutcomeFailed is an action that failed, see Outcome.Err.
	OutcomeFailed
	// OutcomeNotAttempted is a branch deletion not attempted as closing its pull request failed.
	OutcomeNotAttempted
)

func (k OutcomeKind) String() string {
	switch k {
	case OutcomePlanned:
		return "planned"
	case OutcomeSkipped:
		return "skipped"
	case OutcomeDone:
		return "done"
	case OutcomeFailed:
		return "failed"
	default:
		return "not attempted"
	}
}

// Outcome is how an action turned out.
type Outcome struct {
	Kind OutcomeKind
	// URL is the pull request's, for a create, update or close that was done.
	URL string
	// PullRequest is the pull request a create or update that was done made, nil otherwise.
	PullRequest *doupplugin.PullRequest
	// Err is why it failed, an *ActionError.
	Err error
}

// ActionResult is an action & how it turned out.
type ActionResult struct {
	Action  Action
	Outcome Outcome
}

// RepoReport is what happened to a repo.
type RepoReport struct {
	Repo RepoID
	// Err is why the repo couldn't be updated, nil when it could.
	Err *RepoError
	// DependencyErrors are the dependencies whose versions couldn't be looked up.
	DependencyErrors []*DependencyError
	// Actions are every action decided, in the order they were decided, with their outcomes.
	Actions []ActionResult
}

// Success is whether the repo has no error, no dependency error & no failed action.
func (r *RepoReport) Success() bool {
	if r.Err != nil || len(r.DependencyErrors) > 0 {
		return false
	}
	for _, result := range r.Actions {
		if result.Outcome.Kind == OutcomeFailed {
			return false
		}
	}
	return true
}

// UpdateReport is what happened in a run, a report per repo in the order of the bot config's `repos`.
type UpdateReport struct {
	DryRun bool
	Repos  []*RepoReport
}

// Success is whether every repo was successful.
func (r *UpdateReport) Success() bool {
	return len(r.FailedRepos()) == 0
}

// FailedRepos are the repos that weren't successful.
func (r *UpdateReport) FailedRepos() []*RepoReport {
	var failed []*RepoReport
	for _, repo := range r.Repos {
		if !repo.Success() {
			failed = append(failed, repo)
		}
	}
	return failed
}
