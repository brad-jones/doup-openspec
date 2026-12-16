# Design

## Context

See [proposal.md](proposal.md) for why, & the [core/cache](specs/core/cache/spec.md),
[cli/cache](specs/cli/cache/spec.md) & [proxy/cache](specs/proxy/cache/spec.md) specs for what. Where things stand:

| Piece                                         | Today                                                                                                                                                                                                                                                                                                                        |
| --------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`doup_proxy`](../../../projects/doup_proxy/) | `src/cache.go`'s `ResponseCache` has `Stats()` & `Clear()`, but only on a cache opened with `OpenResponseCache`, which makes `entries/` & `bodies/`, sweeps & evicts. Its private `read` removes an entry file it can't parse. Nothing in `lib.go` exposes the cache; `CacheStats` there is the management interface's type. |
| [`doup_host`](../../../projects/doup_host/)   | `Options.CacheDir` is the proxy's cache dir, bind mounted at `/cache`, defaulting to `<os.UserCacheDir()>/doup/proxy` in `New` (`src/host.go`). The proxy's container runs as `doupsandbox.OwnerOf(CacheDir)`, so its files belong to the dir's owner.                                                                       |
| [`doup_core`](../../../projects/doup_core/)   | `Options.CacheDir` is passed straight to `douphost.Options.CacheDir` in `src/update.go` (one place, used by `Update` & `UpdateLocal`). `doup_proxy` is only an indirect requirement.                                                                                                                                         |
| [`doup_cli`](../../../projects/doup_cli/)     | Never sets `CacheDir`. `app.getenv` is the (injectable) env; every `doupcore` call goes through an `app.runX` hook that tests swap for fakes.                                                                                                                                                                                |

## Goals / Non-Goals

**Goals:**

- Read & clear the proxy's cache on the host's file system, never starting a container
  ([ADR-0037](../../../docs/decisions/0037-keep-doups-own-caches-under-one-cache-dir-and-leave-images-to-the-container-runtime.md)).
- One definition of doup's cache dir, used by `doup update` & `doup cache` alike.
- Keep the cache's on-disk layout known only to `doup_proxy`.

**Non-Goals:**

- Changing the management interface's `cache.stats` & `cache.clear`, or the cache's layout.
- Re-implementing `os.UserCacheDir`'s per-OS rules against the injected env; only `DOUP_CACHE_DIR` is read from it.
- Changing `doup_host`'s own `Options.CacheDir` fallback (`<os.UserCacheDir()>/doup/proxy`). Core now always passes a
  dir, so it only applies to other callers of the host library, & the host keeps ignoring `DOUP_CACHE_DIR`.

## Decisions

### D1. `doup_proxy` reads & clears a cache dir without opening it

Add to `src/cache.go`:

- `StatCacheDir(dir string) (CacheStats, error)`: lists `<dir>/entries`, counting each `<key>.json` (not starting with
  `.`) that parses, & summing its `Size`. A missing `entries/` (or `dir`) gives a zero `CacheStats` & no error; any
  other error listing it is returned. Entry files that can't be read or parsed are skipped, never removed, & nothing is
  created, so reading never changes the dir (proxy/cache "Read without a proxy").
- `ClearCacheDir(dir string) error`: removes every file in `<dir>/entries`, then every file in `<dir>/bodies`, ignoring
  `ErrNotExist` for the dirs & each file, & leaves `salt` & the two dirs in place. Entries go first so a failure never
  leaves an entry pointing at a body already removed, which `StatCacheDir` would still count. It stops at the first
  other error, returning it wrapped with the file's path, so a failed clear leaves the files it hadn't reached yet (a
  re-run removes them). It creates nothing.

To share code: split the parsing half of `(*ResponseCache).read` into `readEntryFile(path) (cacheEntry, bool)`, which
`read` calls before removing a bad file as today, & which `StatCacheDir` calls alone. Make `(*ResponseCache).Clear` call
`ClearCacheDir(c.dir)` before resetting `size`. `Stats` stays on `scan` (it may tidy as the proxy does).

