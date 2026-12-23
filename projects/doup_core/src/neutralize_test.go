package src

import (
	"regexp"
	"strings"
	"testing"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// neutralizeCase is release notes, with code that must be left as written & link addresses that must be kept.
type neutralizeCase struct {
	in    string
	code  []string
	hrefs []string
}

// neutralizeCases are the notes that broke earlier, hand written attempts at neutralize.
var neutralizeCases = []neutralizeCase{
	{in: "Thanks @someone, @org/team & (@a-b)!"},
	{
		in:    "Fixes #12, owner/repo#34, GH-56 & https://github.com/o/r/pull/5",
		hrefs: []string{"https://redirect.github.com/o/r/pull/5"},
	},
	{in: "_@emph_ **@strong** mail me@example.com &#64;entity"},
	{in: "```sh\nnpm i @types/node #1\n```\nthen @a", code: []string{"npm i @types/node #1"}},
	{in: "> ```sh\n> npm i @scope/pkg\n> ```\n@a", code: []string{"npm i @scope/pkg"}},
	{in: "    indented @a\n\n@b", code: []string{"indented @a"}},
	{in: "`npm install\n--save` thanks @a", code: []string{"npm install"}},
	{in: "<pre><code>npm i @scope/pkg</code></pre> @a", code: []string{"npm i @scope/pkg"}},
	{in: "<code>@x</code> @a", code: []string{"@x"}},
	{in: "- Escape `<code>` in titles\n- Thanks @a\n- Handle `</code>` too", code: []string{"<code>", "</code>"}},
	{in: "`<code>` Thanks @a `</code>`"},
	{in: "[s][t]\n\n[t]: /changelog#123\n\n@a", hrefs: []string{"/changelog#123"}},
	{in: "[d](/releases/v(1)#123) #4", hrefs: []string{"/releases/v(1)#123"}},
	{in: "[docs](/releases/v1\\)#123) #4", hrefs: []string{"/releases/v1)#123"}},
	{in: "@https://github.com/o/r/issues/1", hrefs: []string{"https://redirect.github.com/o/r/issues/1"}},
	{
		in: "<p>see https://github.com/o/r/issues/12345#issuecomment-1.</p> github.com/o/r/pull/6",
		hrefs: []string{
			"https://redirect.github.com/o/r/issues/12345#issuecomment-1",
			"https://redirect.github.com/o/r/pull/6",
		},
	},
	{in: `<a href="/changelog#123">x</a> #4`, hrefs: []string{"/changelog#123"}},
	{in: "x <pre><code>@s/one</code> @s/two</pre> @a", code: []string{"@s/one", "@s/two"}},
	{in: "[d](</changelog#123>) #4", hrefs: []string{"/changelog#123"}},
	{in: "- Requires Python < 3.13, thanks @a\n- Fixed <br> in titles"},
	{in: "\\`Thanks @a`"},
	{in: "`Thanks @a`` @b"},
	{in: "- Fix `@foo\n- bar"},
	{in: "Fix `x\n---\nThanks @b `y`"},
	{in: "## Fix `x\nThanks @b `y`"},
	{in: "`x @a\n \ny`"},
	{in: "Fixed ``` in titles.\n\nThanks @a!"},
	{
		in:    "[a](https://e.com/log#123) [b](/log#4) https://e.com/x#5 #6",
		hrefs: []string{"https://e.com/log#123", "/log#4", "https://e.com/x#5"},
	},
	{in: "[d](https://e.com/?user=@a),@b", hrefs: []string{"https://e.com/?user=@a"}},
	{in: "[docs](https://example.com/?user=@a#123)", hrefs: []string{"https://example.com/?user=@a#123"}},
	{
		in:    "[docs](https://example.com/github.com/o/r/issues/1) <a href=\"//www.github.com/o/r/pull/2\">x</a>",
		hrefs: []string{"https://example.com/github.com/o/r/issues/1", "//redirect.github.com/o/r/pull/2"},
	},
	{
		in:    "[w](https://github.com/o/r/wiki/issues/1) [i](HTTPS://GitHub.com/o/r/issues/3?x=1)",
		hrefs: []string{"https://github.com/o/r/wiki/issues/1", "https://redirect.github.com/o/r/issues/3?x=1"},
	},
	{
		// Addresses url.Parse can't read are still redirected, but only on GitHub's host.
		in: `<a href="https://github.com/o/r/issues/1#%zz">a</a> <a href="//x@www.github.com:443/o/r/pull/2/%zz">b</a>` +
			` <a href="https://example.com/github.com/o/r/issues/3/%zz">c</a>`,
		hrefs: []string{
			"https://redirect.github.com/o/r/issues/1#%zz", "//redirect.github.com/o/r/pull/2/%zz",
			"https://example.com/github.com/o/r/issues/3/%zz",
		},
	},
	// In text, GitHub takes an issue's address as a reference even on redirect.github.com or another subdomain.
	{
		in:    "<p>https://redirect.github.com/o/r/issues/1 & see api.github.com/o/r/pull/2</p>",
		hrefs: []string{"https://redirect.github.com/o/r/issues/1", "https://redirect.github.com/o/r/pull/2"},
	},
	// What is dropped can't join the text either side of it into a mark that wasn't defused.
	{in: "Thanks @<!-- x -->someone, Fixes #<!-- -->1 & GH-<!-- -->2"},
	{in: "@<script>x</script>someone <code>@<!-- -->x</code>", code: []string{"@x"}},
	{in: "see github.com/o/r/<!-- -->issues/1 & <em>@</em><!-- -->a"},
	{in: "```sh\necho '~~~'\n```\n@a", code: []string{"echo '~~~'"}},
	{in: "```sh\nnpm i @a\n\n\nnpm i @b", code: []string{"npm i @a\n\n\nnpm i @b"}},
	{in: "<pre>\nx @a\n\ny @b", code: []string{"x @a\n\ny @b"}},
	{in: "<!-- x\n\n@a"},
	{in: "  <pre>\nx"},
	{in: "<plaintext>@a</details>\n\n@b"},
	{in: "<template>@a</template> <xmp>@b</xmp> <script>@c</script> @d"},
	{
		in:    "<a href=\"https://github.com/o/r/issues/1\" title=\"@a\">@b</a>",
		hrefs: []string{"https://redirect.github.com/o/r/issues/1"},
	},
	{in: "| a | b |\n| - | - |\n| @a | `@b` |", code: []string{"@b"}},
}

// liveMarks are what GitHub would act on in html, a body: marks in text outside <pre> & <code>, issue addresses in text
// outside links, & attributes that are the address of an issue on GitHub's own host.
func liveMarks(t *testing.T, body string) (live []string) {
	mark := regexp.MustCompile(`@[A-Za-z0-9]|#[0-9]|(?i:\bgh)-[0-9]`)
	// An attribute links back when it is on GitHub's host, whatever else its address holds.
	issue := regexp.MustCompile(`(?i)^\s*((https?:)?//)?(www\.)?github\.com/[^/]+/[^/]+/(issues|pulls?|discussions)/`)
	nodes, err := xhtml.ParseFragment(
		strings.NewReader(body),
		&xhtml.Node{Type: xhtml.ElementNode, Data: "body", DataAtom: atom.Body},
	)
	require.NoError(t, err)
	// GitHub takes an issue's address in text as a reference whatever its host, as it does on redirect.github.com.
	textIssue := regexp.MustCompile(`(?i)github\.com/[^/\s]+/[^/\s]+/(issues|pulls?|discussions)/[0-9]`)
	var walk func(n *xhtml.Node, code, link bool)
	walk = func(n *xhtml.Node, code, link bool) {
		if n.Type == xhtml.TextNode && !code {
			live = append(live, mark.FindAllString(n.Data, -1)...)
			if !link {
				live = append(live, textIssue.FindAllString(n.Data, -1)...)
			}
		}
		for _, a := range n.Attr {
			live = append(live, issue.FindAllString(a.Val, -1)...)
		}
		code = code || n.DataAtom == atom.Pre || n.DataAtom == atom.Code
		link = link || n.DataAtom == atom.A
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, code, link)
		}
	}
	for _, n := range nodes {
		walk(n, false, false)
	}
	return live
}

