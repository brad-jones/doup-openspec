package src

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

// MaxBodyLen is the most a pull request body may grow to, in bytes. Release notes are cut down to fit. It is well
// below GitHub's limit of 65,536 characters, leaving room for what the platform plugin adds (eg: version markers).
const MaxBodyLen = 60_000

const (
	doupLink = "[doup](https://github.com/brad-jones/doup-openspec)"
	// omittedReserve is room kept for the line saying how many release notes were left out.
	omittedReserve = 64
	// minNotesRoom is room kept for release notes when cutting down the table of occurrences.
	minNotesRoom = 1024
)

// CommitMessage is the commit message of an update, also used as its pull request's title, eg:
// `chore(doup): update serde from 1.2.3 to 1.4.0`.
func CommitMessage(u *PlannedUpdate) string {
	return fmt.Sprintf("chore(doup): update %s from %s to %s", u.Dependency.Name, u.From(), u.To)
}

// closeComment is the comment posted on a pull request as doup closes it.
func closeComment(reason Reason) string {
	return "doup is closing this pull request. " + reason.String() + "\n"
}

// prBody is the markdown body of an update's pull request, at most MaxBodyLen bytes long. notes are the dependency's
// release notes, notesErr why they couldn't be fetched, & rebuilt why an open pull request is being rebuilt (nil when
// it isn't).
func prBody(u *PlannedUpdate, notes []doupplugin.EcosystemReleaseNote, notesErr error, rebuilt Reason) string {
	footer := "\n---\n\nThis pull request is managed by " + doupLink + ". doup rebuilds it when a newer version is " +
		"out, when doup or its plugins change, or when the default branch moves on, & closes it once it isn't " +
		"needed. Close it to decline this version: doup won't propose it again. Pushing to its branch stops doup " +
		"touching it, until the branch is deleted.\n"

	occurrences := u.Dependency.Occurrences
	fits := func(head string) bool { return len(head)+len(footer)+minNotesRoom <= MaxBodyLen }
	head := bodyHead(u, rebuilt, occurrences, 0)
	if !fits(head) {
		// The most occurrences that still fit, found by bisection as a head grows with every one it lists.
		keep := sort.Search(len(occurrences)+1, func(n int) bool {
			return !fits(bodyHead(u, rebuilt, occurrences[:n], len(occurrences)-n))
		}) - 1
		keep = max(keep, 0)
		head = bodyHead(u, rebuilt, occurrences[:keep], len(occurrences)-keep)
	}

	var b strings.Builder
	b.WriteString(head)
	b.WriteString("\n## Release notes\n\n")
	switch {
	case notesErr != nil:
		b.WriteString("_The release notes couldn't be fetched._\n")
	case len(notesUpTo(notes, u.To)) == 0:
		b.WriteString("_No release notes were found._\n")
	default:
		budget := MaxBodyLen - b.Len() - len(footer) - omittedReserve
		b.WriteString(fitNotes(notesUpTo(notes, u.To), budget))
	}
	b.WriteString(footer)
	return b.String()
}

// bodyHead is everything in a body before its release notes, listing occurrences, plus a count of omitted more.
func bodyHead(u *PlannedUpdate, rebuilt Reason, occurrences []doupplugin.Occurrence, omitted int) string {
	var b strings.Builder
	if u.Kind == Latest {
		fmt.Fprintf(&b, "This updates %s from %s to %s, its newest version, beyond its declared constraints.\n\n",
			code(u.Dependency.Name), code(u.From()), code(u.To))
		b.WriteString("> [!WARNING]\n> This update goes beyond the dependency's declared constraints, so it may " +
			"contain breaking changes.\n")
	} else {
		fmt.Fprintf(&b, "This updates %s from %s to %s, the newest version its declared constraints allow.\n",
			code(u.Dependency.Name), code(u.From()), code(u.To))
	}
	if u.Other != "" {
		another := "another pull request"
		if u.OtherPR != nil {
			another = pullLink(u.OtherPR)
		}
		if u.Kind == Latest {
			fmt.Fprintf(&b, "\ndoup also proposes %s, the newest version within its declared constraints, in %s. "+
				"Merge that one instead if you're not ready for breaking changes.\n", code(u.Other), another)
		} else {
			fmt.Fprintf(&b, "\ndoup also proposes %s, its latest version, in %s, which may contain breaking "+
				"changes.\n", code(u.Other), another)
		}
	}
	if rebuilt != nil {
		b.WriteString("\n> [!NOTE]\n> doup rebuilt this pull request. " + rebuilt.String() + "\n")
	}

	registry := "(the ecosystem's default)"
	if r := u.Registry(); r != "" {
		registry = cell(r)
	}
	b.WriteString("\n## Dependency\n\n| | |\n| --- | --- |\n")
	fmt.Fprintf(&b, "| Dependency | %s |\n", cell(u.Dependency.Name))
	fmt.Fprintf(&b, "| Ecosystem plugin | %s |\n", cell(u.Plugin))
	fmt.Fprintf(&b, "| Registry | %s |\n", registry)
	fmt.Fprintf(&b, "| Current version | %s |\n", cell(u.From()))
	fmt.Fprintf(&b, "| Updated to | %s (%s) |\n", cell(u.To), u.Kind)

	b.WriteString("\n## Where it's used\n\n")
	if len(occurrences) == 0 && omitted == 0 {
		b.WriteString("_The ecosystem plugin didn't say where it's used._\n")
		return b.String()
	}
	b.WriteString("| Manifest | Lock file | Declared | Locked |\n| --- | --- | --- | --- |\n")
	for _, o := range occurrences {
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", cell(o.ManifestPath), optionalCell(o.LockPath),
			cell(o.CurrentVersion), optionalCell(o.LockedVersion))
	}
	if omitted > 0 {
		fmt.Fprintf(&b, "\n_%d more left out._\n", omitted)
	}
	return b.String()
}

