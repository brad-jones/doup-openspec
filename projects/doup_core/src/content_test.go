package src

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func serdeUpdate(kind UpdateKind, to, other string) *PlannedUpdate {
	d := serde("1.4.0", "2.0.0")
	d.Dependency.Occurrences = []doupplugin.Occurrence{
		{
			ManifestPath:   "a/Cargo.toml",
			LockPath:       ptr("a/Cargo.lock"),
			CurrentVersion: "^1.2.3",
			LockedVersion:  ptr("1.2.3"),
		},
		{ManifestPath: "b/Cargo.toml", CurrentVersion: "1"},
	}
	return &PlannedUpdate{Plugin: "cargo", Dependency: d.Dependency, Kind: kind, To: to, Branch: branchOf("cargo",
		&d.Dependency, kind), Other: other}
}

func notes(versions ...string) []doupplugin.EcosystemReleaseNote {
	out := make([]doupplugin.EcosystemReleaseNote, len(versions))
	for i, v := range versions {
		out[i] = doupplugin.EcosystemReleaseNote{Version: v, URL: "https://example.com/" + v, Body: new("Notes of " + v)}
	}
	return out
}

func versionsOf(notes []doupplugin.EcosystemReleaseNote) []string {
	out := make([]string, len(notes))
	for i, n := range notes {
		out[i] = n.Version
	}
	return out
}

// Scenario: "Title".
func TestTitle(t *testing.T) {
	u := serdeUpdate(Next, "1.4.0", "")
	assert.Equal(t, "chore(doup): update serde from 1.2.3 to 1.4.0", CommitMessage(u))
}

// Scenario: "Latest update".
func TestLatestBody(t *testing.T) {
	body := prBody(serdeUpdate(Latest, "2.0.0", "1.4.0"), nil, nil, nil)
	assert.Contains(t, body, "[!WARNING]")
	assert.Contains(t, body, "breaking changes")
	assert.Contains(t, body, "doup also proposes `1.4.0`")
	assert.Contains(t, body, "| Dependency | `serde` |")
	assert.Contains(t, body, "| Ecosystem plugin | `cargo` |")
	assert.Contains(t, body, "| Registry | (the ecosystem's default) |")
	assert.Contains(t, body, "| Updated to | `2.0.0` (latest) |")
	assert.Contains(t, body, "| `a/Cargo.toml` | `a/Cargo.lock` | `^1.2.3` | `1.2.3` |")
	assert.Contains(t, body, "| `b/Cargo.toml` | (none) | `1` | (none) |")
	assert.Contains(t, body, "managed by [doup]")
}

func TestNextBody(t *testing.T) {
	body := prBody(serdeUpdate(Next, "1.4.0", "2.0.0"), nil, nil, nil)
	assert.NotContains(t, body, "[!WARNING]")
	assert.Contains(t, body, "doup also proposes `2.0.0`, its latest version")
	assert.Contains(t, body, "_No release notes were found._")
}

// Scenario: "Pipe in a name".
func TestValuesAreShownSafely(t *testing.T) {
	u := serdeUpdate(Next, "1.4.0", "")
	u.Dependency.Name = "we|ird`name"
	body := prBody(u, nil, nil, nil)
	assert.Contains(t, body, "| Dependency | ``we\\|ird`name`` |")
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(line, "| Dependency |") {
			assert.Equal(t, 3, strings.Count(line, "|")-strings.Count(line, `\|`), "the row keeps its columns")
		}
	}
	assert.Equal(t, "`` `x` ``", code("`x`"))
	assert.Equal(t, "(none)", code(" "))
	assert.Equal(t, "`a b`", code("a\nb"))
}

