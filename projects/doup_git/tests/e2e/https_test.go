package e2e

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

func TestClonesAPublicRepositoryFromGitHub(t *testing.T) {
	// git's own connect timeout is 5 minutes, so bound the test rather than hang on a bad network.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	skipIfUnreachable := func(err error) {
		t.Helper()
		var unreachable *doupgit.RemoteUnreachableError
		if errors.As(err, &unreachable) || errors.Is(err, context.DeadlineExceeded) {
			t.Skipf("github.com is unreachable from here: %v", err)
		}
		require.NoError(t, err)
	}
	branchStatus := func(repo *doupgit.ClonedRepo, branch string) doupgit.BranchStatus {
		t.Helper()
		status, err := repo.BranchStatus(ctx, branch)
		skipIfUnreachable(err)
		return status
	}

	dest := filepath.Join(t.TempDir(), "clone")
	repo, err := doupgit.Clone(ctx, doupgit.CloneOptions{
		URL: "https://github.com/octocat/Hello-World.git", Destination: dest, Depth: 1,
	})
	skipIfUnreachable(err)
	assert.True(t, exists(filepath.Join(dest, "README")))
	heads, err := repo.RemoteHeads(ctx)
	skipIfUnreachable(err)
	assert.Equal(t, "master", heads.DefaultBranch)
	assert.True(t, slices.Contains(heads.Branches(), "master"))
	assert.Equal(t, doupgit.BranchStatus{}, branchStatus(repo, "master"))
	// `test` has commits of its own, which only a shallow-exclude fetch over HTTPS can find here.
	assert.NotEmpty(t, branchStatus(repo, "test").Authors)
}
