package src

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// removeFails removes plugins from the repo at dir, expecting it to fail without reaching r or changing either file.
func removeFails(t *testing.T, r *testRegistry, dir string, plugins ...string) error {
	t.Helper()
	r.requests()
	before := files(t, dir)
	_, err := Remove(t.Context(), RemoveOptions{StartDir: dir, Plugins: plugins})
	require.Error(t, err)
	assert.Zero(t, r.requests(), "no registry is reached")
	assert.Equal(t, before, files(t, dir))
	return err
}

// removeOne removes plugins from the repo at dir, expecting success, & returns the report.
func removeOne(t *testing.T, dir string, plugins ...string) *RemoveReport {
	t.Helper()
	report, err := Remove(t.Context(), RemoveOptions{StartDir: dir, Plugins: plugins})
	require.NoError(t, err)
	return report
}

// script writes an empty script at path, relative to the repo at dir.
func script(t *testing.T, dir, path string) {
	t.Helper()
	path = filepath.Join(dir, filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, nil, 0o644))
}

// lockedRepo is a repo whose pinned platform & ecosystems are locked, each ecosystem a range on an image of r with a
// release in it.
func lockedRepo(t *testing.T, r *testRegistry, ecosystems ...string) string {
	t.Helper()
	uses := make([]string, len(ecosystems))
	for i, ecosystem := range ecosystems {
		r.push(t, "acme/"+ecosystem, "0.1.0")
		uses[i] = r.image("acme/"+ecosystem) + "@^0.1"
	}
	dir := lockRepo(t, pinned(r), uses...)
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	r.requests()
	return dir
}

// locked reports whether the repo's doup.lock has an entry for use.
func locked(t *testing.T, dir, use string) bool {
	t.Helper()
	_, ok := readLock(t, dir).Find((&doupconfig.DoupRepoPlugin{Use: use}).Reference())
	return ok
}

// Scenario: "No config".
func TestRemoveWithoutAConfig(t *testing.T) {
	r := newTestRegistry(t)
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	err := removeFails(t, r, dir, "go")
	var noConfig *NoConfigError
	require.ErrorAs(t, err, &noConfig)
	assert.NoFileExists(t, filepath.Join(dir, "doup.yaml"))
}

// Scenario: "Script file deleted first".
func TestRemoveAScriptWhoseFileWasDeleted(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n"+
		"  - use: ./.doup/ecosystems/apm.ts\n")
	err := removeFails(t, r, dir, "apm")
	var notFound *doupconfig.ScriptNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, "./.doup/ecosystems/apm.ts", notFound.Use)
}

// Scenario: "Invalid reference".
func TestRemoveAnInvalidReference(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n  - use: bun@^0.1\n")
	err := removeFails(t, r, dir, "bun", "ghcr.io/acme/foo:^1")
	var refErr *doupconfig.InvalidPluginRefError
	require.ErrorAs(t, err, &refErr)
	assert.Contains(t, refErr.Reason, "a version range must follow `@`")
}

// Scenario: "Range given".
func TestRemoveAPluginWithAVersion(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n  - use: bun@^0.1\n")
	for _, plugin := range []string{"go@^0.1", officialGo + ":0.1.0", "go@" + digestA} {
		err := removeFails(t, r, dir, plugin)
		var unremovable *UnremovablePluginError
		require.ErrorAs(t, err, &unremovable, plugin)
		assert.Equal(t, plugin, unremovable.Plugin)
		assert.Contains(t, err.Error(), "plugins are removed by name alone, eg: `go`")
	}
}

// requirePlatformRejected expects err to reject plugin as the platform.
func requirePlatformRejected(t *testing.T, err error, plugin string) {
	t.Helper()
	var unremovable *UnremovablePluginError
	require.ErrorAs(t, err, &unremovable)
	assert.Equal(t, plugin, unremovable.Plugin)
	assert.Contains(t, err.Error(), "only ecosystem plugins can be removed")
}

