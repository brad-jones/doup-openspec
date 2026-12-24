package src

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// addRepo is a repo whose doup.yaml is config, & returns its root.
func addRepo(t *testing.T, config string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"), []byte(config), 0o644))
	return dir
}

// files are the contents of the repo's doup.yaml & doup.lock, empty when missing.
func files(t *testing.T, dir string) [2]string {
	t.Helper()
	var out [2]string
	for i, name := range []string{"doup.yaml", "doup.lock"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if !os.IsNotExist(err) {
			require.NoError(t, err)
		}
		out[i] = string(data)
	}
	return out
}

// requests is how many requests reached the registry, & forgets them.
func (r *testRegistry) requests() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(r.paths)
	r.paths = nil
	return n
}

// addFails adds plugins to the repo at dir, expecting it to fail without reaching r or changing either file.
func addFails(t *testing.T, r *testRegistry, dir string, plugins ...string) error {
	t.Helper()
	r.requests()
	before := files(t, dir)
	_, err := Add(t.Context(), AddOptions{StartDir: dir, Plugins: plugins})
	require.Error(t, err)
	assert.Zero(t, r.requests(), "no registry is reached")
	assert.Equal(t, before, files(t, dir))
	return err
}

// addUnchanged adds plugins to the repo at dir, expecting every one to be present, so nothing is resolved or written.
func addUnchanged(t *testing.T, r *testRegistry, dir string, plugins ...string) *AddReport {
	t.Helper()
	r.requests()
	before := files(t, dir)
	report, err := Add(t.Context(), AddOptions{StartDir: dir, Plugins: plugins})
	require.NoError(t, err)
	assert.Zero(t, r.requests(), "no registry is reached")
	assert.Equal(t, before, files(t, dir))
	assert.False(t, report.Written)
	assert.Nil(t, report.Lock)
	return report
}

const officialGo = "ghcr.io/brad-jones/doup-openspec/ecosystem-go"

// Scenario: "From a subdirectory".
func TestAddFromASubdirectory(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.0")
	dir := pinnedRepo(t, r)
	src := filepath.Join(dir, "src")
	require.NoError(t, os.Mkdir(src, 0o755))
	report := addOne(t, src, r.image("acme/bun"))
	assert.Equal(t, filepath.Join(dir, "doup.yaml"), report.ConfigPath)
	assert.Equal(t, filepath.Join(dir, "doup.lock"), report.Lock.Path)
	pin := r.image("acme/bun") + "@^0.1.0"
	assert.Equal(t, []string{pin}, ecosystems(t, dir)[1:])
	_, ok := readLock(t, dir).Find((&doupconfig.DoupRepoPlugin{Use: pin}).Reference())
	assert.True(t, ok)
	assert.NoFileExists(t, filepath.Join(src, "doup.yaml"))
	assert.NoFileExists(t, filepath.Join(src, "doup.lock"))
}

// Scenario: "No config".
func TestAddWithoutAConfig(t *testing.T) {
	r := newTestRegistry(t)
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	err := addFails(t, r, dir, "go")
	var noConfig *NoConfigError
	require.ErrorAs(t, err, &noConfig)
	assert.NoFileExists(t, filepath.Join(dir, "doup.yaml"))
}

// Scenario: "Short name".
func TestAddAShortName(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: "+officialGo+":1.2.3\n")
	report := addUnchanged(t, r, dir, "go")
	assert.Equal(t, []AddedPlugin{
		{Requested: "go", Name: "go", Use: officialGo + ":1.2.3", Status: AddPresent},
	}, report.Plugins)
}

// Scenario: "Invalid reference".
func TestAddAnInvalidReference(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.0")
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n")
	err := addFails(t, r, dir, r.image("acme/bun"), "ghcr.io/acme/foo:^1")
	var refErr *doupconfig.InvalidPluginRefError
	require.ErrorAs(t, err, &refErr)
	assert.Contains(t, refErr.Reason, "a version range must follow `@`")
}

