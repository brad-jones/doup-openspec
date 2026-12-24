package e2e

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// removeConfig is a repo config with the official platform, go & a placeholder ecosystem pinned to a digest, so it is
// valid but the placeholder is never locked or reached. Each ecosystem is under its own comment.
const removeConfig = `# Comments are kept.
platform:
  use: github@^0.1
ecosystems:
  # Go
  - use: go@^0.1
  # A placeholder, pinned so it is never locked.
  - use: ghcr.io/acme/placeholder@` + fakeDigest + `
`

// lockedRemoveRepo is a repo of removeConfig, locked by `doup lock`, & its lock.
func lockedRemoveRepo(t *testing.T) (string, string) {
	t.Helper()
	repo := newRepo(t, removeConfig)
	r := runDoup(t, repo, "lock")
	require.Equal(t, 0, r.code, r.stderr)
	lock := string(readLock(t, repo))
	require.Contains(t, lock, goImage)
	return repo, lock
}

// Scenarios: "Remove an official plugin", "Removed & not present" & "Success".
func TestRemoveTheOfficialGoPlugin(t *testing.T) {
	repo, lockBefore := lockedRemoveRepo(t)

	r := runDoup(t, repo, "remove", "go")
	require.Equal(t, 0, r.code, r.stderr)

	// go & its comment are gone, the placeholder & its comment are kept.
	config := readConfig(t, repo)
	assert.Contains(t, config, "# Comments are kept.")
	assert.Contains(t, config, "  # A placeholder, pinned so it is never locked.\n  - use: ghcr.io/acme/placeholder@")
	assert.NotContains(t, config, "# Go")
	assert.NotContains(t, config, "go@^0.1")

	// The report is the remove line alone: github is kept, & go's own entry is folded into its line.
	assert.Equal(t, "✔ Removed go\n", r.stdout)

	lock := string(readLock(t, repo))
	assert.NotContains(t, lock, goImage)
	github := regexp.MustCompile(`name = '` + regexp.QuoteMeta(githubImage) + `'\n\n\[\[images\.versions\]\]\n[^\[]*`)
	assert.Equal(t, github.FindString(lockBefore), github.FindString(lock), "github's entry is kept as it was")
}

// Scenario: "Dry run".
func TestRemoveDryRunWritesNothing(t *testing.T) {
	repo, lock := lockedRemoveRepo(t)

	r := runDoup(t, repo, "remove", "go", "--dry-run")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "● Would remove go\nDry run: nothing written\n", r.stdout)
	assert.Equal(t, removeConfig, readConfig(t, repo))
	assert.Equal(t, lock, string(readLock(t, repo)))
}

// Scenario: "Nothing present".
func TestRemoveAPluginNotPresent(t *testing.T) {
	repo := newRepo(t, removeConfig)

	r := runDoup(t, repo, "remove", "bun")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "○ Skipped bun, not present\n", r.stdout)
	assert.Equal(t, removeConfig, readConfig(t, repo))
	assert.Nil(t, readLock(t, repo))
}
