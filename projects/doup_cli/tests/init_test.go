package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: "Piped". The run's stdin is the null device, so never a terminal.
func TestInitNeedsATerminal(t *testing.T) {
	if doup == "" {
		t.Skip("doup isn't built under -short")
	}
	dir := newRepo(t, "")
	require.NoError(t, os.Remove(filepath.Join(dir, ".git")))
	git := exec.Command("git", "init", "-q", dir)
	out, err := git.CombinedOutput()
	require.NoError(t, err, string(out))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module acme.test/app\n"), 0o644))
	before := entries(t, dir)

	r := runDoup(t, dir, "init")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "doup init asks questions, so needs stdin & stderr to be a terminal")
	assert.Contains(t, r.stderr, "write a doup.yaml by hand")
	assert.Empty(t, r.stdout)
	assert.Equal(t, before, entries(t, dir), "nothing is written")
}

// entries are the names in dir.
func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := make([]string, len(list))
	for i, entry := range list {
		names[i] = entry.Name()
	}
	return names
}
