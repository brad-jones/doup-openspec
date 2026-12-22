package main

import (
	"context"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const goImage = "ghcr.io/brad-jones/doup-openspec/ecosystem-go"

// Scenarios: "A YAML config" & "A range & an exact tag" & "Short name expanded".
func TestRangesAndExactTagsAreDependencies(t *testing.T) {
	dir := repoDir(t, map[string]string{"doup.yaml": "platform:\n  use: github@^0.1\necosystems:\n  - use: go:0.1.4\n"})

	deps := discover(t, newPlugin(t, dir))
	require.Len(t, deps, 2)
	assert.Equal(t, "ghcr.io/brad-jones/doup-openspec/platform-github", deps[0].Name)
	assert.Nil(t, deps[0].Registry)
	assert.Equal(t, "^0.1", deps[0].Occurrences[0].CurrentVersion)
	assert.Equal(t, goImage, deps[1].Name)
	assert.Equal(t, "0.1.4", deps[1].Occurrences[0].CurrentVersion)
	assert.Equal(t, "0.1.4", deps[1].CurrentVersion)
}

// Scenario: "Left alone".
func TestPluginsWithoutAVersionAreLeftAlone(t *testing.T) {
	dir := repoDir(t, map[string]string{
		"doup.yaml": "platform:\n  use: ghcr.io/acme/platform@" + digestA + "\necosystems:\n" +
			"  - use: go\n  - use: go:0.2.0-rc.1\n    id: rc\n  - use: ghcr.io/acme/npm@" + digestA + "\n  - use: ./plugins/mine.ts\n",
		"plugins/mine.ts": "",
	})
	assert.Empty(t, discover(t, newPlugin(t, dir)))
}

// Scenario: "Same image twice".
func TestPluginsOfOneImageAreOneDependency(t *testing.T) {
	dir := repoDir(t, map[string]string{
		"doup.yaml": "platform:\n  use: ghcr.io/acme/platform@" + digestA +
			"\necosystems:\n  - use: ghcr.io/acme/npm@^1\n    id: a\n  - use: ghcr.io/acme/npm@^2\n    id: b\n",
	})
	deps := discover(t, newPlugin(t, dir))
	require.Len(t, deps, 1)
	assert.Equal(t, "ghcr.io/acme/npm", deps[0].Name)
	assert.Len(t, deps[0].Occurrences, 2)
}

// Scenarios: "Locked occurrence" & "Locked range".
func TestOccurrencesNameTheConfigAndLock(t *testing.T) {
	dir := repoDir(t, map[string]string{
		"doup.yaml": config("go@^0.1"),
		"doup.lock": lockOf([3]string{goImage, "^0.1", "0.1.3"}),
	})
	deps := discover(t, newPlugin(t, dir))
	require.Len(t, deps, 2)
	assert.Equal(t, sdk.Occurrence{
		ManifestPath: "doup.yaml", LockPath: new("doup.lock"), CurrentVersion: "^0.1", LockedVersion: new("0.1.3"),
	}, deps[1].Occurrences[0])
	assert.Equal(t, "0.1.3", deps[1].CurrentVersion)
}

// Scenario: "No lock file".
func TestWithoutALockFile(t *testing.T) {
	deps := discover(t, newPlugin(t, repoDir(t, map[string]string{"doup.yaml": config("go@^0.1")})))
	assert.Nil(t, deps[1].Occurrences[0].LockPath)
	assert.Nil(t, deps[1].Occurrences[0].LockedVersion)
	assert.Equal(t, "0.1.0", deps[1].CurrentVersion)
}

// Scenario: "Mixed occurrences".
func TestCurrentVersionIsTheLowestOfTheOccurrences(t *testing.T) {
	dir := repoDir(t, map[string]string{
		"doup.yaml": "platform:\n  use: ghcr.io/acme/platform@" + digestA +
			"\necosystems:\n  - use: ghcr.io/acme/npm@^0.1\n    id: a\n  - use: ghcr.io/acme/npm:0.1.0\n    id: b\n",
		"doup.lock": lockOf([3]string{"ghcr.io/acme/npm", "^0.1", "0.1.3"}),
	})
	deps := discover(t, newPlugin(t, dir))
	assert.Equal(t, "0.1.0", deps[0].CurrentVersion)
}

// Scenarios: "JSON config" (first of the names) & "Nested config ignored" & "No config".
func TestConfigIsReadFromTheWorkspaceRootOnly(t *testing.T) {
	dir := repoDir(t, map[string]string{"examples/doup.yaml": config("go@^0.1")})
	assert.Empty(t, discover(t, newPlugin(t, dir)))

	dir = repoDir(t, map[string]string{
		"doup.json": `{"platform":{"use":"github@^0.2"},"ecosystems":[{"use":"go@^0.2"}]}`,
		"doup.yaml": config("go@^0.1"),
	})
	deps := discover(t, newPlugin(t, dir))
	assert.Equal(t, "doup.json", deps[0].Occurrences[0].ManifestPath)
	assert.Equal(t, "^0.2", deps[0].Occurrences[0].CurrentVersion)
}

// Scenario: "Invalid config".
func TestInvalidConfigFailsWithTheFile(t *testing.T) {
	p := newPlugin(t, repoDir(t, map[string]string{"doup.yaml": "ecosystems:\n  - use: go\n"}))
	_, err := p.DiscoverDeps(context.Background())
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
	assert.Contains(t, err.Error(), "doup.yaml")
}

// Scenario: "Env overrides don't apply".
func TestEnvOverridesAndSecretsAreNotResolved(t *testing.T) {
	t.Setenv("DOUP_REPO_ECOSYSTEMS__0__USE", "go@^9")
	dir := repoDir(
		t,
		map[string]string{"doup.yaml": config("go@^0.1") + "with:\n  github_token: ${secret:github_token}\n"},
	)
	deps := discover(t, newPlugin(t, dir))
	assert.Equal(t, "^0.1", deps[1].Occurrences[0].CurrentVersion)
}
