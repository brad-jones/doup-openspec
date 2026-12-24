package src

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// golangXGroup is group golang-x's grouped update of kind, of golang.org/x/net from v0.29.0 to v0.30.0 & (with two)
// golang.org/x/text from v0.19.0 to v0.20.0, each used in go.mod.
func golangXGroup(t *testing.T, kind UpdateKind, two bool) *PlannedUpdate {
	t.Helper()
	net := depOf("go", "golang.org/x/net", "v0.29.0", "v0.30.0")
	text := depOf("go", "golang.org/x/text", "v0.19.0", "v0.20.0")
	if kind == Latest {
		net = depOf("go", "golang.org/x/net", "v0.29.0", "v0.29.0", "v0.30.0")
		text = depOf("go", "golang.org/x/text", "v0.19.0", "v0.19.0", "v0.20.0")
	}
	deps := []DependencyState{net}
	if two {
		deps = append(deps, text)
	}
	for i := range deps {
		deps[i].Dependency.Occurrences = []doupplugin.Occurrence{{ManifestPath: "go.mod", CurrentVersion: "v0"}}
	}
	plan := planUpdates(deps, []doupconfig.DependencyRule{golangXRule})
	require.Len(t, plan.Grouped, 1)
	return &plan.Grouped[0]
}

// Scenario: "Grouped title".
func TestGroupedTitle(t *testing.T) {
	assert.Equal(t, "chore(doup): update group golang-x", Title(golangXGroup(t, Next, true)))
	assert.Equal(t, "chore(doup): update group golang-x (latest)", Title(golangXGroup(t, Latest, true)))
	assert.Equal(t, "chore(doup): update serde from 1.2.3 to 1.4.0", Title(serdeUpdate(Next, "1.4.0", "")))
}

// Scenario: "Grouped commit".
func TestGroupedCommitMessage(t *testing.T) {
	assert.Equal(t, "chore(doup): update group golang-x\n\n"+
		"update golang.org/x/net from v0.29.0 to v0.30.0\n"+
		"update golang.org/x/text from v0.19.0 to v0.20.0", CommitMessage(golangXGroup(t, Next, true)))
}

// Scenarios: "Grouped body" & "Grouped footer".
func TestGroupedBody(t *testing.T) {
	u := golangXGroup(t, Latest, true)
	u.Other = "group-x"
	u.OtherPR = &doupplugin.PullRequest{Number: 12, URL: "https://github.com/acme/app/pull/12"}
	body := groupBody(u, []memberNotes{{notes: notes("v0.30.0")}, {notes: notes("v0.20.0")}}, nil)
	assert.Contains(t, body, "This updates 2 dependencies of the `golang-x` group")
	assert.Contains(t, body, "[!WARNING]")
	assert.Contains(t, body, "[pull request #12](https://github.com/acme/app/pull/12)")
	assert.Contains(t, body, "| `golang.org/x/net` | `go` | (default) | `v0.29.0` | `v0.30.0` |")
	assert.Contains(t, body, "| `golang.org/x/text` | `go` | (default) | `v0.19.0` | `v0.20.0` |")
	assert.Contains(t, body, "| `golang.org/x/net` | `go.mod` | (none) | `v0` | (none) |")
	assert.Contains(t, body, "### `golang.org/x/net`")
	assert.Contains(t, body, "### `golang.org/x/text`")
	assert.Contains(t, body, "Notes of v0.30.0")
	assert.Contains(t, body, "Notes of v0.20.0")
	assert.Contains(t, body, "Close it to decline this set of updates: doup proposes the group again only once an "+
		"update in it changes.")
	assert.Less(t, strings.Index(body, "### `golang.org/x/net`"), strings.Index(body, "### `golang.org/x/text`"))
}

func TestGroupedBodyOfOne(t *testing.T) {
	body := groupBody(golangXGroup(t, Next, false), nil, nil)
	assert.Contains(t, body, "This updates 1 dependency of the `golang-x` group")
	assert.NotContains(t, body, "[!WARNING]")
}

