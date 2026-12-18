package e2e

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

func TestClonesAPublicRepositoryFromGitHub(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "clone")
	repo, err := doupgit.Clone(context.Background(), doupgit.CloneOptions{
		URL: "https://github.com/octocat/Hello-World.git", Destination: dest, Depth: 1,
	})
	require.NoError(t, err)
	assert.True(t, exists(filepath.Join(dest, "README")))
	heads, err := repo.RemoteHeads(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "master", heads.DefaultBranch)
	assert.True(t, slices.Contains(heads.Branches(), "master"))
	assert.Equal(t, doupgit.BranchStatus{}, status(t, repo, "master"))
	// `test` has commits of its own, which only a shallow-exclude fetch over HTTPS can find here.
	assert.NotEmpty(t, status(t, repo, "test").Authors)
}
