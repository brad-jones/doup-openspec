package src

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const officialDoupEco = "brad-jones/doup-openspec/ecosystem-doup"

// Scenarios: "Every repo has a doup ecosystem", "A repo's own doup ecosystem wins" & "A development build".
func TestImplicitDoupEcosystem(t *testing.T) {
	listed := func(uses ...string) []*doupconfig.DoupRepoPlugin {
		out := make([]*doupconfig.DoupRepoPlugin, len(uses))
		for i, use := range uses {
			out[i] = &doupconfig.DoupRepoPlugin{Use: use}
		}
		return out
	}
	for name, test := range map[string]struct {
		version string
		listed  []*doupconfig.DoupRepoPlugin
		want    string
	}{
		"a release":            {"0.2.0", listed("go@^0.1"), "doup:0.2.0"},
		"a development build":  {"0.0.0-dev", listed("go@^0.1"), ""},
		"no version":           {"", listed("go@^0.1"), ""},
		"a pre-release":        {"0.2.0-rc.1", listed("go@^0.1"), ""},
		"listed by short name": {"0.2.0", listed("go@^0.1", "doup@^0.2"), ""},
		"listed by image":      {"0.2.0", listed("ghcr.io/" + officialDoupEco + ":0.1.0"), ""},
		"listed by id": {
			"0.2.0",
			[]*doupconfig.DoupRepoPlugin{{ID: "doup", Use: "./plugins/mine.ts"}},
			"",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := implicitDoupEcosystem(test.version, test.listed)
			if test.want == "" {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, test.want, got.Use)
			assert.Equal(t, "doup", got.Name())
		})
	}
}

// Scenario: "Locked".
func TestLockLocksTheImplicitDoupEcosystem(t *testing.T) {
	r := officialRegistry(t)
	want := r.push(t, officialDoupEco, "0.2.0")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@"+digestA)

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: "0.2.0"})
	require.NoError(t, err)
	doup := findLocked(t, report, "doup")
	assert.Equal(t, LockedPlugin{
		Name: "doup", Image: "ghcr.io/" + officialDoupEco, Tag: "0.2.0", Digest: want, Status: LockAdded,
	}, doup)
	assert.Equal(t, "0.2.0", lockedTag(t, dir, "doup:0.2.0"))
	assert.NotContains(t, readFile(t, filepath.Join(dir, "doup.yaml")), "doup")
}

// Scenario: "A development build".
func TestLockWithoutAReleaseLocksOnlyListedPlugins(t *testing.T) {
	r := officialRegistry(t)
	r.push(t, officialDoupEco, "0.2.0")
	r.push(t, "acme/bun", "latest")
	dir := lockRepo(t, pinned(r), r.image("acme/bun"))

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: "0.0.0-dev"})
	require.NoError(t, err)
	assert.Len(t, report.Plugins, 1)
}

// Scenario: "Kept".
func TestLockKeepsTheImplicitDoupEcosystemWithoutAskingTheRegistry(t *testing.T) {
	r := officialRegistry(t)
	r.push(t, officialDoupEco, "0.2.0")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@"+digestA)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: "0.2.0"})
	require.NoError(t, err)
	r.requests()

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: "0.2.0"})
	require.NoError(t, err)
	assert.Equal(t, LockKept, findLocked(t, report, "doup").Status)
	assert.False(t, report.Written)
	assert.Zero(t, r.requested(officialDoupEco))
}

// Scenario: "Locking a new doup".
func TestLockReplacesTheImplicitDoupEcosystemOfAnOlderDoup(t *testing.T) {
	r := officialRegistry(t)
	r.push(t, officialDoupEco, "0.1.5")
	r.push(t, officialDoupEco, "0.2.0")
	dir := lockRepo(t, pinned(r), r.image("acme/bun")+"@"+digestA)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: "0.1.5"})
	require.NoError(t, err)

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: "0.2.0"})
	require.NoError(t, err)
	assert.Equal(t, []string{"ghcr.io/" + officialDoupEco + ":0.1.5"}, report.Removed)
	assert.Equal(t, "0.2.0", lockedTag(t, dir, "doup:0.2.0"))
	assert.Empty(t, lockedTag(t, dir, "doup:0.1.5"))
}

