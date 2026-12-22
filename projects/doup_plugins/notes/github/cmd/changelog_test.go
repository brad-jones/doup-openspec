package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const keepAChangelog = "# Changelog\n\n## [1.2.3] - 2024-01-31\n\n### Added\n\n- thing\n\n## [1.2.2] - 2024-01-01\n\n- older\n"

func TestKeepAChangelog(t *testing.T) {
	f := &fakeGitHub{files: map[string]string{"|CHANGELOG.md": keepAChangelog}}
	n := fetch(t, start(t, f, nil), repo, "1.2.3")["1.2.3"]
	require.Equal(t, "### Added\n\n- thing", n.Body)
	require.Equal(t, "https://github.com/acme/foo/blob/HEAD/CHANGELOG.md#123---2024-01-31", n.URL)
}

func TestChangelogOrderAndFallbacks(t *testing.T) {
	f := &fakeGitHub{files: map[string]string{
		"|crates/foo/CHANGELOG.md": "## 1.2.3\n\npackage\n",
		"|CHANGELOG.md":            "## 1.2.3\n\nroot\n\n## 1.1.0\n\nroot old\n",
	}}
	p := start(t, f, nil)
	src := map[string]any{"repository": "acme/foo", "directory": "crates/foo/"}
	notes := fetch(t, p, src, "1.2.3")
	require.Equal(t, "package", notes["1.2.3"].Body)
	require.Equal(t, "https://github.com/acme/foo/blob/HEAD/crates/foo/CHANGELOG.md#123", notes["1.2.3"].URL)
	require.Equal(
		t,
		1,
		f.count("/repos/acme/foo/contents/"),
		"the root is not read once the package changelog has every version",
	)

	notes = fetch(t, p, src, "1.2.3", "1.1.0")
	require.Equal(t, "root old", notes["1.1.0"].Body)
	require.Equal(t, "package", notes["1.2.3"].Body)

	empty := &fakeGitHub{files: map[string]string{"|CHANGELOG.md": "## 1.2.3\n\nroot\n"}}
	notes = fetch(t, start(t, empty, nil), src, "1.2.3")
	require.Equal(t, "root", notes["1.2.3"].Body)
}

func TestNoChangelog(t *testing.T) {
	require.Empty(t, fetch(t, start(t, &fakeGitHub{}, nil), repo, "1.2.3"))
}

func TestRefsAreReadAndLinked(t *testing.T) {
	f := &fakeGitHub{
		files: map[string]string{"release/1.x|CHANGELOG.md": "## 1.2.3\n\nbranch\n", "|CHANGELOG.md": "## 1.2.3\n\nhead\n"},
	}
	p := start(t, f, nil)
	n := fetch(t, p, map[string]any{"repository": "acme/foo", "ref": "release/1.x"}, "1.2.3")["1.2.3"]
	require.Equal(t, "branch", n.Body)
	require.Equal(t, "https://github.com/acme/foo/blob/release/1.x/CHANGELOG.md#123", n.URL)
	require.Contains(t, f.requests[len(f.requests)-1], "ref=release%2F1.x")

	require.Empty(t, fetch(t, p, map[string]any{"repository": "acme/foo", "ref": "nope"}, "1.2.3"))
}

func TestChangelogOnEnterprise(t *testing.T) {
	f := &fakeGitHub{files: map[string]string{"|CHANGELOG.md": "## 1.2.3\n\nbody\n"}}
	p := start(t, f, map[string]string{"GITHUB_SERVER_URL": "https://git.example.com"})
	_, _, err := parseRepository("https://git.example.com/acme/foo", p.cfg.serverURL)
	require.NoError(t, err)
	n := fetch(t, p, map[string]any{"repository": "https://git.example.com/acme/foo"}, "1.2.3")["1.2.3"]
	require.Equal(t, "https://git.example.com/acme/foo/blob/HEAD/CHANGELOG.md#123", n.URL)
}

func TestHeadingForms(t *testing.T) {
	text := "## pkg@1.2.3\n\na\n\n## [1.3.0](https://example.com/compare) (2024-02-01)\n\nb\n\n## 1.4.0-rc.1\n\nc\n\n" +
		"## 1.5.0 (replaces 1.2.9)\n\nd\n\n## v1.6.0\n\ne\n"
	got := sections(
		text,
		false,
		[]string{"1.2.3", "1.3.0", "1.4.0-rc.1", "1.2.9", "1.5.0", "1.6.0"},
		"https://x/CHANGELOG.md",
	)
	require.Equal(t, "a", got["1.2.3"].body)
	require.Equal(t, "b", got["1.3.0"].body)
	require.Equal(t, "https://x/CHANGELOG.md#130-2024-02-01", got["1.3.0"].url)
	require.Equal(t, "c", got["1.4.0-rc.1"].body)
	require.Equal(t, "d", got["1.5.0"].body)
	require.Equal(t, "e", got["1.6.0"].body)
	require.NotContains(t, got, "1.2.9")
}

func TestSectionBoundaries(t *testing.T) {
	text := "# Changelog\n\n## 1.2.3\n\n### Patch Changes\n\n- fix\n\n```md\n## 1.2.2\n```\n\n## 1.2.2\n\nold\n\n## 1.1.0\n\n## 1.0.0\n\nfirst\n"
	got := sections(text, false, []string{"1.2.3", "1.2.2", "1.1.0", "1.0.0"}, "u")
	require.Equal(t, "### Patch Changes\n\n- fix\n\n```md\n## 1.2.2\n```", got["1.2.3"].body)
	require.Equal(t, "old", got["1.2.2"].body)
	require.NotContains(t, got, "1.1.0", "a blank section has no note")
	require.Equal(t, "first", got["1.0.0"].body)
}