// codeAndHrefs are the texts of every <pre> & <code> element of body, & every link address in it.
func codeAndHrefs(t *testing.T, body string) (code, hrefs []string) {
	nodes, err := xhtml.ParseFragment(
		strings.NewReader(body),
		&xhtml.Node{Type: xhtml.ElementNode, Data: "body", DataAtom: atom.Body},
	)
	require.NoError(t, err)
	var text func(n *xhtml.Node) string
	text = func(n *xhtml.Node) string {
		if n.Type == xhtml.TextNode {
			return n.Data
		}
		var b strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.WriteString(text(c))
		}
		return b.String()
	}
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.DataAtom == atom.Pre || n.DataAtom == atom.Code {
			code = append(code, text(n))
		}
		for _, a := range n.Attr {
			if a.Key == "href" {
				hrefs = append(hrefs, a.Val)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return code, hrefs
}

func TestNeutralizeLeavesNothingLive(t *testing.T) {
	for _, c := range neutralizeCases {
		out := Neutralize(c.in)
		assert.Empty(t, liveMarks(t, out), "%q became %q", c.in, out)
		assert.NotContains(t, out, "\n", "one line, so one HTML block, for %q", c.in)
		assert.True(t, out == "" || strings.HasPrefix(out, "<div>") && strings.HasSuffix(out, "</div>"),
			"one <div> or nothing, for %q: %q", c.in, out)
	}
}

func TestNeutralizeLeavesCodeAndAddressesAsWritten(t *testing.T) {
	for _, c := range neutralizeCases {
		out := Neutralize(c.in)
		code, hrefs := codeAndHrefs(t, out)
		for _, want := range c.code {
			assert.True(t, containsSubstring(code, want), "code %q of %q not in %q", want, c.in, code)
		}
		for _, want := range c.hrefs {
			assert.Contains(t, hrefs, want, "%q became %q", c.in, out)
		}
	}
}

func containsSubstring(all []string, want string) bool {
	for _, s := range all {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}

// Mentions still read as written, only with an invisible character in them.
func TestNeutralizedMentionsShowAsWritten(t *testing.T) {
	out := Neutralize("Thanks @someone for #12")
	assert.Equal(t, "<div><p>Thanks @"+zeroWidthSpace+"someone for #"+zeroWidthSpace+"12</p>&#10;</div>", out)
}

// A fence or HTML block a note leaves open can't take in the end of its section, or the next note.
func TestUnclosedNotesDontRunOn(t *testing.T) {
	open, next := "```sh\nnpm i @a\n\n<pre>\nx", "```sh\nnpm i @types/node\n```\nThanks @b"
	body := fitNotes([]doupplugin.EcosystemReleaseNote{
		{Version: "2.0.0", Body: &open}, {Version: "1.0.0", Body: &next},
	}, MaxBodyLen)
	assert.Equal(t, 2, strings.Count(body, "\n</details>\n"))
	assert.Contains(
		t,
		body,
		"<pre><code class=\"language-sh\">npm i @types/node&#10;</code></pre>&#10;<p>Thanks @"+zeroWidthSpace+"b</p>",
	)
}

// Comments are dropped, so notes can't hold a marker the platform plugin would read back, & notes of which nothing
// shows are no notes.
func TestCommentsAreDropped(t *testing.T) {
	assert.Equal(t, "<div>&#10;<p>x</p>&#10;</div>", Neutralize("<!-- doup:version=9.9.9 -->\n\nx"))
	for _, body := range []string{"<!-- only a comment -->", "<div></div>", "<p><script>x</script></p>", "<div>\n<br>\n</div>"} {
		assert.Equal(t, noNotes, noteBody(doupplugin.EcosystemReleaseNote{Version: "1.0.0", Body: &body}), body)
	}
	for _, body := range []string{`<p><img src="x.png"></p>`, "---", "<p><!-- x -->y</p>"} {
		assert.NotEqual(t, noNotes, noteBody(doupplugin.EcosystemReleaseNote{Version: "1.0.0", Body: &body}), body)
	}
}

// Scenario: "Mentions", as a pull request body shows them.
func TestNoteSectionsNeverMention(t *testing.T) {
	body := "Thanks @someone"
	section := noteSection(doupplugin.EcosystemReleaseNote{Version: "1.0.0", Body: &body}, true)
	assert.NotContains(t, section, "@someone")
	assert.Contains(t, section, "@"+zeroWidthSpace+"someone")
}
