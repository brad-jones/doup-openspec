# Tasks

## 1. Core reports carry what a line needs

- [x] 1.1 In `projects/doup_core/src/lock.go`, add `Use` & `ID` to `LockedPlugin` (`ID` set only when the plugin's name
      isn't the name its `use` gives), & replace `LockReport.Removed []string` with `[]LockRemoved{Name, Image,
      Requirement, Tag, Digest}` & a `Ref()` giving the old `<image>@<range>` / `<image>:<tag>` string. Name a removed
      entry as a `use` would name its image: an official plugin's short name, any other image's repository. Re-export
      `LockRemoved` from `lib.go`. Tasks 1.1 & 1.2 are verified together, as neither builds alone.
- [x] 1.2 In `projects/doup_core/src/upgrade.go`, carry the structured removed entries through `UpgradeReport.Removed`,
      & in `projects/doup_cli/cmd/self_update.go` & (until task 3.1 rewrites it) `writeLockEntries` in `cmd/lock.go`
      print `Ref()`, so every report's output is unchanged for now. Print `entry.Ref()` in
      `projects/doup_core/tests/example_test.go`'s `Example_lock` (which has no `// Output:`, so check it compiles).
      Move every `Removed: []string` fixture to `LockRemoved`: `doup_core/src/lock_test.go`, `src/remove_test.go`,
      `src/upgrade_test.go`, `src/doup_ecosystem_test.go`, `doup_cli/cmd/lock_test.go`, `cmd/remove_test.go` &
      `cmd/self_update_test.go`, & every whole-struct `LockedPlugin` assertion (eg: `doup_core/src/add_test.go`,
      `src/doup_ecosystem_test.go`, `src/lock_test.go`, `src/remove_test.go`) to the new fields. Verify 1.1 & 1.2 with
      `go test ./...` in `doup_core` & `doup_cli`: the "Report" & "Plugin with an id" scenarios of `core/lock` pass, &
      every CLI test passes with its expected output unchanged.
- [x] 1.3 In `projects/doup_core/src/remove.go`, add `Entry` to `RemovedPlugin`: the `Ref()` of the removed lock entry
      its `use` matched, found with `DoupLockFile.Find` on the lock as loaded & kept only if locking removed it (design
      Decision 4); empty for a script, a plugin pinned to a digest, one with no entry, or an entry another ecosystem
      still uses. Every whole-`RemoveReport` assertion in `src/remove_test.go` gains `Entry`. Verify with
      `src/remove_test.go`'s report scenario asserting the entry, & a case removing by id beside another ecosystem on
      the same image.
- [x] 1.4 Run `pixi run -- task tidy`, then `CGO_ENABLED=0 go build ./...` in `doup_core` & `doup_cli`; both build.

## 2. The line writer

- [ ] 2.1 Add `projects/doup_cli/cmd/report_line.go` with the shared line form of design Decision 1: a writer for
      `<mark> <Verb> <subject>[ (<pin>)][, <note>]`, `shortDigest` (algorithm & first 12 hex digits), the pin, & the
      lock line for a locked plugin (with `as <id>`) & for a removed entry, in real & dry run form. Verify with unit
      tests in `cmd/report_line_test.go` for each mark, the short digest (incl. a digest shorter than 12 digits left
      whole), the `as <id>` subject & a removed range & tag entry.

## 3. `doup lock`

- [ ] 3.1 Rewrite `writeLockReport` in `projects/doup_cli/cmd/lock.go` on the line writer: a line per locked plugin then
      per removed entry, or `No plugins to lock`, & no file line. Keep `writeLockEntries` & `lockFileLine` for `add.go`
      & `remove.go` until task 5.1, & `writeReportLine` for `self_update.go`. Log `wrote doup.lock` at debug with its
      path when the lock was written. Verify with `cmd/lock_test.go` updated to the `cli/lock` scenarios (Added, kept &
      removed; Up to date; Upgraded; Nothing to lock; Verbose; Default level), including the styled-vs-plain test.
