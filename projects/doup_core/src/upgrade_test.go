package src

import (
	"os"
	"path/filepath"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Official short names (eg: `go@^0.1`) are always on ghcr.io, so images of the test registry stand in for them.

// lockedUpgradeRepo is a repo of a pinned platform & ecosystems, locked as its registry is now.
func lockedUpgradeRepo(t *testing.T, r *testRegistry, ecosystems ...string) string {
	t.Helper()
	dir := lockRepo(t, pinned(r), ecosystems...)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	return dir
}

// upgrade plans & applies an upgrade of the repo at dir, expecting success.
func upgrade(t *testing.T, dir string, latest bool) *UpgradeReport {
	t.Helper()
	plan, err := PlanUpgrade(t.Context(), UpgradeOptions{StartDir: dir, Latest: latest})
	require.NoError(t, err)
	report, err := plan.Apply()
	require.NoError(t, err)
	return report
}

func findUpgraded(t *testing.T, report *UpgradeReport, plugin string) UpgradedPlugin {
	t.Helper()
	for _, p := range report.Plugins {
		if p.Name == plugin {
			return p
		}
	}
	t.Fatalf("%s isn't in the report", plugin)
	return UpgradedPlugin{}
}

// lockedTag is the tag the lock at dir pins use to, "" when it has no entry for it.
func lockedTag(t *testing.T, dir, use string) string {
	t.Helper()
	lock := readLock(t, dir)
	if lock == nil {
		return ""
	}
	locked, _ := lock.Find((&doupconfig.DoupRepoPlugin{Use: use}).Reference())
	return locked.Tag
}

// Scenario: "From a subdirectory".
func TestUpgradeFromASubdirectory(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	use := r.image("acme/go") + "@^0.1"
	dir := lockRepo(t, pinned(r), use)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "src"), 0o755))

	plan, err := PlanUpgrade(t.Context(), UpgradeOptions{StartDir: filepath.Join(dir, "src")})
	require.NoError(t, err)
	report, err := plan.Apply()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "doup.yaml"), report.ConfigPath)
	assert.Equal(t, filepath.Join(dir, "doup.lock"), report.LockPath)
	assert.True(t, report.LockWritten)
	assert.Equal(t, "0.1.3", lockedTag(t, dir, use))
}

// Scenario: "No config".
func TestUpgradeWithoutAConfig(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	_, err := PlanUpgrade(t.Context(), UpgradeOptions{StartDir: dir})
	var noConfig *NoConfigError
	require.ErrorAs(t, err, &noConfig)
	assert.NoFileExists(t, filepath.Join(dir, "doup.lock"))
}

// Scenario: "Env override ignored".
func TestUpgradeIgnoresEnvOverrides(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/github", "0.1.0")
	r.push(t, "acme/github", "0.2.0")
	dir := lockRepo(t, r.image("acme/github")+"@^0.1", r.image("acme/npm")+"@"+digestA)
	t.Setenv("DOUP_REPO_PLATFORM__USE", r.image("acme/github")+"@^0.2")

	report := upgrade(t, dir, false)
	github := findUpgraded(t, report, "acme-github")
	assert.Equal(t, r.image("acme/github")+"@^0.1", github.Use)
	assert.Equal(t, "0.1.0", github.Tag)
}

// Scenario: "Upgrade within range".
func TestUpgradeWithinRange(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	use := r.image("acme/go") + "@^0.1"
	dir := lockedUpgradeRepo(t, r, use)
	want := r.push(t, "acme/go", "0.1.4")
	config := files(t, dir)[0]

	report := upgrade(t, dir, false)
	assert.Equal(t, UpgradedPlugin{
		Name: "acme-go", Image: r.image("acme/go"), FromUse: use, Use: use, FromTag: "0.1.3", Tag: "0.1.4",
		Digest: want, Status: LockUpgraded,
	}, findUpgraded(t, report, "acme-go"))
	assert.Equal(t, "0.1.4", lockedTag(t, dir, use))
	assert.Equal(t, config, files(t, dir)[0], "doup.yaml is unchanged")
	assert.False(t, report.ConfigChanged)
	assert.False(t, report.ConfigWritten)
}

