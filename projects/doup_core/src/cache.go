package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
)

// ErrNoCacheDir is returned when DOUP_CACHE_DIR isn't set & the OS has no per-user cache dir.
var ErrNoCacheDir = errors.New("no cache dir, set DOUP_CACHE_DIR")

// CacheDir is doup's cache dir: getenv("DOUP_CACHE_DIR") made absolute when not empty, else DefaultCacheDir().
func CacheDir(getenv func(string) string) (string, error) {
	if dir := getenv("DOUP_CACHE_DIR"); dir != "" {
		return filepath.Abs(dir)
	}
	return DefaultCacheDir()
}

// DefaultCacheDir is <os.UserCacheDir()>/doup, or an error wrapping ErrNoCacheDir (& os.UserCacheDir's).
func DefaultCacheDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNoCacheDir, err)
	}
	return filepath.Join(dir, "doup"), nil
}

// cache is one of doup's caches, kept in a subdir of doup's cache dir.
type cache struct {
	name   string
	subdir string
	stat   func(dir string) (doupproxy.CacheUsage, error)
	clear  func(dir string) error
}

// caches are doup's caches, in doup's order.
var caches = []cache{
	{name: "proxy", subdir: "proxy", stat: doupproxy.StatCache, clear: doupproxy.ClearCache},
}

// CacheNames are the names of doup's caches, in doup's order: only "proxy".
func CacheNames() []string {
	names := make([]string, len(caches))
	for i, c := range caches {
		names[i] = c.name
	}
	return names
}

// CacheOptions configure reading & clearing doup's caches.
type CacheOptions struct {
	// Dir is doup's cache dir, CacheDir(os.Getenv) when empty.
	Dir string
	// Caches are the names of the caches to clear, every cache when empty. Unused by ReadCaches.
	Caches []string
	// Logger gets debug logs of what is read & cleared. Discarded when nil.
	Logger *slog.Logger
}

// CacheStatus is one cache: its name, its dir, how many responses it holds & their total size in bytes.
type CacheStatus struct {
	Name      string
	Dir       string
	Responses uint64
	Size      uint64
}

// UnknownCacheError is a name given to ClearCaches that is no cache.
type UnknownCacheError struct {
	Name string
}

func (e *UnknownCacheError) Error() string {
	return fmt.Sprintf("%q is no cache, the caches are: %s", e.Name, strings.Join(CacheNames(), ", "))
}

// CacheError is a cache that couldn't be read or cleared; Unwrap gives why.
type CacheError struct {
	// Name is the cache's name.
	Name string
	// Op is "read" or "clear".
	Op  string
	Err error
}

func (e *CacheError) Error() string {
	return fmt.Sprintf("failed to %s the %s cache: %v", e.Op, e.Name, e.Err)
}

func (e *CacheError) Unwrap() error { return e.Err }

// ReadCaches reads every cache, in doup's order. A cache whose dir doesn't exist holds nothing. It changes nothing &
// needs no container runtime.
func ReadCaches(ctx context.Context, opts CacheOptions) (statuses []CacheStatus, err error) {
	ctx, end := startSpan(ctx, "cache.read")
	defer func() { end(&err) }()
	logger := discardLogger(opts.Logger)
	dir, err := cacheOptionsDir(opts)
	if err != nil {
		return nil, err
	}
	for _, c := range caches {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		path := filepath.Join(dir, c.subdir)
		usage, err := c.stat(path)
		if err != nil {
			return nil, &CacheError{Name: c.name, Op: "read", Err: err}
		}
		logger.DebugContext(ctx, "read a cache", "cache", c.name, "dir", path, "responses", usage.Entries,
			"size", usage.Size)
		statuses = append(statuses, CacheStatus{Name: c.name, Dir: path, Responses: usage.Entries, Size: usage.Size})
	}
	return statuses, nil
}

// ClearCaches clears the caches named in opts.Caches, or every cache, in doup's order, returning the names cleared.
// An unknown name fails it before anything is cleared. A cache whose dir doesn't exist is cleared without creating
// anything. It needs no container runtime.
func ClearCaches(ctx context.Context, opts CacheOptions) (cleared []string, err error) {
	ctx, end := startSpan(ctx, "cache.clear")
	defer func() { end(&err) }()
	logger := discardLogger(opts.Logger)
	for _, name := range opts.Caches {
		if !slices.Contains(CacheNames(), name) {
			return nil, &UnknownCacheError{Name: name}
		}
	}
	dir, err := cacheOptionsDir(opts)
	if err != nil {
		return nil, err
	}
	for _, c := range caches {
		if len(opts.Caches) > 0 && !slices.Contains(opts.Caches, c.name) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return cleared, err
		}
		path := filepath.Join(dir, c.subdir)
		if err := c.clear(path); err != nil {
			return cleared, &CacheError{Name: c.name, Op: "clear", Err: err}
		}
		logger.DebugContext(ctx, "cleared a cache", "cache", c.name, "dir", path)
		cleared = append(cleared, c.name)
	}
	return cleared, nil
}

func cacheOptionsDir(opts CacheOptions) (string, error) {
	if opts.Dir != "" {
		return opts.Dir, nil
	}
	return CacheDir(os.Getenv)
}

// proxyCacheDir is the proxy cache's dir in doup's cache dir dir, CacheDir(os.Getenv) when empty.
func proxyCacheDir(dir string) (string, error) {
	dir, err := cacheOptionsDir(CacheOptions{Dir: dir})
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(caches, func(c cache) bool { return c.name == "proxy" })
	return filepath.Join(dir, caches[i].subdir), nil
}
