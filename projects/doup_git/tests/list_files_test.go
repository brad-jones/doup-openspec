package tests

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

// newWorkingTree is an empty working tree with a `main` branch & no commits.
func newWorkingTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "doup@example.com", "init", "-q", "-b", "main")
	return dir
}

func writeTreeFile(t *testing.T, root, path, contents string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	writeFile(t, full, contents)
}

func TestListsTrackedAndUntrackedButNotIgnoredFiles(t *testing.T) {
	root := newWorkingTree(t)
	writeTreeFile(t, root, "a/go.mod", "module a\n")
	writeTreeFile(t, root, ".gitignore", "build/\n")
	git(t, root, "doup@example.com", "add", ".")
	git(t, root, "doup@example.com", "commit", "-q", "-m", "one")
	writeTreeFile(t, root, "b/go.mod", "module b\n")
	writeTreeFile(t, root, "build/go.mod", "module build\n")

	files, err := doupgit.ListFiles(context.Background(), root)
	require.NoError(t, err)
	assert.Equal(t, []string{".gitignore", "a/go.mod", "b/go.mod"}, files)

	// Listing changes nothing.
	assert.Equal(t, "?? b/", git(t, root, "doup@example.com", "status", "--porcelain"))
}

func TestDoesNotListADeletedFile(t *testing.T) {
	root := newWorkingTree(t)
	writeTreeFile(t, root, "old.txt", "old\n")
	writeTreeFile(t, root, "new.txt", "new\n")
	git(t, root, "doup@example.com", "add", ".")
	git(t, root, "doup@example.com", "commit", "-q", "-m", "one")
	require.NoError(t, os.Remove(filepath.Join(root, "old.txt")))

	files, err := doupgit.ListFiles(context.Background(), root)
	require.NoError(t, err)
	assert.Equal(t, []string{"new.txt"}, files)
}

func TestListingFilesOutsideAWorkingTreeFails(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.path("file"), "x")
	for _, dir := range []string{t.TempDir(), f.path("origin.git"), f.path("file")} {
		_, err := doupgit.ListFiles(context.Background(), dir)
		var notARepo *doupgit.NotARepoError
		require.ErrorAs(t, err, &notARepo, dir)
		assert.Equal(t, canonical(t, dir), canonical(t, notARepo.Path), dir)
		assert.Contains(t, err.Error(), notARepo.Path, dir)
	}
}