Keeping the salt: it holds no secret & no response, & a running proxy keeps its salt in memory, so removing it would
only split the cache into partitions no later proxy reads. A running proxy keeps working when cleared (proxy/cache
"Cleared under a running proxy"): `entries/` & `bodies/` still exist, so its next store succeeds; a lookup of a cleared
entry is a miss; an entry whose body went is already forgotten by `openBody`. Its in-memory `size` is then too high,
which only makes its next eviction re-count from disk.

Re-export from `lib.go`, under a new "Cache dirs" group:

```go
// CacheUsage is how many responses a cache dir holds & their total size in bytes.
type CacheUsage = src.CacheStats

// StatCache counts the responses in a cache dir & their size, without a proxy & without changing anything.
func StatCache(dir string) (CacheUsage, error) { return src.StatCacheDir(dir) }

// ClearCache removes every response from a cache dir, without a proxy. It keeps the salt & creates nothing.
func ClearCache(dir string) error { return src.ClearCacheDir(dir) }
```

Alternative considered: start the proxy's container & call `cache.stats`/`cache.clear`. Rejected by ADR-0037: it needs a
container runtime & the proxy's image just to count files. Another: re-implement the layout in `doup_core`. Rejected, it
would couple core to the proxy's private file format.

### D2. `doup_core` owns doup's cache dir & its caches

Add `src/cache.go`:

```go
// ErrNoCacheDir is returned when DOUP_CACHE_DIR isn't set & the OS has no per-user cache dir.
var ErrNoCacheDir = errors.New("no cache dir, set DOUP_CACHE_DIR")

// CacheDir is doup's cache dir: getenv("DOUP_CACHE_DIR") made absolute when not empty, else DefaultCacheDir().
func CacheDir(getenv func(string) string) (string, error)

// DefaultCacheDir is <os.UserCacheDir()>/doup, or an error wrapping ErrNoCacheDir (& os.UserCacheDir's).
func DefaultCacheDir() (string, error)

// CacheNames are the names of doup's caches, in doup's order: only "proxy".
func CacheNames() []string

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
type UnknownCacheError struct{ Name string } // Error(): `"plugins" is no cache, the caches are: proxy`

// CacheError is a cache that couldn't be read or cleared; Unwrap gives why.
type CacheError struct{ Name string; Op string; Err error } // Error(): `failed to clear the proxy cache: <err>`

func ReadCaches(ctx context.Context, opts CacheOptions) ([]CacheStatus, error)
func ClearCaches(ctx context.Context, opts CacheOptions) ([]string, error) // the names cleared, in doup's order
```

The caches are a private table, `var caches = []cache{{name: "proxy", subdir: "proxy", stat: doupproxy.StatCache, clear:
doupproxy.ClearCache}}`, so the order is the table's & unit tests can swap `stat`/`clear` for failing fakes.

- `CacheDir` uses `filepath.Abs` for a relative `DOUP_CACHE_DIR` (core/cache "Relative"); `DefaultCacheDir` wraps
  `os.UserCacheDir`'s error with `ErrNoCacheDir` (`fmt.Errorf("%w: %w", ErrNoCacheDir, err)`).
- `ReadCaches` stats each cache's `<Dir>/<subdir>`, returning a `CacheError{Op: "read"}` on the first failure.
- `ClearCaches` first checks every name (returning `UnknownCacheError` for the first unknown one, before clearing
  anything), de-duplicates them, then clears the selected caches in table order, returning a `CacheError{Op: "clear"}`
  on the first failure. It checks `ctx.Err()` before each cache.
- Both run under a `core.cache.read` / `core.cache.clear` span (`startSpan(ctx, "cache.read")`), & neither touches
  `doup_sandbox`, the runtime or any config.