// fitNotes renders notes (newest first) in collapsible sections, the newest open, within budget bytes. Once a note no
// longer fits, it & every older note become links, & any that don't fit even then are counted.
func fitNotes(notes []doupplugin.EcosystemReleaseNote, budget int) string {
	var b strings.Builder
	i := 0
	for ; i < len(notes); i++ {
		section := noteSection(notes[i], i == 0)
		if b.Len()+len(section) > budget {
			break
		}
		b.WriteString(section)
	}
	listed := false
	for ; i < len(notes); i++ {
		link := "- " + noteHeading(notes[i]) + "\n"
		if !listed {
			link = "Older releases:\n\n" + link
		}
		if b.Len()+len(link) > budget {
			break
		}
		b.WriteString(link)
		listed = true
	}
	if left := len(notes) - i; left > 0 {
		fmt.Fprintf(&b, "\n_%d older releases left out._\n", left)
	}
	return b.String()
}

func noteSection(note doupplugin.EcosystemReleaseNote, open bool) string {
	details := "<details>"
	if open {
		details = "<details open>"
	}
	return details + "\n<summary>" + noteHeading(note) + "</summary>\n\n" + noteBody(note) + "\n\n</details>\n\n"
}

// noNotes is the body of a version no plugin found release notes for.
const noNotes = "_No release notes were found for this version._"

// noteBody is a note's body, trimmed, or noNotes when it has none.
func noteBody(note doupplugin.EcosystemReleaseNote) string {
	if !hasBody(note) {
		return noNotes
	}
	return neutralize(strings.TrimSpace(*note.Body))
}

// zeroWidthSpace is inserted into text GitHub would otherwise act on, so it shows as written but links & notifies no
// one.
const zeroWidthSpace = "\u200b"

var (
	headingStart        = regexp.MustCompile(`^ {0,3}#{1,6}(?:\s|$)`)
	blockStart          = regexp.MustCompile(`^ {0,3}(?:[-*+]\s|\d+[.)]\s|#{1,6}(?:\s|$)|>)`)
	openingFencePattern = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	closingFence        = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})[ \\t]*$")
	// mentionPattern is an @user or @org/team mention, not part of a word, an email address or an HTML entity.
	mentionPattern = regexp.MustCompile(`(^|[^A-Za-z0-9@.&/` + "`" + `])@([A-Za-z0-9])`)
	// refPattern is the #123 of an issue or pull request reference, as in owner/repo#123, not part of an entity.
	refPattern = regexp.MustCompile(`(^|[^&])#(\d)`)
	// issueURLPattern is a web address of a GitHub issue or pull request, which would be linked back from it.
	issueURLPattern = regexp.MustCompile(`(https?://)(?:www\.)?github\.com(/[^/\s]+/[^/\s]+/(?:issues?|pulls?)/\d)`)
)

// neutralize makes release notes copied from upstream safe to post: no @mention notifies a user, & no issue or pull
// request reference or address leaves a back link on an upstream repository. Addresses go via redirect.github.com,
// which GitHub does not count as a reference. Code is left as written, as GitHub acts on nothing in it.
func neutralize(body string) string {
	var out, prose strings.Builder
	flush := func() {
		last := 0
		text := prose.String()
		for _, loc := range codeSpans(text) {
			out.WriteString(neutralizeText(text[last:loc[0]]))
			out.WriteString(text[loc[0]:loc[1]])
			last = loc[1]
		}
		out.WriteString(neutralizeText(text[last:]))
		prose.Reset()
	}
	fence := ""
	for _, line := range strings.SplitAfter(body, "\n") {
		bare := strings.TrimRight(line, "\r\n")
		if fence == "" {
			if opened := openingFence(bare); opened != "" {
				flush()
				fence = opened
				out.WriteString(line)
			} else {
				prose.WriteString(line)
			}
			continue
		}
		out.WriteString(line)
		if closing := closingFence.FindStringSubmatch(bare); closing != nil &&
			closing[1][0] == fence[0] && len(closing[1]) >= len(fence) {
			fence = ""
		}
	}
	flush()
	return out.String()
}

