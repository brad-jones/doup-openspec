package src

import (
	"cmp"
	"slices"
	"strings"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// DependencyState is a dependency, the plugin that found it & its new versions.
type DependencyState struct {
	Plugin     string
	Dependency doupplugin.Dependency
	// Versions are its new versions, nil when it is up to date.
	Versions *doupplugin.Versions
}

// BranchState is a doup branch as it was observed on the remote.
type BranchState struct {
	// Tip is the commit at its tip, the lease for changing it.
	Tip string
	// Foreign is set when someone other than doup authored a commit on it, or it couldn't be compared.
	Foreign bool
	// Uncomparable is set when it couldn't be compared with the default branch (& so is Foreign).
	Uncomparable bool
	// Behind is whether it doesn't contain the default branch's tip.
	Behind bool
}

// RepoState is everything observed in a repo that reconciliation decides from.
type RepoState struct {
	// Dependencies are every dependency whose versions were looked up.
	Dependencies []DependencyState
	// Failed are the dependencies whose versions couldn't be looked up. Their branches are protected.
	Failed []DependencyState
	// Skipped are the ecosystem plugins that couldn't be loaded & were skipped, see implicitDoupEcosystem. The pull
	// requests & branches of all their updates are protected, as nothing says whether they are still wanted.
	Skipped []string
	// Branches are every doup branch on the remote, by name.
	Branches map[string]BranchState
	// OpenPRs are the open pull requests from doup branches.
	OpenPRs []doupplugin.PullRequest
	// ClosedPRs are the pull requests closed without merging on the branches of the available updates.
	ClosedPRs []doupplugin.PullRequest
	// Fingerprints are the current fingerprints, by ecosystem plugin.
	Fingerprints map[string]Fingerprint
	// Limits are the repo's limits on new pull requests. The zero value has none.
	Limits Limits
	// NewThisHour is how many pull requests from doup branches were created in the current UTC hour, whatever became
	// of them. Only counted when Limits.MaxNewPerHour is set.
	NewThisHour int
	// Rules are the repo config's dependency rules, which put updates in groups.
	Rules []doupconfig.DependencyRule
}

// Limits are a repo's limits on new pull requests, see the repo config's `pull_requests`. A limit of 0 is off.
type Limits struct {
	// MaxOpen is the most pull requests from doup branches open at once.
	MaxOpen int
	// MaxNewPerHour is the most new pull requests from doup branches in each UTC clock hour.
	MaxNewPerHour int
}

// branchOf names the branch of an update, see doupgit.UpdateBranch.
func branchOf(plugin string, dep *doupplugin.Dependency, kind UpdateKind) string {
	registry := ""
	if dep.Registry != nil {
		registry = *dep.Registry
	}
	return doupgit.UpdateBranch{Plugin: plugin, Dependency: dep.Name, Registry: registry, Latest: kind == Latest}.String()
}

// updatesOf are a dependency's updates: next unless it is the current version, & latest unless it is the current or
// next version.
func updatesOf(d *DependencyState) []PlannedUpdate {
	if d.Versions == nil {
		return nil
	}
	current := d.Dependency.CurrentVersion
	next := d.Versions.Next
	latest := ""
	if d.Versions.Latest != nil && *d.Versions.Latest != current && *d.Versions.Latest != next {
		latest = *d.Versions.Latest
	}
	if next == current {
		next = ""
	}
	var updates []PlannedUpdate
	if next != "" {
		updates = append(updates, PlannedUpdate{
			Plugin: d.Plugin, Dependency: d.Dependency, Kind: Next, To: next,
			Branch: branchOf(d.Plugin, &d.Dependency, Next), Other: latest,
		})
	}
	if latest != "" {
		updates = append(updates, PlannedUpdate{
			Plugin: d.Plugin, Dependency: d.Dependency, Kind: Latest, To: latest,
			Branch: branchOf(d.Plugin, &d.Dependency, Latest), Other: next,
		})
	}
	return updates
}

// compareDependencies orders dependencies by plugin, name & registry.
func compareDependencies(a, b DependencyState) int {
	return cmp.Or(
		cmp.Compare(a.Plugin, b.Plugin),
		cmp.Compare(a.Dependency.Name, b.Dependency.Name),
		cmp.Compare(registryOf(&a.Dependency), registryOf(&b.Dependency)),
	)
}

func registryOf(dep *doupplugin.Dependency) string {
	if dep.Registry == nil {
		return ""
	}
	return *dep.Registry
}

// heldBack is why a grouped update can't be built in full: the dependency whose versions couldn't be looked up, or the
// plugin that was skipped.
type heldBack struct {
	dependency, plugin string
}

// reconcile decides a repo's actions from what was observed, without any I/O: the updates (created, updated or
// skipped), grouped ones first by group & kind, then the rest in dependency order, then pull requests to close by
// number, then branches to delete by name.
func reconcile(state *RepoState) []Action {
	deps := slices.Clone(state.Dependencies)
	slices.SortStableFunc(deps, compareDependencies)
	plan := planUpdates(deps, state.Rules)

	// protected branches are neither closed nor deleted: a failed dependency's own, & those of the groups it, or a
	// skipped plugin, could be in, which are held back.
	protected := map[string]bool{}
	held := map[string]heldBack{}
	hold := func(branch string, why heldBack) {
		protected[branch] = true
		if _, ok := held[branch]; !ok {
			held[branch] = why
		}
	}
	for i := range state.Failed {
		d := &state.Failed[i]
		for _, kind := range []UpdateKind{Next, Latest} {
			protected[branchOf(d.Plugin, &d.Dependency, kind)] = true
			if group := groupOf(state.Rules, d.Plugin, &d.Dependency, kind); group != "" {
				hold(groupBranchOf(group, kind), heldBack{dependency: d.Dependency.Name})
			}
		}
	}
	for _, plugin := range state.Skipped {
		for _, rule := range state.Rules {
			if rule.Match != nil && len(rule.Match.Ecosystems) > 0 && !slices.Contains(rule.Match.Ecosystems, plugin) {
				continue
			}
			for _, kind := range []UpdateKind{Next, Latest} {
				if rule.Match == nil || len(rule.Match.Kinds) == 0 || slices.Contains(rule.Match.Kinds, kind.String()) {
					hold(groupBranchOf(rule.Group, kind), heldBack{plugin: plugin})
				}
			}
		}
	}
	// A dependency's own branch whose update moved into a held back group stays until the group can be built.
	for branch, moved := range plan.MovedTo {
		if protected[moved.branch()] {
			protected[branch] = true
		}
	}
	skipped := func(branch string) bool {
		return slices.ContainsFunc(state.Skipped, func(plugin string) bool {
			return strings.HasPrefix(branch, doupgit.BranchPrefix+plugin+"/")
		})
	}
	// known says which dependency each possible update branch belongs to, & groups which group each possible group
	// branch belongs to, to say why its pull request is closed.
	known := map[string]*DependencyState{}
	for i := range deps {
		for _, kind := range []UpdateKind{Next, Latest} {
			known[branchOf(deps[i].Plugin, &deps[i].Dependency, kind)] = &deps[i]
		}
	}
	groups := map[string]bool{}
	for _, group := range ruleGroups(state.Rules) {
		for _, kind := range []UpdateKind{Next, Latest} {
			groups[groupBranchOf(group, kind)] = true
		}
	}
	_, pluginNamedGroup := state.Fingerprints["group"]

	openByBranch := map[string]*doupplugin.PullRequest{}
	open := slices.Clone(state.OpenPRs)
	slices.SortFunc(open, func(a, b doupplugin.PullRequest) int { return cmp.Compare(a.Number, b.Number) })
	for i := range open {
		if _, ok := openByBranch[open[i].HeadBranch]; !ok {
			openByBranch[open[i].HeadBranch] = &open[i]
		}
	}
	closedByBranch := map[string][]doupplugin.PullRequest{}
	closed := slices.Clone(state.ClosedPRs)
	slices.SortFunc(closed, func(a, b doupplugin.PullRequest) int { return cmp.Compare(a.Number, b.Number) })
	for _, pr := range closed {
		closedByBranch[pr.HeadBranch] = append(closedByBranch[pr.HeadBranch], pr)
	}

	var actions []Action
	claimed := map[int64]bool{}
	used := map[string]bool{}
	for _, update := range append(plan.Grouped, plan.Single...) {
		u := update
		group := u.IsGroup()
		branch, exists := state.Branches[u.Branch]
		pr := openByBranch[u.Branch]
		if pr != nil {
			claimed[pr.Number] = true
			used[u.Branch] = true
		}
		action := Action{Update: &u, PullRequest: pr, Branch: u.Branch, Lease: branch.Tip}
		why, isHeld := held[u.Branch]
		switch {
		case group && isHeld:
			used[u.Branch] = true
			action.Kind = ActionSkip
			action.Reason = SkipReason{
				Kind: SkipHeldBack, Number: numberOf(pr), Group: true,
				HeldBackDependency: why.dependency, HeldBackPlugin: why.plugin,
			}
		case exists && branch.Foreign:
			used[u.Branch] = true
			action.Kind = ActionSkip
			action.Reason = SkipReason{
				Kind: SkipForeign, Number: numberOf(pr), Uncomparable: branch.Uncomparable, Group: group,
			}
		case closedAt(closedByBranch[u.Branch], u.To) != nil:
			declined := closedAt(closedByBranch[u.Branch], u.To)
			action.Kind = ActionSkip
			action.PullRequest = declined
			action.Reason = SkipReason{Kind: SkipClosed, Number: declined.Number, Group: group}
		case pr != nil:
			action.Kind, action.Reason = rebuildOrSkip(fingerprintOf(state.Fingerprints, &u), pr, &u,
				exists && branch.Behind)
		default:
			used[u.Branch] = true
			action.Kind = ActionCreatePr
			reason := CreateReason{Group: group}
			for _, c := range closedByBranch[u.Branch] {
				reason.Closed = append(reason.Closed, ClosedPR{Number: c.Number, Version: c.Version})
			}
			action.Reason = reason
		}
		actions = append(actions, action)
	}

	var closes []Action
	closing := map[string]int64{}
	for i := range open {
		pr := &open[i]
		if claimed[pr.Number] || protected[pr.HeadBranch] || skipped(pr.HeadBranch) {
			continue
		}
		claimed[pr.Number] = true
		if _, ok := closing[pr.HeadBranch]; !ok {
			closing[pr.HeadBranch] = pr.Number
		}
		reason := CloseReason{Kind: closeKind(known[pr.HeadBranch])}
		switch moved, ok := plan.MovedTo[pr.HeadBranch]; {
		case ok:
			reason = CloseReason{Kind: CloseGrouped, Group: moved.group, groupBranch: moved.branch()}
		case groups[pr.HeadBranch]:
			reason = CloseReason{Kind: CloseGroupEmpty}
		case known[pr.HeadBranch] == nil && !pluginNamedGroup &&
			strings.HasPrefix(pr.HeadBranch, doupgit.BranchPrefix+"group/"):
			reason = CloseReason{Kind: CloseGroupGone}
		}
		closes = append(closes, Action{
			Kind: ActionClosePr, PullRequest: pr, Branch: pr.HeadBranch, Lease: state.Branches[pr.HeadBranch].Tip,
			Reason: reason,
		})
	}

	deferCreates(actions, state.Limits, len(open)-len(closes), state.NewThisHour)
	linkPairs(actions)
	actions = append(actions, closes...)

	names := make([]string, 0, len(state.Branches))
	for name := range state.Branches {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		branch := state.Branches[name]
		if used[name] || branch.Foreign || protected[name] || skipped(name) {
			continue
		}
		reason := DeleteReason{Kind: DeleteUnused}
		if number, ok := closing[name]; ok {
			reason = DeleteReason{Kind: DeleteClosing, Number: number}
		} else if prs := closedByBranch[name]; len(prs) > 0 {
			reason = DeleteReason{Kind: DeleteClosed, Number: prs[len(prs)-1].Number}
		}
		actions = append(actions, Action{Kind: ActionDeleteBranch, Branch: name, Lease: branch.Tip, Reason: reason})
	}
	return actions
}

// deferCreates keeps the creates among actions within limits, given how many pull requests from doup branches stay
// open & how many were created this UTC hour. `next` updates are kept before `latest` ones, each in the order they
// were decided (dependency order), & the rest become skips deferred to a later run, naming the limit that held them
// back. Their branches stay used, so they are kept.
func deferCreates(actions []Action, limits Limits, open, newThisHour int) {
	var creates []*Action
	for i := range actions {
		if actions[i].Kind == ActionCreatePr {
			creates = append(creates, &actions[i])
		}
	}
	slices.SortStableFunc(creates, func(a, b *Action) int { return cmp.Compare(a.Update.Kind, b.Update.Kind) })

	room, limit := len(creates), DeferMaxOpen
	if limits.MaxOpen > 0 {
		room = min(room, max(limits.MaxOpen-open, 0))
	}
	if limits.MaxNewPerHour > 0 && limits.MaxNewPerHour-newThisHour < room {
		room, limit = max(limits.MaxNewPerHour-newThisHour, 0), DeferMaxNewPerHour
	}
	if room == len(creates) {
		return
	}
	reason := SkipReason{Kind: SkipDeferred, Limit: limit, Value: limits.MaxOpen, Count: open + room}
	if limit == DeferMaxNewPerHour {
		reason.Value, reason.Count = limits.MaxNewPerHour, newThisHour+room
	}
	for _, a := range creates[room:] {
		a.Kind, a.Reason = ActionSkip, reason
	}
}

// linkPairs links the pull requests of a dependency's next & latest updates to each other. Each update is given its
// other's open pull request, if it has one. One that is otherwise up to date is rebuilt when what its body links to is
// not what the other's pull request will be: it will be created, or it is a different one or none any more.
func linkPairs(actions []Action) {
	byBranch := map[string]*Action{}
	for i := range actions {
		if actions[i].Update != nil {
			byBranch[actions[i].Branch] = &actions[i]
		}
	}
	for i := range actions {
		a := &actions[i]
		if a.Update == nil {
			continue
		}
		var other *Action
		if a.Update.Other != "" {
			other = byBranch[pairBranch(a.Update)]
		}
		var linked int64
		creating := other != nil && other.Kind == ActionCreatePr
		if other != nil && !creating && other.PullRequest != nil {
			if sk, ok := other.Reason.(SkipReason); !ok || sk.Kind != SkipClosed {
				linked = other.PullRequest.Number
				pr := *other.PullRequest
				a.Update.OtherPR = &pr
			}
		}
		if a.Kind == ActionSkip && a.PullRequest != nil && a.Reason.(SkipReason).Kind == SkipUpToDate &&
			(creating || PairOf(a.PullRequest.Fingerprint) != linked) {
			a.Kind = ActionUpdatePr
			a.Reason = UpdateReason{
				Kind: UpdatePairChanged, Number: a.PullRequest.Number, From: a.PullRequest.Version, To: a.Update.To,
				Group: a.Update.IsGroup(),
			}
		}
	}
}

// rebuildOrSkip decides what to do with an update's open pull request.
func rebuildOrSkip(
	current Fingerprint,
	pr *doupplugin.PullRequest,
	u *PlannedUpdate,
	behind bool,
) (ActionKind, Reason) {
	reason := UpdateReason{Number: pr.Number, From: pr.Version, To: u.To, Group: u.IsGroup()}
	if pr.Version != u.To {
		reason.Kind = UpdateNewVersion
		if u.IsGroup() {
			reason.Kind = UpdateGroupChanged
		}
		return ActionUpdatePr, reason
	}
	if changes := current.ChangesSince(pr.Fingerprint); len(changes) > 0 {
		reason.Kind, reason.Changes = UpdateDoupChanged, changes
		return ActionUpdatePr, reason
	}
	if behind {
		reason.Kind = UpdateBehind
		return ActionUpdatePr, reason
	}
	return ActionSkip, SkipReason{Kind: SkipUpToDate, Number: pr.Number, Group: u.IsGroup()}
}

// closedAt is the first of prs closed at version, nil when none was.
func closedAt(prs []doupplugin.PullRequest, version string) *doupplugin.PullRequest {
	for i := range prs {
		if prs[i].Version == version {
			return &prs[i]
		}
	}
	return nil
}

// closeKind says why a pull request on a branch of dep (nil when no dependency has it) is closed.
func closeKind(dep *DependencyState) CloseKind {
	switch {
	case dep == nil:
		return CloseNoLongerUsed
	case dep.Versions == nil:
		return CloseUpToDate
	default:
		return CloseNotNeeded
	}
}

func numberOf(pr *doupplugin.PullRequest) int64 {
	if pr == nil {
		return 0
	}
	return pr.Number
}