// Scenario: "Script plugin".
func TestAddAScriptPlugin(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n")
	err := addFails(t, r, dir, "./.doup/ecosystems/apm.ts")
	var unsupported *UnsupportedPluginError
	require.ErrorAs(t, err, &unsupported)
	assert.Contains(t, err.Error(), "script plugins are not supported yet")
	assert.Contains(t, err.Error(), "by hand")
}

// Scenario: "Official platform plugin".
func TestAddAnOfficialPlatformPlugin(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n")
	err := addFails(t, r, dir, "ghcr.io/brad-jones/doup-openspec/platform-github")
	var unsupported *UnsupportedPluginError
	require.ErrorAs(t, err, &unsupported)
	assert.Contains(t, err.Error(), "only ecosystem plugins can be added")
}

// Scenario: "Name of the platform".
func TestAddAPluginWithThePlatformsName(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n")
	err := addFails(t, r, dir, "github")
	var unsupported *UnsupportedPluginError
	require.ErrorAs(t, err, &unsupported)
	assert.Contains(t, err.Error(), `"github", is the platform's`)
	assert.Contains(t, err.Error(), "`id`")
}

// Scenario: "Same name".
func TestAddAPluginWithTheSameName(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n")
	report := addUnchanged(t, r, dir, "go@^0.2")
	assert.Equal(t, []AddedPlugin{
		{Requested: "go@^0.2", Name: "go", Use: "go@^0.1", Status: AddPresent},
	}, report.Plugins)
}

// Scenario: "Same image under an id".
func TestAddAPluginWithTheSameImageUnderAnID(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - id: go-frontend\n    use: go@^0.1\n")
	report := addUnchanged(t, r, dir, "go")
	assert.Equal(t, []AddedPlugin{
		{Requested: "go", Name: "go-frontend", Use: "go@^0.1", Status: AddPresent},
	}, report.Plugins)
}

// Scenario: "All present".
func TestAddWhenEveryPluginIsPresent(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n")
	report := addUnchanged(t, r, dir, "go", officialGo)
	assert.Len(t, report.Plugins, 2)
	for _, plugin := range report.Plugins {
		assert.Equal(t, AddPresent, plugin.Status)
	}
}

// pinnedRepo is a repo whose platform & only ecosystem are pinned to digests, so neither is ever locked or reached.
func pinnedRepo(t *testing.T, r *testRegistry) string {
	t.Helper()
	return addRepo(t, "platform: { use: \""+pinned(r)+"\" }\necosystems:\n  - use: \""+
		r.image("acme/placeholder")+"@"+digestA+"\"\n")
}

// ecosystems are the `use` of every ecosystem in the repo's doup.yaml, as written.
func ecosystems(t *testing.T, dir string) []string {
	t.Helper()
	config, err := doupconfig.FromFile[doupconfig.DoupRepoConfigFile](filepath.Join(dir, "doup.yaml"))
	require.NoError(t, err, "the saved config reloads")
	var uses []string
	for _, plugin := range config.Ecosystems {
		uses = append(uses, plugin.Use)
	}
	return uses
}

// addOne adds plugins to the repo at dir, expecting success, & returns the report.
func addOne(t *testing.T, dir string, plugins ...string) *AddReport {
	t.Helper()
	report, err := Add(t.Context(), AddOptions{StartDir: dir, Plugins: plugins})
	require.NoError(t, err)
	return report
}

// Scenario: "Short name pinned". A short name is always on ghcr.io, so an image of the test registry stands in.
func TestAddPinsAPluginWithoutAVersionToItsHighestRelease(t *testing.T) {
	r := newTestRegistry(t)
	for _, tag := range []string{"0.1.6", "0.1.7", "0.2.0-beta.1", "latest", "v9.0.0"} {
		r.push(t, "acme/go", tag)
	}
	dir := pinnedRepo(t, r)
	report := addOne(t, dir, r.image("acme/go"))
	assert.Equal(t, r.image("acme/go")+"@^0.1.7", report.Plugins[0].Use)
	assert.Equal(t, AddAdded, report.Plugins[0].Status)
	assert.False(t, report.Plugins[0].NoVersionTags)
	assert.Equal(t, r.image("acme/go")+"@^0.1.7", ecosystems(t, dir)[1])
}

