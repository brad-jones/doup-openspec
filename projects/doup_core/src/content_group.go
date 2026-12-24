package src

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// noteOverhead is about what a note's section adds to its version, URL & body.
const noteOverhead = 96

// memberNotes are a grouped update's member's release notes, & why they couldn't be fetched.
type memberNotes struct {
	notes []doupplugin.EcosystemReleaseNote
	err   error
}

const groupFooter = "\n---\n\nThis pull request is managed by " + doupLink + ". doup rebuilds it when the updates in " +
	"its group change, when doup or its plugins change, or when the default branch moves on, & closes it once it " +
	"isn't needed. Close it to decline this set of updates: doup proposes the group again only once an update in it " +
	"changes. Pushing to its branch stops doup touching it, until the branch is deleted.\n"

// groupOccurrence is an occurrence of a grouped update's member's dependency.
type groupOccurrence struct {
	dependency string
	doupplugin.Occurrence
}

// groupBody is the markdown body of a grouped update's pull request, at most MaxBodyLen bytes long. notes are each
// member's release notes, by index, & rebuilt why an open pull request is being rebuilt (nil when it isn't).
func groupBody(u *PlannedUpdate, notes []memberNotes, rebuilt Reason) string {
	var occurrences []groupOccurrence
	for _, m := range u.Members {
		for _, o := range m.Dependency.Occurrences {
			occurrences = append(occurrences, groupOccurrence{dependency: m.Dependency.Name, Occurrence: o})
		}
	}
	headings := memberHeadings(u.Members)
	// Each listed member keeps room for its heading & a line saying what was left out of its notes, or why it has none.
	reserve := func(listed int) int {
		n := minNotesRoom
		for _, h := range headings[:listed] {
			n += len(h) + omittedReserve
		}
		return n
	}
	fits := func(head string, listed int) bool { return len(head)+len(groupFooter)+reserve(listed) <= MaxBodyLen }

	// Cut occurrences first, then members, each by bisection as a head grows with every row it lists.
	listed := len(u.Members)
	head := groupHead(u, rebuilt, listed, occurrences, 0)
	if !fits(head, listed) {
		keep := sort.Search(len(occurrences)+1, func(n int) bool {
			return !fits(groupHead(u, rebuilt, listed, occurrences[:n], len(occurrences)-n), listed)
		}) - 1
		keep = max(keep, 0)
		head = groupHead(u, rebuilt, listed, occurrences[:keep], len(occurrences)-keep)
		if !fits(head, listed) {
			listed = sort.Search(len(u.Members)+1, func(n int) bool {
				return !fits(groupHead(u, rebuilt, n, nil, len(occurrences)), n)
			}) - 1
			listed = max(listed, 0)
			head = groupHead(u, rebuilt, listed, nil, len(occurrences))
		}
	}

	var b strings.Builder
	b.WriteString(head)
	b.WriteString("\n## Release notes\n")
	pool := MaxBodyLen - b.Len() - len(groupFooter)
	for _, h := range headings[:listed] {
		pool -= len(h) + omittedReserve
	}
	budgets := noteBudgets(u.Members[:listed], notes, max(pool, 0))
	for i := range u.Members[:listed] {
		m := &u.Members[i]
		b.WriteString(headings[i])
		switch {
		case i < len(notes) && notes[i].err != nil:
			b.WriteString("_The release notes couldn't be fetched._\n")
		case len(notesUpTo(memberNotesOf(notes, i), m.To)) == 0:
			b.WriteString("_No release notes were found._\n")
		default:
			b.WriteString(fitNotes(notesUpTo(memberNotesOf(notes, i), m.To), budgets[i]))
		}
	}
	if left := len(u.Members) - listed; left > 0 {
		fmt.Fprintf(&b, "\n_The release notes of %d more updates in this group are left out._\n", left)
	}
	b.WriteString(groupFooter)
	return b.String()
}

func memberNotesOf(notes []memberNotes, i int) []doupplugin.EcosystemReleaseNote {
	if i >= len(notes) {
		return nil
	}
	return notes[i].notes
}