func TestSetextHeadingsAreNotSections(t *testing.T) {
	require.Empty(t, sections("1.2.3\n=====\n\nnotes\n", false, []string{"1.2.3"}, "u"))
}

func TestRepeatedHeadingAnchors(t *testing.T) {
	text := "# Core\n\n## 1.2.3\n\ncore\n\n# Extras\n\n## 1.2.3\n\nextras\n"
	h := headings(strings.Split(text, "\n"))
	require.Equal(t, "123", h[1].anchor)
	require.Equal(t, "123-1", h[3].anchor)
	// The first section named for a version wins.
	require.Equal(t, "core", sections(text, false, []string{"1.2.3"}, "u")["1.2.3"].body)
}

func TestIndentedHeadings(t *testing.T) {
	require.Equal(t, "ok", sections("   ## 1.0.0\n\nok\n", false, []string{"1.0.0"}, "u")["1.0.0"].body)
	require.Empty(t, sections("    ## 1.0.0\n\ncode\n", false, []string{"1.0.0"}, "u"))
}

func TestLongSectionsAreCut(t *testing.T) {
	text := "## 1.0.0\n\n" + strings.Repeat("a line of the notes\n", 5000)
	n := sections(text, false, []string{"1.0.0"}, "https://x/CHANGELOG.md")["1.0.0"]
	require.Less(t, len(n.body), 17<<10)
	require.True(t, strings.HasSuffix(n.body, "[See the full release notes](https://x/CHANGELOG.md#100)"))
}

func TestCutByTheReadLimit(t *testing.T) {
	text := "## 1.0.0\n\nshort so far"
	n := sections(text, true, []string{"1.0.0"}, "https://x/CHANGELOG.md")["1.0.0"]
	require.Equal(t, "short so far\n\n[See the full release notes](https://x/CHANGELOG.md#100)", n.body)
	n = sections(text+"\n\n## 0.9.0\n\nolder", true, []string{"1.0.0"}, "https://x/CHANGELOG.md")["1.0.0"]
	require.Equal(t, "short so far", n.body, "a section that ends before the cut is whole")
}

func TestLargeChangelogs(t *testing.T) {
	padding := strings.Repeat("- an old entry in the changelog\n", (2<<20)/32)
	f := &fakeGitHub{files: map[string]string{"|CHANGELOG.md": "## 1.2.3\n\nnewest\n\n## 1.0.0\n\n" + padding}}
	require.Equal(t, "newest", fetch(t, start(t, f, nil), repo, "1.2.3")["1.2.3"].Body)

	huge := "## 1.2.3\n\n" + strings.Repeat("x\n", maxChangelog)
	f = &fakeGitHub{files: map[string]string{"|CHANGELOG.md": huge}}
	n := fetch(t, start(t, f, nil), repo, "1.2.3")["1.2.3"]
	require.True(t, strings.HasSuffix(n.Body, fmt.Sprintf("[See the full release notes](%s)", n.URL)))
	require.Less(t, len(n.Body), 17<<10)
}

func TestChangelogThatIsADirectory(t *testing.T) {
	f := &fakeGitHub{files: map[string]string{"|CHANGELOG.md": `[{"name":"1.2.3.md","type":"file"}]`}}
	require.Empty(t, fetch(t, start(t, f, nil), repo, "1.2.3"))
}

func TestFencesCloseOnlyWithAsLongAFence(t *testing.T) {
	text := "## 1.2.3\n\n````md\n```\n## 1.2.2\n```\n````\n\nafter\n\n## 1.2.2\n\nold\n"
	got := sections(text, false, []string{"1.2.3", "1.2.2"}, "u")
	require.Equal(t, "````md\n```\n## 1.2.2\n```\n````\n\nafter", got["1.2.3"].body)
	require.Equal(t, "old", got["1.2.2"].body)

	// A fence with an info string doesn't close one, & neither does one of another kind.
	got = sections("## 1.0.0\n\n~~~\n```\n## 0.9.0\n```js\n~~~\n\nend\n", false, []string{"1.0.0", "0.9.0"}, "u")
	require.Contains(t, got["1.0.0"].body, "end")
	require.NotContains(t, got, "0.9.0")
}

func TestGeneratedAnchorsAreNotReused(t *testing.T) {
	h := headings(strings.Split("## 1.2.3\n\n## 1.2.3\n\n## 1.2.3-1\n\n## 1.2.3\n", "\n"))
	var anchors []string
	for _, x := range h {
		anchors = append(anchors, x.anchor)
	}
	require.Equal(t, []string{"123", "123-1", "123-1-1", "123-2"}, anchors)
}

func TestIndentedFencesAreCode(t *testing.T) {
	text := "## 1.2.3\n\nexample:\n\n    ```\n    code\n\n## 1.2.2\n\nold\n"
	got := sections(text, false, []string{"1.2.3", "1.2.2"}, "u")
	require.Contains(t, got["1.2.3"].body, "    code")
	require.Equal(t, "old", got["1.2.2"].body)

	got = sections("## 1.0.0\n\n  ```\n  ## 0.9.0\n  ```\n\n## 0.9.0\n\nold\n", false, []string{"1.0.0", "0.9.0"}, "u")
	require.Equal(t, "old", got["0.9.0"].body, "a fence indented by up to three spaces still fences")
}