// Scenario: "Name of the platform". `github@^0.1` fails as versioned, not as the platform.
func TestRemoveThePlatformByName(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n  - use: bun@^0.1\n")
	requirePlatformRejected(t, removeFails(t, r, dir, "github"), "github")
	assert.Contains(t, removeFails(t, r, dir, "github@^0.1").Error(), "removed by name alone")
}

// Scenario: "Script path of the platform".
func TestRemoveThePlatformByScriptPath(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: ./.doup/platform.ts }\necosystems:\n  - use: go@^0.1\n  - use: bun@^0.1\n")
	script(t, dir, ".doup/platform.ts")
	requirePlatformRejected(t, removeFails(t, r, dir, "./.doup/platform.ts"), "./.doup/platform.ts")
	requirePlatformRejected(t, removeFails(t, r, dir, "./.doup/../.doup/platform.ts"), "./.doup/../.doup/platform.ts")
}

// Scenario: "Official platform plugin".
func TestRemoveAnOfficialPlatformPlugin(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: ghcr.io/acme/doup-platform:1.0.0 }\necosystems:\n  - use: go@^0.1\n"+
		"  - use: bun@^0.1\n")
	plugin := "ghcr.io/brad-jones/doup-openspec/platform-github"
	requirePlatformRejected(t, removeFails(t, r, dir, plugin), plugin)
}

// Scenario: "Image of the platform".
func TestRemoveThePlatformByImage(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: ghcr.io/acme/doup-platform:1.0.0 }\necosystems:\n  - use: go@^0.1\n"+
		"  - use: bun@^0.1\n")
	requirePlatformRejected(t, removeFails(t, r, dir, "ghcr.io/acme/doup-platform"), "ghcr.io/acme/doup-platform")
}

// Scenario: "Ambiguous image".
func TestRemoveAnAmbiguousImage(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - id: go-frontend\n    use: go@^0.1\n"+
		"  - id: go-backend\n    use: go@^0.1\n  - use: bun@^0.1\n")
	err := removeFails(t, r, dir, "go")
	var unremovable *UnremovablePluginError
	require.ErrorAs(t, err, &unremovable)
	assert.Equal(t, `cannot remove plugin "go": it is ambiguous, more than one ecosystem uses its image: `+
		"`go-frontend`, `go-backend`, remove one by its name", err.Error())
}

// Scenario: "Only ecosystem".
func TestRemoveTheOnlyEcosystem(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n")
	err := removeFails(t, r, dir, "go")
	var last *LastEcosystemError
	require.ErrorAs(t, err, &last)
	assert.Equal(t, filepath.Join(dir, "doup.yaml"), last.ConfigPath)
	assert.Contains(t, err.Error(), "without an ecosystem, it needs at least one")
}

// Scenario: "Every ecosystem".
func TestRemoveEveryEcosystem(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n  - use: bun@^0.1\n")
	err := removeFails(t, r, dir, "go", "npm", "bun")
	var last *LastEcosystemError
	require.ErrorAs(t, err, &last)
}

// Scenario: "One plugin rejected".
func TestRemoveWritesNothingWhenAPluginIsRejected(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n  - use: bun@^0.1\n")
	err := removeFails(t, r, dir, "bun", "go@^0.1")
	var unremovable *UnremovablePluginError
	require.ErrorAs(t, err, &unremovable)
	assert.Equal(t, "go@^0.1", unremovable.Plugin)
}

// Scenario: "None present".
func TestRemoveWhenNoPluginIsPresent(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n  - use: bun@^0.1\n")
	before := files(t, dir)
	report := removeOne(t, dir, "npm", "./.doup/ecosystems/missing.ts")
	assert.Zero(t, r.requests(), "no registry is reached")
	assert.Equal(t, before, files(t, dir))
	assert.Equal(t, &RemoveReport{
		ConfigPath: filepath.Join(dir, "doup.yaml"),
		Plugins: []RemovedPlugin{
			{Requested: "npm", Name: "npm", Status: RemoveNotPresent},
			{Requested: "./.doup/ecosystems/missing.ts", Name: "missing", Status: RemoveNotPresent},
		},
	}, report)
}

