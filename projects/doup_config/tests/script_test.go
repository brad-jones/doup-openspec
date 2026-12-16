package tests

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repoDir makes a dir that looks like a clone, so searching for the repo config stops there.
func repoDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	mkdir(t, dir, ".git")
	return dir
}

func loadRepo(t *testing.T, dir string) (*doupconfig.Loaded[repo], error) {
	t.Helper()
	return doupconfig.Load[repo](doupconfig.WithStartDir(dir), doupconfig.WithEnviron(nil))
}

func repoWithScript(use string) string {
	return "platform: { use: github }\necosystems: [{ use: '" + use + "' }]\n"
}

func TestScriptPluginsAreResolvedRelativeToTheConfig(t *testing.T) {
	dir := repoDir(t)
	ts := write(t, dir, ".doup/ecosystems/apm.ts", "")
	py := write(t, dir, ".doup/ecosystems/custom.py", "")
	write(t, dir, "doup.yaml", "platform: { use: github }\n"+
		"ecosystems: [{ use: ./.doup/ecosystems/apm.ts }, { use: ./.doup/ecosystems/custom.py }]\n")

	loaded, err := loadRepo(t, dir)
	require.NoError(t, err)
	for _, config := range []*repo{loaded.File, loaded.Merged} {
		script := config.Ecosystems[0].Reference().Script
		require.NotNil(t, script)
		assert.Equal(t, ts, script.Path, "the path is absolute")
		assert.Equal(t, doupconfig.LanguageTypeScript, script.Language)
		assert.Equal(t, "apm", config.Ecosystems[0].Name())

		script = config.Ecosystems[1].Reference().Script
		assert.Equal(t, py, script.Path)
		assert.Equal(t, doupconfig.LanguagePython, script.Language)
	}
}

func TestScriptPluginsInASubdirOfTheRepoMayReachUpIntoIt(t *testing.T) {
	dir := repoDir(t)
	script := write(t, dir, "scripts/a.mjs", "")
	write(t, dir, "sub/doup.yaml", repoWithScript("../scripts/a.mjs"))

	loaded, err := loadRepo(t, filepath.Join(dir, "sub"))
	require.NoError(t, err)
	assert.Equal(t, script, loaded.Merged.Ecosystems[0].Reference().Script.Path)
}

func TestScriptPluginsAreResolvedFromTheStartDirWithoutAFile(t *testing.T) {
	dir := repoDir(t)
	script := write(t, dir, "a.ts", "")
	loaded, err := doupconfig.Load[repo](
		doupconfig.WithStartDir(dir),
		doupconfig.WithEnviron(env(
			"DOUP_REPO_PLATFORM__USE", "github", "DOUP_REPO_ECOSYSTEMS__0__USE", "./a.ts")),
	)
	require.NoError(t, err)
	assert.Nil(t, loaded.File)
	assert.Equal(t, script, loaded.Merged.Ecosystems[0].Reference().Script.Path)
}

func TestMissingScriptsNameThePath(t *testing.T) {
	dir := repoDir(t)
	write(t, dir, "doup.yaml", repoWithScript("./.doup/missing.ts"))
	mkdir(t, dir, "adir.ts")

	_, err := loadRepo(t, dir)
	var missing *doupconfig.ScriptNotFoundError
	require.ErrorAs(t, err, &missing)
	assert.Equal(t, "./.doup/missing.ts", missing.Use)
	assert.Equal(t, filepath.Join(dir, ".doup", "missing.ts"), missing.Path)
	assert.Contains(t, err.Error(), strconv.Quote(filepath.Join(dir, ".doup", "missing.ts")))

	write(t, dir, "doup.yaml", repoWithScript("./adir.ts"))
	_, err = loadRepo(t, dir)
	assert.ErrorAs(t, err, &missing, "a directory is not a script")
}

func TestScriptsOutsideTheRepoAreRejected(t *testing.T) {
	dir := repoDir(t)
	outside := t.TempDir()
	write(t, outside, "evil.py", "")
	write(t, dir, "sub/doup.yaml", repoWithScript("../../etc/passwd.py"))

	var escaped *doupconfig.ScriptOutsideRepoError
	_, err := loadRepo(t, filepath.Join(dir, "sub"))
	require.ErrorAs(t, err, &escaped)
	assert.Equal(t, "../../etc/passwd.py", escaped.Use)
	assert.Contains(t, err.Error(), "inside the repository")

	// A real file outside the repo, reached with `../`.
	rel, err := filepath.Rel(dir, filepath.Join(outside, "evil.py"))
	require.NoError(t, err)
	write(t, dir, "doup.yaml", repoWithScript(filepath.ToSlash("./"+rel)))
	_, err = loadRepo(t, dir)
	assert.ErrorAs(t, err, &escaped)

	// A symlink in the repo that points outside it.
	require.NoError(t, os.Symlink(filepath.Join(outside, "evil.py"), filepath.Join(dir, "link.py")))
	write(t, dir, "doup.yaml", repoWithScript("./link.py"))
	_, err = loadRepo(t, dir)
	assert.ErrorAs(t, err, &escaped)

	// As is a symlinked dir.
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "linked")))
	write(t, dir, "doup.yaml", repoWithScript("./linked/evil.py"))
	_, err = loadRepo(t, dir)
	assert.ErrorAs(t, err, &escaped)
}

func TestSymlinksInsideTheRepoAreFollowed(t *testing.T) {
	dir := repoDir(t)
	target := write(t, dir, "real/plugin.ts", "")
	require.NoError(t, os.Symlink(filepath.Join(dir, "real", "plugin.ts"), filepath.Join(dir, "alias.ts")))
	write(t, dir, "doup.yaml", repoWithScript("./alias.ts"))

	loaded, err := loadRepo(t, dir)
	require.NoError(t, err)
	assert.Equal(t, target, loaded.Merged.Ecosystems[0].Reference().Script.Path, "it is the real path")
	assert.Equal(t, "alias", loaded.Merged.Ecosystems[0].Name())
}

func TestUnsupportedScriptLanguagesAreRejected(t *testing.T) {
	dir := repoDir(t)
	write(t, dir, "plugin.rb", "")
	write(t, dir, "doup.yaml", repoWithScript("./plugin.rb"))
	_, err := loadRepo(t, dir)
	var unsupported *doupconfig.UnsupportedScriptError
	require.ErrorAs(t, err, &unsupported)
	assert.Equal(t, ".rb", unsupported.Ext)
	assert.Contains(t, err.Error(), `".rb" scripts`)
}

func TestWithoutAGitDirTheConfigDirIsTheRepoRoot(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	write(t, dir, "a/plugin.ts", "")
	write(t, dir, "doup.yaml", repoWithScript("./a/plugin.ts"))
	_, err = loadRepo(t, dir)
	require.NoError(t, err)

	write(t, dir, "doup.yaml", repoWithScript("../plugin.ts"))
	_, err = loadRepo(t, dir)
	var escaped *doupconfig.ScriptOutsideRepoError
	assert.ErrorAs(t, err, &escaped)
}
