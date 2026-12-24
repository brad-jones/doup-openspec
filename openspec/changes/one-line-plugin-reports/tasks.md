# Tasks

## 1. Core reports carry what a line needs

- [ ] 1.1 In `projects/doup_core/src/lock.go`, add `Use` & `ID` to `LockedPlugin` (`ID` set only when the plugin's name
      isn't the name its `use` gives), & replace `LockReport.Removed []string` with `[]LockRemoved{Name, Image,
      Requirement, Tag, Digest}` & a `Ref()` giving the old `<image>@<range>` / `<image>:<tag>` string. Name a removed
      entry by `PluginRef.Name()` of its image. Re-export `LockRemoved` from `lib.go`. Verify with updated
      `src/lock_test.go` & `src/doup_ecosystem_test.go` (the "Report" & "Plugin with an id" scenarios of `core/lock`).
- [ ] 1.2 In `projects/doup_core/src/upgrade.go`, carry the structured removed entries through `UpgradeReport.Removed`,
      & in `projects/doup_cli/cmd/self_update.go` print `Ref()` so `doup self-update`'s output is unchanged. Verify with
      `src/upgrade_test.go` & `cmd/self_update_test.go` passing without changing their expected output.
- [ ] 1.3 In `projects/doup_core/src/remove.go`, add `Image` (the repository, empty for a script) to `RemovedPlugin`.
      Verify with `src/remove_test.go`'s report scenario asserting the image.
- [ ] 1.4 Run `pixi run -- task tidy`, then `CGO_ENABLED=0 go build ./...` in `doup_core` & `doup_cli`; both build.

## 2. The line writer

- [ ] 2.1 Add `projects/doup_cli/cmd/report_line.go` with the shared line form of design Decision 1: a writer for
      `<mark> <Verb> <subject>[ (<pin>)][, <note>]`, `shortDigest` (algorithm & first 12 hex digits), the pin, & the
      lock line for a locked plugin (with `as <id>`) & for a removed entry, in real & dry run form. Verify with unit
      tests in `cmd/report_line_test.go` for each mark, the short digest (incl. a digest shorter than 12 digits left
      whole), the `as <id>` subject & a removed range & tag entry.

## 3. `doup lock`

- [ ] 3.1 Rewrite `writeLockReport` in `projects/doup_cli/cmd/lock.go` on the line writer: a line per locked plugin then
      per removed entry, or `No plugins to lock`, & no file line. Drop `writeLockEntries` & `lockFileLine` once nothing
      uses them; keep `writeReportLine` for `self_update.go`. Log `wrote doup.lock` at debug with its path when the lock
      was written. Verify with `cmd/lock_test.go` updated to the `cli/lock` scenarios (Added, kept & removed; Up to
      date; Upgraded; Nothing to lock; Verbose; Default level), including the styled-vs-plain test.
- [ ] 3.2 Update `projects/doup_cli/tests/e2e/lock_test.go` to the new lines. Verify it compiles with `go vet ./...` in
      `projects/doup_cli/tests`.

## 4. `doup add`

- [ ] 4.1 Rewrite `writeAddReport` in `projects/doup_cli/cmd/add.go`: per plugin asked for, `✔ Added <use> (<pin>)` (pin
      from the lock entry of the same name, none when not locked, `, no version tags, using latest` when so) or `○
      Skipped <use>, already present`; then the lock's other added & removed entries; then `Dry run: nothing written`
      for a dry run that edits the config. Log each file written at debug. Verify with `cmd/add_test.go` updated to the
      `cli/add` scenarios (Dry run; Added & present; Everything present; Another plugin locked too; Unused entry pruned;
      No version tags; Several plugins; Pinned to a digest; Verbose).
- [ ] 4.2 Update `projects/doup_cli/tests/e2e/add_test.go` to the new lines. Verify it compiles with `go vet ./...` in
      `projects/doup_cli/tests`.

## 5. `doup remove`

- [ ] 5.1 Rewrite `writeRemoveReport` in `projects/doup_cli/cmd/remove.go`: per plugin asked for, `✔ Removed <name>` or
      `○ Skipped <name>, not present`; then the lock's added entries & removed entries whose image isn't a removed
      plugin's; then `Dry run: nothing written` for a dry run that edits the config. Log each file written at debug.
      Verify with `cmd/remove_test.go` updated to the `cli/remove` scenarios (Dry run; Removed & not present; Nothing
      present; Another plugin locked too; Removed; Several plugins; Verbose).
- [ ] 5.2 Update `projects/doup_cli/tests/e2e/remove_test.go` to the new lines. Verify it compiles with `go vet ./...`
      in `projects/doup_cli/tests`.

## 6. Docs & checks

- [ ] 6.1 Update the `doup lock`, `doup add` & `doup remove` sections of `projects/doup_cli/README.md`: their example
      reports, the text describing their last line, & that the files written are logged at debug. Verify by reading the
      sections against the specs, & with `pixi run -- dprint check`.
- [ ] 6.2 Run `pixi run -- task lint`, `pixi run -- task test:unit` & `pixi run -- task test:integration`; all pass.
- [ ] 6.3 Run the `doup_cli` e2e tests for add, lock & remove (`go test -count=1 -run 'Add|Lock|Remove' ./e2e/` in
      `projects/doup_cli/tests`); they pass against ghcr.io.

## Workflow follow-up

- Sync the delta specs & archive the change.