// Remove without plugins fails before looking for a config.
func TestRemoveWithoutPlugins(t *testing.T) {
	_, err := Remove(t.Context(), RemoveOptions{StartDir: t.TempDir()})
	assert.ErrorIs(t, err, ErrNoPluginsToRemove)
}

// Scenario: "From a subdirectory".
func TestRemoveFromASubdirectory(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockedRepo(t, r, "go", "bun")
	src := filepath.Join(dir, "src")
	require.NoError(t, os.Mkdir(src, 0o755))
	report := removeOne(t, src, "acme-go")
	assert.Equal(t, filepath.Join(dir, "doup.yaml"), report.ConfigPath)
	assert.Equal(t, filepath.Join(dir, "doup.lock"), report.Lock.Path)
	assert.True(t, report.Written)
	assert.True(t, report.Lock.Written)
	assert.Equal(t, []string{r.image("acme/bun") + "@^0.1"}, ecosystems(t, dir))
	assert.False(t, locked(t, dir, r.image("acme/go")+"@^0.1"))
	assert.True(t, locked(t, dir, r.image("acme/bun")+"@^0.1"))
	assert.NoFileExists(t, filepath.Join(src, "doup.yaml"))
	assert.NoFileExists(t, filepath.Join(src, "doup.lock"))
}

// commentedRepo is a locked repo with a comment above each of the ecosystems go (with network, when not empty), bun &
// npm, all images of r.
func commentedRepo(t *testing.T, r *testRegistry, network string) string {
	t.Helper()
	for _, name := range []string{"go", "bun", "npm"} {
		r.push(t, "acme/"+name, "0.1.0")
	}
	goPlugin := "  # Go\n  - use: \"" + r.image("acme/go") + "@^0.1\" # go's\n"
	if network != "" {
		goPlugin += "    network: " + network + "\n"
	}
	dir := addRepo(t, "# Comments are kept.\nplatform: { use: \""+pinned(r)+"\" }\necosystems:\n"+goPlugin+
		"  # Bun\n  - use: \""+r.image("acme/bun")+"@^0.1\" # bun's\n"+
		"  # npm\n  - use: \""+r.image("acme/npm")+"@^0.1\" # npm's\n")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	return dir
}

// Scenarios: "Comments kept" & "Comments kept on a value saved in another form".
func TestRemoveKeepsEveryOtherEcosystemsComments(t *testing.T) {
	for name, tc := range map[string]struct{ network, saved string }{
		"as written":        {"", ""},
		"network true":      {"true", "    network: {}\n"},
		"network quoted no": {`"false"`, "    network: false\n"},
	} {
		network, saved := tc.network, tc.saved
		t.Run(name, func(t *testing.T) {
			r := newTestRegistry(t)
			dir := commentedRepo(t, r, network)
			removeOne(t, dir, "acme-bun")
			assert.Equal(t, "# Comments are kept.\nplatform: {use: \""+pinned(r)+"\"}\necosystems:\n"+
				"  # Go\n  - use: \""+r.image("acme/go")+"@^0.1\" # go's\n"+saved+
				"  # npm\n  - use: \""+r.image("acme/npm")+"@^0.1\" # npm's\n",
				files(t, dir)[0])
			assert.Equal(t, []string{r.image("acme/go") + "@^0.1", r.image("acme/npm") + "@^0.1"}, ecosystems(t, dir))
		})
	}
}

// Scenario: "Env override ignored".
func TestRemoveIgnoresEnvOverrides(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/npm", "0.1.0")
	dir := lockedRepo(t, r, "go", "bun")
	t.Setenv("DOUP_REPO_ECOSYSTEMS__0__USE", r.image("acme/npm")+"@^0.1")
	report := removeOne(t, dir, "acme-bun")
	assert.Equal(t, []string{r.image("acme/go") + "@^0.1"}, ecosystems(t, dir))
	assert.Equal(t, LockKept, findLocked(t, report.Lock, "acme-go").Status)
	assert.True(t, locked(t, dir, r.image("acme/go")+"@^0.1"))
	assert.False(t, locked(t, dir, r.image("acme/npm")+"@^0.1"))
}

