package src

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// Rebase brings the one doup pull request at prURL up to date with its default branch, as Update would, without
// touching any other pull request or branch. Its repo is the bot config's repo whose origin is on the URL's host, at a
// path the URL's path starts with (see ADR-0061), cloned with that repo's auth & env scope. The pull request is the one
// of the repo's open doup pull requests whose URL is prURL. Only its dependency's versions are looked up, & only the
// actions on its branch are carried out: rebuilt when an update would rebuild it, skipped when it is up to date or
// someone else pushed to it, closed (& its branch deleted) when no update claims it. A rebase never creates a pull
// request.
//
// It fails before anything runs when prURL isn't an http or https URL, or no repo of the bot config has it. Otherwise
// every error is in the report, as for Update, eg: when the pull request isn't an open doup pull request.
func Rebase(ctx context.Context, prURL string, opts Options) (*UpdateReport, error) {
	r := newRun(opts)
	target, err := parsePullRequestURL(prURL)
	if err != nil {
		return nil, err
	}
	index, ok := pickRepoForPullRequest(r.bot, target)
	if !ok {
		return nil, &NoRepoForPullRequestError{URL: target.display}
	}
	job := botJob(r.bot, index)
	job.target = &target
	return r.update(ctx, []repoJob{job}), nil
}

// pullRequestURL is a pull request's URL, as given to a rebase.
type pullRequestURL struct {
	// display is the URL as given, its password redacted.
	display string
	// host is lowercased, without any port, & path has no leading or trailing `/`.
	host, path string
}

// parsePullRequestURL parses an http or https URL.
func parsePullRequestURL(raw string) (pullRequestURL, error) {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return pullRequestURL{}, &NotAPullRequestURLError{URL: doupgit.RedactURL(raw)}
	}
	return pullRequestURL{
		display: doupgit.RedactURL(raw),
		host:    strings.ToLower(parsed.Hostname()),
		path:    strings.Trim(parsed.Path, "/"),
	}, nil
}

// same is whether other is the same pull request's URL: the same host, ignoring case, & the same path, ignoring a
// trailing `/`. Scheme, user info, port, query & fragment don't matter.
func (u pullRequestURL) same(other string) bool {
	parsed, err := parsePullRequestURL(other)
	return err == nil && parsed.host == u.host && parsed.path == u.path
}

// pickRepoForPullRequest is the index of the bot config's repo whose origin is on u's host, at a path u's path starts
// with in whole segments. The longest path wins, & of equally long ones the first. False when no repo matches.
func pickRepoForPullRequest(bot *doupconfig.DoupBotConfigFile, u pullRequestURL) (int, bool) {
	best, bestLen := -1, -1
	for i, repo := range bot.Repos {
		location, ok := doupgit.ParseRemoteLocation(repo.Origin)
		if !ok || location.Host != u.host || location.Path == "" {
			continue
		}
		if u.path != location.Path && !strings.HasPrefix(u.path, location.Path+"/") {
			continue
		}
		if len(location.Path) > bestLen {
			best, bestLen = i, len(location.Path)
		}
	}
	return best, best >= 0
}

// find finds the pull request a rebase targets among the repo's open doup pull requests.
func (p *repo) find(ctx context.Context) error {
	var open []doupplugin.PullRequest
	if err := p.pluginCalls.with(ctx, func() (err error) {
		open, err = p.pc.ListOpenPrs(ctx, doupgit.BranchPrefix)
		return err
	}); err != nil {
		return err
	}
	for i := range open {
		if strings.HasPrefix(open[i].HeadBranch, doupgit.BranchPrefix) && p.job.target.same(open[i].URL) {
			pr := open[i]
			p.target = &pr
			return nil
		}
	}
	return &PullRequestNotFoundError{URL: p.job.target.display}
}

// onBranch is whether d has an update on branch, whatever its versions.
func onBranch(d *DependencyState, branch string) bool {
	return branchOf(d.Plugin, &d.Dependency, Next) == branch || branchOf(d.Plugin, &d.Dependency, Latest) == branch
}

// onTargetBranch says which of deps a rebase of the pull request on branch looks up: those with an update on branch,
// & those a rule would put, either kind, in the groups involved. For a group's branch, that's the group (both kinds,
// so its pair is reconciled), & for a dependency's, the groups its updates are in, so a rebase can tell whether the
// group its update moved into is held back.
func onTargetBranch(rules []doupconfig.DependencyRule, deps []DependencyState, branch string,
) func(*DependencyState) bool {
	groups := map[string]bool{}
	for _, group := range ruleGroups(rules) {
		if groupBranchOf(group, Next) == branch || groupBranchOf(group, Latest) == branch {
			groups[group] = true
		}
	}
	for i := range deps {
		if onBranch(&deps[i], branch) {
			for _, kind := range []UpdateKind{Next, Latest} {
				if group := groupOf(rules, deps[i].Plugin, &deps[i].Dependency, kind); group != "" {
					groups[group] = true
				}
			}
		}
	}
	return func(d *DependencyState) bool {
		if onBranch(d, branch) {
			return true
		}
		for _, kind := range []UpdateKind{Next, Latest} {
			if group := groupOf(rules, d.Plugin, &d.Dependency, kind); groups[group] {
				return true
			}
		}
		return false
	}
}

