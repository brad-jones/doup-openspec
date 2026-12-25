package src

import (
	"bytes"
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/v2"
	"github.com/yuin/goldmark/v2/extension"
	gmhtml "github.com/yuin/goldmark/v2/renderer/html"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// zeroWidthSpace is inserted into text GitHub would otherwise act on, so it shows as written but links & notifies no
// one.
const zeroWidthSpace = "\u200b"

var (
	// markdown renders release notes to HTML. Raw HTML in the notes is kept, as it is defused like everything else.
	// Line breaks are kept as GitHub keeps them in a pull request body.
	markdown = goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(gmhtml.WithUnsafe(), gmhtml.WithHardWraps()),
	)

	// markPattern is a mark GitHub acts on in text: an @ before a user or team, & a # or GH- before an issue number.
	// A zero width space goes before its last character.
	markPattern = regexp.MustCompile(`@[A-Za-z0-9]|#[0-9]|(?i:\bgh)-[0-9]`)
	// issueURLPattern is the address of a GitHub issue, pull request or discussion in text, which would be linked back
	// from wherever it is posted, on GitHub's host or any of its subdomains. Its groups are what comes before it, its
	// scheme & its path. It is broad on purpose, as GitHub finds such addresses in text even within another address,
	// & even on redirect.github.com, so in text that host is defused too.
	issueURLPattern = regexp.MustCompile(
		`(?i)(^|[^a-z0-9.-])(https?://)?(?:[a-z0-9-]+\.)*github\.com(/[^/\s"'<>]+/[^/\s"'<>]+/(?:issues|pulls?|discussions)/[0-9]+(?:[/#?][^\s"'<>]*[^\s"'<>.,;:!?)])?)`,
	)
	// issuePathPattern is the path of a GitHub issue, pull request or discussion.
	issuePathPattern = regexp.MustCompile(`(?i)^/[^/]+/[^/]+/(?:issues|pulls?|discussions)/[0-9]+(?:[/#?]|$)`)
	// issueAddressPattern is an attribute that is the address of a GitHub issue, pull request or discussion on
	// GitHub's own host, for one url.Parse can't read. Its groups are its scheme & its path.
	issueAddressPattern = regexp.MustCompile(
		`(?i)^(\s*(?:https?:)?//)(?:[^/?#@\s]*@)?(?:www\.)?github\.com(?::[0-9]*)?(/[^/]+/[^/]+/(?:issues|pulls?|discussions)/[0-9])`,
	)
)

// Neutralize makes release notes copied from upstream safe to post: no @mention notifies a user, & no issue or pull
// request reference or address leaves a back link on an upstream repository.
//
// The notes are rendered to HTML & the HTML is defused as a tree, so what is posted is exactly what was defused:
//   - text outside <pre> & <code> has a zero width space put into every mark GitHub acts on (see markPattern),
//   - GitHub issue, pull request & discussion addresses, in text & attributes, go via redirect.github.com, which
//     GitHub does not count as a reference.
//
// Code is left as written. HTML comments & elements whose content isn't markup are dropped. The result is one <div> on
// one line, so it is a single HTML block that no blank line ends & no fence or tag in the notes can leave open. It is
// empty when nothing of the notes is left to show.
func Neutralize(body string) string {
	var rendered bytes.Buffer
	if err := markdown.Convert([]byte(body), &rendered); err != nil {
		return defusedText(body)
	}
	root := &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := xhtml.ParseFragment(&rendered, root)
	if err != nil {
		return defusedText(body)
	}
	for _, n := range nodes {
		root.AppendChild(n)
	}
	prune(root)
	defuse(root, false, false)
	if !shows(root) {
		return ""
	}

	var out strings.Builder
	if err := xhtml.Render(&out, root); err != nil {
		return defusedText(body)
	}
	// Render quotes every attribute with ", so an apostrophe needs no escaping, & is easier read as written.
	return strings.NewReplacer("\n", "&#10;", "&#39;", "'").Replace(out.String())
}

// dropped are elements whose content isn't parsed as markup, so they could run on into whatever is posted after the
// notes. GitHub strips them from a body anyway. Comments are dropped too, so notes can't hold a marker the platform
// plugin would read back (eg: `<!-- doup:version=1.0.0 -->`).
var dropped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Plaintext: true, atom.Xmp: true, atom.Iframe: true, atom.Noembed: true,
	atom.Noframes: true, atom.Noscript: true, atom.Textarea: true, atom.Title: true, atom.Template: true,
}