// Scenario: "Third-party image pinned".
func TestAddPinsAThirdPartyImage(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/doup-foo", "1.0.0")
	r.push(t, "acme/doup-foo", "1.2.0")
	dir := pinnedRepo(t, r)
	addOne(t, dir, r.image("acme/doup-foo"))
	assert.Equal(t, r.image("acme/doup-foo")+"@^1.2.0", ecosystems(t, dir)[1])
}

// Scenario: "Only latest".
func TestAddAnImageWithoutVersionsAsLatest(t *testing.T) {
	r := newTestRegistry(t)
	digest := r.push(t, "acme/doup-foo", "latest")
	dir := pinnedRepo(t, r)
	report := addOne(t, dir, r.image("acme/doup-foo"))
	assert.Equal(t, r.image("acme/doup-foo"), report.Plugins[0].Use)
	assert.True(t, report.Plugins[0].NoVersionTags)
	assert.Equal(t, r.image("acme/doup-foo"), ecosystems(t, dir)[1])
	locked := findLocked(t, report.Lock, "acme-doup-foo")
	assert.Equal(t, "latest", locked.Tag)
	assert.Equal(t, digest, locked.Digest)
}

// Scenarios: "Range" & "Exact tag".
func TestAddAPluginWithAVersionAsGiven(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.2.0")
	r.push(t, "acme/doup-foo", "1.0.0")
	r.push(t, "acme/doup-foo", "1.1.0")
	dir := pinnedRepo(t, r)
	report := addOne(t, dir, r.image("acme/go")+"@^0.2", r.image("acme/doup-foo")+":1.0.0")
	assert.Equal(t, r.image("acme/go")+"@^0.2", report.Plugins[0].Use)
	assert.Equal(t, r.image("acme/doup-foo")+":1.0.0", report.Plugins[1].Use)
	assert.Equal(t, []string{r.image("acme/go") + "@^0.2", r.image("acme/doup-foo") + ":1.0.0"}, ecosystems(t, dir)[1:])
}

// Scenario: "Asked for twice".
func TestAddAPluginAskedForTwice(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.3")
	dir := pinnedRepo(t, r)
	report := addOne(t, dir, r.image("acme/bun"), r.image("acme/bun")+"@^0.1", r.image("acme/bun"))
	pin := r.image("acme/bun") + "@^0.1.3"
	assert.Equal(t, []AddedPlugin{
		{Requested: r.image("acme/bun"), Name: "acme-bun", Use: pin, Status: AddAdded},
		{Requested: r.image("acme/bun") + "@^0.1", Name: "acme-bun", Use: pin, Status: AddPresent},
		{Requested: r.image("acme/bun"), Name: "acme-bun", Use: pin, Status: AddPresent},
	}, report.Plugins)
	assert.Equal(t, []string{pin}, ecosystems(t, dir)[1:])
}

// Scenario: "Comments kept".
func TestAddKeepsTheConfigsComments(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.0")
	r.push(t, "acme/bun", "0.1.0")
	dir := addRepo(t, "# Comments are kept.\nplatform: { use: \""+pinned(r)+"\" }\n\necosystems:\n  # Go\n  - use: \""+
		r.image("acme/go")+"@^0.1\"\n")
	report := addOne(t, dir, r.image("acme/bun")+"@^0.1")
	assert.True(t, report.Written)
	config := files(t, dir)[0]
	assert.Contains(t, config, "# Comments are kept.")
	assert.Contains(t, config, "# Go")
	assert.Equal(t, []string{r.image("acme/go") + "@^0.1", r.image("acme/bun") + "@^0.1"}, ecosystems(t, dir))
}

// Scenario: "Env override ignored".
func TestAddIgnoresEnvOverrides(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.0")
	r.push(t, "acme/bun", "0.1.0")
	dir := pinnedRepo(t, r)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"), []byte("platform: { use: \""+pinned(r)+
		"\" }\necosystems:\n  - use: \""+r.image("acme/go")+"@^0.1\"\n"), 0o644))
	t.Setenv("DOUP_REPO_ECOSYSTEMS__0__USE", r.image("acme/go")+"@^0.2")

	report := addOne(t, dir, r.image("acme/bun")+"@^0.1")
	assert.Equal(t, r.image("acme/go")+"@^0.1", ecosystems(t, dir)[0])
	assert.Equal(t, "0.1.0", findLocked(t, report.Lock, "acme-go").Tag)
}

