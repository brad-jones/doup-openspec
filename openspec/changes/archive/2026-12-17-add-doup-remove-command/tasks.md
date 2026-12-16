# Tasks

## 1. `doup_config`: save pure removals in place

- [x] 1.1 In `projects/doup_config/src/yaml.go`, make `patchInPlace` take the new node's style along with its value &
      tag when a scalar's decoded value changes type (`reflect.TypeOf(old) != reflect.TypeOf(updated)`), per design D1.
      A scalar that keeps its type keeps its quoting. Verify a new unit test in `src/yaml_test.go` that a quoted
      `"false"` patched to `false` is written unquoted & the patch succeeds, & a `DoupRepoConfigFile` test in
      `tests/save_test.go` that loads with `FromFile`, edits the literal view & `Save`s for the "Quoted boolean"
      scenario (an ecosystem appended to a config with `network: "false"` keeps every comment). Verify `pixi run -- go
      test ./projects/doup_config/... ./projects/doup_config/tests/...` passes with every existing test unchanged.
- [x] 1.2 In `projects/doup_config/src/yaml.go`, make `patchSequence` align an updated sequence that is the original
      with items removed, per design D1: when `updated` is shorter & a greedy in-order subsequence of the original, keep
      only the matched original nodes, patching in place any whose raw value differs. Otherwise patch by position as
      today. Change `patchYAML` to `patchYAML(original, normalized, updated []byte)`, a nil `normalized` meaning none,
      threading its value alongside `old` & using it only for the alignment. In `src/config_file.go`, make `save` build
      the normalized original (the original decoded into the config's type & serialized with `toYAML`, or nil when that
      fails) & pass it to `patchYAML`. Verify new unit tests in `src/yaml_test.go`: removing the middle of three
      commented block items keeps the first & third under their own comments & drops the second's; removing from a flow
      sequence keeps its flow style; removing the first item (pinning that a comment directly under the sequence's key
      goes with it); a shorter update that isn't a subsequence still patches by position; & a kept item whose normalized
      value differs from its raw one still aligns. Also verify `DoupRepoConfigFile` tests in `tests/save_test.go` that
      load with `FromFile`, edit the literal view & `Save`: "Item removed from a list", "Item removed before one saved
      in another form" (the first ecosystem has `network: true`, which ends up as `network: {}` under its own comment) &
      "Item removed before one with a quoted boolean" (`network: "false"`). Verify `pixi run -- go test
      ./projects/doup_config/... ./projects/doup_config/tests/...` passes, the two existing `patchYAML` calls in
      `src/yaml_test.go` only gaining a `nil` argument & every existing assertion unchanged.
- [x] 1.3 Document in `projects/doup_config/README.md` that saving a YAML config drops removed sequence items with their
      comments & keeps every other item's, comparing items as they save, & that a value saved as another type than
      written (eg: `"false"` as `false`) loses the quoting it no longer needs. Verify `pixi run -- dprint check
      projects/doup_config/README.md` passes.

## 2. `doup_core`: `Remove`

- [x] 2.1 Add `src/remove.go` with `RemoveOptions`, `RemoveReport`, `RemovedPlugin`, `RemoveStatus`
      (`RemoveRemoved`/`RemoveNotPresent`, with `String()`), `UnremovablePluginError`, `LastEcosystemError` &
      `ErrNoPluginsToRemove`, & steps 0 to 4 of design D2. That covers finding & loading the config, matching each
      plugin by name, then by image or script path, rejecting versions, the platform (by name, image or script path) &
      ambiguous images, the last-ecosystem check, & returning early when nothing is present. Adapt scenarios written
      with official short names to images on the fake registry, digest pinned plugins or entries already in `doup.lock`,
      as `src/add_test.go` does (design Goals). Verify unit tests in `src/remove_test.go`, using the fake registry from
      `src/lock_test.go` & failing on any registry call, for the scenarios that fail or return early: "No config",
      "Script file deleted first", "Invalid reference", "Range given", "Name of the platform", "Script path of the
      platform", "Official platform plugin", "Image of the platform", "Ambiguous image", "Only ecosystem", "Every
      ecosystem", "One plugin rejected", "None present" & no plugins (`ErrNoPluginsToRemove`). Each failure must leave
      both files' bytes unchanged.
- [x] 2.2 Add steps 5 to 8 of design D2. Drop the matched ecosystems & `planLock` the edited config. Stop there in a dry
      run. Otherwise check the context, `Save` the config & then write the lock, returning `ConfigWrittenError` when
      only the lock write fails, & update `ConfigWrittenError`'s doc comment to name `Remove` too. Run it all under a
      `remove` span. Verify unit tests for the scenarios that remove: "From a subdirectory", "Comments kept", "Comments
      kept on a value saved in another form", "Env override ignored", "Derived name", "Named by id", "Script plugin by
      name", "Same image", "Same image under an id", "Script path", "Script path from a subdirectory", "Script path not
      clean", "One not present", "Asked for twice", "Script path not present", "Entry pruned" (no registry request),
      "Another plugin not yet locked", "Another plugin fails to lock", "Lock write fails after the config is written" (a
      `ConfigWrittenError`), "Dry run" & "Report". Also verify that a context cancelled once the lock is resolved writes
      nothing: pass an already cancelled context with every remaining plugin locked, so `planLock` reaches no registry &
      succeeds, & step 8 returns `context.Canceled` with both files' bytes unchanged. Verify that every saved config
      reloads with `FromFile` (design D3).
