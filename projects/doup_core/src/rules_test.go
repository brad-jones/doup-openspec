package src

import (
	"strings"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// depOf is a dependency of plugin at current, with new versions next & (optionally) latest.
func depOf(plugin, name, current, next string, latest ...string) DependencyState {
	d := DependencyState{Plugin: plugin, Dependency: doupplugin.Dependency{Name: name, CurrentVersion: current}}
	if next != "" {
		d.Versions = &doupplugin.Versions{Next: next}
		if len(latest) > 0 {
			d.Versions.Latest = &latest[0]
		}
	}
	return d
}

func rule(group string, match *doupconfig.DependencyMatch) doupconfig.DependencyRule {
	return doupconfig.DependencyRule{Match: match, Group: group}
}

// Scenarios of "A rule matches updates by ecosystem, name & kind".
func TestRuleMatches(t *testing.T) {
	t.Run("Every criterion must match", func(t *testing.T) {
		r := rule("golang-x", &doupconfig.DependencyMatch{Ecosystems: []string{"go"}, Names: []string{"golang.org/x/*"}})
		assert.True(t, ruleMatches(&r, "go", "golang.org/x/net", Next))
		assert.False(t, ruleMatches(&r, "go", "github.com/spf13/cobra", Next))
		assert.False(t, ruleMatches(&r, "cargo", "golang.org/x/fake", Next))
	})
	t.Run("Kind", func(t *testing.T) {
		r := rule("g", &doupconfig.DependencyMatch{Kinds: []string{"next"}})
		assert.True(t, ruleMatches(&r, "cargo", "serde", Next))
		assert.False(t, ruleMatches(&r, "cargo", "serde", Latest))
	})
	t.Run("No match", func(t *testing.T) {
		r := rule("all", nil)
		assert.True(t, ruleMatches(&r, "go", "a", Next))
		assert.True(t, ruleMatches(&r, "bun", "b", Latest))
	})
	t.Run("Any item of a criterion", func(t *testing.T) {
		r := rule("g", &doupconfig.DependencyMatch{Ecosystems: []string{"go", "bun"}, Names: []string{"a", "b*"}})
		assert.True(t, ruleMatches(&r, "bun", "bc", Next))
		assert.False(t, ruleMatches(&r, "bun", "c", Next))
	})
}

// Scenarios of "Name patterns are whole-name globs".
func TestGlobMatch(t *testing.T) {
	for _, tc := range []struct {
		pattern, name string
		match         bool
	}{
		{"github.com/aws/aws-sdk-go-v2/*", "github.com/aws/aws-sdk-go-v2/service/s3", true}, // Star across slashes
		{"@types/node", "@types/node-fetch", false},                                         // Whole name
		{"Serde", "serde", false},                                                           // Case-sensitive
		{"v?", "v1", true},                                                                  // Single character
		{"v?", "v10", false},
		{"*", "", true},
		{"*", "anything/at/all", true},
		{"a*", "a", true},
		{"*b", "aab", true},
		{"a*b*c", "axxbyyc", true},
		{"a*b*c", "axxbyy", false},
		{"a**b", "ab", true},
		{"?", "é", true},
		{"a[b]", "a[b]", true},
		{"", "", true},
		{"", "a", false},
	} {
		assert.Equal(t, tc.match, globMatch(tc.pattern, tc.name), "%q against %q", tc.pattern, tc.name)
	}
}

// Scenarios of "The last matching rule wins".
func TestGroupOfTakesTheLastMatchingRule(t *testing.T) {
	rules := []doupconfig.DependencyRule{
		rule("types", &doupconfig.DependencyMatch{Names: []string{"@types/*"}}),
		rule("node", &doupconfig.DependencyMatch{Names: []string{"@types/node"}}),
		rule("golang-x", &doupconfig.DependencyMatch{Names: []string{"golang.org/x/*"}}),
	}
	of := func(name string) string {
		return groupOf(rules, "bun", &doupplugin.Dependency{Name: name}, Next)
	}
	assert.Equal(t, "node", of("@types/node"), "Later rule overrides")
	assert.Equal(t, "types", of("@types/react"))
	assert.Empty(t, of("github.com/spf13/cobra"), "Unmatched")
}

// Scenarios of "A group has an update per kind", "A grouped update's updates are in dependency order", "A group's
// branches are named for the group" & "A grouped update's version covers every update in it".
func TestPlanUpdates(t *testing.T) {
	golangX := []doupconfig.DependencyRule{
		rule("golang-x", &doupconfig.DependencyMatch{Names: []string{"golang.org/x/*"}}),
	}

	t.Run("Next & latest", func(t *testing.T) {
		plan := planUpdates([]DependencyState{
			depOf("go", "golang.org/x/net", "v0.1.0", "v0.2.0", "v1.0.0"),
			depOf("go", "golang.org/x/text", "v0.1.0", "v0.3.0"),
		}, golangX)
		assert.Empty(t, plan.Single)
		require.Len(t, plan.Grouped, 2)
		next, latest := plan.Grouped[0], plan.Grouped[1]
		assert.Equal(t, Next, next.Kind)
		assert.Equal(t, []string{"golang.org/x/net", "golang.org/x/text"}, memberNames(next))
		assert.Equal(t, Latest, latest.Kind)
		assert.Equal(t, []string{"golang.org/x/net"}, memberNames(latest))
		assert.Equal(t, "v1.0.0", latest.Members[0].To)
		assert.Equal(t, latest.To, next.Other)
		assert.Equal(t, next.To, latest.Other)
		assert.True(t, next.IsGroup())
		assert.Equal(t, "create PR: group golang-x (next, 2 updates)",
			(&Action{Kind: ActionCreatePr, Update: &next}).Describe())
		for _, m := range next.Members {
			assert.Empty(t, m.Branch, "a member never stands alone")
			assert.Empty(t, m.Other)
		}
	})

	t.Run("Group of one", func(t *testing.T) {
		plan := planUpdates([]DependencyState{depOf("go", "golang.org/x/net", "v0.1.0", "v0.2.0")}, golangX)
		require.Len(t, plan.Grouped, 1)
		assert.Equal(t, groupBranchOf("golang-x", Next), plan.Grouped[0].Branch)
		assert.Empty(t, plan.Grouped[0].Other)
	})

	t.Run("Across ecosystems", func(t *testing.T) {
		plan := planUpdates([]DependencyState{depOf("bun", "zod", "1", "2"), depOf("go", "a", "1", "2")},
			[]doupconfig.DependencyRule{rule("all", &doupconfig.DependencyMatch{Kinds: []string{"next"}})})
		require.Len(t, plan.Grouped, 1)
		assert.Equal(t, []string{"bun", "go"}, plan.Grouped[0].Plugins())
	})

	t.Run("Order", func(t *testing.T) {
		deps := []DependencyState{
			depOf(
				"bun",
				"zod",
				"1",
				"2",
			),
			depOf("go", "golang.org/x/net", "1", "2"),
			depOf("go", "golang.org/x/text", "1", "2"),
		}
		plan := planUpdates(deps, []doupconfig.DependencyRule{rule("all", nil)})
		assert.Equal(t, []string{"zod", "golang.org/x/net", "golang.org/x/text"}, memberNames(plan.Grouped[0]))
	})

	t.Run("Groups by name then kind", func(t *testing.T) {
		plan := planUpdates([]DependencyState{depOf("go", "a", "1", "2", "3"), depOf("go", "b", "1", "2", "3")},
			[]doupconfig.DependencyRule{
				rule("zz", &doupconfig.DependencyMatch{Names: []string{"a"}}),
				rule("aa", &doupconfig.DependencyMatch{Names: []string{"b"}}),
			})
		var names []string
		for _, u := range plan.Grouped {
			names = append(names, u.Group+" "+u.Kind.String())
		}
		assert.Equal(t, []string{"aa next", "aa latest", "zz next", "zz latest"}, names)
	})

	t.Run("Branch names", func(t *testing.T) {
		plan := planUpdates([]DependencyState{depOf("go", "golang.org/x/net", "1", "2", "3")}, golangX)
		assert.True(t, strings.HasPrefix(plan.Grouped[0].Branch, "doup/group/next/golang-x-"))
		assert.True(t, strings.HasPrefix(plan.Grouped[1].Branch, "doup/group/latest/golang-x-"))
	})

	t.Run("Stable branch", func(t *testing.T) {
		types := []doupconfig.DependencyRule{rule("types", &doupconfig.DependencyMatch{Names: []string{"@types/*"}})}
		one := planUpdates([]DependencyState{depOf("bun", "@types/a", "1", "2")}, types)
		two := planUpdates([]DependencyState{depOf("bun", "@types/a", "1", "2"), depOf("bun", "@types/b", "1", "2")}, types)
		assert.Equal(t, one.Grouped[0].Branch, two.Grouped[0].Branch)
		assert.NotEqual(t, one.Grouped[0].To, two.Grouped[0].To, "a member joining changes the version")
	})

	t.Run("New version of a member", func(t *testing.T) {
		before := planUpdates([]DependencyState{
			depOf("go", "golang.org/x/net", "v0.29.0", "v0.30.0"), depOf("go", "golang.org/x/text", "v0.19.0", "v0.20.0"),
		}, golangX)
		after := planUpdates([]DependencyState{
			depOf("go", "golang.org/x/net", "v0.29.0", "v0.30.0"), depOf("go", "golang.org/x/text", "v0.19.0", "v0.21.0"),
		}, golangX)
		assert.NotEqual(t, before.Grouped[0].To, after.Grouped[0].To)
	})

	t.Run("Same updates", func(t *testing.T) {
		deps := []DependencyState{depOf("go", "golang.org/x/net", "v0.29.0", "v0.30.0")}
		first, second := planUpdates(deps, golangX), planUpdates(deps, golangX)
		assert.Equal(t, first.Grouped[0].To, second.Grouped[0].To)
		assert.Regexp(t, `^group-[0-9a-f]{16}$`, first.Grouped[0].To)
	})

	t.Run("Registry is part of the version", func(t *testing.T) {
		alt := depOf("cargo", "serde", "1", "2")
		alt.Dependency.Registry = ptr("https://alt")
		all := []doupconfig.DependencyRule{rule("all", nil)}
		assert.NotEqual(t, planUpdates([]DependencyState{depOf("cargo", "serde", "1", "2")}, all).Grouped[0].To,
			planUpdates([]DependencyState{alt}, all).Grouped[0].To)
	})

	t.Run("Next update grouped, latest alone", func(t *testing.T) {
		d := depOf("cargo", "serde", "1.2.3", "1.4.0", "2.0.0")
		plan := planUpdates([]DependencyState{d}, []doupconfig.DependencyRule{
			rule("rust", &doupconfig.DependencyMatch{Names: []string{"serde"}, Kinds: []string{"next"}}),
		})
		require.Len(t, plan.Grouped, 1)
		require.Len(t, plan.Single, 1)
		assert.Equal(t, groupBranchOf("rust", Next), plan.Grouped[0].Branch)
		lone := plan.Single[0]
		assert.Equal(t, latestBranch(d), lone.Branch)
		assert.Equal(t, groupBranchOf("rust", Next), pairBranch(&lone))
		assert.Equal(t, movedTo{group: "rust", kind: Next}, plan.MovedTo[nextBranch(d)])
	})
}

func memberNames(u PlannedUpdate) []string {
	names := make([]string, len(u.Members))
	for i, m := range u.Members {
		names[i] = m.Dependency.Name
	}
	return names
}