// Scenario: "Added & kept".
func TestAddKeepsWhatIsAlreadyLocked(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/github", "0.1.0")
	goDigest := r.push(t, "acme/go", "0.1.0")
	r.push(t, "acme/bun", "0.1.3")
	dir := addRepo(t, "platform: { use: \""+r.image("acme/github")+"@^0.1\" }\necosystems:\n  - use: \""+
		r.image("acme/go")+"@^0.1\"\n")
	_, err := Lock(t.Context(), LockOptions{StartDir: dir})
	require.NoError(t, err)
	r.push(t, "acme/go", "0.1.1")
	r.requests()

	report := addOne(t, dir, r.image("acme/bun"))
	r.mu.Lock()
	for _, path := range r.paths {
		assert.NotContains(t, path, "/acme/github/", "locked plugins don't reach their registry")
		assert.NotContains(t, path, "/acme/go/", "locked plugins don't reach their registry")
	}
	r.mu.Unlock()
	assert.Equal(t, LockKept, findLocked(t, report.Lock, "acme-github").Status)
	kept := findLocked(t, report.Lock, "acme-go")
	assert.Equal(t, LockKept, kept.Status)
	assert.Equal(t, "0.1.0", kept.Tag)
	assert.Equal(t, goDigest, kept.Digest)
	bun := findLocked(t, report.Lock, "acme-bun")
	assert.Equal(t, LockAdded, bun.Status)
	assert.Equal(t, "0.1.3", bun.Tag)
	_, ok := readLock(t, dir).Find((&doupconfig.DoupRepoPlugin{Use: r.image("acme/bun") + "@^0.1.3"}).Reference())
	assert.True(t, ok)
}

// Scenario: "Another plugin not yet locked".
func TestAddLocksEveryPluginWithoutAnEntry(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.0")
	r.push(t, "acme/bun", "0.1.0")
	dir := addRepo(t, "platform: { use: \""+pinned(r)+"\" }\necosystems:\n  - use: \""+r.image("acme/go")+"@^0.1\"\n")
	report := addOne(t, dir, r.image("acme/bun"))
	assert.Equal(t, LockAdded, findLocked(t, report.Lock, "acme-go").Status)
	assert.Equal(t, LockAdded, findLocked(t, report.Lock, "acme-bun").Status)
	assert.True(t, report.Lock.Written)
	lock := readLock(t, dir)
	for _, use := range ecosystems(t, dir) {
		_, ok := lock.Find((&doupconfig.DoupRepoPlugin{Use: use}).Reference())
		assert.True(t, ok, use)
	}
}

// Scenario: "One plugin fails".
func TestAddWritesNothingWhenAPluginFails(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.0")
	dir := pinnedRepo(t, r)
	before := files(t, dir)
	r.fail = "acme/does-not-exist"
	_, err := Add(t.Context(), AddOptions{StartDir: dir, Plugins: []string{
		r.image("acme/bun"), r.image("acme/does-not-exist"),
	}})
	var lockErr *PluginLockError
	require.ErrorAs(t, err, &lockErr)
	assert.Equal(t, "acme-does-not-exist", lockErr.Plugin)
	assert.Equal(t, before, files(t, dir))
}

// Scenario: "Another plugin fails to lock".
func TestAddWritesNothingWhenAnotherPluginFailsToLock(t *testing.T) {
	r := newTestRegistry(t)
	r.push(t, "acme/go", "0.1.0")
	r.push(t, "acme/bun", "0.1.0")
	dir := addRepo(t, "platform: { use: \""+pinned(r)+"\" }\necosystems:\n  - use: \""+r.image("acme/go")+"@^9\"\n")
	before := files(t, dir)
	_, err := Add(t.Context(), AddOptions{StartDir: dir, Plugins: []string{r.image("acme/bun")}})
	var noMatch *NoMatchingTagError
	require.ErrorAs(t, err, &noMatch)
	assert.Equal(t, "acme-go", noMatch.Plugin)
	assert.Equal(t, "^9", noMatch.Range)
	assert.Equal(t, before, files(t, dir))
}

