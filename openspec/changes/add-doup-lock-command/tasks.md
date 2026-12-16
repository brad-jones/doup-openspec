# Tasks

## 1. The `doup lock` command

- [ ] 1.1 Add `runLock` to `app` (defaulting to `doupcore.Lock`), & extend the test helpers: `fakes` gets a `lock` func
      & `run` a `lock *doupcore.LockOptions`, per design D1. Verify `pixi run -- go test ./projects/doup_cli/...` still
      passes unchanged.
- [ ] 1.2 Add `cmd/lock.go` with `lockCommand()`, registered on the root command, per design D1 & D2. `[NAME...]`,
      `--upgrade` & `--dir` map to `LockOptions{StartDir, Upgrade, UpgradeAll, Logger}`, & names without `--upgrade` are
      a usage error raised in `Args`. Verify unit tests in `cmd/lock_test.go` for "First lock" (no flags: empty
      `StartDir`, no upgrades), "Given directory" (`--dir` sets `StartDir`), "Upgrade every plugin" (`UpgradeAll`),
      "Upgrade one plugin" (`Upgrade: [go]`, not `UpgradeAll`) & "Name without --upgrade" (a usage error & non-zero
      status, with `runLock` never called), & that `Logger` is set.
- [ ] 1.3 Add `writeLockReport` per design D3: one line per plugin (status, name, `<image>:<tag>@<digest>`), one per
      removed entry, then `wrote <path>`, `<path> is up to date` or `no plugins to lock`, written to stdout through the
      colour profile & secrets mask. Verify unit tests for "Added, kept & removed", "Up to date" & "Nothing to lock" on
      a non-TTY profile, for "Quiet" (`-qq` writes nothing to stderr & the report to stdout), & that a styled profile
      changes only colours, not words.
- [ ] 1.4 Return core's errors unchanged & write no report on failure, per design D4. Verify unit tests where the fake
      returns an `UnknownPluginError` ("Unknown name"), a `NoMatchingTagError` ("No tag in range") & a
      `PluginLockError`: each exits non-zero, shows the error's whole chain on stderr & leaves stdout empty. Verify one
      more where it returns `context.Canceled` ("Ctrl+C while resolving") & exits non-zero.
- [ ] 1.5 Document `doup lock` in `projects/doup_cli/README.md`: its usage, flags & positional names, what is kept,
      added, upgraded & removed, the report, the exit statuses, & that credentials come from the docker config, or none.
      Replace "So far it has one command" & drop `lock` from the "come later" list. Verify `pixi run -- dprint check
      projects/doup_cli/README.md` passes & `go run ./projects/doup_cli/cmd lock --help` matches what the README says.

## 2. End-to-end tests

- [ ] 2.1 Create the `projects/doup_cli/tests` module (`package tests`, its own `go.mod`), register it with `pixi run --
      go work use ./projects/doup_cli/tests`, & add a `TestMain` that builds `doup` into a temp dir with `go build -o
      <tmp>/doup ./cmd` run from the `doup_cli` module, per design D5. Add helpers that create a temp repo (a `.git`
      entry & a `doup.yaml`), point `DOCKER_CONFIG` at an empty temp dir & run the binary, capturing stdout, stderr &
      the exit status. Run `pixi run -- task tidy`. Verify `pixi run -- go work edit -json` lists the module & `pixi
      run -- task lint` passes.
- [ ] 2.2 Add tests against ghcr.io, skipped by `-short`, for "First lock" (`github@^0.1` & `go@^0.1` are locked to tags
      matching `^0\.1\.\d+$` & digests matching `^sha256:[0-9a-f]{64}$`, the same in `doup.lock` & on stdout), "Up to
      date" (a re-run reports up to date & leaves the file's bytes & modification time unchanged) & "Given directory"
      (`--dir` from another directory). Verify they pass with `pixi run -- task test:integration`.
- [ ] 2.3 Add tests for "Upgrade one plugin" (a seeded lock with made-up digests: `--upgrade go` replaces `go`'s with a
      real one & keeps `github`'s byte for byte), "No config", "No tag in range" (`go@^9`) & "Image that doesn't exist"
      (an image on ghcr.io that doesn't exist, reached anonymously). Each failure case must check a non-zero status, an
      error naming the plugin (or saying where it looked), & an unchanged lock. Verify they pass with `pixi run -- task
      test:integration`, & are skipped with `-short`.

## 3. Dogfooding

- [ ] 3.1 Change [`doup.yaml`](../../../doup.yaml) to `github@^0.1` & `go@^0.1`, per design D6. Verify `pixi run -- task
      build:doup_cli` & then `projects/doup_cli/bin/doup-<os>-<arch> lock` at the repo root writes `doup.lock`, pinning
      both to `0.1.x` tags & the digests ghcr.io resolves, & that a second run reports it up to date.
- [ ] 3.2 Check that `pixi run -- dprint check` passes with `doup.lock` exactly as `doup lock` wrote it. If dprint would
      reformat it, add `doup.lock` to `dprint.json`'s `excludes` & check again. Commit `doup.lock`.
- [ ] 3.3 Verify `task run:update -- --dry-run` still runs the local `0.0.0-dev` images through its overrides &
      `--allow-unlocked`, with the committed lock in place, & reports planned actions rather than "not locked" errors.

## 4. Integration checks

- [ ] 4.1 Verify `pixi run -- task lint`, `pixi run -- task test:unit` & `pixi run -- task test:integration` pass, &
      that `CGO_ENABLED=0 go build ./...` succeeds in `projects/doup_cli`.
- [ ] 4.2 Verify `pixi run -- openspec validate add-doup-lock-command --strict` passes.

## Workflow follow-up

- Archive the change once implemented & verified, syncing `cli/lock` into `openspec/specs/`.
- The first published `doup` with `lock` ships in the next release, after which `doup lock` & `doup update` can run from
  a release binary alone.