// Scenario: "Derived name".
func TestRemoveByADerivedName(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/doup-npm", "1.0.0")
	dir := lockedRepo(t, r, "go")
	writeLockConfig(t, dir, pinned(r), r.image("acme/go")+"@^0.1", r.image("acme/doup-npm")+":1.0.0")
	report := removeOne(t, dir, "acme-doup-npm")
	assert.Equal(t, []RemovedPlugin{{
		Requested: "acme-doup-npm", Name: "acme-doup-npm", Use: r.image("acme/doup-npm") + ":1.0.0",
		Status: RemoveRemoved,
	}}, report.Plugins)
	assert.Equal(t, []string{r.image("acme/go") + "@^0.1"}, ecosystems(t, dir))
}

// Scenario: "Named by id".
func TestRemoveByID(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.0")
	r.push(t, "acme/go", "0.2.0")
	dir := addRepo(t, "platform: { use: \""+pinned(r)+"\" }\necosystems:\n  - use: \""+r.image("acme/go")+"@^0.1\"\n"+
		"  - id: go-frontend\n    use: \""+r.image("acme/go")+"@^0.2\"\n")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	report := removeOne(t, dir, "go-frontend")
	assert.Equal(t, []RemovedPlugin{{
		Requested: "go-frontend", Name: "go-frontend", Use: r.image("acme/go") + "@^0.2",
		Entry: r.image("acme/go") + "@^0.2", Status: RemoveRemoved,
	}}, report.Plugins)
	assert.Equal(t, []string{r.image("acme/go") + "@^0.2"}, refs(report.Lock.Removed),
		"only its own entry is removed, not the other ecosystem's on the same image")
	assert.Equal(t, []string{r.image("acme/go") + "@^0.1"}, ecosystems(t, dir))
}

// Scenario: "Entry another ecosystem still uses".
func TestRemoveAnEntryAnotherEcosystemStillUses(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.0")
	use := r.image("acme/go") + "@^0.1"
	dir := addRepo(t, "platform: { use: \""+pinned(r)+"\" }\necosystems:\n"+
		"  - { id: a, use: \""+use+"\" }\n  - { id: b, use: \""+use+"\" }\n")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	report := removeOne(t, dir, "a")
	assert.Equal(t, []RemovedPlugin{{Requested: "a", Name: "a", Use: use, Status: RemoveRemoved}}, report.Plugins,
		"no entry, as b still uses it")
	assert.Empty(t, report.Lock.Removed)
	assert.True(t, locked(t, dir, use))
}

// A removed plugin's entry is found by the lock's own matching, which ignores a range's whitespace.
func TestRemoveFindsAnEntryWrittenWithOtherSpacing(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockedRepo(t, r, "go", "bun")
	writeLockConfig(t, dir, pinned(r), r.image("acme/go")+"@^0.1", r.image("acme/bun")+"@>=0.1  <0.2")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	report := removeOne(t, dir, "acme-bun")
	require.Len(t, report.Lock.Removed, 1)
	assert.Equal(t, report.Lock.Removed[0].Ref(), report.Plugins[0].Entry)
}

// scriptRepo is a locked repo with the ecosystems go, an image of r, & the script `./.doup/ecosystems/apm.ts`.
func scriptRepo(t *testing.T, r *testRegistry) string {
	t.Helper()
	dir := lockedRepo(t, r, "go")
	writeLockConfig(t, dir, pinned(r), r.image("acme/go")+"@^0.1", "./.doup/ecosystems/apm.ts")
	script(t, dir, ".doup/ecosystems/apm.ts")
	return dir
}

