package e2e

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

// TestMain isolates every git, the module's included, from the developer's & the system's git config (eg: commit
// signing, credential helpers, url rewrites).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "doup-git-tests-")
	if err != nil {
		panic(err)
	}
	global := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(global, nil, 0o600); err != nil {
		panic(err)
	}
	_ = os.Setenv("GIT_CONFIG_GLOBAL", global)
	_ = os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func status(t *testing.T, repo *doupgit.ClonedRepo, branch string) doupgit.BranchStatus {
	t.Helper()
	status, err := repo.BranchStatus(context.Background(), branch)
	require.NoError(t, err, branch)
	return status
}

// assertNoFileContains checks no file under dir (eg: a clone, `.git` included) contains any of secrets.
func assertNoFileContains(t *testing.T, dir string, secrets ...string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, secret := range secrets {
			require.NotContains(t, string(contents), secret, "a secret was written to %s", path)
		}
		return nil
	})
	require.NoError(t, err)
}
