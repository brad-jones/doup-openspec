package tests

import (
	"path/filepath"
	"strings"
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
	needsNetwork(t)
	repo, lockBefore := lockedRemoveRepo(t)

	r := runDoup(t, repo, "remove", "go")
	require.Equal(t, 0, r.code, r.stderr)

	// go & its comment are gone, the placeholder & its comment are kept.
	config := readConfig(t, repo)
	assert.Contains(t, config, "# Comments are kept.")
	assert.Contains(t, config, "  # A placeholder, pinned so it is never locked.\n  - use: ghcr.io/acme/placeholder@")
	assert.NotContains(t, config, "# Go")
	assert.NotContains(t, config, "go@^0.1")

	// The report is the remove line, the config written, then the lock's report: github kept & go's entry removed.
	lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
	require.Len(t, lines, 5, r.stdout)
	assert.Equal(t, "  removed       go  go@^0.1", lines[0])
	assert.Equal(t, "wrote "+filepath.Join(repo, "doup.yaml"), lines[1])
	m := lockedLine.FindStringSubmatch(lines[2])
	require.NotNil(t, m, lines[2])
	assert.Equal(t, []string{"kept", "github", githubImage}, m[1:4])
	assert.Equal(t, "  removed               "+goImage+"@^0.1", lines[3])
	assert.Equal(t, "wrote "+filepath.Join(repo, "doup.lock"), lines[4])

	lock := string(readLock(t, repo))
	assert.NotContains(t, lock, goImage)
	assert.Contains(t, lock, "tag = '"+m[4]+"'\ndigest = '"+m[5]+"'\n", "github's entry is kept as it was")
	assert.Contains(t, lockBefore, "tag = '"+m[4]+"'\ndigest = '"+m[5]+"'\n")
}

// Scenario: "Dry run".
func TestRemoveDryRunWritesNothing(t *testing.T) {
	needsNetwork(t)
	repo, lock := lockedRemoveRepo(t)

	r := runDoup(t, repo, "remove", "go", "--dry-run")
	require.Equal(t, 0, r.code, r.stderr)
	assert.True(t, strings.HasPrefix(r.stdout, "  would remove  go  go@^0.1\n"), r.stdout)
	assert.Contains(t, r.stdout, "  removed               "+goImage+"@^0.1\n")
	assert.True(t, strings.HasSuffix(r.stdout, "\ndry run: nothing written\n"), r.stdout)
	assert.Equal(t, removeConfig, readConfig(t, repo))
	assert.Equal(t, lock, string(readLock(t, repo)))
}

// Scenario: "Nothing present".
func TestRemoveAPluginNotPresent(t *testing.T) {
	needsNetwork(t)
	repo := newRepo(t, removeConfig)

	r := runDoup(t, repo, "remove", "bun")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "  not present   bun\n"+filepath.Join(repo, "doup.yaml")+" is unchanged\n", r.stdout)
	assert.Equal(t, removeConfig, readConfig(t, repo))
	assert.Nil(t, readLock(t, repo))
}
