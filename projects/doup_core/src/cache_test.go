package src

import (
	"errors"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fakeEnv(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func requireLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("os.UserCacheDir's rules are Linux's")
	}
}

// fakeProxyCache swaps the proxy cache's stat & clear for fakes, recording the dirs cleared.
func fakeProxyCache(t *testing.T, stat func(string) (doupproxy.CacheUsage, error), clear func(string) error,
) *[]string {
	t.Helper()
	saved := caches
	t.Cleanup(func() { caches = saved })
	var cleared []string
	caches = []cache{{name: "proxy", subdir: "proxy", stat: stat, clear: func(dir string) error {
		cleared = append(cleared, dir)
		if clear == nil {
			return nil
		}
		return clear(dir)
	}}}
	return &cleared
}

// Scenario: Default
func TestTheCacheDirDefaultsToTheOSCacheDir(t *testing.T) {
	requireLinux(t)
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "/home/u")
	dir, err := CacheDir(fakeEnv(nil))
	require.NoError(t, err)
	assert.Equal(t, "/home/u/.cache/doup", dir)

	t.Setenv("XDG_CACHE_HOME", "/xdg")
	assert.Equal(t, "/xdg/doup", must(DefaultCacheDir()))
}

// Scenario: Set
func TestDOUPCACHEDIRSetsTheCacheDir(t *testing.T) {
	want := filepath.Join(t.TempDir(), "cache")
	assert.Equal(t, want, must(CacheDir(fakeEnv(map[string]string{"DOUP_CACHE_DIR": want}))))
}

// Scenario: Relative
func TestARelativeCacheDirIsReadFromTheCurrentDir(t *testing.T) {
	work := t.TempDir()
	t.Chdir(work)
	dir := must(CacheDir(fakeEnv(map[string]string{"DOUP_CACHE_DIR": filepath.Join(".cache", "doup")})))
	assert.Equal(t, filepath.Join(must(os.Getwd()), ".cache", "doup"), dir)
	assert.True(t, filepath.IsAbs(dir))
}

// Scenario: Empty
func TestAnEmptyDOUPCACHEDIRIsTheDefault(t *testing.T) {
	requireLinux(t)
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "/home/u")
	assert.Equal(t, "/home/u/.cache/doup", must(CacheDir(fakeEnv(map[string]string{"DOUP_CACHE_DIR": ""}))))
}

// Scenario: No cache dir
func TestWithoutACacheDirItSaysToSetDOUPCACHEDIR(t *testing.T) {
	requireLinux(t)
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "")
	_, err := CacheDir(fakeEnv(nil))
	require.ErrorIs(t, err, ErrNoCacheDir)
	assert.Contains(t, err.Error(), "set DOUP_CACHE_DIR")

	_, err = ReadCaches(t.Context(), CacheOptions{})
	require.ErrorIs(t, err, ErrNoCacheDir)
	_, err = proxyCacheDir("")
	require.ErrorIs(t, err, ErrNoCacheDir)
}

// Scenario: Only the proxy cache
func TestTheProxyCacheIsTheOnlyCache(t *testing.T) {
	assert.Equal(t, []string{"proxy"}, CacheNames())
	dir := t.TempDir()
	statuses, err := ReadCaches(t.Context(), CacheOptions{Dir: dir})
	require.NoError(t, err)
	assert.Equal(t, []CacheStatus{{Name: "proxy", Dir: filepath.Join(dir, "proxy")}}, statuses)
}

// Scenario: Responses cached
func TestReadingACacheGivesItsResponsesAndSize(t *testing.T) {
	var statted string
	fakeProxyCache(t, func(dir string) (doupproxy.CacheUsage, error) {
		statted = dir
		return doupproxy.CacheUsage{Entries: 2, Size: 4000}, nil
	}, nil)
	dir := t.TempDir()
	statuses, err := ReadCaches(t.Context(), CacheOptions{Dir: dir})
	require.NoError(t, err)
	want := filepath.Join(dir, "proxy")
	assert.Equal(t, []CacheStatus{{Name: "proxy", Dir: want, Responses: 2, Size: 4000}}, statuses)
	assert.Equal(t, want, statted)
}

// Scenario: Never used (read & clear)
func TestAMissingCacheDirIsEmptyAndStaysMissing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	statuses, err := ReadCaches(t.Context(), CacheOptions{Dir: dir})
	require.NoError(t, err)
	assert.Equal(t, []CacheStatus{{Name: "proxy", Dir: filepath.Join(dir, "proxy")}}, statuses)
	assert.NoDirExists(t, dir)

	cleared, err := ClearCaches(t.Context(), CacheOptions{Dir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"proxy"}, cleared)
	assert.NoDirExists(t, dir)
}

