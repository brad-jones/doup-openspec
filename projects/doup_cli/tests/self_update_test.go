package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests below reach GitHub, Sigstore & ghcr.io over the network, sending GITHUB_TOKEN (from the process env) when
// it's set. Each run's stdin is the null device, so never a terminal.

// Scenario: "In CI".
func TestSelfUpdateWithoutYesNeedsATerminal(t *testing.T) {
	needsNetwork(t)
	r := runDoup(t, newRepo(t, officialPlugins), "self-update")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "--yes")
	assert.Empty(t, r.stdout)
}

// Scenario: "Local build", with a plugin report.
func TestSelfUpdateOfADevelopmentBuild(t *testing.T) {
	needsNetwork(t)
	dir := newRepo(t, officialPlugins)

	r := runDoup(t, dir, "self-update", "--yes")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stdout, "doup 0.0.0-dev is a development build, so isn't updated")
	assert.Regexp(t, `(?m)^  (kept|added|upgraded)\s+github\s+`+regexp.QuoteMeta(githubImage)+`:`, r.stdout)
	assert.Regexp(t, `(?m)^  (kept|added|upgraded)\s+go\s+`+regexp.QuoteMeta(goImage)+`:`, r.stdout)
	assert.Contains(t, r.stdout, filepath.Join(dir, "doup.lock"))
	assert.NotNil(t, readLock(t, dir))
}

var updatedLine = regexp.MustCompile(`(?m)^  updated\s+doup 0\.0\.1 → (\S+) at (.+)$`)

// Scenarios: "Replaced" & "New release without the hand over", or "Updated" once the latest release has self-update.
func TestSelfUpdateReplacesAnOldDoup(t *testing.T) {
	needsNetwork(t)
	exe := filepath.Join(t.TempDir(), "doup")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-X main.version=0.0.1", "-o", exe, "./cmd")
	build.Dir = ".."
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := build.CombinedOutput()
	require.NoError(t, err, "%s", out)

	r := runDoupWith(t, exe, newRepo(t, ""), "self-update", "--yes")
	m := updatedLine.FindStringSubmatch(r.stdout)
	require.NotNil(t, m, "doup was updated: stdout %q, stderr %q", r.stdout, r.stderr)
	latest := m[1]

	version, err := exec.Command(exe, "--version").Output()
	require.NoError(t, err)
	assert.Equal(t, "doup version "+latest, strings.TrimSpace(string(version)))

	if exec.Command(exe, "self-update", "--continue", "--help").Run() == nil {
		require.Equal(t, 0, r.code, r.stderr)
		assert.Contains(t, r.stdout, "no plugins to upgrade")
		return
	}
	// The latest release predates self-update, so can't take over.
	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.stderr, "doup was updated to "+latest+", but the plugins weren't upgraded")
	assert.Contains(t, r.stderr, "run `doup self-update` again")
}

// runDoupWith is runDoup with another doup executable.
func runDoupWith(t *testing.T, exe, dir string, args ...string) result {
	t.Helper()
	original := doup
	doup = exe
	defer func() { doup = original }()
	return runDoup(t, dir, args...)
}
