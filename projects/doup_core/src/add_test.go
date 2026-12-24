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

// Scenario: "Script plugin", in "Plugins that can't be added are rejected".
func TestAddAPythonScriptPlugin(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n")
	writeScript(t, dir, ".doup/ecosystems/custom.py")
	err := addFails(t, r, dir, "./.doup/ecosystems/custom.py")
	var unsupported *UnsupportedPluginError
	require.ErrorAs(t, err, &unsupported)
	assert.Contains(t, err.Error(), "Python script plugins are not supported yet")

	// Whether or not the file exists.
	err = addFails(t, r, dir, "./.doup/ecosystems/missing.py")
	require.ErrorAs(t, err, &unsupported)
}

// writeScript writes an empty script at name, a slash separated path in the repo at dir, & returns its path.
func writeScript(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("export {};\n"), 0o644))
	return path
}

// Scenario: "From the repo's root", in "A TypeScript script is added by its path".
func TestAddAScriptFromTheReposRoot(t *testing.T) {
	r := newTestRegistry(t)
	dir := pinnedRepo(t, r)
	writeScript(t, dir, ".doup/ecosystems/apm.ts")
	r.requests()
	report := addOne(t, dir, "./.doup/ecosystems/apm.ts")
	assert.Zero(t, r.requests(), "a script never reaches a registry")
	assert.Equal(t, []AddedPlugin{
		{Requested: "./.doup/ecosystems/apm.ts", Name: "apm", Use: "./.doup/ecosystems/apm.ts", Status: AddAdded},
	}, report.Plugins)
	assert.True(t, report.Written)
	assert.Equal(t, []string{"./.doup/ecosystems/apm.ts"}, ecosystems(t, dir)[1:])
	require.NotNil(t, report.Lock)
	for _, locked := range report.Lock.Plugins {
		assert.NotEqual(t, "apm", locked.Name, "a script is never locked")
	}
	assert.NotContains(t, files(t, dir)[1], "apm")
}

// Scenario: "From a subdirectory", in "A TypeScript script is added by its path".
func TestAddAScriptFromASubdirectory(t *testing.T) {
	r := newTestRegistry(t)
	dir := pinnedRepo(t, r)
	writeScript(t, dir, "tools/apm.ts")
	report := addOne(t, filepath.Join(dir, "tools"), "./tools/apm.ts")
	assert.Equal(t, filepath.Join(dir, "doup.yaml"), report.ConfigPath)
	assert.Equal(t, "./tools/apm.ts", report.Plugins[0].Use)
	assert.Equal(t, []string{"./tools/apm.ts"}, ecosystems(t, dir)[1:])
}

// A script's path is written cleaned, with `/` separators, keeping its leading `./` or `../`.
func TestAddWritesAScriptsPathCleaned(t *testing.T) {
	for requested, want := range map[string]string{
		"./.doup/../.doup/ecosystems/apm.ts": "./.doup/ecosystems/apm.ts",
		"./tools/./apm.ts":                   "./tools/apm.ts",
		"./../x/apm.ts":                      "../x/apm.ts",
		"../x/../x/apm.ts":                   "../x/apm.ts",
		"./apm.ts":                           "./apm.ts",
	} {
		assert.Equal(t, want, cleanScriptUse(requested), requested)
	}

	// A config in a subdir of the repo reaches up into it.
	r := newTestRegistry(t)
	root := pinnedRepo(t, r)
	sub := filepath.Join(root, "sub")
	require.NoError(t, os.Mkdir(sub, 0o755))
	require.NoError(t, os.Rename(filepath.Join(root, "doup.yaml"), filepath.Join(sub, "doup.yaml")))
	writeScript(t, root, "x/apm.ts")
	report := addOne(t, sub, "./../x/./apm.ts")
	assert.Equal(t, "../x/apm.ts", report.Plugins[0].Use)
	assert.Equal(t, []string{"../x/apm.ts"}, ecosystems(t, sub)[1:])
}

// Scenario: "Outside the repository", in "A TypeScript script is added by its path".
func TestAddAScriptOutsideTheRepository(t *testing.T) {
	r := newTestRegistry(t)
	dir := pinnedRepo(t, r)
	outside := writeScript(t, t.TempDir(), "evil.ts")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "tools"), 0o755))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "tools", "link.ts")))
	err := addFails(t, r, dir, "./tools/link.ts")
	var escaped *doupconfig.ScriptOutsideRepoError
	require.ErrorAs(t, err, &escaped)
	assert.Contains(t, err.Error(), "must be inside the repository")
}