// Scenario: "Never written".
func TestUpgradeNeverWritesTheImplicitDoupEcosystemToTheConfig(t *testing.T) {
	r := officialRegistry(t)
	r.push(t, officialDoupEco, "0.2.0")
	r.push(t, "acme/bun", "0.1.3")
	use := r.image("acme/bun") + "@^0.1"
	dir := lockRepo(t, pinned(r), use)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: "0.2.0"})
	require.NoError(t, err)
	r.push(t, "acme/bun", "0.2.0")

	plan, err := PlanUpgrade(t.Context(), UpgradeOptions{StartDir: dir, Latest: true, Version: "0.2.0"})
	require.NoError(t, err)
	report, err := plan.Apply()
	require.NoError(t, err)
	assert.True(t, report.ConfigWritten)
	config := readFile(t, filepath.Join(dir, "doup.yaml"))
	assert.Contains(t, config, "@^0.2.0")
	assert.NotContains(t, config, "doup:")
	assert.Equal(t, "0.2.0", lockedTag(t, dir, "doup:0.2.0"), "its entry is kept")
	assert.Equal(t, "doup", findUpgraded(t, report, "doup").Name)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

// Scenario: "A skipped doup ecosystem keeps its updates".
func TestReconcileProtectsTheUpdatesOfASkippedEcosystem(t *testing.T) {
	acme := DependencyState{Plugin: "doup", Dependency: doupplugin.Dependency{Name: "acme", CurrentVersion: "1.0.0"}}
	branch := nextBranch(acme)
	s := state()
	s.Skipped = []string{"doup"}
	s.OpenPRs = []doupplugin.PullRequest{openPR(7, branch, "1.1.0", currentFingerprint)}
	s.Branches[branch] = BranchState{}

	assert.Empty(t, reconcile(s), "nothing is closed or deleted")

	s.Skipped = nil
	assert.Equal(t, []ActionKind{ActionClosePr, ActionDeleteBranch}, kinds(reconcile(s)))
}

const devBuild = "0.0.0-dev"

// doupImage is the official `ecosystem-doup` image, as its lock entries name it.
const doupImage = "ghcr.io/" + officialDoupEco

// lockDoupEntry adds an entry for use (eg: `doup:0.1.6`, as a release of doup locks its implicit ecosystem, or
// `doup@^0.1`) to the repo's doup.lock, pinned to digest, creating the file when there is none.
func lockDoupEntry(t *testing.T, dir, use, digest string) {
	t.Helper()
	path := filepath.Join(dir, "doup.lock")
	lock, err := doupconfig.LoadLock(path)
	require.NoError(t, err)
	if lock == nil {
		lock = &doupconfig.DoupLockFile{}
	}
	ref := (&doupconfig.DoupRepoPlugin{Use: use}).Reference()
	tag := ref.Image.Tag
	if ref.Image.Range != nil {
		tag = "0.1.6"
	}
	require.NoError(t, lock.Insert(ref, doupconfig.LockedVersion{Tag: tag, Digest: digest}))
	require.NoError(t, lock.Write(path))
}

// lockedDigest is the digest the lock at dir pins use to, "" when it has no entry for it.
func lockedDigest(t *testing.T, dir, use string) string {
	t.Helper()
	locked, _ := readLock(t, dir).Find((&doupconfig.DoupRepoPlugin{Use: use}).Reference())
	return locked.Digest
}

// devRepo is a repo whose ecosystems are acme/<name>@^0.1, each with a 0.1.0 release in r & locked, & whose doup.lock
// also has an entry for the implicit `doup` ecosystem at 0.1.6, as doup 0.1.6 locked it. Requests so far are forgotten.
func devRepo(t *testing.T, r *testRegistry, ecosystems ...string) string {
	t.Helper()
	dir := lockedRepo(t, r, ecosystems...)
	lockDoupEntry(t, dir, "doup:0.1.6", digestA)
	r.requests()
	return dir
}