func TestNoteHeadingsAreEscaped(t *testing.T) {
	assert.Equal(t, `<a href="https://x/?a=1&amp;b=2">&lt;b&gt;</a>`,
		noteHeading(doupplugin.EcosystemReleaseNote{Version: "<b>", URL: "https://x/?a=1&b=2"}))
	assert.Equal(t, "1.0.0", noteHeading(doupplugin.EcosystemReleaseNote{Version: "1.0.0", URL: "javascript:alert(1)"}),
		"only web addresses are linked")
}

func TestNoteBodiesNeverMentionOrLinkBack(t *testing.T) {
	z := zeroWidthSpace
	body := "Thanks @someone, @org/team & (@a-b)!\nFixes #12, owner/repo#34 & https://github.com/o/r/pull/5 " +
		"_@emph_ mail me@example.com, `@x` &#123; plain #heading"
	want := "Thanks @" + z + "someone, @" + z + "org/team & (@" + z + "a-b)!\nFixes #" + z + "12, owner/repo#" + z + "34 & " +
		"https://redirect.github.com/o/r/pull/5 _@" + z + "emph_ mail me@example.com, `@x` &#123; plain #heading"
	n := doupplugin.EcosystemReleaseNote{Version: "1.0.0", Body: &body}
	assert.Equal(t, want, noteBody(n))
	assert.NotContains(t, noteSection(n, true), "@someone")
}

func TestNeutralizeLeavesCodeAndAddressesAlone(t *testing.T) {
	z := zeroWidthSpace
	for in, want := range map[string]string{
		"```sh\nnpm i @types/node #1\n```\nthen @a":                        "```sh\nnpm i @types/node #1\n```\nthen @" + z + "a",
		"> ```sh\n> npm i @scope/pkg\n> ```\n@a":                           "> ```sh\n> npm i @scope/pkg\n> ```\n@" + z + "a",
		"    indented @a\n\n@b":                                            "    indented @a\n\n@" + z + "b",
		"`npm install\n--save` thanks @a":                                  "`npm install\n--save` thanks @" + z + "a",
		"<pre><code>npm i @scope/pkg</code></pre> @a":                      "<pre><code>npm i @scope/pkg</code></pre> @" + z + "a",
		"<code>@x</code> @a":                                               "<code>@x</code> @" + z + "a",
		"- Escape `<code>` in titles\n- Thanks @a\n- Handle `</code>` too": "- Escape `<code>` in titles\n- Thanks @" + z + "a\n- Handle `</code>` too",
		"`<code>` Thanks @a `</code>`":                                     "`<code>` Thanks @" + z + "a `</code>`",
		"[s][t]\n\n[t]: /changelog#123 @a":                                 "[s][t]\n\n[t]: /changelog#123 @" + z + "a",
		"[d](/releases/v(1)#123) #4":                                       "[d](/releases/v(1)#123) #" + z + "4",
		"@https://github.com/o/r/issues/1":                                 "@https://redirect.github.com/o/r/issues/1",
		`<a href="/changelog#123">x</a> #4`:                                `<a href="/changelog#123">x</a> #` + z + `4`,
		"x <pre><code>@s/one</code> @s/two</pre> @a":                       "x <pre><code>@s/one</code> @s/two</pre> @" + z + "a",
		"[d](</changelog#123>) #4":                                         "[d](</changelog#123>) #" + z + "4",
		"- Requires Python < 3.13, thanks @a\n- Fixed <br> in titles":      "- Requires Python < 3.13, thanks @" + z + "a\n- Fixed <br> in titles",
		"\\`Thanks @a`":                                                    "\\`Thanks @" + z + "a`",
		"`Thanks @a`` @b":                                                  "`Thanks @" + z + "a`` @" + z + "b",
		"- Fix `@foo\n- bar":                                               "- Fix `@" + z + "foo\n- bar",
		"Fix `x\n---\nThanks @b `y`":                                       "Fix `x\n---\nThanks @" + z + "b `y`",
		"Fixed ``` in titles.\n\nThanks @a!":                               "Fixed ``` in titles.\n\nThanks @" + z + "a!",
		"[a](https://e.com/log#123) [b](/log#4) https://e.com/x#5 #6":      "[a](https://e.com/log#123) [b](/log#4) https://e.com/x#5 #" + z + "6",
		"[d](https://e.com/?user=@a),@b":                                   "[d](https://e.com/?user=@a),@" + z + "b",
		"```sh\necho '~~~'\n```\n@a":                                       "```sh\necho '~~~'\n```\n@" + z + "a",
	} {
		assert.Equal(t, want, neutralize(in), in)
	}
}