// noteBudgets shares pool bytes between members' release notes: smallest need first, each member getting at most an
// equal share of what is left, so a member needing less passes room on whatever its place.
func noteBudgets(members []PlannedUpdate, notes []memberNotes, pool int) []int {
	needs := make([]int, len(members))
	for i := range members {
		if i < len(notes) && notes[i].err == nil {
			// An estimate from the notes as given, so no note is rendered twice: fitNotes keeps to the budget anyway.
			for _, note := range notesUpTo(notes[i].notes, members[i].To) {
				needs[i] += len(note.Version) + len(note.URL) + len(noNotes) + noteOverhead
				if note.Body != nil {
					needs[i] += len(*note.Body)
				}
			}
		}
	}
	order := make([]int, len(members))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return needs[a] - needs[b] })
	budgets := make([]int, len(members))
	for k, i := range order {
		share := pool / (len(order) - k)
		budgets[i] = min(needs[i], share)
		pool -= budgets[i]
	}
	return budgets
}

// memberHeadings are the release notes headings of members: each dependency's name, with its plugin (& registry, when
// it has one) when two members share a name.
func memberHeadings(members []PlannedUpdate) []string {
	counts := map[string]int{}
	for _, m := range members {
		counts[m.Dependency.Name]++
	}
	headings := make([]string, len(members))
	for i := range members {
		m := &members[i]
		heading := code(m.Dependency.Name)
		if counts[m.Dependency.Name] > 1 {
			from := code(m.Plugin)
			if r := m.Registry(); r != "" {
				from += ", " + code(r)
			}
			heading += " (" + from + ")"
		}
		headings[i] = "\n### " + heading + "\n\n"
	}
	return headings
}

// groupHead is everything in a grouped body before its release notes: listing the first listed members & occurrences,
// plus a count of omitted more occurrences.
func groupHead(u *PlannedUpdate, rebuilt Reason, listed int, occurrences []groupOccurrence, omitted int) string {
	var b strings.Builder
	dependencies := "dependencies"
	if len(u.Members) == 1 {
		dependencies = "dependency"
	}
	if u.Kind == Latest {
		fmt.Fprintf(&b, "This updates %d %s of the %s group, each to its newest version, beyond its declared "+
			"constraints.\n\n", len(u.Members), dependencies, code(u.Group))
		b.WriteString("> [!WARNING]\n> These updates go beyond the dependencies' declared constraints, so they may " +
			"contain breaking changes.\n")
	} else {
		fmt.Fprintf(&b, "This updates %d %s of the %s group, each to the newest version its declared constraints "+
			"allow.\n", len(u.Members), dependencies, code(u.Group))
	}
	if u.Other != "" {
		another := "another pull request"
		if u.OtherPR != nil {
			another = pullLink(u.OtherPR)
		}
		if u.Kind == Latest {
			fmt.Fprintf(&b, "\ndoup also proposes the group's updates within their declared constraints, in %s. "+
				"Merge that one instead if you're not ready for breaking changes.\n", another)
		} else {
			fmt.Fprintf(&b, "\ndoup also proposes the group's latest versions, in %s, which may contain breaking "+
				"changes.\n", another)
		}
	}
	if rebuilt != nil {
		b.WriteString("\n> [!NOTE]\n> doup rebuilt this pull request. " + rebuilt.String() + "\n")
	}

	b.WriteString("\n## Updates\n\n| Dependency | Ecosystem plugin | Registry | Current version | Updated to |\n" +
		"| --- | --- | --- | --- | --- |\n")
	for i := range u.Members[:listed] {
		m := &u.Members[i]
		registry := "(default)"
		if r := m.Registry(); r != "" {
			registry = cell(r)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", cell(m.Dependency.Name), cell(m.Plugin), registry,
			cell(m.From()), cell(m.To))
	}
	if more := len(u.Members) - listed; more > 0 {
		fmt.Fprintf(&b, "\n_%d more updates in this group._\n", more)
	}

	b.WriteString("\n## Where they're used\n\n")
	if len(occurrences) == 0 && omitted == 0 {
		b.WriteString("_The ecosystem plugins didn't say where they're used._\n")
		return b.String()
	}
	if len(occurrences) > 0 {
		b.WriteString("| Dependency | Manifest | Lock file | Declared | Locked |\n| --- | --- | --- | --- | --- |\n")
	}
	for _, o := range occurrences {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", cell(o.dependency), cell(o.ManifestPath),
			optionalCell(o.LockPath), cell(o.CurrentVersion), optionalCell(o.LockedVersion))
	}
	if omitted > 0 {
		fmt.Fprintf(&b, "\n_%d more left out._\n", omitted)
	}
	return b.String()
}