// codeSpans are the [start, end) offsets of the inline code spans in text. Like in markdown, a span is closed by a run
// of
// backticks as long as the one that opened it, may cross a line break & never crosses a block boundary. A run with no
// matching closer is plain text.
func codeSpans(text string) [][2]int {
	var spans [][2]int
	for i := 0; i < len(text); {
		if text[i] != '`' {
			i++
			continue
		}
		n := backtickRun(text, i)
		end := -1
		lineStart := strings.LastIndexByte(text[:i], '\n') + 1
		heading := headingStart.MatchString(text[lineStart:])
		for j := i + n; j < len(text); {
			if text[j] == '\n' && (heading || startsBlock(text[j+1:])) {
				break
			}
			if text[j] != '`' {
				j++
				continue
			}
			m := backtickRun(text, j)
			if m == n {
				end = j + m
				break
			}
			j += m
		}
		if end < 0 {
			i += n
			continue
		}
		spans = append(spans, [2]int{i, end})
		i = end
	}
	return spans
}

// startsBlock is whether the line at the start of text is blank or opens a new block, ie: a list item, heading or
// quote,
// so ends any code span that is open.
func startsBlock(text string) bool {
	line, _, _ := strings.Cut(text, "\n")
	return strings.TrimSpace(line) == "" || blockStart.MatchString(line)
}

// backtickRun is how many backticks text holds in a row from offset i.
func backtickRun(text string, i int) int {
	n := 0
	for i+n < len(text) && text[i+n] == '`' {
		n++
	}
	return n
}

// openingFence is the fence a line opens a fenced code block with, or "" when it opens none. Like in markdown, a fence
// is at least 3 backticks or tildes, indented at most 3 spaces, & a backtick fence's info string holds no backtick. A
// block that is never closed runs to the end of the notes.
func openingFence(line string) string {
	m := openingFencePattern.FindStringSubmatch(line)
	if m == nil || (m[1][0] == '`' && strings.Contains(m[2], "`")) {
		return ""
	}
	return m[1]
}

func neutralizeText(text string) string {
	text = issueURLPattern.ReplaceAllString(text, "${1}redirect.github.com${2}")
	return breakMarks(breakMarks(text, mentionPattern), refPattern)
}

// breakMarks breaks each @mention or #123 reference pattern finds in text, except in link destinations, where they are
// part of an address. The pattern's second group is the character after the mark.
func breakMarks(text string, pattern *regexp.Regexp) string {
	var b strings.Builder
	last := 0
	for _, m := range pattern.FindAllStringSubmatchIndex(text, -1) {
		mark := m[4] - 1
		start := strings.LastIndexAny(text[:mark], " \t\r\n(<)") + 1
		inLink := strings.Contains(text[start:mark], "://") || (start >= 2 && text[start-2:start] == "](")
		if inLink {
			continue
		}
		b.WriteString(text[last:m[4]])
		b.WriteString(zeroWidthSpace)
		last = m[4]
	}
	b.WriteString(text[last:])
	return b.String()
}

// hasBody is whether a note holds any notes: a null or blank body holds none.
func hasBody(note doupplugin.EcosystemReleaseNote) bool {
	return note.Body != nil && strings.TrimSpace(*note.Body) != ""
}

// noteHeading is a note's version, as HTML, linking to its URL when that is a web address.
func noteHeading(note doupplugin.EcosystemReleaseNote) string {
	version := html.EscapeString(note.Version)
	if strings.HasPrefix(note.URL, "https://") || strings.HasPrefix(note.URL, "http://") {
		return `<a href="` + html.EscapeString(note.URL) + `">` + version + "</a>"
	}
	return version
}

// pullLink is a markdown link to a pull request, by its number.
func pullLink(pr *doupplugin.PullRequest) string {
	text := fmt.Sprintf("pull request #%d", pr.Number)
	if strings.HasPrefix(pr.URL, "https://") || strings.HasPrefix(pr.URL, "http://") {
		return "[" + text + "](" + escapeURL(pr.URL) + ")"
	}
	return text
}

// escapeURL percent-encodes whatever in a URL could end a markdown link or start other markup: control characters,
// whitespace, non-ASCII bytes & any of `<>()[]\"'` + "`" + `.
func escapeURL(u string) string {
	var b strings.Builder
	for i := 0; i < len(u); i++ {
		c := u[i]
		if c <= ' ' || c >= 0x7f || strings.IndexByte("<>()[]\\\"'`", c) >= 0 {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// code is value as markdown inline code that shows it as written, whatever backticks it holds.
func code(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	if value == "" {
		return "(none)"
	}
	longest, run := 0, 0
	for _, r := range value {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	if strings.HasPrefix(value, "`") || strings.HasSuffix(value, "`") {
		value = " " + value + " "
	}
	return fence + value + fence
}

// cell is code that is also safe in a table cell: a `|` would end the cell, even within code.
func cell(value string) string {
	return strings.ReplaceAll(code(value), "|", `\|`)
}

func optionalCell(value *string) string {
	if value == nil {
		return "(none)"
	}
	return cell(*value)
}