// prune drops comments & dropped elements from n & everything in it, then joins the text left on either side of each
// into one node. Rendered, text nodes side by side are one text, so a mark split by what was dropped (eg:
// `@<!-- -->user`) would otherwise be missed by defuse, which reads one node at a time, yet be live once posted.
func prune(n *xhtml.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		switch {
		case c.Type == xhtml.CommentNode, c.Type == xhtml.ElementNode && dropped[c.DataAtom]:
			n.RemoveChild(c)
		case c.Type == xhtml.ElementNode:
			prune(c)
		}
		c = next
	}
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if prev := c.PrevSibling; c.Type == xhtml.TextNode && prev != nil && prev.Type == xhtml.TextNode {
			prev.Data += c.Data
			n.RemoveChild(c)
		}
		c = next
	}
}

// defuse defuses the element n & everything in it, once prune has. code is whether n is in a <pre> or <code> element,
// whose text GitHub acts on nothing in, & link whether it is in an <a> element.
func defuse(n *xhtml.Node, code, link bool) {
	for i := range n.Attr {
		n.Attr[i].Val = redirectIssueURL(n.Attr[i].Val)
	}
	code = code || n.DataAtom == atom.Pre || n.DataAtom == atom.Code
	link = link || n.DataAtom == atom.A
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		switch {
		case c.Type == xhtml.ElementNode:
			defuse(c, code, link)
		case c.Type == xhtml.TextNode && !code:
			for _, d := range defuseText(c.Data, link) {
				n.InsertBefore(d, c)
			}
			n.RemoveChild(c)
		}
		c = next
	}
}

// showsOnItsOwn are elements that show something even when empty, eg: an image or a rule.
var showsOnItsOwn = map[atom.Atom]bool{
	atom.Img: true, atom.Hr: true, atom.Input: true, atom.Video: true, atom.Audio: true, atom.Picture: true,
	atom.Svg: true, atom.Math: true, atom.Object: true, atom.Embed: true, atom.Canvas: true,
}

// shows is whether n holds anything that shows: text that isn't only whitespace, or an element that shows on its own,
// at any depth. Elements left empty (eg: by prune) show nothing.
func shows(n *xhtml.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case xhtml.TextNode:
			if strings.TrimSpace(c.Data) != "" {
				return true
			}
		case xhtml.ElementNode:
			if showsOnItsOwn[c.DataAtom] || shows(c) {
				return true
			}
		}
	}
	return false
}

// defuseText is text with every mark broken. Outside a link, GitHub takes the address of an issue in text as a
// reference even on redirect.github.com, so each one becomes a link to it there, showing the address as written.
func defuseText(text string, link bool) []*xhtml.Node {
	var nodes []*xhtml.Node
	plain := func(s string) {
		if s != "" {
			nodes = append(nodes, &xhtml.Node{Type: xhtml.TextNode, Data: breakMarks(s)})
		}
	}
	last := 0
	if !link {
		for _, m := range issueURLPattern.FindAllStringSubmatchIndex(text, -1) {
			start := m[3] // after what comes before the address
			plain(text[last:start])
			scheme := "https://"
			if m[4] >= 0 {
				scheme = text[m[4]:m[5]]
			}
			a := &xhtml.Node{
				Type: xhtml.ElementNode, Data: "a", DataAtom: atom.A,
				Attr: []xhtml.Attribute{{Key: "href", Val: scheme + "redirect.github.com" + text[m[6]:m[7]]}},
			}
			a.AppendChild(&xhtml.Node{Type: xhtml.TextNode, Data: breakMarks(text[start:m[1]])})
			nodes = append(nodes, a)
			last = m[1]
		}
	}
	plain(text[last:])
	return nodes
}

// breakMarks puts a zero width space into every mark in text.
func breakMarks(text string) string {
	return markPattern.ReplaceAllStringFunc(text, func(m string) string {
		return m[:len(m)-1] + zeroWidthSpace + m[len(m)-1:]
	})
}

// redirectIssueURL is value, an attribute's, sent via redirect.github.com when it is the address of a GitHub issue,
// pull request or discussion. Any other value, including an address on another host that holds `github.com/`, is kept.
// An address url.Parse can't read (eg: one with a bad escape), which a browser may still follow, is matched as text.
func redirectIssueURL(value string) string {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return issueAddressPattern.ReplaceAllString(value, "${1}redirect.github.com${2}")
	}
	if u.Scheme != "" && !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return value
	}
	host := strings.ToLower(u.Hostname())
	if (host != "github.com" && host != "www.github.com") || !issuePathPattern.MatchString(u.EscapedPath()) {
		return value
	}
	u.Host = "redirect.github.com"
	return u.String()
}

// defusedText is body as preformatted text with every mark broken, should it not be rendered.
func defusedText(body string) string {
	return "<div><pre>" + strings.ReplaceAll(html.EscapeString(breakMarks(body)), "\n", "&#10;") + "</pre></div>"
}
