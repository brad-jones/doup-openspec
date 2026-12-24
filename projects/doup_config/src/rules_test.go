package src

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const rulesBase = "platform: { use: github }\necosystems: [{ use: go }, { id: go-tools, use: go }, { use: bun }]\n"

// The scenarios of the "Dependency rules" & "Group names are safe in branch names" requirements.
func TestDependencyRulesSchema(t *testing.T) {
	base := `"platform": {"use": "github"}, "ecosystems": [{"use": "go"}]`
	for _, tc := range []struct {
		name, rules, pointer string
	}{
		{"group rule", `[{"match": {"ecosystems": ["go"], "names": ["golang.org/x/*"]}, "group": "golang-x"}]`, ""},
		{"no match", `[{"group": "all"}]`, ""},
		{"kinds", `[{"match": {"kinds": ["next", "latest"]}, "group": "all"}]`, ""},
		{"unknown kind", `[{"match": {"kinds": ["major"]}, "group": "all"}]`, "/dependency_rules/0/match/kinds/0"},
		{"empty criterion", `[{"match": {"names": []}, "group": "all"}]`, "/dependency_rules/0/match/names"},
		{"empty name", `[{"match": {"names": [""]}, "group": "all"}]`, "/dependency_rules/0/match/names/0"},
		{"rule without a group", `[{"match": {"names": ["@types/*"]}}]`, "/dependency_rules/0"},
		{"unknown key", `[{"group": "types", "group_name": "types"}]`, "/dependency_rules/0/group_name"},
		{"unknown match key", `[{"match": {"registries": ["x"]}, "group": "types"}]`, "/dependency_rules/0/match/registries"},
		{"valid group", `[{"group": "golang-x"}]`, ""},
		{"invalid group", `[{"group": "Golang_X"}]`, "/dependency_rules/0/group"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := FromJSON[DoupRepoConfigFile]([]byte(`{` + base + `, "dependency_rules": ` + tc.rules + `}`))
			if tc.pointer == "" {
				require.NoError(t, err)
				return
			}
			var schemaErr *SchemaError
			require.ErrorAs(t, err, &schemaErr)
			assert.Equal(t, tc.pointer, schemaErr.Pointer)
		})
	}
}

func TestDependencyRulesKeepTheirOrder(t *testing.T) {
	config := repoFromYAML(t, rulesBase+"dependency_rules:\n"+
		"  - { match: { ecosystems: [go], names: ['golang.org/x/*'] }, group: golang-x }\n"+
		"  - { group: all }\n")
	require.Len(t, config.DependencyRules, 2)
	assert.Equal(t, DependencyRule{
		Match: &DependencyMatch{Ecosystems: []string{"go"}, Names: []string{"golang.org/x/*"}}, Group: "golang-x",
	}, config.DependencyRules[0])
	assert.Equal(t, DependencyRule{Group: "all"}, config.DependencyRules[1])
}

// The scenarios of the "Rules name ecosystems of the config" requirement.
func TestDependencyRulesNameEcosystemsOfTheConfig(t *testing.T) {
	load := func(ecosystems string) error {
		_, err := FromYAML[DoupRepoConfigFile]([]byte(rulesBase + "dependency_rules:\n  - { group: g }\n" +
			"  - { match: { ecosystems: " + ecosystems + " }, group: g }\n"))
		return err
	}

	t.Run("Unknown ecosystem", func(t *testing.T) {
		err := load("[go, npm]")
		var unknown *UnknownRuleEcosystemError
		require.ErrorAs(t, err, &unknown)
		assert.Equal(t, 1, unknown.Rule)
		assert.Equal(t, "npm", unknown.Name)
		assert.Contains(t, err.Error(), "dependency rule 1")
		assert.Contains(t, err.Error(), `"npm"`)
	})
	t.Run("Named by id", func(t *testing.T) { assert.NoError(t, load("[go-tools]")) })
	t.Run("doup's own ecosystem", func(t *testing.T) { assert.NoError(t, load("[doup]")) })
	t.Run("The platform isn't an ecosystem", func(t *testing.T) {
		var unknown *UnknownRuleEcosystemError
		assert.ErrorAs(t, load("[github]"), &unknown)
	})
}

func TestDependencyRulesRoundTrip(t *testing.T) {
	without := repoFromYAML(t, rulesBase)
	data, err := without.ToYAML()
	require.NoError(t, err)
	assert.NotContains(t, string(data), "dependency_rules")

	with := repoFromYAML(t, rulesBase+"dependency_rules:\n  - { match: { kinds: [next] }, group: b }\n  - { group: a }\n")
	data, err = with.ToYAML()
	require.NoError(t, err)
	again := repoFromYAML(t, string(data))
	assert.Equal(t, with.DependencyRules, again.DependencyRules)
}