// Scenario: "Platform upgraded too".
func TestUpgradeThePlatform(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/github", "0.1.0")
	use := r.image("acme/github") + "@^0.1"
	dir := lockRepo(t, use, r.image("acme/npm")+"@"+digestA)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	r.push(t, "acme/github", "0.1.1")

	report := upgrade(t, dir, false)
	assert.Equal(t, "0.1.1", findUpgraded(t, report, "acme-github").Tag)
	assert.Equal(t, LockUpgraded, findUpgraded(t, report, "acme-github").Status)
	assert.Equal(t, "0.1.1", lockedTag(t, dir, use))
}

// Scenario: "Pinned digest".
func TestUpgradeLeavesPinnedPluginsOut(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	dir := lockRepo(t, pinned(r), r.image("acme/npm")+"@"+digestA, r.image("acme/go")+"@^0.1")
	r.requests()

	report := upgrade(t, dir, false)
	require.Len(t, report.Plugins, 1)
	assert.Equal(t, "acme-go", report.Plugins[0].Name)
	assert.Zero(t, r.requested("acme/npm"), "no registry is asked about a pinned plugin")
	assert.Zero(t, r.requested("acme/github"), "no registry is asked about a pinned platform")
}

// Scenario: "Newer minor before 1.0".
func TestUpgradeFindsANewerMinorBefore1(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	r.push(t, "acme/go", "0.2.0")
	use := r.image("acme/go") + "@^0.1"
	dir := lockedUpgradeRepo(t, r, use)

	report := upgrade(t, dir, false)
	plugin := findUpgraded(t, report, "acme-go")
	assert.Equal(t, "0.1.3", plugin.Tag)
	assert.Equal(t, LockKept, plugin.Status)
	assert.Equal(t, "0.2.0", plugin.NewerRelease)
	assert.Equal(t, use, plugin.Use)
	assert.False(t, report.LockChanged)
}

// Scenario: "Pre-release ignored".
func TestUpgradeIgnoresPreReleases(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	r.push(t, "acme/go", "0.2.0-rc.1")
	dir := lockedUpgradeRepo(t, r, r.image("acme/go")+"@^0.1")

	report := upgrade(t, dir, false)
	assert.Empty(t, findUpgraded(t, report, "acme-go").NewerRelease)
}

// A newer release only counts when it's higher than the range's own tag.
func TestUpgradeIgnoresAnOlderReleaseOutsideTheRange(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	r.push(t, "acme/go", "1.2.0")
	dir := lockedUpgradeRepo(t, r, r.image("acme/go")+"@>=1")

	report := upgrade(t, dir, false)
	assert.Empty(t, findUpgraded(t, report, "acme-go").NewerRelease)
}

// Scenario: "Only a newer release".
func TestUpgradeARangeThatMatchesNothing(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.2.0")
	dir := lockRepo(t, pinned(r), r.image("acme/go")+"@^0.1")
	before := files(t, dir)

	_, err := PlanUpgrade(t.Context(), UpgradeOptions{StartDir: dir})
	var noMatch *NoMatchingTagError
	require.ErrorAs(t, err, &noMatch)
	assert.Equal(t, NoMatchingTagError{
		Plugin: "acme-go", Image: r.image("acme/go"), Range: "^0.1", Newest: "0.2.0",
	}, *noMatch)
	for _, want := range []string{`"acme-go"`, r.image("acme/go"), "^0.1", "0.2.0", "--latest"} {
		assert.Contains(t, err.Error(), want)
	}
	assert.Equal(t, before, files(t, dir))
}

