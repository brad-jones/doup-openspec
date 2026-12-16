package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// addConfig is a repo config with the official platform & a placeholder ecosystem pinned to a digest, so it is valid
// but the placeholder is never locked or reached.
const addConfig = `# Comments are kept.
platform:
  use: github@^0.1
ecosystems:
  # A placeholder, pinned so it is never locked.
  - use: ghcr.io/acme/placeholder@` + fakeDigest + `
`

// addedGo is the add report line of go, pinned to a caret range on its highest release.
var addedGo = regexp.MustCompile(`(?m)^  (added|would add)\s+go\s+go@\^(\d+\.\d+\.\d+)$`)

// readConfig is the doup.yaml in dir.
func readConfig(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "doup.yaml"))
	require.NoError(t, err)
	return string(data)
}

// Scenarios: "Add an official plugin", "Added & present" & "Success".
func TestAddTheOfficialGoPlugin(t *testing.T) {
	needsNetwork(t)
	repo := newRepo(t, addConfig)

	r := runDoup(t, repo, "add", "go")
	require.Equal(t, 0, r.code, r.stderr)
	m := addedGo.FindStringSubmatch(r.stdout)
	require.NotNil(t, m, r.stdout)
	assert.Equal(t, "added", m[1])
	version := m[2]

	config := readConfig(t, repo)
	assert.Contains(t, config, "# Comments are kept.")
	assert.Contains(t, config, "# A placeholder, pinned so it is never locked.")
	assert.True(t, strings.HasSuffix(config, "- use: go@^"+version+"\n"), config)

	// The report is the add line, the config written, then the lock's report.
	lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
	require.Len(t, lines, 5, r.stdout)
	assert.Equal(t, "wrote "+filepath.Join(repo, "doup.yaml"), lines[1])
	plugins, last := reported(t, strings.Join(lines[2:], "\n"))
	assert.Equal(t, "wrote "+filepath.Join(repo, "doup.lock"), last)
	require.Len(t, plugins, 2)
	assert.Equal(t, lockedPlugin{"added", "github", githubImage, plugins[0].tag, plugins[0].digest}, plugins[0])
	assert.Equal(t, lockedPlugin{"added", "go", goImage, version, plugins[1].digest}, plugins[1])
	lock := string(readLock(t, repo))
	for _, plugin := range plugins {
		assert.Regexp(t, digest, plugin.digest)
		assert.Contains(
			t,
			lock,
			"tag = '"+plugin.tag+"'\ndigest = '"+plugin.digest+"'\n",
			"the lock pins what was reported",
		)
	}
	assert.Contains(t, lock, "requirement = '^"+version+"'")

	// Adding it again finds it present & writes nothing.
	again := runDoup(t, repo, "add", "go")
	require.Equal(t, 0, again.code, again.stderr)
	assert.Equal(t, "  present    go  go@^"+version+"\n"+filepath.Join(repo, "doup.yaml")+" is unchanged\n", again.stdout)
	assert.Equal(t, config, readConfig(t, repo))
	assert.Equal(t, lock, string(readLock(t, repo)))
}

// Scenario: "Dry run".
func TestAddDryRunWritesNothing(t *testing.T) {
	needsNetwork(t)
	repo := newRepo(t, addConfig)

	r := runDoup(t, repo, "add", "go", "--dry-run")
	require.Equal(t, 0, r.code, r.stderr)
	m := addedGo.FindStringSubmatch(r.stdout)
	require.NotNil(t, m, r.stdout)
	assert.Equal(t, "would add", m[1])
	assert.True(t, strings.HasSuffix(r.stdout, "\ndry run: nothing written\n"), r.stdout)
	assert.Equal(t, addConfig, readConfig(t, repo))
	assert.Nil(t, readLock(t, repo))
}

// Scenarios: "Image that doesn't exist" & "Failure".
func TestAddAnImageThatDoesNotExist(t *testing.T) {
	needsNetwork(t)
	repo := newRepo(t, addConfig)

	r := runDoup(t, repo, "add", "ghcr.io/brad-jones/doup-openspec-does-not-exist/missing")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, `failed to lock plugin "brad-jones-doup-openspec-does-not-exist-missing"`)
	assert.Contains(t, r.stderr, "may not exist or may not be public")
	assert.Empty(t, r.stdout, "a failure writes no report")
	assert.Equal(t, addConfig, readConfig(t, repo))
	assert.Nil(t, readLock(t, repo))
}