// An unclosed fence would otherwise swallow the closing tag of its note's section & the next note.
func TestUnclosedFenceIsClosed(t *testing.T) {
	assert.Equal(t, "```sh\nnpm i @a\n```", neutralize("```sh\nnpm i @a"))
	assert.Equal(t, "~~~~\nx\n~~~~", neutralize("~~~~\nx"))
	assert.Equal(t, "<pre>\nx @a\n</pre>", neutralize("<pre>\nx @a"), "so does an HTML block")
	assert.Equal(t, "<!-- x\n-->", neutralize("<!-- x"))
	assert.Equal(t, "  <pre>\nx\n</pre>", neutralize("  <pre>\nx"), "even when indented")
	assert.Equal(t, "> ```\n> x", neutralize("> ```\n> x"), "a quote ends its fence")
}

// Scenario: "Shared notes": each pull request only shows notes up to its own version.
func TestNotesUpToTheUpdatesVersion(t *testing.T) {
	all := notes("1.3.0", "1.4.0", "2.0.0")
	assert.Equal(t, []string{"1.4.0", "1.3.0"}, versionsOf(notesUpTo(all, "1.4.0")))
	assert.Equal(t, []string{"2.0.0", "1.4.0", "1.3.0"}, versionsOf(notesUpTo(all, "2.0.0")))
}

// Scenario: "Lenient versions".
func TestLenientVersions(t *testing.T) {
	assert.Equal(t, []string{"v1.3", "nightly"}, versionsOf(notesUpTo(notes("nightly", "v1.3", "v1.5"), "1.4.0")))
	assert.Equal(t, []string{"b", "a"}, versionsOf(notesUpTo(notes("b", "a"), "whatever")),
		"an unreadable target keeps every note, in order")
}

// Scenario: "Two notes".
func TestCollapsibleNotes(t *testing.T) {
	body := prBody(serdeUpdate(Next, "1.4.0", ""), notes("1.3.0", "1.4.0"), nil, nil)
	newest := strings.Index(body, "<details open>\n<summary><a href=\"https://example.com/1.4.0\">1.4.0</a></summary>")
	older := strings.Index(body, "<details>\n<summary><a href=\"https://example.com/1.3.0\">1.3.0</a></summary>")
	require.GreaterOrEqual(t, newest, 0)
	require.GreaterOrEqual(t, older, 0)
	assert.Less(t, newest, older)
	assert.Contains(t, body, "Notes of 1.4.0")
}

// Scenario: "Too many notes".
// Scenario: "No notes found": a null or blank body is still a section, headed by its version & URL.
func TestVersionsWithoutNotes(t *testing.T) {
	ns := notes("1.3.0", "1.4.0")
	ns[0].Body, ns[1].Body = nil, new(" \n")
	body := prBody(serdeUpdate(Next, "1.4.0", ""), ns, nil, nil)
	for _, v := range []string{"1.3.0", "1.4.0"} {
		assert.Contains(t, body, `<summary><a href="https://example.com/`+v+`">`+v+`</a></summary>`+"\n\n"+noNotes)
	}
}