// Scenario: "Missing script", in "A TypeScript script is added by its path".
func TestAddAMissingScript(t *testing.T) {
	r := newTestRegistry(t)
	dir := pinnedRepo(t, r)
	err := addFails(t, r, dir, "./.doup/missing.ts")
	var missing *doupconfig.ScriptNotFoundError
	require.ErrorAs(t, err, &missing)
	assert.Contains(t, err.Error(), "./.doup/missing.ts")
	assert.Contains(t, err.Error(), filepath.Join(dir, ".doup", "missing.ts"))
}

// The script is read from the config's dir, not from where adding starts.
func TestAddReadsAScriptFromTheConfigsDir(t *testing.T) {
	r := newTestRegistry(t)
	dir := pinnedRepo(t, r)
	writeScript(t, dir, "tools/tools/apm.ts")
	err := addFails(t, r, filepath.Join(dir, "tools"), "./apm.ts")
	var missing *doupconfig.ScriptNotFoundError
	require.ErrorAs(t, err, &missing)
	assert.Equal(t, filepath.Join(dir, "apm.ts"), missing.Path)
}

// nameTaken expects err to say name is taken, & to add it by hand with an `id`.
func nameTaken(t *testing.T, err error, name, how string) {
	t.Helper()
	var unsupported *UnsupportedPluginError
	require.ErrorAs(t, err, &unsupported)
	assert.Contains(t, err.Error(), `its name, "`+name+`", is `+how)
	assert.Contains(t, err.Error(), "by hand with an `id`")
}

// Scenario: "Script named like another ecosystem".
func TestAddAScriptNamedLikeAnotherEcosystem(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n")
	writeScript(t, dir, "tools/go.ts")
	nameTaken(t, addFails(t, r, dir, "./tools/go.ts"), "go", "already the name of an ecosystem")

	// An ecosystem named by its id counts too.
	dir = addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - id: go\n    use: bun@^0.1\n")
	writeScript(t, dir, "tools/go.ts")
	nameTaken(t, addFails(t, r, dir, "./tools/go.ts"), "go", "already the name of an ecosystem")
}

// Scenario: "Another script of the same name".
func TestAddAnotherScriptOfTheSameName(t *testing.T) {
	r := newTestRegistry(t)
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	writeScript(t, dir, "a/apm.ts")
	writeScript(t, dir, "b/apm.ts")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"),
		[]byte("platform: { use: github@^0.1 }\necosystems:\n  - use: ./a/apm.ts\n"), 0o644))
	nameTaken(t, addFails(t, r, dir, "./b/apm.ts"), "apm", "already the name of an ecosystem")

	// Even when an ecosystem under an id is that same script: the name rule comes first.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"), []byte("platform: { use: github@^0.1 }\n"+
		"ecosystems:\n  - use: ./a/apm.ts\n  - id: custom\n    use: ./b/apm.ts\n"), 0o644))
	nameTaken(t, addFails(t, r, dir, "./b/apm.ts"), "apm", "already the name of an ecosystem")
}

// Scenario: "Image named like a script ecosystem".
func TestAddAnImageNamedLikeAScriptEcosystem(t *testing.T) {
	r := newTestRegistry(t)
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	writeScript(t, dir, "tools/go.ts")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"),
		[]byte("platform: { use: github@^0.1 }\necosystems:\n  - use: ./tools/go.ts\n"), 0o644))
	nameTaken(t, addFails(t, r, dir, "go"), "go", "already the name of an ecosystem")
	nameTaken(t, addFails(t, r, dir, "go@^0.2"), "go", "already the name of an ecosystem")
}

// addScriptRepo is a repo with the scripts given, whose pinned config's only ecosystem is ecosystem.
func addScriptRepo(t *testing.T, r *testRegistry, ecosystem string, scripts ...string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	for _, script := range scripts {
		writeScript(t, dir, script)
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"), []byte("platform: { use: \""+pinned(r)+
		"\" }\necosystems:\n"+ecosystem), 0o644))
	return dir
}

// Scenario: "Same script under another spelling".
func TestAddTheSameScriptUnderAnotherSpelling(t *testing.T) {
	r := newTestRegistry(t)
	dir := addScriptRepo(t, r, "  - use: ./.doup/ecosystems/apm.ts\n", ".doup/ecosystems/apm.ts")
	report := addUnchanged(t, r, dir, "./.doup/../.doup/ecosystems/apm.ts")
	assert.Equal(t, []AddedPlugin{{
		Requested: "./.doup/../.doup/ecosystems/apm.ts", Name: "apm", Use: "./.doup/ecosystems/apm.ts",
		Status: AddPresent,
	}}, report.Plugins)
}