// Scenarios: "Script plugin by name", "Script path", "Script path from a subdirectory" & "Script path not clean".
func TestRemoveAScriptPlugin(t *testing.T) {
	for name, tc := range map[string]struct{ startDir, plugin string }{
		"by name":               {"", "apm"},
		"by path":               {"", "./.doup/ecosystems/apm.ts"},
		"by path from a subdir": {"src", "./.doup/ecosystems/apm.ts"},
		"by an unclean path":    {"", "./.doup/../.doup/ecosystems/apm.ts"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newTestRegistry(t)
			dir := scriptRepo(t, r)
			startDir := filepath.Join(dir, tc.startDir)
			require.NoError(t, os.MkdirAll(startDir, 0o755))
			report := removeOne(t, startDir, tc.plugin)
			assert.Zero(t, r.requests(), "no registry is reached")
			assert.Equal(t, []RemovedPlugin{{
				Requested: tc.plugin, Name: "apm", Use: "./.doup/ecosystems/apm.ts", Status: RemoveRemoved,
			}}, report.Plugins)
			assert.True(t, report.Written)
			assert.Equal(t, []string{r.image("acme/go") + "@^0.1"}, ecosystems(t, dir))
		})
	}
}

// Scenario: "Same image".
func TestRemoveByImage(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockedRepo(t, r, "bun", "go")
	report := removeOne(t, dir, r.image("acme/go"))
	assert.Equal(t, []RemovedPlugin{{
		Requested: r.image("acme/go"), Name: "acme-go", Use: r.image("acme/go") + "@^0.1",
		Entry: r.image("acme/go") + "@^0.1", Status: RemoveRemoved,
	}}, report.Plugins)
	assert.Equal(t, []string{r.image("acme/bun") + "@^0.1"}, ecosystems(t, dir))
}

// Scenario: "Same image under an id".
func TestRemoveByImageUnderAnID(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.0")
	dir := lockedRepo(t, r, "bun")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"), []byte("platform: { use: \""+pinned(r)+
		"\" }\necosystems:\n  - use: \""+r.image("acme/bun")+"@^0.1\"\n  - id: go-frontend\n    use: \""+
		r.image("acme/go")+"@^0.1\"\n"), 0o644))
	report := removeOne(t, dir, r.image("acme/go"))
	assert.Equal(t, []RemovedPlugin{{
		Requested: r.image("acme/go"), Name: "go-frontend", Use: r.image("acme/go") + "@^0.1", Status: RemoveRemoved,
	}}, report.Plugins)
	assert.Equal(t, []string{r.image("acme/bun") + "@^0.1"}, ecosystems(t, dir))
}

// Scenarios: "One not present", "Asked for twice" & "Script path not present".
func TestRemoveSkipsPluginsNotPresent(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockedRepo(t, r, "go", "bun")
	bun := r.image("acme/bun") + "@^0.1"
	report := removeOne(t, dir, "acme-bun", "npm", r.image("acme/bun"), "./.doup/ecosystems/missing.ts")
	assert.Equal(t, []RemovedPlugin{
		{Requested: "acme-bun", Name: "acme-bun", Use: bun, Entry: bun, Status: RemoveRemoved},
		{Requested: "npm", Name: "npm", Status: RemoveNotPresent},
		{Requested: r.image("acme/bun"), Name: "acme-bun", Use: bun, Entry: bun, Status: RemoveRemoved},
		{Requested: "./.doup/ecosystems/missing.ts", Name: "missing", Status: RemoveNotPresent},
	}, report.Plugins)
	assert.True(t, report.Written)
	assert.Equal(t, []string{r.image("acme/go") + "@^0.1"}, ecosystems(t, dir))
}