func assertNoDoupPlugin(t *testing.T, report *LockReport) {
	t.Helper()
	for _, plugin := range report.Plugins {
		assert.NotEqual(t, "doup", plugin.Name, "a development build locks no doup ecosystem")
	}
}

// Scenarios: "Locked by a development build" & core/lock's "Implicit doup ecosystem in a development build".
func TestDevBuildLockKeepsTheImplicitDoupEntry(t *testing.T) {
	r := officialRegistry(t)
	dir := devRepo(t, r, "bun")

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: devBuild})
	require.NoError(t, err)
	assert.Empty(t, report.Removed)
	assertNoDoupPlugin(t, report)
	assert.Equal(t, digestA, lockedDigest(t, dir, "doup:0.1.6"))
	assert.Equal(t, "0.1.0", lockedTag(t, dir, r.image("acme/bun")+"@^0.1"))
	assert.Zero(t, r.requested(officialDoupEco))
}

// Scenario: "Several entries kept by a development build".
func TestDevBuildLockKeepsEveryImplicitDoupEntry(t *testing.T) {
	r := officialRegistry(t)
	dir := devRepo(t, r, "bun")
	lockDoupEntry(t, dir, "doup:0.1.5", digestB)

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: devBuild})
	require.NoError(t, err)
	assert.Empty(t, report.Removed)
	assert.Equal(t, digestB, lockedDigest(t, dir, "doup:0.1.5"))
	assert.Equal(t, digestA, lockedDigest(t, dir, "doup:0.1.6"))
}

// Scenario: "Upgraded by a development build".
func TestDevBuildUpgradeKeepsTheImplicitDoupEntry(t *testing.T) {
	r := officialRegistry(t)
	dir := devRepo(t, r, "bun")
	r.push(t, "acme/bun", "0.1.1")
	r.requests()

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, UpgradeAll: true, Version: devBuild})
	require.NoError(t, err)
	assert.Equal(t, LockUpgraded, findLocked(t, report, "acme-bun").Status)
	assert.Empty(t, report.Removed)
	assertNoDoupPlugin(t, report)
	assert.Equal(t, digestA, lockedDigest(t, dir, "doup:0.1.6"))
	assert.Zero(t, r.requested(officialDoupEco), "no registry is asked about ecosystem-doup")
}

// Scenario: "Added or removed by a development build".
func TestDevBuildAddAndRemoveKeepTheImplicitDoupEntry(t *testing.T) {
	r := officialRegistry(t)
	dir := devRepo(t, r, "go", "bun")
	r.push(t, "acme/npm", "0.1.0")

	_, err := Add(t.Context(), AddOptions{StartDir: dir, Plugins: []string{r.image("acme/npm")}, Version: devBuild})
	require.NoError(t, err)
	assert.Equal(t, digestA, lockedDigest(t, dir, "doup:0.1.6"), "kept by add")

	_, err = Remove(t.Context(), RemoveOptions{StartDir: dir, Plugins: []string{"acme-bun"}, Version: devBuild})
	require.NoError(t, err)
	assert.Equal(t, digestA, lockedDigest(t, dir, "doup:0.1.6"), "kept by remove")
	assert.False(t, locked(t, dir, r.image("acme/bun")+"@^0.1"))
}

// Scenarios: "Removed by name in a development build" & "Removed by name when not listed".
func TestRemovingAnUnlistedDoupChangesNothing(t *testing.T) {
	for _, version := range []string{devBuild, "0.2.0"} {
		t.Run(version, func(t *testing.T) {
			r := officialRegistry(t)
			// The lock has the entry the scenario's doup locks: 0.1.6 from an older release, or 0.2.0 from this one.
			var dir string
			if IsRelease(version) {
				dir, _ = releaseRepo(t, r, "go", "bun")
			} else {
				dir = devRepo(t, r, "go", "bun")
			}
			before := files(t, dir)

			report, err := Remove(t.Context(), RemoveOptions{StartDir: dir, Plugins: []string{"doup"}, Version: version})
			require.NoError(t, err)
			require.Len(t, report.Plugins, 1)
			assert.Equal(t, RemoveNotPresent, report.Plugins[0].Status)
			assert.False(t, report.Written)
			assert.Equal(t, before, files(t, dir))
		})
	}
}

