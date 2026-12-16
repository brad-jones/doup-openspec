# Proposal

## Why

The proxy keeps a response cache between runs, in `<os cache dir>/doup/proxy`, but a user can't see where it is, how
much it holds, or empty it without finding the dir & deleting files by hand. The original Rust doup had `doup cache
info` & `doup cache clear` for this, & it is the next of the Rust commands still to port (`init`, `cache` &
`self-update` are left).

Rust's `cache` can't be ported as is:

- It managed two caches: the wasm plugins `wkg` downloaded into doup's cache dir, & the proxy's responses. Plugins are
  now OCI images, pulled into the container runtime's own image store, which doup shares with everything else the user
  runs & doesn't own. The proxy's response cache is the only cache doup keeps itself.
- It read `DOUP_CACHE_DIR` to move doup's cache dir. Here the dir can't be moved at all: the CLI never sets it & the
  plugin host always uses `<os cache dir>/doup/proxy`.
- It opened the proxy's cache to read it, which here would mean starting the proxy's container (& so needing a container
  runtime) just to count some files.

## What Changes

- **`DOUP_CACHE_DIR`.** doup's cache dir is `$DOUP_CACHE_DIR` when set (a relative path is read from the current dir),
  else `<os cache dir>/doup`. The proxy's response cache is its `proxy` subdir. `doup update` (local mode included) &
  `doup cache` both use it.
- **`doup cache info`.** Writes one line per cache to stdout: its name, how many responses it holds, their total size
  (eg: `3.4 MiB`) & its dir. A cache whose dir doesn't exist yet holds nothing. It never creates, changes or evicts
  anything, & needs no container runtime.
- **`doup cache clear [CACHE...]`.** Empties each named cache, or every cache when none is named, & writes `cleared the
  <name> cache` for each. Only `proxy` is a cache name; any other is a usage error & nothing is cleared. A cache whose
  dir doesn't exist is already empty & clearing it creates nothing. It needs no container runtime.
- **`doup cache`** on its own shows its help.
- Clearing or reading the cache while a `doup update` is running is safe: the running proxy just misses what was
  cleared.
- The help says plugin & tool images are kept by the container runtime & are removed with it, eg: `docker image prune`.
- **Out of scope**:
  - Listing or removing plugin, tool, proxy or reaper images.
  - Caching doup's cache dir in the GitHub Action between workflow runs.
  - Other commands: `init` & `self-update`.

## Capabilities

### New Capabilities

- `core/cache`: doup's caches. Covers where doup's cache dir is (`DOUP_CACHE_DIR` or the default), which caches it holds
  (only the proxy's responses), & what reading & clearing a cache does, without a container runtime.
- `cli/cache`: the `doup cache info` & `doup cache clear` commands. Covers their arguments, their output on stdout, exit
  statuses & `DOUP_CACHE_DIR`.

### Modified Capabilities

- `proxy/cache`: gains "The cache can be read & cleared on disk". A cache dir's responses can be counted, sized &
  removed without a running proxy, & without changing anything when only reading; a running proxy keeps working when its
  cache is cleared under it.

`proxy/management` already has `cache.stats` & `cache.clear` for a running proxy; they are unchanged. `cli/update`
doesn't change: `DOUP_CACHE_DIR`, & updating giving the proxy its `proxy` dir, are defined once, in `core/cache`, for
every command.

## Impact

- **`projects/doup_proxy`**: new public `StatCache(dir)` & `ClearCache(dir)` (& a `CacheUsage` type), working on a cache
  dir without opening it as a proxy does (no dirs made, no sweep, no eviction, nothing removed when reading). Its README
  documents them.
- **`projects/doup_core`**: a new `src/cache.go` with `CacheDir`, `DefaultCacheDir`, `ErrNoCacheDir`, `CacheNames`,
  `ReadCaches` & `ClearCaches` (with `CacheOptions`, `CacheStatus`, `UnknownCacheError` & `CacheError`), re-exported
  from `lib.go`. `Options.CacheDir` becomes doup's cache dir, the plugin host getting its `proxy` subdir. Its README
  documents them.
- **`projects/doup_cli`**: a new `cmd/cache.go` with its unit tests, registered on the root command; `doup update` reads
  `DOUP_CACHE_DIR`. Its README documents `doup cache` & `DOUP_CACHE_DIR`, & its `tests/` module gets end to end tests.
- **Dependencies**: none new. `doup_core` already depends on `doup_proxy` through `doup_host`; it becomes a direct
  requirement.
- **ADRs**: records
  [ADR-0037](../../../docs/decisions/0037-keep-doups-own-caches-under-one-cache-dir-and-leave-images-to-the-container-runtime.md),
  "Keep doup's own caches under one cache dir & leave images to the container runtime" (already written & accepted with
  this change). The change relies on [ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md),
  [ADR-0004](../../../docs/decisions/0004-container-runtime-behind-a-strategy.md),
  [ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md) &
  [ADR-0023](../../../docs/decisions/0023-control-the-proxy-with-json-rpc-over-its-stdio.md).