// Scenario: Unreadable
func TestACacheThatCantBeReadIsNamed(t *testing.T) {
	why := errors.New("permission denied")
	fakeProxyCache(t, func(string) (doupproxy.CacheUsage, error) { return doupproxy.CacheUsage{}, why }, nil)
	_, err := ReadCaches(t.Context(), CacheOptions{Dir: t.TempDir()})
	var cacheErr *CacheError
	require.ErrorAs(t, err, &cacheErr)
	assert.Equal(t, CacheError{Name: "proxy", Op: "read", Err: why}, *cacheErr)
	assert.ErrorIs(t, err, why)
	assert.Equal(t, "failed to read the proxy cache: permission denied", err.Error())
}

// Scenario: Can't remove
func TestACacheThatCantBeClearedIsNamed(t *testing.T) {
	why := errors.New("failed to remove x: permission denied")
	fakeProxyCache(t, nil, func(string) error { return why })
	cleared, err := ClearCaches(t.Context(), CacheOptions{Dir: t.TempDir()})
	var cacheErr *CacheError
	require.ErrorAs(t, err, &cacheErr)
	assert.Equal(t, "proxy", cacheErr.Name)
	assert.Equal(t, "clear", cacheErr.Op)
	assert.ErrorIs(t, err, why)
	assert.Equal(t, "failed to clear the proxy cache: failed to remove x: permission denied", err.Error())
	assert.Empty(t, cleared)
}

// Scenario: Clear everything
// Scenario: Clear by name
// Scenario: Named twice
func TestClearingReportsEachCacheOnce(t *testing.T) {
	dir := t.TempDir()
	for _, names := range [][]string{nil, {"proxy"}, {"proxy", "proxy"}} {
		dirs := fakeProxyCache(t, nil, nil)
		cleared, err := ClearCaches(t.Context(), CacheOptions{Dir: dir, Caches: names})
		require.NoError(t, err)
		assert.Equal(t, []string{"proxy"}, cleared, "%v", names)
		assert.Equal(t, []string{filepath.Join(dir, "proxy")}, *dirs, "%v", names)
	}
}

// Scenario: Unknown name
func TestAnUnknownCacheClearsNothing(t *testing.T) {
	dirs := fakeProxyCache(t, nil, nil)
	_, err := ClearCaches(t.Context(), CacheOptions{Dir: t.TempDir(), Caches: []string{"proxy", "plugins"}})
	var unknown *UnknownCacheError
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, "plugins", unknown.Name)
	assert.Equal(t, `"plugins" is no cache, the caches are: proxy`, err.Error())
	assert.Empty(t, *dirs, "nothing is cleared")
}

// Scenario: Custom cache dir (with the real proxy cache)
func TestClearingOnlyRemovesTheProxysResponses(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string) {
		path := filepath.Join(dir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(rel), 0o644))
	}
	for _, rel := range []string{"proxy/entries/a.json", "proxy/bodies/b", "proxy/salt", "other/x"} {
		write(filepath.FromSlash(rel))
	}

	cleared, err := ClearCaches(t.Context(), CacheOptions{Dir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"proxy"}, cleared)
	assert.Empty(t, must(os.ReadDir(filepath.Join(dir, "proxy", "entries"))))
	assert.Empty(t, must(os.ReadDir(filepath.Join(dir, "proxy", "bodies"))))
	assert.Equal(t, "proxy/salt", string(must(os.ReadFile(filepath.Join(dir, "proxy", "salt")))))
	assert.Equal(t, "other/x", string(must(os.ReadFile(filepath.Join(dir, "other", "x")))))
}

func TestTheProxyGetsTheProxyCacheDir(t *testing.T) {
	dir := t.TempDir()
	assert.Equal(t, filepath.Join(dir, "proxy"), must(proxyCacheDir(dir)))
	env := filepath.Join(t.TempDir(), "env")
	t.Setenv("DOUP_CACHE_DIR", env)
	assert.Equal(t, filepath.Join(env, "proxy"), must(proxyCacheDir("")))
}

// Scenario: Clearing leaves images (ADR-0037's Confirmation): reading & clearing caches can't reach the runtime.
func TestCachesNeverTouchTheContainerRuntime(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "cache.go", nil, parser.ImportsOnly)
	require.NoError(t, err)
	for _, spec := range file.Imports {
		path := must(strconv.Unquote(spec.Path.Value))
		for _, banned := range []string{"/doup_sandbox", "/doup_host"} {
			assert.False(t, strings.HasSuffix(path, banned), "cache.go imports %s", path)
		}
	}
}
