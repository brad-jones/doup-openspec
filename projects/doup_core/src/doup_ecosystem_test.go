package src

import (
	"os"
	"path/filepath"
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
		Name: "doup", Use: "doup:0.2.0", Image: "ghcr.io/" + officialDoupEco, Tag: "0.2.0", Digest: want,
		Status: LockAdded,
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
	assert.Equal(t, []string{"ghcr.io/" + officialDoupEco + ":0.1.5"}, refs(report.Removed))
	assert.Equal(t, "doup", report.Removed[0].Name)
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
