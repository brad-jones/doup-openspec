package tests

import (
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/assert"
)

// The "Set from the env" scenario of the "Dependency rules" requirement.
func TestDependencyRulesFromTheEnv(t *testing.T) {
	loaded, _ := loadRepoText(t, minimalRepoYAML, "DOUP_REPO_DEPENDENCY_RULES__0__GROUP", "all")
	assert.Equal(t, []doupconfig.DependencyRule{{Group: "all"}}, loaded.Merged.DependencyRules)
	assert.Empty(t, loaded.File.DependencyRules, "env overrides aren't in the literal view")
}