// Scenario: "Entry pruned".
func TestRemovePrunesTheLockWithoutReachingARegistry(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/github", "0.1.0")
	r.push(t, "acme/go", "0.1.0")
	r.push(t, "acme/bun", "0.1.0")
	dir := lockRepo(t, r.image("acme/github")+"@^0.1", r.image("acme/go")+"@^0.1", r.image("acme/bun")+"@^0.1")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	before := readLock(t, dir)
	r.requests()

	report := removeOne(t, dir, "acme-bun")
	assert.Zero(t, r.requests(), "no registry is reached")
	assert.Equal(t, LockKept, findLocked(t, report.Lock, "acme-github").Status)
	assert.Equal(t, LockKept, findLocked(t, report.Lock, "acme-go").Status)
	assert.Equal(t, []string{r.image("acme/bun") + "@^0.1"}, refs(report.Lock.Removed))
	after := readLock(t, dir)
	for _, use := range []string{r.image("acme/github") + "@^0.1", r.image("acme/go") + "@^0.1"} {
		ref := (&doupconfig.DoupRepoPlugin{Use: use}).Reference()
		was, _ := before.Find(ref)
		is, ok := after.Find(ref)
		assert.True(t, ok, use)
		assert.Equal(t, was, is, use)
	}
	assert.False(t, locked(t, dir, r.image("acme/bun")+"@^0.1"))
}

// Scenario: "Another plugin not yet locked".
func TestRemoveLocksEveryPluginWithoutAnEntry(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.0")
	dir := lockedRepo(t, r, "bun")
	writeLockConfig(t, dir, pinned(r), r.image("acme/go")+"@^0.1", r.image("acme/bun")+"@^0.1")
	report := removeOne(t, dir, "acme-bun")
	assert.Equal(t, LockAdded, findLocked(t, report.Lock, "acme-go").Status)
	assert.True(t, locked(t, dir, r.image("acme/go")+"@^0.1"))
	assert.False(t, locked(t, dir, r.image("acme/bun")+"@^0.1"))
}

// Scenario: "Another plugin fails to lock".
func TestRemoveWritesNothingWhenAnotherPluginFailsToLock(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.0")
	dir := lockedRepo(t, r, "bun")
	writeLockConfig(t, dir, pinned(r), r.image("acme/go")+"@^9", r.image("acme/bun")+"@^0.1")
	before := files(t, dir)
	_, err := Remove(t.Context(), RemoveOptions{StartDir: dir, Plugins: []string{"acme-bun"}})
	var noMatch *NoMatchingTagError
	require.ErrorAs(t, err, &noMatch)
	assert.Equal(t, "acme-go", noMatch.Plugin)
	assert.Equal(t, "^9", noMatch.Range)
	assert.Equal(t, before, files(t, dir))
}

// Scenario: "Lock write fails after the config is written".
func TestRemoveSaysWhenOnlyTheConfigWasWritten(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a dir the test can't create files in")
	}
	r := newTestRegistry(t)
	dir := lockedRepo(t, r, "go", "bun")
	lockBefore := files(t, dir)[1]
	// The config is written in place, but the lock's temp file can't be created beside it.
	require.NoError(t, os.Chmod(dir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	_, err := Remove(t.Context(), RemoveOptions{StartDir: dir, Plugins: []string{"acme-bun"}})
	var written *ConfigWrittenError
	require.ErrorAs(t, err, &written)
	assert.Equal(t, filepath.Join(dir, "doup.yaml"), written.ConfigPath)
	assert.Equal(t, filepath.Join(dir, "doup.lock"), written.LockPath)
	assert.ErrorIs(t, err, fs.ErrPermission)
	assert.Contains(t, err.Error(), "`doup lock` retries")
	assert.Equal(t, []string{r.image("acme/go") + "@^0.1"}, ecosystems(t, dir))
	assert.Equal(t, lockBefore, files(t, dir)[1])
}

// Cancelling once the lock is resolved still writes nothing.
func TestRemoveCancelledBeforeWritingWritesNothing(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockedRepo(t, r, "go", "bun")
	before := files(t, dir)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := Remove(ctx, RemoveOptions{StartDir: dir, Plugins: []string{"acme-bun"}})
	assert.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, r.requests(), "no registry is reached")
	assert.Equal(t, before, files(t, dir))
}

// Scenario: "Dry run".
func TestRemoveDryRunWritesNothing(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockedRepo(t, r, "go", "bun")
	before := files(t, dir)
	report, err := Remove(t.Context(), RemoveOptions{StartDir: dir, Plugins: []string{"acme-bun"}, DryRun: true})
	require.NoError(t, err)
	assert.Equal(t, before, files(t, dir))
	assert.True(t, report.DryRun)
	assert.False(t, report.Written)
	assert.Equal(t, RemoveRemoved, report.Plugins[0].Status)
	require.NotNil(t, report.Lock)
	assert.False(t, report.Lock.Written)
	assert.Equal(t, []string{r.image("acme/bun") + "@^0.1"}, refs(report.Lock.Removed))
}