- [ ] 3.2 Update `projects/doup_cli/tests/e2e/lock_test.go` to the new lines: assertions on the full digest in stdout
      become a check that the line's short digest is a prefix of the digest `doup.lock` holds, & assertions on the
      `wrote` / `is up to date` line become checks on `doup.lock`'s contents (changed or unchanged). Verify it compiles
      with `go vet ./...` in `projects/doup_cli/tests`.

## 4. `doup add`

- [ ] 4.1 Rewrite `writeAddReport` in `projects/doup_cli/cmd/add.go`: per plugin asked for, `✔ Added <use> (<pin>)` (pin
      from the lock entry of the same name, none when not locked, `, no version tags, using latest` when so) or `○
      Skipped <use>, already present`; then every added or removed lock entry except an added plugin's own (a present
      plugin's newly added entry included); then `Dry run: nothing written` for a dry run that edits the config. Log
      each file written at debug. Verify with `cmd/add_test.go` updated to the `cli/add` scenarios (Dry run; Added &
      present; Everything present; Another plugin locked too; Present but not yet locked; Dry run with an entry pruned;
      Unused entry pruned; No version tags; Official plugin; Several plugins; Pinned to a digest; Verbose).
- [ ] 4.2 Update `projects/doup_cli/tests/e2e/add_test.go` to the new lines. Verify it compiles with `go vet ./...` in
      `projects/doup_cli/tests`.

## 5. `doup remove`

- [ ] 5.1 Rewrite `writeRemoveReport` in `projects/doup_cli/cmd/remove.go`: per plugin asked for, `✔ Removed <name>`
      (`RemovedPlugin.Name`) or `○ Skipped <as asked>, not present` (`RemovedPlugin.Requested`); then the lock's added
      entries & every removed entry whose `Ref()` isn't a removed plugin's `Entry`; then `Dry run: nothing written` for
      a dry run that edits the config. Log each file written at debug. Verify with `cmd/remove_test.go` updated to the
      `cli/remove` scenarios (Dry run; Removed & not present; Nothing present; Another plugin locked too; Unused entry
      pruned; Stale entry of the same image; Dry run with another plugin locked; Removed; Not present, asked for by
      image; Removed by id; Several plugins; Verbose). Then delete `writeLockEntries` & `lockFileLine` from
      `cmd/lock.go`, which nothing uses any more, & check `go build ./...` in `doup_cli`.
- [ ] 5.2 Update `projects/doup_cli/tests/e2e/remove_test.go` to the new lines. Verify it compiles with `go vet ./...`
      in `projects/doup_cli/tests`.

## 6. Docs & checks

- [ ] 6.1 Update the `doup lock`, `doup add` & `doup remove` sections of `projects/doup_cli/README.md`: their example
      reports, the text describing their last line, & that the files written are logged at debug. In its self-update
      report section, describe its plugin lines on their own rather than "as `doup lock` reports" them. In its layout
      table, add `cmd/report_line.go` & update the `cmd/lock.go` row.
- [ ] 6.2 Update `projects/doup_core/README.md`'s descriptions of `LockReport` (its plugins' `Use` & `ID`, & `Removed`
      as `LockRemoved{Name, Image, Requirement, Tag, Digest}`), `RemoveReport` (each removed plugin's `Entry`) &
      `UpgradeReport`'s `Removed`. Verify by reading them against `lib.go`, & with `pixi run -- dprint check`.
- [ ] 6.3 Run `pixi run -- task lint`, `pixi run -- task test:unit` & `pixi run -- task test:integration`; all pass.
- [ ] 6.4 Run the `doup_cli` e2e tests for add, lock & remove (`go test -count=1 -run 'Add|Lock|Remove' ./e2e/` in
      `projects/doup_cli/tests`); they pass against ghcr.io.

## Workflow follow-up

- Sync the delta specs & archive the change.