// targetState is state as a rebase reconciles it: its pull request is the only open one on its branch, so it is the one
// an update claims, rather than another open pull request from the same branch, eg: into another base branch.
func targetState(state *RepoState, target *doupplugin.PullRequest) *RepoState {
	narrowed := *state
	narrowed.OpenPRs = slices.DeleteFunc(slices.Clone(state.OpenPRs), func(pr doupplugin.PullRequest) bool {
		return pr.HeadBranch == target.HeadBranch && pr.Number != target.Number
	})
	return &narrowed
}

// narrowToTarget keeps only a rebase's actions on its pull request's branch, from the actions reconciled for its
// dependency (reconciled from targetState), & only those on its pull request: no other pull request is touched, & its
// branch isn't deleted while another open pull request (in state, as observed) is from it. explained is whether a
// dependency error already says why the pull request may be left alone.
//
// It fails when the pull request is no longer open, as it may have closed or merged since it was found. A create is
// never kept, so a rebase never opens a pull request. An up-to-date pull request that is only rebuilt to link to its
// pair's pull request being created is skipped instead, as a rebase doesn't create that pull request.
func narrowToTarget(
	state *RepoState,
	actions []Action,
	target *doupplugin.PullRequest,
	display string,
	explained bool,
) ([]Action, error) {
	if !slices.ContainsFunc(state.OpenPRs, func(pr doupplugin.PullRequest) bool { return pr.Number == target.Number }) {
		return nil, &PullRequestNotFoundError{URL: display}
	}
	creating := map[string]bool{}
	var kept []Action
	for _, a := range actions {
		if a.Kind == ActionCreatePr {
			creating[a.Branch] = true
		}
		if a.Branch != target.HeadBranch || a.Kind == ActionCreatePr {
			continue
		}
		// A skip changes nothing, & may name another pull request, eg: one that declined its version.
		if a.PullRequest != nil && a.PullRequest.Number != target.Number && a.Kind != ActionSkip {
			continue
		}
		if a.Kind == ActionDeleteBranch && slices.ContainsFunc(state.OpenPRs, func(pr doupplugin.PullRequest) bool {
			return pr.HeadBranch == target.HeadBranch && pr.Number != target.Number
		}) {
			continue
		}
		kept = append(kept, a)
	}
	for i := range kept {
		a := &kept[i]
		// A grouped update held back as a plugin was skipped can't be decided on, like a skipped plugin's own branch.
		if skip, ok := a.Reason.(SkipReason); ok && skip.Kind == SkipHeldBack && !explained {
			return nil, &PullRequestUndecidedError{URL: display}
		}
		reason, ok := a.Reason.(UpdateReason)
		if a.Kind != ActionUpdatePr || !ok || reason.Kind != UpdatePairChanged || a.PullRequest == nil {
			continue
		}
		if creating[pairBranch(a.Update)] && PairOf(a.PullRequest.Fingerprint) == 0 {
			a.Kind = ActionSkip
			a.Reason = SkipReason{Kind: SkipUpToDate, Number: a.PullRequest.Number}
		}
	}
	if len(kept) == 0 && !explained {
		return nil, &PullRequestUndecidedError{URL: display}
	}
	return kept, nil
}

// NotAPullRequestURLError fails a rebase given something that isn't an http or https URL.
type NotAPullRequestURLError struct {
	// URL is what was given, its password redacted.
	URL string
}

func (e *NotAPullRequestURLError) Error() string {
	return fmt.Sprintf("%q isn't a pull request's URL: give its http or https URL, eg: "+
		"https://github.com/acme/app/pull/42", e.URL)
}

// NoRepoForPullRequestError fails a rebase whose pull request URL belongs to no repo of the bot config.
type NoRepoForPullRequestError struct {
	// URL is the pull request's URL, its password redacted.
	URL string
}

func (e *NoRepoForPullRequestError) Error() string {
	return fmt.Sprintf("no repo of the bot config has the pull request %s: its repo's origin must be on the same host, "+
		"at a path the URL starts with", e.URL)
}

// PullRequestNotFoundError fails a rebase's repo when its URL isn't one of the repo's open doup pull requests.
type PullRequestNotFoundError struct {
	// URL is the pull request's URL, its password redacted.
	URL string
}

func (e *PullRequestNotFoundError) Error() string {
	return fmt.Sprintf("%s isn't an open doup pull request: it is closed or merged, isn't from a %s branch, or "+
		"doesn't exist", e.URL, doupgit.BranchPrefix)
}

// PullRequestUndecidedError fails a rebase's repo when doup can't tell whether its pull request is still wanted, as a
// plugin it depends on (its branch's, or one its group's rules could match) couldn't be loaded & was skipped. A failed
// lookup of its dependency, the other reason it is left alone, is already a DependencyError in the report, which makes
// the repo unsuccessful without this error.
type PullRequestUndecidedError struct {
	// URL is the pull request's URL, its password redacted.
	URL string
}

func (e *PullRequestUndecidedError) Error() string {
	return fmt.Sprintf("doup can't tell whether %s is still wanted, as a plugin it depends on couldn't be loaded, "+
		"so it's left alone", e.URL)
}