// Scenario: "Raised by a development build".
func TestDevBuildUpgradeToLatestKeepsTheImplicitDoupEntry(t *testing.T) {
	r := officialRegistry(t)
	dir := devRepo(t, r, "bun")
	r.push(t, "acme/bun", "0.2.0")

	plan, err := PlanUpgrade(t.Context(), UpgradeOptions{StartDir: dir, Latest: true, Version: devBuild})
	require.NoError(t, err)
	report, err := plan.Apply()
	require.NoError(t, err)
	assert.True(t, report.ConfigWritten)
	assert.Equal(t, []string{r.image("acme/bun") + "@^0.2.0"}, ecosystems(t, dir))
	assert.Equal(t, digestA, lockedDigest(t, dir, "doup:0.1.6"))
}

// Scenario: "A range entry in a development build".
func TestDevBuildLockRemovesARangeEntryOfTheDoupImage(t *testing.T) {
	r := officialRegistry(t)
	dir := lockedRepo(t, r, "bun")
	lockDoupEntry(t, dir, "doup@^0.1", digestA)

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: devBuild})
	require.NoError(t, err)
	assert.Equal(t, []string{doupImage + "@^0.1"}, report.Removed)
	assert.Empty(t, lockedDigest(t, dir, "doup@^0.1"))
}

// Scenario: "Listed in a development build", by `use` & by `id`.
func TestDevBuildLockRemovesTheImplicitDoupEntryWhenDoupIsListed(t *testing.T) {
	for name, ecosystem := range map[string]string{
		"by use": "  - use: doup@^0.2\n",
		"by id":  "  - id: doup\n    use: \"%s\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			r := officialRegistry(t)
			r.push(t, officialDoupEco, "0.2.0")
			if name == "by id" {
				ecosystem = fmt.Sprintf(ecosystem, r.image("acme/mine")+"@"+digestB)
			}
			dir := addRepo(t, "platform: { use: \""+pinned(r)+"\" }\necosystems:\n"+ecosystem)
			lockDoupEntry(t, dir, "doup:0.1.6", digestA)

			report, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: devBuild})
			require.NoError(t, err)
			assert.Equal(t, []string{doupImage + ":0.1.6"}, report.Removed)
			assert.Empty(t, lockedDigest(t, dir, "doup:0.1.6"))
		})
	}
}

// Scenario: "Upgrading doup by name in a development build".
func TestDevBuildCantUpgradeDoupByName(t *testing.T) {
	r := officialRegistry(t)
	dir := devRepo(t, r, "bun")
	before := files(t, dir)

	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Upgrade: []string{"doup"}, Version: devBuild})
	var unknown *UnknownPluginError
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, []string{"doup"}, unknown.Names)
	assert.Zero(t, r.requests(), "nothing is resolved")
	assert.Equal(t, before, files(t, dir))
}

// Scenario: "Set up".
func TestInitLocksTheImplicitDoupEcosystemAsAnExactTag(t *testing.T) {
	releasedPlugins(t)
	discovery := initDiscovery(t, nil)
	_, err := Init(t.Context(), initOptions(discovery, gitHub(), "go"))
	require.NoError(t, err)
	assert.Equal(t, "0.2.0", lockedTag(t, discovery.Root, "doup:0.2.0"), "an entry with no requirement")
}

// releaseRepo is devRepo locked by doup 0.2.0: its doup.lock has the implicit `doup` ecosystem at 0.2.0.
func releaseRepo(t *testing.T, r *testRegistry, ecosystems ...string) (dir, digest string) {
	t.Helper()
	digest = r.push(t, officialDoupEco, "0.2.0")
	dir = lockedRepo(t, r, ecosystems...)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: "0.2.0"})
	require.NoError(t, err)
	require.Equal(t, digest, lockedDigest(t, dir, "doup:0.2.0"))
	r.requests()
	return dir, digest
}

