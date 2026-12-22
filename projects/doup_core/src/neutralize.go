package src

import (
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// zeroWidthSpace is inserted into text GitHub would otherwise act on, so it shows as written but links & notifies no
// one.
const zeroWidthSpace = "\u200b"

var (
	// mentionPattern is an @user or @org/team mention, not part of a word, an email address or an HTML entity. Its second
	// group is the character after the @.
	mentionPattern = regexp.MustCompile(`(^|[^A-Za-z0-9@.&/])@([A-Za-z0-9])`)
	// refPattern is the #123 of an issue or pull request reference, as in owner/repo#123, not part of an entity. Its
	// second group is the digit after the #.
	refPattern = regexp.MustCompile(`(^|[^&])#(\d)`)
	// issueURLPattern is a web address of a GitHub issue or pull request, which would be linked back from it. Its first
	// group is the scheme & its second the rest of the address after the host.
	issueURLPattern = regexp.MustCompile(`(https?://)(?:www\.)?github\.com(/[^/\s]+/[^/\s]+/(?:issues?|pulls?)/\d)`)

	// referenceDefinition is the start of a link reference definition's line, up to a mark in its address.
	referenceDefinition = regexp.MustCompile(`^ {0,3}\[[^\]]+\]:\s*\S*$`)
	// htmlCodeTagPattern is a tag of an HTML <pre> or <code> element, which is code just like markdown's. Its first group
	// is the slash of a closing tag.
	htmlCodeTagPattern = regexp.MustCompile(`(?i)^<(/?)(?:pre|code)\b`)
	// htmlStartTag is an HTML tag at the start of a string.
	htmlStartTag = regexp.MustCompile(`(?s)^</?[A-Za-z][^>]*>`)
	// htmlTagPattern is any HTML tag.
	htmlTagPattern = regexp.MustCompile(`(?s)</?[A-Za-z][^>]*>`)

	markdown = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()
)

// edit replaces the bytes from start to end of the notes with text.
type edit struct {
	start, end int
	text       string
}

// neutralize makes release notes copied from upstream safe to post: no @mention notifies a user, & no issue or pull
// request reference or address leaves a back link on an upstream repository. Addresses go via redirect.github.com,
// which GitHub does not count as a reference. Code is left as written, as GitHub acts on nothing in it, so the notes
// are parsed as markdown to tell code from prose.
func neutralize(body string) string {
	code, closing := codeIn(body)

	var edits []edit
	for _, m := range issueURLPattern.FindAllStringSubmatchIndex(body, -1) {
		if !code[m[0]] {
			edits = append(edits, edit{m[0], m[4], body[m[2]:m[3]] + "redirect.github.com"})
		}
	}
	for _, pattern := range []*regexp.Regexp{mentionPattern, refPattern} {
		for _, m := range pattern.FindAllStringSubmatchIndex(body, -1) {
			mark := m[4] - 1
			if !code[mark] && !inLinkAddress(body, mark) {
				edits = append(edits, edit{m[4], m[4], zeroWidthSpace})
			}
		}
	}
	sort.Slice(edits, func(i, j int) bool {
		if edits[i].start != edits[j].start {
			return edits[i].start < edits[j].start
		}
		return edits[i].end > edits[j].end
	})

	var b strings.Builder
	last := 0
	for _, e := range edits {
		if e.start < last {
			continue
		}
		b.WriteString(body[last:e.start])
		b.WriteString(e.text)
		last = e.end
	}
	b.WriteString(body[last:])
	return b.String() + closing
}

// inLinkAddress is whether the mark at offset i of text is in a link's address, inline or in a reference definition,
// where @ & # are part of it. It ends at
// the address's closing parenthesis.
func inLinkAddress(text string, i int) bool {
	if referenceDefinition.MatchString(text[strings.LastIndexByte(text[:i], '\n')+1 : i]) {
		return true
	}
	if lt := strings.LastIndexByte(text[:i], '<'); lt > strings.LastIndexByte(text[:i], '>') {
		if loc := htmlStartTag.FindStringIndex(text[lt:]); loc != nil && lt+loc[1] > i {
			return true
		}
	}
	depth, closed, start := 0, 0, 0
	for j := i - 1; j >= 0; j-- {
		c := text[j]
		if c == '<' && j >= 2 && text[j-2:j] == "](" && !strings.Contains(text[j:i], ">") {
			return true
		}
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '<' {
			start = j + 1
			break
		}
		switch c {
		case ')':
			if closed == 0 {
				closed = j + 1
			}
			depth++
		case '(':
			if depth == 0 {
				return text[max(j-1, 0):j+1] == "](" || strings.Contains(text[j+1:i], "://")
			}
			depth--
		}
	}
	return strings.Contains(text[max(start, closed):i], "://")
}

// endMarker is appended to the notes to see whether they leave a fenced code block open.
const endMarker = "<!-- end of notes -->"

// codeIn is, for every byte of body, whether it is in code: a code block or a code span. When body ends inside a fenced
// code block, closing is what closes it, as the block would otherwise run on into whatever is posted after the notes.
func codeIn(body string) (code []bool, closing string) {
	src := []byte(body + "\n\n" + endMarker)
	code = make([]bool, len(src))
	mark := func(s text.Segment) {
		for i := s.Start; i < s.Stop && i < len(src); i++ {
			code[i] = true
		}
	}
	htmlOpen, htmlDepth := -1, 0
	htmlTag := func(tag text.Segment) {
		m := htmlCodeTagPattern.FindSubmatch(src[tag.Start:tag.Stop])
		switch {
		case m == nil:
		case len(m[1]) == 0:
			if htmlDepth == 0 {
				htmlOpen = tag.Stop
			}
			htmlDepth++
		case htmlDepth > 0:
			htmlDepth--
			if htmlDepth == 0 {
				mark(text.NewSegment(htmlOpen, tag.Start))
			}
		}
	}
	_ = ast.Walk(markdown.Parse(text.NewReader(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if n.Type() == ast.TypeBlock {
			htmlOpen, htmlDepth = -1, 0
		}
		switch n := n.(type) {
		case *ast.HTMLBlock:
			lines := n.Lines()
			if lines.Len() > 0 {
				if lines.At(0).Start < len(body) && lines.At(lines.Len()-1).Start >= len(body) {
					closing = "\n" + htmlBlockEnd(src[lines.At(0).Start:lines.At(0).Stop])
				}
				start, stop := lines.At(0).Start, lines.At(lines.Len()-1).Stop
				htmlDepth = 0
				for _, loc := range htmlTagPattern.FindAllIndex(src[start:stop], -1) {
					htmlTag(text.NewSegment(start+loc[0], start+loc[1]))
				}
				if htmlDepth > 0 {
					mark(text.NewSegment(htmlOpen, stop))
				}
			}
		case *ast.RawHTML:
			for i := range n.Segments.Len() {
				htmlTag(n.Segments.At(i))
			}
		case *ast.FencedCodeBlock:
			lines := n.Lines()
			for i := range lines.Len() {
				mark(lines.At(i))
				if lines.At(i).Start >= len(body) {
					closing = "\n" + fenceBefore(src, lines.At(0).Start)
				}
			}
		case *ast.CodeBlock:
			lines := n.Lines()
			for i := range lines.Len() {
				mark(lines.At(i))
			}
		case *ast.CodeSpan:
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					mark(t.Segment)
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return code, closing
}

// fenceBefore is a fence that closes the fenced code block whose content starts at offset start of src: the one that
// opens it is on the line before.
func fenceBefore(src []byte, start int) string {
	before := strings.TrimRight(string(src[:start]), "\r\n")
	line := strings.TrimLeft(before[strings.LastIndexByte(before, '\n')+1:], " >")
	if line == "" || (line[0] != '`' && line[0] != '~') {
		return "```"
	}
	return strings.Repeat(line[:1], max(3, len(line)-len(strings.TrimLeft(line, line[:1]))))
}

// htmlBlockEnd is what ends an HTML block that starts with line, when it is one that only an end condition ends. Blocks
// of the other kinds end at a blank line, which the notes are followed by.
func htmlBlockEnd(line []byte) string {
	lower := strings.ToLower(strings.TrimLeft(string(line), " "))
	for _, tag := range []string{"pre", "script", "style", "textarea"} {
		if strings.HasPrefix(lower, "<"+tag) {
			return "</" + tag + ">"
		}
	}
	switch {
	case strings.HasPrefix(lower, "<!--"):
		return "-->"
	case strings.HasPrefix(lower, "<?"):
		return "?>"
	case strings.HasPrefix(lower, "<![cdata["):
		return "]]>"
	}
	return ">"
}