func TestTooManyNotes(t *testing.T) {
	var many []doupplugin.EcosystemReleaseNote
	for i := range 500 {
		many = append(many, doupplugin.EcosystemReleaseNote{
			Version: fmt.Sprintf("1.%d.0", i), URL: fmt.Sprintf("https://example.com/%d", i),
			Body: new(strings.Repeat("x", 2000)),
		})
	}
	body := prBody(serdeUpdate(Next, "1.499.0", ""), many, nil, nil)
	assert.LessOrEqual(t, len(body), MaxBodyLen)
	assert.Contains(t, body, "<details open>\n<summary><a href=\"https://example.com/499\">1.499.0</a>")
	assert.Contains(t, body, "Older releases:")
	assert.Regexp(t, `_\d+ older releases left out\._`, body)
	assert.True(t, strings.HasSuffix(body, "until the branch is deleted.\n"), "the footer is kept")
}

func TestHugeNotesAndOccurrencesStillFit(t *testing.T) {
	u := serdeUpdate(Next, "1.4.0", "")
	for i := range 5000 {
		u.Dependency.Occurrences = append(u.Dependency.Occurrences, doupplugin.Occurrence{
			ManifestPath: fmt.Sprintf("crates/%d/Cargo.toml", i), CurrentVersion: "1",
		})
	}
	body := prBody(
		u,
		[]doupplugin.EcosystemReleaseNote{{Version: "1.4.0", URL: "https://x", Body: new(strings.Repeat("y", 100_000))}},
		nil,
		nil,
	)
	assert.LessOrEqual(t, len(body), MaxBodyLen)
	assert.Regexp(t, `_\d+ more left out\._`, body)
	assert.NotContains(t, body, "yyyy", "a note too big for the body becomes a link")
}

// Scenario: "Notes unavailable".
func TestNotesUnavailable(t *testing.T) {
	body := prBody(serdeUpdate(Next, "1.4.0", ""), nil, errors.New("boom"), nil)
	assert.Contains(t, body, "_The release notes couldn't be fetched._")
}

// Scenario: "Rebuilt for a new version".
func TestRebuiltBody(t *testing.T) {
	reason := UpdateReason{Kind: UpdateNewVersion, Number: 3, From: "1.3.0", To: "1.4.0"}
	body := prBody(serdeUpdate(Next, "1.4.0", ""), nil, nil, reason)
	assert.Contains(t, body, "[!NOTE]\n> doup rebuilt this pull request. Pull request #3 proposed 1.3.0, but a newer "+
		"version, 1.4.0, is available.")
}

// Scenario: "Close comment".
func TestCloseComment(t *testing.T) {
	comment := closeComment(CloseReason{Kind: CloseNoLongerUsed})
	assert.Contains(t, comment, "no longer used")
}

// Scenario: "Paired pull requests link to each other".
func TestPairedBodiesLinkToTheOtherPullRequest(t *testing.T) {
	latest := serdeUpdate(Latest, "2.0.0", "1.4.0")
	latest.OtherPR = &doupplugin.PullRequest{Number: 7, URL: "https://example.com/pull/7"}
	assert.Contains(t, prBody(latest, nil, nil, nil), "in [pull request #7](https://example.com/pull/7)")

	next := serdeUpdate(Next, "1.4.0", "2.0.0")
	next.OtherPR = &doupplugin.PullRequest{Number: 8, URL: "https://example.com/pull/8"}
	assert.Contains(t, prBody(next, nil, nil, nil), "in [pull request #8](https://example.com/pull/8)")

	assert.Contains(t, prBody(serdeUpdate(Next, "1.4.0", "2.0.0"), nil, nil, nil), "in another pull request")
}

func TestPullRequestLinkCantBeBrokenByItsURL(t *testing.T) {
	u := serdeUpdate(Next, "1.4.0", "2.0.0")
	u.OtherPR = &doupplugin.PullRequest{Number: 8, URL: "https://example.com/pull/8)\n\n---\n\n<b>\\"}
	assert.Contains(t, prBody(u, nil, nil, nil), "(https://example.com/pull/8%29%0A%0A---%0A%0A%3Cb%3E%5C)")
}