// Scenario: "Another plugin added or removed".
func TestAddAndRemoveKeepTheImplicitDoupEntry(t *testing.T) {
	r := officialRegistry(t)
	dir, digest := releaseRepo(t, r, "go", "bun")
	r.push(t, "acme/npm", "0.1.0")
	r.requests()

	_, err := Add(t.Context(), AddOptions{StartDir: dir, Plugins: []string{r.image("acme/npm")}, Version: "0.2.0"})
	require.NoError(t, err)
	assert.Equal(t, digest, lockedDigest(t, dir, "doup:0.2.0"), "kept by add")

	_, err = Remove(t.Context(), RemoveOptions{StartDir: dir, Plugins: []string{"acme-bun"}, Version: "0.2.0"})
	require.NoError(t, err)
	assert.Equal(t, digest, lockedDigest(t, dir, "doup:0.2.0"), "kept by remove")
	assert.Zero(t, r.requested(officialDoupEco), "without reaching its registry")
}

// Scenario: "Upgraded".
func TestUpgradeReResolvesAMovedImplicitDoupTag(t *testing.T) {
	r := officialRegistry(t)
	dir, before := releaseRepo(t, r, "bun")
	moved := r.push(t, officialDoupEco, "0.2.0")
	require.NotEqual(t, before, moved)

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, UpgradeAll: true, Version: "0.2.0"})
	require.NoError(t, err)
	assert.Equal(t, LockUpgraded, findLocked(t, report, "doup").Status)
	assert.Empty(t, report.Removed)
	assert.Equal(t, moved, lockedDigest(t, dir, "doup:0.2.0"))
}

// Scenario: "Upgraded from an older doup".
func TestUpgradeReplacesTheImplicitDoupEntryOfAnOlderDoup(t *testing.T) {
	r := officialRegistry(t)
	dir := devRepo(t, r, "bun")
	r.push(t, officialDoupEco, "0.2.0")

	report, err := Lock(t.Context(), LockOptions{StartDir: dir, UpgradeAll: true, Version: "0.2.0"})
	require.NoError(t, err)
	assert.Equal(t, LockAdded, findLocked(t, report, "doup").Status)
	assert.Equal(t, []string{doupImage + ":0.1.6"}, report.Removed)
	assert.Equal(t, "0.2.0", lockedTag(t, dir, "doup:0.2.0"))
}

// Scenario: "Added by name".
func TestAddingDoupListsItInPlaceOfTheImplicitOne(t *testing.T) {
	r := officialRegistry(t)
	dir, _ := releaseRepo(t, r, "go")

	report, err := Add(t.Context(), AddOptions{StartDir: dir, Plugins: []string{"doup"}, Version: "0.2.0"})
	require.NoError(t, err)
	assert.Equal(t, AddAdded, report.Plugins[0].Status)
	assert.Equal(t, []string{r.image("acme/go") + "@^0.1", "doup@^0.2.0"}, ecosystems(t, dir))
	assert.Equal(t, "0.2.0", lockedTag(t, dir, "doup@^0.2.0"))
	assert.Empty(t, lockedTag(t, dir, "doup:0.2.0"))
	assert.Equal(t, 1, strings.Count(readFile(t, filepath.Join(dir, "doup.lock")), "ecosystem-doup"))
}

// Scenario: "Removed by name".
func TestRemovingAListedDoupBringsBackTheImplicitOne(t *testing.T) {
	r := officialRegistry(t)
	r.push(t, officialDoupEco, "0.2.0")
	r.push(t, "acme/go", "0.1.0")
	dir := lockRepo(t, pinned(r), r.image("acme/go")+"@^0.1", "doup@^0.2")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir, Version: "0.2.0"})
	require.NoError(t, err)
	require.Equal(t, "0.2.0", lockedTag(t, dir, "doup@^0.2"))

	_, err = Remove(t.Context(), RemoveOptions{StartDir: dir, Plugins: []string{"doup"}, Version: "0.2.0"})
	require.NoError(t, err)
	assert.Equal(t, []string{r.image("acme/go") + "@^0.1"}, ecosystems(t, dir))
	assert.Equal(t, "0.2.0", lockedTag(t, dir, "doup:0.2.0"))
	assert.Empty(t, lockedTag(t, dir, "doup@^0.2"))
}