// Scenario: "Range raised".
func TestUpgradeRaisesARange(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	want := r.push(t, "acme/go", "0.2.0")
	use := r.image("acme/go") + "@^0.1"
	dir := lockedUpgradeRepo(t, r, use)

	report := upgrade(t, dir, true)
	raised := r.image("acme/go") + "@^0.2.0"
	assert.Equal(t, UpgradedPlugin{
		Name: "acme-go", Image: r.image("acme/go"), FromUse: use, Use: raised, FromTag: "0.1.3", Tag: "0.2.0",
		Digest: want, Status: LockUpgraded,
	}, findUpgraded(t, report, "acme-go"))
	assert.Equal(t, []string{raised}, ecosystems(t, dir))
	assert.Equal(t, "0.2.0", lockedTag(t, dir, raised))
	assert.Empty(t, lockedTag(t, dir, use), "the go@^0.1 entry is removed")
	assert.Equal(t, []string{r.image("acme/go") + "@^0.1"}, refs(report.Removed))
	assert.True(t, report.ConfigChanged)
	assert.True(t, report.ConfigWritten)
	assert.True(t, report.LockWritten)
}

// Scenario: "Full image reference".
func TestUpgradeRaisesAFullImageReference(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/doup-npm", "1.2.5")
	r.push(t, "acme/doup-npm", "2.0.0")
	dir := lockedUpgradeRepo(t, r, r.image("acme/doup-npm")+"@~1.2")

	upgrade(t, dir, true)
	assert.Equal(t, []string{r.image("acme/doup-npm") + "@^2.0.0"}, ecosystems(t, dir))
}

// Scenario: "Range that matched nothing raised".
func TestUpgradeRaisesARangeThatMatchedNothing(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.2.0")
	dir := lockRepo(t, pinned(r), r.image("acme/go")+"@^0.1")

	report := upgrade(t, dir, true)
	raised := r.image("acme/go") + "@^0.2.0"
	assert.Equal(t, []string{raised}, ecosystems(t, dir))
	assert.Equal(t, "0.2.0", lockedTag(t, dir, raised))
	plugin := findUpgraded(t, report, "acme-go")
	assert.Equal(t, LockAdded, plugin.Status, "it had no entry")
	assert.Empty(t, plugin.FromTag)
}

// Scenario: "Exact tag kept".
func TestUpgradeKeepsAnExactTag(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	use := r.image("acme/go") + ":0.1.3"
	dir := lockedUpgradeRepo(t, r, use)
	want := r.push(t, "acme/go", "0.1.3")
	r.push(t, "acme/go", "0.2.0")

	report := upgrade(t, dir, true)
	assert.Equal(t, []string{use}, ecosystems(t, dir))
	plugin := findUpgraded(t, report, "acme-go")
	assert.Equal(t, use, plugin.Use)
	assert.Equal(t, "0.1.3", plugin.Tag)
	assert.Equal(t, want, plugin.Digest, "locked to 0.1.3's digest now")
	assert.Empty(t, plugin.NewerRelease)
	assert.False(t, report.ConfigWritten)
}

// Scenario: "Registry fails".
func TestUpgradeRegistryFails(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	r.push(t, "acme/go", "0.2.0")
	r.push(t, "acme/bun", "0.1.3")
	r.push(t, "acme/bun", "0.2.0")
	dir := lockedUpgradeRepo(t, r, r.image("acme/go")+"@^0.1", r.image("acme/bun")+"@^0.1")
	before := files(t, dir)
	r.fail = "/acme/bun/"

	_, err := PlanUpgrade(t.Context(), UpgradeOptions{StartDir: dir, Latest: true})
	var pluginErr *PluginLockError
	require.ErrorAs(t, err, &pluginErr)
	assert.Equal(t, "acme-bun", pluginErr.Plugin)
	assert.Contains(t, err.Error(), "acme-bun")
	assert.Equal(t, before, files(t, dir))
}

// Scenario: "Comments kept".
func TestUpgradeKeepsTheConfigsComments(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	r.push(t, "acme/go", "0.2.0")
	dir := addRepo(t, "# Comments are kept.\nplatform: { use: \""+pinned(r)+"\" }\n\necosystems:\n  # Go\n  - use: \""+
		r.image("acme/go")+"@^0.1\"\n")

	upgrade(t, dir, true)
	config := files(t, dir)[0]
	assert.Contains(t, config, "# Comments are kept.")
	assert.Contains(t, config, "  # Go\n  - use: \""+r.image("acme/go")+"@^0.2.0\"")
}