- [x] 2.3 Re-export `Remove` & its types, constants & errors from `lib.go`, per design D2. Document `Remove` in
      `projects/doup_core/README.md`: matching (a script path is read from the config's dir), not present plugins,
      rejections, the last ecosystem, a script plugin whose file was already deleted (the config no longer loads, so it
      can't be removed), resolving before writing, the dry run & the report, & add `src/remove.go` (`Remove`) to its
      Layout table. Verify `pixi run -- go build ./projects/doup_core/...` & `pixi run -- dprint check
      projects/doup_core/README.md` pass.

## 3. `doup_cli`: the `doup remove` command

- [x] 3.1 Add `runRemove` to `app` (defaulting to `doupcore.Remove`) & extend `fakes` & `run` in `cmd/helpers_test.go`
      with a `remove` hook. Add `cmd/remove.go` with `removeCommand()`, registered on the root command after `add`,
      taking `PLUGIN...` (`cobra.MinimumNArgs(1)`), `--dir` & `--dry-run` mapped to `RemoveOptions{StartDir, Plugins,
      DryRun, Logger}`, per design D4. Verify unit tests in `cmd/remove_test.go` that the options are passed through
      ("Remove an official plugin", "Given directory", "Dry run"), & that "No plugins" is a usage error with a non-zero
      status & `runRemove` never called.
- [x] 3.2 Add `writeRemoveReport` per design D4. It writes the `removed`/`would remove`/`not present` lines with name &
      `use`, then `wrote <config>` or `<config> is unchanged`, then the lock entries & `wrote <lock>`/`<lock> is up to
      date`, or `dry run: nothing written` in a dry run. It writes to stdout through the colour profile & secrets mask.
      Verify unit tests for "Removed & not present", "Nothing present", "Dry run" & "Quiet".
- [x] 3.3 Return core's errors unchanged & write no report on failure. Verify unit tests where the fake returns a
      `NoConfigError` ("No config"), an `UnremovablePluginError` ("Version given"), a `LastEcosystemError` ("Last
      ecosystem"), a `ConfigWrittenError` ("Lock write fails"), a `PluginLockError` & a `context.Canceled` ("Ctrl+C
      while locking"). Each must exit non-zero, show the whole chain on stderr & leave stdout empty ("Failure"). Also
      verify a success where a plugin is not present exits `0` ("Success").
- [x] 3.4 Document `doup remove` in `projects/doup_cli/README.md`: usage, flags, matching (a script path is read from
      the config's dir), what is rejected, the last ecosystem, a script whose file was already deleted, the report, exit
      statuses & credentials. Update the command list so it says doup has four commands, including `doup remove`, &
      `remove` is no longer in the "come later" list, & add `cmd/remove.go` to the layout table. Verify `pixi run --
      dprint check projects/doup_cli/README.md` passes & `pixi run -- go run ./projects/doup_cli/cmd remove --help`
      matches the README.

## 4. End-to-end tests

- [x] 4.1 Add `projects/doup_cli/tests/remove_test.go` per design D5, skipped by `-short`, for: `doup lock` then `doup
      remove go` (`go` & its comment gone, the placeholder & its comment kept, `github` kept in the lock & `go`'s entry
      reported removed & gone from `doup.lock`); `doup lock` then `doup remove go --dry-run` (both files' bytes
      unchanged); & `doup remove bun` (exit `0`, `bun` not present, `doup.yaml is unchanged`, both files unchanged).
      Verify they pass with `pixi run -- task test:integration`.

## 5. Integration checks

- [x] 5.1 Verify `pixi run -- task lint` & `pixi run -- task test` pass, & that `CGO_ENABLED=0 go build ./...` (prefixed
      with `pixi run --`) succeeds in `doup_config`, `doup_core` & `doup_cli`.
- [x] 5.2 Build `doup` with `pixi run -- task build:doup_cli`, & run the host's binary
      (`projects/doup_cli/bin/doup-<os>-<arch>`) as `doup remove bun --dry-run` & `doup remove go --dry-run` at this
      repo's root. Verify the first reports `bun` as not present & `doup.yaml` as unchanged, & the second fails saying
      the config needs at least one ecosystem, & that neither run changes `doup.yaml` or `doup.lock`.

## Workflow follow-up

- Verify the change with the `openspec-verify-change` skill.
- Archive the change, syncing its specs, & commit the result.