// Scenario: "Report".
func TestRemoveReport(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockedRepo(t, r, "go", "bun")
	goLocked, ok := readLock(t, dir).Find((&doupconfig.DoupRepoPlugin{Use: r.image("acme/go") + "@^0.1"}).Reference())
	require.True(t, ok)
	goDigest := goLocked.Digest
	bunLocked, ok := readLock(t, dir).Find((&doupconfig.DoupRepoPlugin{Use: r.image("acme/bun") + "@^0.1"}).Reference())
	require.True(t, ok)
	report := removeOne(t, dir, "acme-bun", "npm")
	assert.Equal(t, &RemoveReport{
		ConfigPath: filepath.Join(dir, "doup.yaml"),
		Plugins: []RemovedPlugin{
			{
				Requested: "acme-bun", Name: "acme-bun", Use: r.image("acme/bun") + "@^0.1",
				Entry: r.image("acme/bun") + "@^0.1", Status: RemoveRemoved,
			},
			{Requested: "npm", Name: "npm", Status: RemoveNotPresent},
		},
		Written: true,
		Lock: &LockReport{
			Path: filepath.Join(dir, "doup.lock"),
			Plugins: []LockedPlugin{
				{
					Name: "acme-go", Use: r.image("acme/go") + "@^0.1", Image: r.image("acme/go"), Tag: "0.1.0",
					Digest: goDigest, Status: LockKept,
				},
			},
			Removed: []LockRemoved{{
				Name: r.image("acme/bun"), Image: r.image("acme/bun"), Requirement: "^0.1", Tag: bunLocked.Tag,
				Digest: bunLocked.Digest,
			}},
			Written: true,
		},
	}, report)
}

// withRules appends rules, as YAML list items, to the repo config at dir.
func withRules(t *testing.T, dir string, rules ...string) {
	t.Helper()
	path := filepath.Join(dir, "doup.yaml")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	text := string(data) + "dependency_rules:\n"
	for _, rule := range rules {
		text += "  - " + rule + "\n"
	}
	require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
}

// Scenario: "Named by a rule".
func TestRemoveAnEcosystemARuleNames(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockedRepo(t, r, "go", "bun")
	withRules(t, dir, "{ match: { ecosystems: [acme-bun] }, group: js }", "{ group: all }",
		"{ match: { ecosystems: [acme-go, acme-bun] }, group: both }")
	err := removeFails(t, r, dir, "acme-bun")
	var named *RuleNamesEcosystemError
	require.ErrorAs(t, err, &named)
	assert.Equal(t, "acme-bun", named.Ecosystem)
	assert.Equal(t, []int{0, 2}, named.Rules)
	assert.Contains(t, err.Error(), `"acme-bun"`)
	assert.Contains(t, err.Error(), "dependency rule 0, 2")
}

// Scenario: "Not named by any rule".
func TestRemoveAnEcosystemNoRuleNames(t *testing.T) {
	r := newTestRegistry(t)
	dir := lockedRepo(t, r, "go", "bun")
	withRules(t, dir, "{ match: { ecosystems: [acme-go] }, group: golang }")
	report := removeOne(t, dir, "acme-bun")
	assert.True(t, report.Written)
	assert.Equal(t, []string{r.image("acme/go") + "@^0.1"}, ecosystems(t, dir))
	config, err := doupconfig.FromFile[doupconfig.DoupRepoConfigFile](filepath.Join(dir, "doup.yaml"))
	require.NoError(t, err)
	assert.Equal(t, []doupconfig.DependencyRule{{
		Match: &doupconfig.DependencyMatch{Ecosystems: []string{"acme-go"}}, Group: "golang",
	}}, config.DependencyRules)
}