// Scenario: "Same script", in "A plugin already present is left alone".
func TestAddTheSameScriptUnderAnID(t *testing.T) {
	r := newTestRegistry(t)
	dir := addScriptRepo(t, r, "  - id: custom\n    use: ./.doup/ecosystems/apm.ts\n", ".doup/ecosystems/apm.ts")
	report := addUnchanged(t, r, dir, "./.doup/../.doup/ecosystems/apm.ts")
	assert.Equal(t, []AddedPlugin{{
		Requested: "./.doup/../.doup/ecosystems/apm.ts", Name: "custom", Use: "./.doup/ecosystems/apm.ts",
		Status: AddPresent,
	}}, report.Plugins)

	// The same file through a symlink is the same script too.
	require.NoError(t, os.Symlink(filepath.Join(dir, ".doup", "ecosystems", "apm.ts"), filepath.Join(dir, "alias.ts")))
	report = addUnchanged(t, r, dir, "./alias.ts")
	assert.Equal(t, AddPresent, report.Plugins[0].Status)
	assert.Equal(t, "custom", report.Plugins[0].Name)
}

// Scenario: "Same script twice in one request".
func TestAddTheSameScriptTwiceInOneRequest(t *testing.T) {
	r := newTestRegistry(t)
	dir := pinnedRepo(t, r)
	writeScript(t, dir, ".doup/ecosystems/apm.ts")
	report := addOne(t, dir, "./.doup/ecosystems/apm.ts", "./.doup/../.doup/ecosystems/apm.ts")
	assert.Equal(t, []AddedPlugin{
		{Requested: "./.doup/ecosystems/apm.ts", Name: "apm", Use: "./.doup/ecosystems/apm.ts", Status: AddAdded},
		{
			Requested: "./.doup/../.doup/ecosystems/apm.ts", Name: "apm", Use: "./.doup/ecosystems/apm.ts",
			Status: AddPresent,
		},
	}, report.Plugins)
	assert.Equal(t, []string{"./.doup/ecosystems/apm.ts"}, ecosystems(t, dir)[1:])
}

// Scenario: "Script & image of one name in one request".
func TestAddAScriptAndAnImageOfOneNameInOneRequest(t *testing.T) {
	r := newTestRegistry(t)
	dir := pinnedRepo(t, r)
	writeScript(t, dir, "tools/go.ts")
	writeScript(t, dir, "other/go.ts")
	for _, plugins := range [][]string{
		{"go", "./tools/go.ts"},
		{"./tools/go.ts", "go"},
		{"./tools/go.ts", "./other/go.ts"},
	} {
		err := addFails(t, r, dir, plugins...)
		nameTaken(t, err, "go", "asked for twice")
		assert.Contains(t, err.Error(), `by "`+plugins[0]+`" & "`+plugins[1]+`"`)
	}
}

// A script with the platform's name is rejected as any plugin with it is.
func TestAddAScriptWithThePlatformsName(t *testing.T) {
	r := newTestRegistry(t)
	dir := addRepo(t, "platform: { use: github@^0.1 }\necosystems:\n  - use: go@^0.1\n")
	writeScript(t, dir, "tools/github.ts")
	err := addFails(t, r, dir, "./tools/github.ts")
	assert.Contains(t, err.Error(), `"github", is the platform's`)
}

// A script & an image are added together, only the image being pinned & locked.
func TestAddAScriptAndAnImage(t *testing.T) {
	r := newTestRegistry(t)
	digest := r.push(t, "acme/bun", "0.1.3")
	dir := pinnedRepo(t, r)
	writeScript(t, dir, "tools/apm.ts")
	report := addOne(t, dir, "./tools/apm.ts", r.image("acme/bun"))
	assert.Equal(t, []string{"./tools/apm.ts", r.image("acme/bun") + "@^0.1.3"}, ecosystems(t, dir)[1:])
	assert.Equal(t, []LockedPlugin{
		{
			Name: "acme-bun", Use: r.image("acme/bun") + "@^0.1.3", Image: r.image("acme/bun"), Tag: "0.1.3",
			Digest: digest, Status: LockAdded,
		},
	}, report.Lock.Plugins)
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
