# Tasks

## 1. `doup_proxy`: read & clear a cache dir on disk

- [x] 1.1 In `projects/doup_proxy/src/cache.go`, split the parsing half of `(*ResponseCache).read` into
      `readEntryFile(path) (cacheEntry, bool)` (`read` still removes a file it can't parse), & add `StatCacheDir(dir)
      (CacheStats, error)` & `ClearCacheDir(dir) error` per design D1. Make `(*ResponseCache).Clear` call
      `ClearCacheDir(c.dir)` then reset `size`. Verify new unit tests in `src/cache_test.go` that store real responses
      with `OpenResponseCache` & `Store` for the proxy/cache scenarios "Read without a proxy" (2 responses of 4000
      bytes; every file's bytes & mtime unchanged, a corrupt entry file skipped & left in place), "Read a missing
      directory", "Clear without a proxy" (0 responses after, `entries/` & `bodies/` still present, `salt` bytes
      unchanged, which is what makes "Same secret after a clear" hold), "Clear a missing directory" (nothing created),
      "Unreadable directory" (an `entries/` dir with mode `0o000`, skipped when running as root, giving an error) &
      "Can't remove" (a read-only `bodies/` dir, skipped when running as root, giving an error naming the file, with
      every entry already removed). Verify `pixi run -- go test ./projects/doup_proxy/...` passes with every existing
      test unchanged.
- [x] 1.2 Re-export `CacheUsage`, `StatCache` & `ClearCache` from `projects/doup_proxy/lib.go` per design D1. Give
      `newWorld` in `tests/helpers_test.go` a `cacheDir` field holding the dir it passes as `Options.CacheDir`, & add
      "Cleared under a running proxy" to `tests/proxy_test.go`: a fresh cached response, `ClearCache(w.cacheDir)`, then
      two repeats reported `miss` then `hit`; & "Same secret after a clear": a response stored with a secret after the
      clear is a `hit` for the same secret from a second proxy on the same dir (`newWorldIn`). Verify `pixi run -- go
      test ./projects/doup_proxy/tests/...` passes (it is Linux only, like the rest of that module).
- [x] 1.3 Document `StatCache` & `ClearCache` in the Cache section of `projects/doup_proxy/README.md`: they work on a
      cache dir without a proxy, reading changes nothing, clearing keeps `salt` & creates nothing, & a running proxy
      keeps working when cleared. Verify `pixi run -- dprint check projects/doup_proxy/README.md` passes.

## 2. `doup_core`: doup's cache dir & caches

- [x] 2.1 Make `doup_proxy` a direct requirement of `projects/doup_core` (it already resolves through `doup_host`) & add
      `src/cache.go` with `ErrNoCacheDir`, `CacheDir`, `DefaultCacheDir`, `CacheNames`, `CacheOptions`, `CacheStatus`,
      `UnknownCacheError`, `CacheError`, `ReadCaches`, `ClearCaches`, the private `caches` table & `proxyCacheDir`, per
      design D2, with `core.cache.read` & `core.cache.clear` spans. Verify unit tests in `src/cache_test.go` per design
      D4 for the core/cache scenarios "Default" (Linux only), "Only the proxy cache", "Set", "Relative", "Empty", "No
      cache dir" (`errors.Is(err, ErrNoCacheDir)`), "Responses cached" (via a fake `stat`), "Never used" (for read &
      clear, on a missing temp dir that still doesn't exist after), "Unreadable" & "Can't remove" (fakes returning
      errors, giving a `CacheError` naming `proxy`), "Clear everything", "Clear by name", "Named twice" & "Unknown name"
      (a fake `clear` never called), "Custom cache dir" (the real table on a temp dir holding files in `proxy/entries/`,
      `proxy/bodies/`, `proxy/salt` & a sibling `other/x`: `ClearCaches` empties only `entries/` & `bodies/`), &
      `proxyCacheDir` giving `<dir>/proxy`, & `<DOUP_CACHE_DIR>/proxy` when `dir` is empty, & a test that parses
      `src/cache.go`'s imports & fails if it imports `doup_sandbox` or `doup_host` ("Clearing leaves images"). Verify
      `pixi run -- task tidy` leaves every module tidy & `pixi run -- go test ./projects/doup_core/...` passes.
- [x] 2.2 In `projects/doup_core/src/update.go`, change `Options.CacheDir`'s doc per design D2, & make `openLoader`
      resolve `proxyCacheDir(r.opts.CacheDir)` after the `Options.Plugins` early return & before opening the Docker
      runtime, passing it as `douphost.Options.CacheDir` & returning its error. Verify `pixi run -- go test
      ./projects/doup_core/... ./projects/doup_core/tests/...` passes with every existing test unchanged.
- [x] 2.3 Re-export the cache API from `projects/doup_core/lib.go`, & document it in `projects/doup_core/README.md`: a
      "Caches" section on doup's cache dir (`DOUP_CACHE_DIR`, relative paths, the default, `ErrNoCacheDir`), the `proxy`
      cache, `ReadCaches` & `ClearCaches` (missing dirs, unknown names, order, no container runtime) & that images are
      left to the runtime (link ADR-0037); `Options.CacheDir`'s new meaning; & `src/cache.go` in its Layout table.
      Verify `pixi run -- go build ./projects/doup_core/...` & `pixi run -- dprint check projects/doup_core/README.md`
      pass.

## 3. `doup_cli`: the `doup cache` commands

- [x] 3.1 Add `runCacheRead` & `runCacheClear` to `app` (defaulting to `doupcore.ReadCaches` & `doupcore.ClearCaches`) &
      matching `cacheRead`/`cacheClear` hooks to `fakes` & `runDoup` in `cmd/helpers_test.go`. Add `cmd/cache.go` with
      `cacheCommand()` (registered on the root after `remove`), its `info` & `clear` subcommands, their `Args`
      validation, `formatSize` & the report writers, per design D3. Verify unit tests in `cmd/cache_test.go` for the
      cli/cache scenarios "No subcommand" (help listing `info` & `clear` & mentioning `DOUP_CACHE_DIR` & `docker image
      prune`, status `0`), "Responses cached", "Never used", "One response", "Just under a unit", "Argument given",
      "Unknown subcommand" (`doup cache inf`: usage error, non-zero, neither fake called), "Clear everything", "Clear by
      name", "Unknown cache" (usage error, fake never called), "Custom cache dir" (the fake gets `Dir` from
      `DOUP_CACHE_DIR`), "Quiet", "Success", "Can't read" (a `CacheError{Op: "read"}` from the fake: non-zero, error
      names `proxy`, stdout empty), "Can't clear" (a `CacheError` from the fake: non-zero, error names `proxy`, stdout
      empty), & `formatSize` at 0, 512, 1023, 1024, 1048575, 3565158 & 2 TiB.
- [x] 3.2 In `cmd/update.go`, resolve `doupcore.CacheDir(a.getenv)` & set `Options.CacheDir`, returning its error before
      running anything, per design D3. Verify a unit test in `cmd/update_test.go` that with `DOUP_CACHE_DIR=<tmp>` both
      `doup update` & `doup update --local` pass `<tmp>` as `Options.CacheDir` to their fakes (core/cache "Update uses
      the cache dir"), & (Linux only) that `doup update` fails saying to set `DOUP_CACHE_DIR` without calling its fakes
      when `DOUP_CACHE_DIR` is absent from the fake env & `HOME` & `XDG_CACHE_HOME` are emptied with `t.Setenv` (as
      `os.UserCacheDir` reads the real process env), with every existing test unchanged.
- [x] 3.3 Document `doup cache` in `projects/doup_cli/README.md`: usage of `info` & `clear [CACHE...]`, the output, the
      `proxy` cache, `DOUP_CACHE_DIR` & its default (also for `doup update`), that images are left to the container
      runtime (eg: `docker image prune`) & exit statuses. Update the command list to five commands including `doup
      cache`, drop `cache` from the "come later" list, & add `cmd/cache.go` to the Layout table. Verify `pixi run --
      dprint check projects/doup_cli/README.md` passes & `pixi run -- go run ./projects/doup_cli/cmd cache --help`
      matches the README.

## 4. End-to-end tests

- [x] 4.1 Add `runDoupEnv(t, dir string, env []string, args ...string)` to `projects/doup_cli/tests/helpers_test.go`,
      appending `env` (`KEY=value` pairs) after the process env, & make `runDoup` call `runDoupEnv(t, dir, nil,
      args...)`, so existing callers are unchanged & the module still compiles. Add
      `projects/doup_cli/tests/cache_test.go` per design D4, each test running the built binary in an empty
      `t.TempDir()` (no repo or bot config) with `DOCKER_HOST=unix:///nonexistent/docker.sock` (cli/cache "No config &
      no container runtime"): `doup cache info` & `doup cache clear` with `DOUP_CACHE_DIR` set to a missing temp dir (`0
      responses`, `0 B`, `<dir>/proxy`, `cleared the proxy cache`, the dir still missing), `doup cache clear plugins`
      (non-zero, names `proxy`, stdout empty) & `doup cache info` with `HOME`, `XDG_CACHE_HOME` & `DOUP_CACHE_DIR` empty
      (Linux only; non-zero, says to set `DOUP_CACHE_DIR`). Verify they pass with `pixi run -- task test:integration`.

## 5. Integration checks

- [x] 5.1 Verify `pixi run -- task lint` & `pixi run -- task test` pass, & that `CGO_ENABLED=0 go build ./...` (prefixed
      with `pixi run --`) succeeds in `doup_proxy`, `doup_core` & `doup_cli`.
- [x] 5.2 Build `doup` with `pixi run -- task build:doup_cli` & run the host's binary
      (`projects/doup_cli/bin/doup-<os>-<arch>`) as `doup cache`, `doup cache info` & `DOUP_CACHE_DIR=$(mktemp -d) doup
      cache clear`. Verify the first shows help listing `info` & `clear`, the second shows the `proxy` cache in `<os
      cache dir>/doup/proxy`, & the third prints `cleared the proxy cache`, all exiting `0`.

## Workflow follow-up

- Verify the change with the `openspec-verify-change` skill.
- Archive the change, syncing its specs, & commit the result.
