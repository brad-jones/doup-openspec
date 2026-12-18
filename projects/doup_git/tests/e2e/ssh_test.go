package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

const sshSkipped = "set DOUP_TEST_SSH_URL & DOUP_TEST_SSH_KEY (eg: in .env, loaded by `task`) to run"

// TestClonesOverSSHWithAnInMemoryKey needs a private repo & a read-only deploy key for it, which only CI & opted-in
// devs have.
func TestClonesOverSSHWithAnInMemoryKey(t *testing.T) {
	url, key := os.Getenv("DOUP_TEST_SSH_URL"), os.Getenv("DOUP_TEST_SSH_KEY")
	if url == "" || key == "" {
		if os.Getenv("CI") != "" {
			t.Fatal(sshSkipped)
		}
		t.Skip(sshSkipped)
	}
	dest := filepath.Join(t.TempDir(), "clone")
	repo, err := doupgit.Clone(context.Background(), doupgit.CloneOptions{
		URL: url, Destination: dest, Depth: 1, Auth: doupgit.SSHAuth{Key: key},
	})
	require.NoError(t, err)
	assert.True(t, exists(filepath.Join(dest, "README.md")))
	// The key is only held in memory, so this proves the clone's auth is reused.
	heads, err := repo.RemoteHeads(context.Background())
	require.NoError(t, err)
	assert.NotEmpty(t, heads.DefaultBranch)
	assert.NotEmpty(t, heads.Branches())
	assert.Equal(t, doupgit.BranchStatus{}, status(t, repo, heads.DefaultBranch))
	// The repo's own files may hold example keys, which share their first lines with every key.
	assertNoFileContains(t, dest, strings.TrimSpace(key))
	assertNoFileContains(t, filepath.Join(dest, ".git"), keyLines(key)...)
}

// keyLines is the lines of key's base64 body that are its own. The first line is the same for every unencrypted
// key, & short lines could turn up anywhere by chance, so both are left out.
func keyLines(key string) []string {
	var lines []string
	for line := range strings.Lines(key) {
		if line = strings.TrimSpace(line); len(line) >= 16 && !strings.HasPrefix(line, "-----") {
			lines = append(lines, line)
		}
	}
	return lines[min(1, len(lines)):]
}
