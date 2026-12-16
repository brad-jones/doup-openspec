package tests

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runCache runs doup in an empty dir, without any config, & with no container runtime reachable.
func runCache(t *testing.T, env []string, args ...string) result {
	t.Helper()
	if doup == "" {
		t.Skip("needs doup, which isn't built under -short")
	}
	env = append([]string{"DOCKER_HOST=unix:///nonexistent/docker.sock"}, env...)
	return runDoupEnv(t, t.TempDir(), env, args...)
}

// Scenarios: "Never used" & "No config & no container runtime".
func TestCacheInfoOnAMissingCacheDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	r := runCache(t, []string{"DOUP_CACHE_DIR=" + dir}, "cache", "info")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "proxy  0 responses  0 B  "+filepath.Join(dir, "proxy")+"\n", r.stdout)
	assert.NoDirExists(t, dir)
}

// Scenarios: "Clear everything" & "Custom cache dir", on a cache dir never used.
func TestCacheClearOnAMissingCacheDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	r := runCache(t, []string{"DOUP_CACHE_DIR=" + dir}, "cache", "clear")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "cleared the proxy cache\n", r.stdout)
	assert.NoDirExists(t, dir)
}

// Scenario: "Unknown cache".
func TestClearingAnUnknownCacheFails(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	r := runCache(t, []string{"DOUP_CACHE_DIR=" + dir}, "cache", "clear", "plugins")
	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.stderr, `"plugins" is no cache, the caches are: proxy`)
	assert.Empty(t, r.stdout)
	assert.NoDirExists(t, dir)
}

// Scenario: "No cache dir".
func TestCacheInfoWithoutACacheDir(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("os.UserCacheDir's rules are Linux's")
	}
	r := runCache(t, []string{"HOME=", "XDG_CACHE_HOME=", "DOUP_CACHE_DIR="}, "cache", "info")
	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.stderr, "set DOUP_CACHE_DIR")
	assert.Empty(t, r.stdout)
}
