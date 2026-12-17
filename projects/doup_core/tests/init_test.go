package tests

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

// initRepo is a working tree with a commit of files (path to contents), & origin as its `origin` unless empty.
func initRepo(t *testing.T, origin string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	git(t, root, "init", "-q", "-b", "main")
	for path, contents := range files {
		full := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(contents), 0o644))
	}
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "init")
	if origin != "" {
		git(t, root, "remote", "add", "origin", origin)
	}
	return root
}

func sameDir(t *testing.T, want, got string) {
	t.Helper()
	wantReal, err := filepath.EvalSymlinks(want)
	require.NoError(t, err)
	gotReal, err := filepath.EvalSymlinks(got)
	require.NoError(t, err)
	assert.Equal(t, wantReal, gotReal)
}

// Scenario: "From a subdirectory".
func TestDiscoverInitFromASubdirectory(t *testing.T) {
	root := initRepo(t, "https://github.com/acme/app", map[string]string{"src/main.go": "package main\n"})
	discovery, err := doupcore.DiscoverInit(context.Background(), filepath.Join(root, "src"))
	require.NoError(t, err)
	sameDir(t, root, discovery.Root)
	assert.Equal(t, "https://github.com/acme/app", discovery.Origin)
	assert.Equal(t, &doupgit.RemoteLocation{Host: "github.com", Path: "acme/app"}, discovery.Location)
	require.NotNil(t, discovery.Platform)
	assert.Equal(t, "github", discovery.Platform.Name)
	assert.Empty(t, discovery.ExistingConfig)
	assert.Empty(t, discovery.Ecosystems)
}

// Scenario: "Password removed".
func TestDiscoverInitRemovesTheOriginsPassword(t *testing.T) {
	root := initRepo(t, "https://user:secret@git.example.com/a/b", nil)
	discovery, err := doupcore.DiscoverInit(context.Background(), root)
	require.NoError(t, err)
	assert.Equal(t, "https://user@git.example.com/a/b", discovery.Origin)
	assert.Equal(t, &doupgit.RemoteLocation{Host: "git.example.com", Path: "a/b"}, discovery.Location)
	assert.Nil(t, discovery.Platform)
}

// Scenario: "No origin".
func TestDiscoverInitWithoutAnOrigin(t *testing.T) {
	root := initRepo(t, "", map[string]string{"go.mod": "module a\n"})
	discovery, err := doupcore.DiscoverInit(context.Background(), filepath.Join(root))
	require.NoError(t, err)
	sameDir(t, root, discovery.Root)
	assert.Empty(t, discovery.Origin)
	assert.Nil(t, discovery.Location)
	assert.Nil(t, discovery.Platform)
	require.Len(t, discovery.Ecosystems, 1)
	assert.Equal(t, []string{"go.mod"}, discovery.Ecosystems[0].Manifests)
}

// Scenario: "Not a repo".
func TestDiscoverInitOutsideAWorkingTree(t *testing.T) {
	dir := t.TempDir()
	_, err := doupcore.DiscoverInit(context.Background(), dir)
	var notARepo *doupgit.NotARepoError
	require.ErrorAs(t, err, &notARepo)
	assert.Contains(t, err.Error(), filepath.Base(dir))
}

// Scenario: "Existing JSON config".
func TestDiscoverInitFindsAnExistingConfig(t *testing.T) {
	root := initRepo(t, "git@github.com:acme/app.git", map[string]string{"doup.json": "{}\n"})
	discovery, err := doupcore.DiscoverInit(context.Background(), root)
	require.NoError(t, err)
	assert.Equal(t, "doup.json", discovery.ExistingConfig)
	assert.Equal(t, "git@github.com:acme/app.git", discovery.Origin)
	require.NotNil(t, discovery.Platform)
}

// Scenario: "Nested modules".
func TestDiscoverInitDetectsNestedModulesGitSees(t *testing.T) {
	root := initRepo(t, "", map[string]string{
		"go.work":    "go 1.27\n",
		"b/go.mod":   "module b\n",
		".gitignore": "build/\n",
	})
	// a/go.mod is untracked, & build/go.mod ignored.
	for path, contents := range map[string]string{"a/go.mod": "module a\n", "build/go.mod": "module build\n"} {
		full := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(contents), 0o644))
	}
	discovery, err := doupcore.DiscoverInit(context.Background(), root)
	require.NoError(t, err)
	require.Len(t, discovery.Ecosystems, 1)
	assert.Equal(t, "go", discovery.Ecosystems[0].Info.Name)
	assert.Equal(t, []string{"go.work", "a/go.mod", "b/go.mod"}, discovery.Ecosystems[0].Manifests)
}
