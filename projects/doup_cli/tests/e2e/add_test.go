package e2e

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

// addedGo is the add report line of go, pinned to a caret range on its highest release, with its pin.
var addedGo = regexp.MustCompile(
	`(?m)^(✔ Added|● Would add) go@\^(\d+\.\d+\.\d+) \(` + regexp.QuoteMeta(
		goImage,
	) + `:([^\s@]+)@(sha256:[0-9a-f]{12})\)$`,
)

// readConfig is the doup.yaml in dir.
func readConfig(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "doup.yaml"))
	require.NoError(t, err)
	return string(data)
}

// Scenarios: "Add an official plugin", "Added & present" & "Success".
func TestAddTheOfficialGoPlugin(t *testing.T) {
	repo := newRepo(t, addConfig)

	r := runDoup(t, repo, "add", "go")
	require.Equal(t, 0, r.code, r.stderr)
	m := addedGo.FindStringSubmatch(r.stdout)
	require.NotNil(t, m, r.stdout)
	assert.Equal(t, "✔ Added", m[1])
	version := m[2]
	assert.Equal(t, version, m[3], "go is locked to the release its range starts at")

	config := readConfig(t, repo)
	assert.Contains(t, config, "# Comments are kept.")
	assert.Contains(t, config, "# A placeholder, pinned so it is never locked.")
	assert.True(t, strings.HasSuffix(config, "- use: go@^"+version+"\n"), config)

	// The report is go's line, then a line for github, which wasn't locked yet. No line names a file.
	lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
	require.Len(t, lines, 2, r.stdout)
	assert.Equal(t, m[0], lines[0])
	plugins := reported(t, lines[1])
	assert.Equal(t, lockedPlugin{"Added", "github@^0.1", githubImage, plugins[0].tag, plugins[0].digest}, plugins[0])
	lock := string(readLock(t, repo))
	for tag, digest := range map[string]string{m[3]: m[4], plugins[0].tag: plugins[0].digest} {
		assert.Regexp(t, regexp.MustCompile("tag = '"+regexp.QuoteMeta(tag)+"'\ndigest = '"+digest+"[0-9a-f]{52}'\n"),
			lock, "the lock pins what was reported, in full")
	}
	assert.Contains(t, lock, "requirement = '^"+version+"'")

	// Adding it again finds it present & writes nothing.
	again := runDoup(t, repo, "add", "go")
	require.Equal(t, 0, again.code, again.stderr)
	assert.Equal(t, "○ Skipped go@^"+version+", already present\n", again.stdout)
	assert.Equal(t, config, readConfig(t, repo))
	assert.Equal(t, lock, string(readLock(t, repo)))
}

// Scenario: "Dry run".
func TestAddDryRunWritesNothing(t *testing.T) {
	repo := newRepo(t, addConfig)

	r := runDoup(t, repo, "add", "go", "--dry-run")
	require.Equal(t, 0, r.code, r.stderr)
	m := addedGo.FindStringSubmatch(r.stdout)
	require.NotNil(t, m, r.stdout)
	assert.Equal(t, "● Would add", m[1])
	assert.True(t, strings.HasSuffix(r.stdout, "\nDry run: nothing written\n"), r.stdout)
	assert.Equal(t, addConfig, readConfig(t, repo))
	assert.Nil(t, readLock(t, repo))
}

// Scenarios: "Image that doesn't exist" & "Failure".
func TestAddAnImageThatDoesNotExist(t *testing.T) {
	repo := newRepo(t, addConfig)

	r := runDoup(t, repo, "add", "ghcr.io/brad-jones/doup-openspec-does-not-exist/missing")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, `failed to lock plugin "brad-jones-doup-openspec-does-not-exist-missing"`)
	assert.Contains(t, r.stderr, "may not exist or may not be public")
	assert.Empty(t, r.stdout, "a failure writes no report")
	assert.Equal(t, addConfig, readConfig(t, repo))
	assert.Nil(t, readLock(t, repo))
}