// Scenario: "Dry run".
func TestAddDryRunWritesNothing(t *testing.T) {
	r := newTestRegistry(t)
	digest := r.push(t, "acme/bun", "0.1.3")
	dir := pinnedRepo(t, r)
	before := files(t, dir)
	report, err := Add(t.Context(), AddOptions{StartDir: dir, Plugins: []string{r.image("acme/bun")}, DryRun: true})
	require.NoError(t, err)
	assert.Equal(t, before, files(t, dir))
	assert.True(t, report.DryRun)
	assert.False(t, report.Written)
	assert.Equal(t, r.image("acme/bun")+"@^0.1.3", report.Plugins[0].Use)
	assert.Equal(t, AddAdded, report.Plugins[0].Status)
	require.NotNil(t, report.Lock)
	assert.False(t, report.Lock.Written)
	assert.Equal(t, digest, findLocked(t, report.Lock, "acme-bun").Digest)
}

// Writing the config but then failing to write its lock says so, & that `doup lock` finishes the job.
func TestAddSaysWhenOnlyTheConfigWasWritten(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a dir the test can't create files in")
	}
	r := newTestRegistry(t)
	r.push(t, "acme/bun", "0.1.0")
	dir := pinnedRepo(t, r)
	// The config is written in place, but the lock's temp file can't be created beside it.
	require.NoError(t, os.Chmod(dir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	_, err := Add(t.Context(), AddOptions{StartDir: dir, Plugins: []string{r.image("acme/bun")}})
	var written *ConfigWrittenError
	require.ErrorAs(t, err, &written)
	assert.Equal(t, filepath.Join(dir, "doup.yaml"), written.ConfigPath)
	assert.Equal(t, filepath.Join(dir, "doup.lock"), written.LockPath)
	assert.ErrorIs(t, err, fs.ErrPermission)
	assert.Contains(t, err.Error(), "`doup lock` retries")
	assert.Equal(t, []string{r.image("acme/bun") + "@^0.1.0"}, ecosystems(t, dir)[1:])
	assert.NoFileExists(t, filepath.Join(dir, "doup.lock"))
}

// Scenario: "Report".
func TestAddReport(t *testing.T) {
	r := newTestRegistry(t)
	goDigest := r.push(t, "acme/go", "0.1.0")
	bunDigest := r.push(t, "acme/bun", "0.1.3")
	dir := addRepo(t, "platform: { use: \""+pinned(r)+"\" }\necosystems:\n  - use: \""+r.image("acme/go")+"@^0.1\"\n")
	report := addOne(t, dir, r.image("acme/bun"), r.image("acme/go"))
	assert.Equal(t, &AddReport{
		ConfigPath: filepath.Join(dir, "doup.yaml"),
		Plugins: []AddedPlugin{
			{Requested: r.image("acme/bun"), Name: "acme-bun", Use: r.image("acme/bun") + "@^0.1.3", Status: AddAdded},
			{Requested: r.image("acme/go"), Name: "acme-go", Use: r.image("acme/go") + "@^0.1", Status: AddPresent},
		},
		Written: true,
		Lock: &LockReport{
			Path: filepath.Join(dir, "doup.lock"),
			Plugins: []LockedPlugin{
				{
					Name: "acme-go", Use: r.image("acme/go") + "@^0.1", Image: r.image("acme/go"), Tag: "0.1.0",
					Digest: goDigest, Status: LockAdded,
				},
				{
					Name: "acme-bun", Use: r.image("acme/bun") + "@^0.1.3", Image: r.image("acme/bun"), Tag: "0.1.3",
					Digest: bunDigest, Status: LockAdded,
				},
			},
			Written: true,
		},
	}, report)
}

// Add without plugins fails before looking for a config.
func TestAddWithoutPlugins(t *testing.T) {
	_, err := Add(t.Context(), AddOptions{StartDir: t.TempDir()})
	assert.ErrorIs(t, err, ErrNoPluginsToAdd)
}
