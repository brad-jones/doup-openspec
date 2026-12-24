package src

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// groupVersionPrefix starts every grouped update's version, see groupVersion.
const groupVersionPrefix = "group-"

// groupVersionLen is how many hex chars of a grouped update's hash its version keeps.
const groupVersionLen = 16

// groupOf is the group the repo config's rules put an update of dep, found by plugin, of kind in: the `group` of the
// last rule matching it (ADR-0065), empty for none.
func groupOf(rules []doupconfig.DependencyRule, plugin string, dep *doupplugin.Dependency, kind UpdateKind) string {
	group := ""
	for i := range rules {
		if ruleMatches(&rules[i], plugin, dep.Name, kind) {
			group = rules[i].Group
		}
	}
	return group
}

// ruleMatches is whether rule picks an update of the dependency name, found by plugin, of kind: every criterion its
// match gives matches, & a criterion left out matches everything.
func ruleMatches(rule *doupconfig.DependencyRule, plugin, name string, kind UpdateKind) bool {
	match := rule.Match
	if match == nil {
		return true
	}
	if len(match.Ecosystems) > 0 && !slices.Contains(match.Ecosystems, plugin) {
		return false
	}
	if len(match.Kinds) > 0 && !slices.Contains(match.Kinds, kind.String()) {
		return false
	}
	if len(match.Names) > 0 && !slices.ContainsFunc(match.Names, func(p string) bool { return globMatch(p, name) }) {
		return false
	}
	return true
}

// globMatch is whether pattern matches the whole of name, case-sensitively: `*` matches any run of characters (none &
// `/` included), `?` any one character, & every other character only itself. Characters are runes, so `?` matches one
// whole non-ASCII character. Every pattern is valid.
func globMatch(pattern, name string) bool {
	p, n := []rune(pattern), []rune(name)
	// The classic linear backtracking matcher: on a mismatch, go back to just after the last `*` & let it swallow one
	// more character of name.
	pi, ni, star, mark := 0, 0, -1, 0
	for ni < len(n) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == n[ni]) && p[pi] != '*':
			pi++
			ni++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ni
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			ni = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// ruleGroups are the names of every group the rules make, in the order they're first named.
func ruleGroups(rules []doupconfig.DependencyRule) []string {
	var groups []string
	for _, rule := range rules {
		if !slices.Contains(groups, rule.Group) {
			groups = append(groups, rule.Group)
		}
	}
	return groups
}

// groupBranchOf names the branch of group's updates of kind, see doupgit.GroupBranch.
func groupBranchOf(group string, kind UpdateKind) string {
	return doupgit.GroupBranch{Group: group, Latest: kind == Latest}.String()
}

// otherKind is the kind of the other update of a pair.
func otherKind(kind UpdateKind) UpdateKind {
	if kind == Next {
		return Latest
	}
	return Next
}

// updatePlan is what planUpdates makes of a repo's dependencies.
type updatePlan struct {
	// Grouped are the grouped updates, by group name then kind.
	Grouped []PlannedUpdate
	// Single are the updates no rule groups, in dependency order.
	Single []PlannedUpdate
	// MovedTo is, for the branch a grouped update would have on its own, the group it is in.
	MovedTo map[string]movedTo
}

// movedTo is the group an update a rule groups is in, & the update's kind.
type movedTo struct {
	group string
	kind  UpdateKind
}

// branch is the branch of the group's update of that kind.
func (m movedTo) branch() string { return groupBranchOf(m.group, m.kind) }

// Branches are the branches of every update planned.
func (p *updatePlan) Branches() []string {
	branches := make([]string, 0, len(p.Grouped)+len(p.Single))
	for _, u := range p.Grouped {
		branches = append(branches, u.Branch)
	}
	for _, u := range p.Single {
		branches = append(branches, u.Branch)
	}
	return branches
}

// planUpdates plans the updates of deps (in dependency order) under the repo config's rules: every update a rule groups
// becomes a member of its group's grouped update of its kind, & the rest stay single updates. A single update whose
// dependency's other update is grouped links to that group's pull request (pairGroup).
func planUpdates(deps []DependencyState, rules []doupconfig.DependencyRule) *updatePlan {
	plan := &updatePlan{MovedTo: map[string]movedTo{}}
	members := map[string]map[UpdateKind][]PlannedUpdate{}
	var names []string
	for i := range deps {
		d := &deps[i]
		for _, u := range updatesOf(d) {
			group := groupOf(rules, d.Plugin, &d.Dependency, u.Kind)
			if group == "" {
				if u.Other != "" {
					u.pairGroup = groupOf(rules, d.Plugin, &d.Dependency, otherKind(u.Kind))
				}
				plan.Single = append(plan.Single, u)
				continue
			}
			plan.MovedTo[u.Branch] = movedTo{group: group, kind: u.Kind}
			if members[group] == nil {
				members[group] = map[UpdateKind][]PlannedUpdate{}
				names = append(names, group)
			}
			member := u
			member.Branch, member.Other = "", ""
			members[group][u.Kind] = append(members[group][u.Kind], member)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		versions := map[UpdateKind]string{}
		for _, kind := range []UpdateKind{Next, Latest} {
			if len(members[name][kind]) > 0 {
				versions[kind] = groupVersion(members[name][kind])
			}
		}
		for _, kind := range []UpdateKind{Next, Latest} {
			if len(members[name][kind]) == 0 {
				continue
			}
			plan.Grouped = append(plan.Grouped, PlannedUpdate{
				Group: name, Kind: kind, To: versions[kind], Branch: groupBranchOf(name, kind),
				Other: versions[otherKind(kind)], Members: members[name][kind],
			})
		}
	}
	return plan
}

// groupVersion is the version of a grouped update of members: `group-` & a hash of every member's plugin, name,
// registry & version, so it changes whenever any of them changes or a member joins or leaves.
func groupVersion(members []PlannedUpdate) string {
	hash := sha256.New()
	for _, m := range members {
		for _, part := range []string{m.Plugin, m.Dependency.Name, m.Registry(), m.To} {
			hash.Write([]byte(part))
			hash.Write([]byte{0})
		}
	}
	return groupVersionPrefix + hex.EncodeToString(hash.Sum(nil))[:groupVersionLen]
}

// pairBranch is the branch of u's other update, which its pull request's body links to: the other kind's branch of the
// same group for a grouped update, the branch of the group the other update is in for a single update whose other
// update is grouped, & otherwise the dependency's other branch.
func pairBranch(u *PlannedUpdate) string {
	switch {
	case u.IsGroup():
		return groupBranchOf(u.Group, otherKind(u.Kind))
	case u.pairGroup != "":
		return groupBranchOf(u.pairGroup, otherKind(u.Kind))
	default:
		return branchOf(u.Plugin, &u.Dependency, otherKind(u.Kind))
	}
}