- `Options.CacheDir`'s doc becomes "doup's cache dir, see CacheDir; CacheDir(os.Getenv) when empty. The plugin host gets
  its `proxy` subdir". Add `proxyCacheDir(dir string) (string, error)` to `src/cache.go`: `dir` (or
  `CacheDir(os.Getenv)` when empty) joined with the proxy entry's `subdir`, so `doup cache` & the host always agree. In
  `src/update.go`'s `openLoader`, after the `Options.Plugins` early return & before the Docker runtime is opened, call
  it (returning its error, so no runtime is needed to fail) & pass the result as `douphost.Options.CacheDir`. When
  `Options.Plugins` is set, the cache dir is unused & not resolved.
- `lib.go` re-exports all of the above.

Alternative considered: keep resolving the default in `doup_host` & have core pass `""`. Rejected: then `doup cache`
would have to duplicate the host's default to find the same dir.

### D3. `doup cache` in the CLI

`cmd/cache.go` adds `cacheCommand()`, registered on the root command after `remove`, a parent with `Args: cobra.NoArgs`
& a `RunE` that returns `cmd.Help()`, so `doup cache` shows its help & exits `0` while `doup cache inf` is a usage error
(cobra only rejects unknown subcommands itself on the root command), & two subcommands:

- `info` (`cobra.NoArgs`) & `clear [CACHE...]`, whose `Args` rejects the first name not in `doupcore.CacheNames()` with
  `invalid argument: ` followed by `doupcore.UnknownCacheError`'s message (`"plugins" is no cache, the caches are:
  proxy`), a usage error before anything runs.
- Both resolve the dir with `doupcore.CacheDir(a.getenv)` & call `a.runCacheRead` / `a.runCacheClear` (defaulting to
  `doupcore.ReadCaches` / `doupcore.ClearCaches`) with `CacheOptions{Dir, Caches, Logger: a.logger}`. Errors are
  returned unchanged, & no report is written on failure.
- `info` writes, through `writeMasked`, one line per cache: `fmt.Sprintf("%-*s  %s  %s  %s\n", nameWidth, name,
  responses, size, dir)`, `nameWidth` being the longest cache name's length, eg: `proxy  12 responses  3.4 MiB
  /tmp/c/proxy`, where `responses` is `1 response` or `<n> responses`, & `size` is `formatSize(n)`: `<n> B` under 1024,
  else `%.1f <unit>` in the largest of `KiB`…`TiB` it is at least 1 of, moving up a unit (below `TiB`) when the value
  rounds to `1024.0`, eg: 1048575 gives `1.0 MiB`.
- `clear` writes `cleared the <name> cache` per name returned.
- The parent's `Long` explains doup's cache dir (`DOUP_CACHE_DIR`, else the OS default, eg: `~/.cache/doup`), that the
  `proxy` cache holds the responses the proxy cached for plugins, & that plugin & tool images are kept by the container
  runtime & pruned with it, eg: `docker image prune`.

`cmd/update.go` resolves `doupcore.CacheDir(a.getenv)` & sets `Options.CacheDir`, returning its error before running
anything, so `DOUP_CACHE_DIR` (which the CLI only reads through `a.getenv`) also moves the cache `doup update` uses.

### D4. Tests

- `doup_proxy/src/cache_test.go`: unit tests storing real responses with `OpenResponseCache` + `Store`, then
  `StatCacheDir` & `ClearCacheDir` for every proxy/cache scenario but the last; "Read without a proxy" compares every
  file's bytes & mtimes before & after, & a corrupt entry file is skipped & left. "Cleared under a running proxy" goes
  in `doup_proxy/tests/proxy_test.go`, using its `newWorld` harness (a served proxy & a fake destination), which gains a
  `cacheDir` field holding the temp dir it gives the proxy.
- `doup_core/src/cache_test.go`: `CacheDir` with a fake `getenv` (set, relative after `t.Chdir`, empty),
  `DefaultCacheDir` via `t.Setenv("XDG_CACHE_HOME", ...)` (Linux only, skipped elsewhere) & with `HOME` &
  `XDG_CACHE_HOME` empty giving `ErrNoCacheDir`; `ReadCaches` & `ClearCaches` on a real temp dir (empty, missing) & with
  the table's funcs swapped for fakes (sizes, names, order, de-duplication, unknown name clearing nothing, failures as
  `CacheError`), & the real table on a populated dir (only `proxy/entries/` & `proxy/bodies/` emptied, `proxy/salt` & a
  sibling dir untouched); `proxyCacheDir` giving `<dir>/proxy`, & `<DOUP_CACHE_DIR>/proxy` (via `t.Setenv`) when `dir`
  is empty. Together with the CLI's check that `DOUP_CACHE_DIR` reaches `Options.CacheDir`, this covers "Update uses the
  cache dir" without a container runtime. A test also parses `src/cache.go`'s imports (`go/parser`) & fails if it
  imports `doup_sandbox` or `doup_host`, per ADR-0037's Confirmation ("Clearing leaves images").
- `doup_cli/cmd/cache_test.go`: with fakes, the options passed (dir from `DOUP_CACHE_DIR`), the report formats
  (`formatSize` table-tested at 0, 512, 1023, 1024, 1048575, 3565158 & 2 TiB), usage errors (an unknown cache & an
  unknown subcommand), `-qq`, failures with empty stdout, & `doup cache` showing help that mentions `DOUP_CACHE_DIR` &
  `docker image prune`. `cmd/update_test.go` gains a check that `DOUP_CACHE_DIR` reaches `Options.CacheDir`, for `doup
  update` & `doup update --local`, & (Linux only) that `doup update` fails saying to set `DOUP_CACHE_DIR` without
  calling its fakes when `DOUP_CACHE_DIR` is absent from the fake env & `HOME` & `XDG_CACHE_HOME` are emptied with
  `t.Setenv`, as `os.UserCacheDir` reads the real process env, not `a.getenv`. (Existing `doup update` unit tests now
  resolve the real user's cache dir; nothing is written there, as their fakes never open a host.)
- `doup_cli/tests/cache_test.go` (end to end, built binary): `tests/helpers_test.go` gains `runDoupEnv(t, dir string,
  env []string, args ...string)`, which appends `env` (`KEY=value` pairs) after the process env, & `runDoup` becomes
  `runDoupEnv(t, dir, nil, args...)`, so existing callers are unchanged. Each cache test runs in an empty `t.TempDir()`
  (no repo or bot config) with `DOCKER_HOST=unix:///nonexistent/docker.sock`, so no container runtime is reachable:
  `info` & `clear` on a missing `DOUP_CACHE_DIR` (nothing created), `clear plugins` failing with nothing cleared, & with
  `HOME`, `XDG_CACHE_HOME` & `DOUP_CACHE_DIR` all empty, `info` failing saying to set `DOUP_CACHE_DIR` (Linux only).
  Caches holding responses are covered by the proxy's & core's tests, as the cache's file format is private to
  `doup_proxy`.

## Risks / Trade-offs

- [A clear can land while a running proxy is still writing a body, so it commits an entry whose body was removed] →
  harmless: `StatCacheDir` counts that entry until the proxy's next lookup of it, which finds the body gone & forgets
  the entry (`openBody`), answering with a miss.

- [On Windows, a body a running proxy has open can't be removed] → `clear` fails naming the `proxy` cache & the file;
  re-running once the run ends succeeds. Windows is tier 2
  ([ADR-0032](../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)).
- [Files a container wrote as another user can't be removed, eg: a cache dir first made by root] → `clear` fails naming
  the file & the permission error; the user removes the dir themselves.
- [`StatCacheDir` reads every entry file, which is slow for a huge cache] → it's what `cache.stats` already does, & the
  cache is bounded (1 GiB by default).
- [`doup update` now fails up front when there's no cache dir, even before a container runtime is reached] → it failed
  in the host before; the error now says to set `DOUP_CACHE_DIR`.

## Migration Plan

None needed; to roll back, revert the change. Caches written in `<os cache dir>/doup/proxy` stay where they were.
