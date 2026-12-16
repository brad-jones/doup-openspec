# Tasks

## 1. `doup_config`: was a version given?

- [x] 1.1 Add `DefaultTag bool` to `ImageRef`, set by `ParsePluginRef` only when the reference gave no tag, digest or
      range, per design D2, & document it in `projects/doup_config/README.md`. Verify unit tests in
      `src/plugin_ref_test.go`: `go`, `ghcr.io/acme/foo` & `localhost:5000/foo` set it, & `go:latest`, `go@latest`,
      `go@^0.1`, `go:1.0.0` & `go@sha256:<64 hex>` don't. Verify `pixi run -- go test ./projects/doup_config/...`
      passes.

## 2. `doup_core`: split `Lock` into a plan & a write

- [x] 2.1 Move the body of `Lock` after loading into `planLock(ctx, config, opts)` & `(*lockPlan).write()`, per design
      D1. `Lock` becomes locate, `FromFile`, `planLock`, `write`, with no change to its errors or report. Verify every
      existing test in `src/lock_test.go` passes unchanged, & a new test shows `planLock` on an in-memory edited config
      returns its report & writes no file.

## 3. `doup_core`: `Add`

- [x] 3.1 Add `src/add.go` with `AddOptions`, `AddReport`, `AddedPlugin`, `AddStatus` & `UnsupportedPluginError`, &
      steps 1 to 3 of design D3: find & load the config, parse each plugin as an ecosystem, reject scripts & official
      platform images & plugins with the platform's name, & mark plugins present by name or image, including ones asked
      for twice. Verify unit tests in `src/add_test.go` with a fake registry that fails if called, for "No config",
      "Short name", "Invalid reference", "Script plugin", "Official platform plugin", "Name of the platform", "Same
      name", "Same image under an id" & "All present". Each must show no registry call & both files unchanged.
- [x] 3.2 Add steps 4 & 5 of design D3: pin unversioned plugins to `^<highest release>` (or leave them as `latest` with
      `NoVersionTags`), resolved concurrently, & append the new ecosystems in order. Verify unit tests for "Short name
      pinned" (pre-releases & `latest` ignored), "Third-party image pinned", "Only latest", "Range", "Exact tag" &
      "Asked for twice" (the later plugin reports the first's final `use`).
- [x] 3.3 Add steps 6 to 8 of design D3: `planLock` the edited config, stop there in a dry run, else `Save` the config &
      then write the lock, with `ConfigWrittenError` when only the lock write fails. Run it under an `add` span. Verify
      unit tests for "From a subdirectory" (the root's `doup.yaml` edited & locked into the `doup.lock` beside it),
      "Comments kept", "Env override ignored", "Added & kept", "Another plugin not yet locked", "One plugin fails",
      "Another plugin fails to lock", "Dry run" & "Report", that a lock write failing after the config is saved returns
      a `ConfigWrittenError`, & that every saved config reloads with `FromFile` (design D4).
- [x] 3.4 Re-export `Add` & its types & constants from `lib.go`, & document `Add` in `projects/doup_core/README.md`:
      pinning, present plugins, rejections, resolving before writing, the dry run & the report. Verify `pixi run -- go
      build ./projects/doup_core/...` & `pixi run -- dprint check projects/doup_core/README.md` pass.

## 4. `doup_cli`: the `doup add` command

- [x] 4.1 Split `writeLockReport` into its entry lines & its last line, per design D5. Verify the existing
      `cmd/lock_test.go` & `cmd/report_test.go` pass unchanged.
- [x] 4.2 Add `runAdd` to `app` (defaulting to `doupcore.Add`), extend `fakes` & `run` with an `add` hook, & add
      `cmd/add.go` with `addCommand()` registered on the root command: `PLUGIN...` (`cobra.MinimumNArgs(1)`), `--dir` &
      `--dry-run` mapped to `AddOptions{StartDir, Plugins, DryRun, Logger}`. Verify unit tests in `cmd/add_test.go` that
      the options are passed through ("Add an official plugin", "Given directory", "Dry run"), & that "No plugins" is a
      usage error with a non-zero status & `runAdd` never called.
- [x] 4.3 Add the add report per design D5: `added`/`would add`/`present` lines with name & `use` & the no-version-tags
      note, then `wrote <config>` or `<config> is unchanged`, then the lock entries & `wrote <lock>`/`<lock> is up to
      date`, or `dry run: nothing written` in a dry run, to stdout through the colour profile & secrets mask. Verify
      unit tests for "Added & present", "Everything present", "No version tags", "Dry run" & "Quiet".
- [x] 4.4 Return core's errors unchanged & write no report on failure. Verify unit tests where the fake returns a
      `NoConfigError` ("No config"), an `UnsupportedPluginError` ("Script plugin"), a `PluginLockError` & a
      `context.Canceled` ("Ctrl+C while resolving"): each exits non-zero, shows the whole chain on stderr & leaves
      stdout empty ("Failure").
- [x] 4.5 Document `doup add` in `projects/doup_cli/README.md`: usage, flags, pinning, present plugins, what is
      rejected, the report, exit statuses & credentials. Update the command list & drop `add` from the "come later"
      list, & add `cmd/add.go` to the layout table. Verify `pixi run -- dprint check projects/doup_cli/README.md` passes
      & `go run ./projects/doup_cli/cmd add --help` matches the README.

## 5. End-to-end tests

- [x] 5.1 Add `projects/doup_cli/tests/add_test.go` per design D6, skipped by `-short`, for: `doup add go` (written as
      `go@^0.1.<n>` with the comments kept, `github` & `go` both locked to tags & digests matching what stdout shows),
      `--dry-run` (both files' bytes unchanged) & an image on ghcr.io that doesn't exist (non-zero status, an error
      naming it, & both files unchanged). Verify they pass with `pixi run -- task test:integration`.

## 6. Integration checks

- [x] 6.1 Verify `pixi run -- task lint` & `pixi run -- task test` pass, & that `CGO_ENABLED=0 go build ./...` (prefixed
      with `pixi run --`) succeeds in `doup_config`, `doup_core` & `doup_cli`.
- [x] 6.2 Build `doup` with `pixi run -- task build:doup_cli`, & run `doup add go --dry-run` at this repo's root. Verify
      it reports `go` as present with `go@^0.1`, says `doup.yaml` is unchanged & leaves `doup.yaml` & `doup.lock`
      untouched.