// Scenarios: "A member's notes couldn't be fetched" & "A member without notes".
func TestGroupedBodyMembersWithoutNotes(t *testing.T) {
	u := golangXGroup(t, Next, true)
	body := groupBody(u, []memberNotes{{err: errors.New("boom")}, {notes: notes("v0.20.0")}}, nil)
	net, text := strings.Index(body, "### `golang.org/x/net`"), strings.Index(body, "### `golang.org/x/text`")
	assert.Contains(t, body[net:text], "_The release notes couldn't be fetched._")
	assert.Contains(t, body[text:], "Notes of v0.20.0")

	body = groupBody(u, []memberNotes{{notes: notes("v0.30.0")}, {}}, nil)
	text = strings.Index(body, "### `golang.org/x/text`")
	assert.Contains(t, body[text:], "_No release notes were found._")
	assert.Contains(t, body, "Notes of v0.30.0")
}

func TestGroupedBodyHeadingsNameThePluginWhenNamesClash(t *testing.T) {
	plan := planUpdates([]DependencyState{depOf("bun", "serde", "1", "2"), depOf("cargo", "serde", "1", "2")},
		[]doupconfig.DependencyRule{rule("all", nil)})
	body := groupBody(&plan.Grouped[0], nil, nil)
	assert.Contains(t, body, "### `serde` (`bun`)")
	assert.Contains(t, body, "### `serde` (`cargo`)")
}

func TestGroupedBodyShowsValuesSafely(t *testing.T) {
	plan := planUpdates([]DependencyState{depOf("go", "a|b`c", "1", "2")}, []doupconfig.DependencyRule{rule("all", nil)})
	body := groupBody(&plan.Grouped[0], nil, nil)
	assert.Contains(t, body, "| ``a\\|b`c`` | `go` |")
}

func longNotes(n, size int, prefix string) []doupplugin.EcosystemReleaseNote {
	out := make([]doupplugin.EcosystemReleaseNote, n)
	for i := range out {
		v := fmt.Sprintf("1.%d.0", n-i)
		out[i] = doupplugin.EcosystemReleaseNote{
			Version: v, URL: "https://example.com/" + v,
			Body: new(prefix + v + " " + strings.Repeat("x", size)),
		}
	}
	return out
}

// Scenario: "Grouped notes".
func TestGroupedNotesShareTheRoom(t *testing.T) {
	deps := []DependencyState{
		depOf("cargo", "a", "1.0.0", "1.500.0"), depOf("cargo", "b", "1.0.0", "1.1.0"),
		depOf("cargo", "c", "1.0.0", "1.1.0"),
	}
	plan := planUpdates(deps, []doupconfig.DependencyRule{rule("all", nil)})
	body := groupBody(&plan.Grouped[0], []memberNotes{
		{notes: longNotes(500, 25_000, "a ")}, {notes: longNotes(1, 100, "b ")}, {notes: longNotes(1, 100, "c ")},
	}, nil)
	assert.LessOrEqual(t, len(body), MaxBodyLen)
	assert.Contains(t, body, "a 1.500.0 xxx", "the heavy first member's newest note is shown in full")
	assert.Contains(t, body, "b 1.1.0 xxx")
	assert.Contains(t, body, "c 1.1.0 xxx")
	assert.Contains(t, body, "older releases left out")
}

// Scenario: "Group too large".
func TestGroupTooLarge(t *testing.T) {
	deps := make([]DependencyState, 1000)
	for i := range deps {
		deps[i] = depOf("cargo", fmt.Sprintf("dep-%04d-%s", i, strings.Repeat("n", 80)), "1", "2")
		deps[i].Dependency.Occurrences = []doupplugin.Occurrence{{ManifestPath: "Cargo.toml", CurrentVersion: "1"}}
	}
	plan := planUpdates(deps, []doupconfig.DependencyRule{rule("all", nil)})
	body := groupBody(&plan.Grouped[0], nil, nil)
	assert.LessOrEqual(t, len(body), MaxBodyLen)
	assert.Contains(t, body, "dep-0000-")
	assert.Regexp(t, `_\d+ more updates in this group\._`, body)
	assert.NotContains(t, body, "dep-0999-")
}

// Scenario: "Many members with many notes".
func TestManyMembersWithManyNotes(t *testing.T) {
	deps := make([]DependencyState, 500)
	members := make([]memberNotes, 500)
	for i := range deps {
		deps[i] = depOf("cargo", fmt.Sprintf("d%03d", i), "1.0.0", "1.500.0")
		members[i] = memberNotes{notes: longNotes(500, 200, "")}
	}
	plan := planUpdates(deps, []doupconfig.DependencyRule{rule("all", nil)})
	body := groupBody(&plan.Grouped[0], members, nil)
	assert.LessOrEqual(t, len(body), MaxBodyLen)
}