// Scenario: "Nothing to change".
func TestUpgradeWithNothingToChange(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	dir := lockedUpgradeRepo(t, r, r.image("acme/go")+"@^0.1")
	lockPath := filepath.Join(dir, "doup.lock")
	past := mustStatTime(t, lockPath)
	before := files(t, dir)

	report := upgrade(t, dir, true)
	assert.False(t, report.ConfigChanged)
	assert.False(t, report.LockChanged)
	assert.False(t, report.ConfigWritten)
	assert.False(t, report.LockWritten)
	assert.Equal(t, LockKept, report.Plugins[0].Status)
	assert.Equal(t, before, files(t, dir))
	assert.Equal(t, past, mustStatTime(t, lockPath))
}

func mustStatTime(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	return info.ModTime().UnixNano()
}

// Scenario: "Dry run with latest".
func TestUpgradePlannedWithLatest(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	r.push(t, "acme/go", "0.2.0")
	dir := lockedUpgradeRepo(t, r, r.image("acme/go")+"@^0.1")
	before := files(t, dir)

	plan, err := PlanUpgrade(t.Context(), UpgradeOptions{StartDir: dir, Latest: true})
	require.NoError(t, err)
	plugin := findUpgraded(t, plan.Report(), "acme-go")
	assert.Equal(t, r.image("acme/go")+"@^0.2.0", plugin.Use)
	assert.Equal(t, "0.2.0", plugin.Tag)
	assert.True(t, plan.Report().ConfigChanged)
	assert.True(t, plan.Report().LockChanged)
	assert.False(t, plan.Report().ConfigWritten)
	assert.False(t, plan.Report().LockWritten)
	assert.Equal(t, before, files(t, dir), "neither file is changed")
}

// Scenario: "Applying a plan".
func TestUpgradeAppliesThePlan(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.3")
	use := r.image("acme/go") + "@^0.1"
	dir := lockedUpgradeRepo(t, r, use)
	r.push(t, "acme/go", "0.1.4")

	plan, err := PlanUpgrade(t.Context(), UpgradeOptions{StartDir: dir})
	require.NoError(t, err)
	r.push(t, "acme/go", "0.1.5")
	r.requests()

	report, err := plan.Apply()
	require.NoError(t, err)
	assert.Zero(t, r.requests(), "no registry is reached")
	assert.Same(t, plan.Report(), report)
	assert.Equal(t, "0.1.4", lockedTag(t, dir, use))
	assert.True(t, report.LockWritten)
}

// Scenario: "Report".
func TestUpgradeReport(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/github", "0.1.0")
	r.push(t, "acme/go", "0.1.3")
	r.push(t, "acme/bun", "0.1.0")
	github, goUse, bun := r.image("acme/github")+"@^0.1", r.image("acme/go")+"@^0.1", r.image("acme/bun")+"@^0.1"
	dir := lockRepo(t, github, goUse, bun)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	writeLockConfig(t, dir, github, goUse)
	goDigest := r.push(t, "acme/go", "0.1.4")
	r.push(t, "acme/go", "0.2.0")

	report := upgrade(t, dir, false)
	require.Len(t, report.Plugins, 2)
	assert.Equal(t, "acme-github", report.Plugins[0].Name)
	assert.Equal(t, LockKept, report.Plugins[0].Status)
	assert.Equal(t, UpgradedPlugin{
		Name: "acme-go", Image: r.image("acme/go"), FromUse: goUse, Use: goUse, FromTag: "0.1.3", Tag: "0.1.4",
		Digest: goDigest, Status: LockUpgraded, NewerRelease: "0.2.0",
	}, report.Plugins[1])
	assert.Equal(t, []string{bun}, refs(report.Removed))
	assert.False(t, report.ConfigWritten)
	assert.True(t, report.LockWritten)
}
