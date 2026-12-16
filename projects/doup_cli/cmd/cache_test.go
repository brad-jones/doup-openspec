package main

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// cacheHolding fakes reading the caches, the proxy cache holding responses of size bytes in all.
func cacheHolding(responses, size uint64) fakes {
	return fakes{cacheRead: func(_ context.Context, opts doupcore.CacheOptions) ([]doupcore.CacheStatus, error) {
		return []doupcore.CacheStatus{{
			Name: "proxy", Dir: filepath.Join(opts.Dir, "proxy"), Responses: responses, Size: size,
		}}, nil
	}}
}

// Scenario: "No subcommand".
func TestCacheShowsItsHelp(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "cache")
	require.Equal(t, 0, r.code, r.stderr)
	for _, want := range []string{"info", "clear", "DOUP_CACHE_DIR", "docker image prune"} {
		assert.Contains(t, r.stdout, want)
	}
	assert.Nil(t, r.cacheRead)
	assert.Nil(t, r.cacheClear)
}

// Scenario: "Unknown subcommand".
func TestAnUnknownCacheSubcommandIsAUsageError(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "cache", "inf")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, `unknown command "inf"`)
	assert.Nil(t, r.cacheRead, "nothing is read")
	assert.Nil(t, r.cacheClear, "nothing is cleared")
}

// Scenario: "Responses cached".
func TestCacheInfoShowsEachCache(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "c")
	r := runDoup(t, map[string]string{"DOUP_CACHE_DIR": dir}, cacheHolding(12, 3565158), "cache", "info")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "proxy  12 responses  3.4 MiB  "+filepath.Join(dir, "proxy")+"\n", r.stdout)
	assert.Equal(t, dir, r.cacheRead.Dir)
	assert.NotNil(t, r.cacheRead.Logger)
}

// Scenario: "Never used".
func TestCacheInfoShowsAnEmptyCache(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "c")
	r := runDoup(t, map[string]string{"DOUP_CACHE_DIR": dir}, cacheHolding(0, 0), "cache", "info")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "proxy  0 responses  0 B  "+filepath.Join(dir, "proxy")+"\n", r.stdout)
}

// Scenarios: "One response" & "Just under a unit".
func TestCacheInfoCountsAndSizes(t *testing.T) {
	r := runDoup(t, nil, cacheHolding(1, 512), "cache", "info")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stdout, "  1 response  512 B  ")

	r = runDoup(t, nil, cacheHolding(3, 1048575), "cache", "info")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stdout, "  3 responses  1.0 MiB  ")
}

// Scenario: "Argument given".
func TestCacheInfoTakesNoArguments(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "cache", "info", "proxy")
	assert.Equal(t, 1, r.code)
	assert.Nil(t, r.cacheRead)
	assert.Empty(t, r.stdout)
}

// Scenarios: "Clear everything", "Clear by name" & "Success".
func TestCacheClearClearsTheCaches(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "cache", "clear")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "cleared the proxy cache\n", r.stdout)
	require.NotNil(t, r.cacheClear)
	assert.Empty(t, r.cacheClear.Caches, "every cache")
	assert.NotNil(t, r.cacheClear.Logger)

	r = runDoup(t, nil, fakes{}, "cache", "clear", "proxy")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "cleared the proxy cache\n", r.stdout)
	assert.Equal(t, []string{"proxy"}, r.cacheClear.Caches)
}

// Scenario: "Unknown cache".
func TestClearingAnUnknownCacheIsAUsageError(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "cache", "clear", "proxy", "plugins")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, `invalid argument: "plugins" is no cache, the caches are: proxy`)
	assert.Nil(t, r.cacheClear, "nothing is cleared")
	assert.Empty(t, r.stdout)
}

// Scenario: "Custom cache dir".
func TestTheCacheCommandsUseDOUPCACHEDIR(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "c")
	r := runDoup(t, map[string]string{"DOUP_CACHE_DIR": dir}, fakes{}, "cache", "clear")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, dir, r.cacheClear.Dir)

	// A relative one is read from the current dir.
	r = runDoup(t, map[string]string{"DOUP_CACHE_DIR": "rel"}, fakes{}, "cache", "info")
	require.Equal(t, 0, r.code, r.stderr)
	assert.True(t, filepath.IsAbs(r.cacheRead.Dir), r.cacheRead.Dir)
	assert.Equal(t, "rel", filepath.Base(r.cacheRead.Dir))
}

// Scenario: "Quiet".
func TestQuietClearStillReports(t *testing.T) {
	r := runDoup(t, nil, fakes{cacheClear: func(ctx context.Context, opts doupcore.CacheOptions) ([]string, error) {
		opts.Logger.ErrorContext(ctx, "a log")
		return []string{"proxy"}, nil
	}}, "cache", "clear", "-qq")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Empty(t, r.stderr)
	assert.Equal(t, "cleared the proxy cache\n", r.stdout)
}

// Scenario: "Can't read".
func TestACacheThatCantBeReadFails(t *testing.T) {
	r := runDoup(t, nil, fakes{cacheRead: func(context.Context, doupcore.CacheOptions) ([]doupcore.CacheStatus, error) {
		return nil, &doupcore.CacheError{Name: "proxy", Op: "read", Err: errors.New("permission denied")}
	}}, "cache", "info")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "failed to read the proxy cache: permission denied")
	assert.Empty(t, r.stdout)
}

// Scenario: "Can't clear".
func TestACacheThatCantBeClearedFails(t *testing.T) {
	r := runDoup(t, nil, fakes{cacheClear: func(context.Context, doupcore.CacheOptions) ([]string, error) {
		return nil, &doupcore.CacheError{Name: "proxy", Op: "clear", Err: errors.New("failed to remove x")}
	}}, "cache", "clear")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "failed to clear the proxy cache: failed to remove x")
	assert.Empty(t, r.stdout)
}

// Scenario: "No cache dir".
func TestTheCacheCommandsFailWithoutACacheDir(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("os.UserCacheDir's rules are Linux's")
	}
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	for _, args := range [][]string{{"cache", "info"}, {"cache", "clear"}} {
		r := runDoup(t, nil, fakes{}, args...)
		assert.Equal(t, 1, r.code, args)
		assert.Contains(t, r.stderr, "set DOUP_CACHE_DIR", args)
		assert.Nil(t, r.cacheRead, args)
		assert.Nil(t, r.cacheClear, args)
		assert.Empty(t, r.stdout, args)
	}
}

func TestFormatSize(t *testing.T) {
	for size, want := range map[uint64]string{
		0:          "0 B",
		512:        "512 B",
		1023:       "1023 B",
		1024:       "1.0 KiB",
		1048575:    "1.0 MiB",
		3565158:    "3.4 MiB",
		2 << 40:    "2.0 TiB",
		2048 << 40: "2048.0 TiB",
	} {
		assert.Equal(t, want, formatSize(size), size)
	}
}
