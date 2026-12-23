# Tasks

## 1. Lock report

- [x] 1.1 In `projects/doup_cli/cmd/lock.go`, make `writeLockEntries` skip plugins whose status is `LockKept` & size the
      name column from the plugins it prints, keeping `lockFileLine`'s `no plugins to lock` check on the whole report.
      Update `lock_test.go` for the `cli/lock` scenarios ("Added, kept & removed" with no `github` line, "Upgraded" with
      no kept line, "Up to date" & "Kept plugins at a verbose log level" printing only the up to date line, "Rewritten
      with every entry kept" printing only `wrote <lock>`, "Nothing to lock"). Also cover `--upgrade` with nothing newer
      printing only the up to date line. Drop the now always-true `LockKept` styling branch, give
      `TestLockReportColoursOnlyAddEmphasis` no kept plugin to rely on, & reword the doc comments of `writeLockReport` &
      `writeLockEntries` (they list changed plugins only). Verify with `pixi run -- go test ./projects/doup_cli/cmd/
      -run '^TestLock'`.
- [x] 1.2 Update `projects/doup_cli/tests/e2e/lock_test.go`: the second `doup lock` in `TestLockTheOfficialPlugins`
      asserts no plugin rows (only the up to date line); `TestLockUpgradeOnePlugin` expects one row, `go` upgraded, &
      proves `github` was kept by the existing lock file comparison rather than a report row; & `kept` is dropped from
      the `lockedLine` regex. Verify it compiles with `pixi run -- go vet ./projects/doup_cli/tests/...`.
- [x] 1.3 Update the `### Lock report` section of `projects/doup_cli/README.md`: kept entries aren't listed, & the
      example has no `kept` row. In its `### Self-update report` section, reword the sentence saying upgraded plugins
      are listed "as `doup lock` reports it" so it no longer implies self-update hides kept plugins too. Reword
      `writeUpgradeEntries`' doc comment in `cmd/self_update.go` the same way (it lists every locked plugin, kept ones
      included), without changing its code. Verify with `pixi run -- dprint check projects/doup_cli/README.md`.

## 2. Add & remove reports

- [x] 2.1 Add a helper beside `lockFileLine` that builds the last line after a config write (`wrote <config> & <lock>`,
      `wrote <config>, <lock> is up to date`, `wrote <config>, no plugins to lock`), & use it in `writeAddReport` &
      `writeRemoveReport` in place of the separate `wrote <config>` line & `lockFileLine`. Keep the dry run & `<config>
      is unchanged` endings. Reword the doc comments of `writeAddReport` & `writeRemoveReport` to match. Verify with
      `pixi run -- go build ./projects/doup_cli/...`.
- [x] 2.2 Update `add_test.go` & `remove_test.go` for the `cli/add` & `cli/remove` scenarios, with `removed` rows losing
      the name column where no plugin row is printed ("Added & present" / "Removed & not present" with no kept lock
      lines & one last line naming both files, "Lock up to date", the dry runs, "Everything present" / "Nothing
      present", & a `wrote /repo/doup.yaml, no plugins to lock` last line for each command), & update
      `TestAddReportNotesAnImageWithoutVersionTags`. Verify with `pixi run -- go test ./projects/doup_cli/cmd/ -run
      'Add|Remove'`.
- [x] 2.3 Update `projects/doup_cli/tests/e2e/add_test.go` & `remove_test.go` for the folded last line & the missing
      kept rows. `TestRemoveTheOfficialGoPlugin` expects 3 lines (the `removed go` row, the `removed <goImage>@^0.1` row
      & `wrote <config> & <lock>`), proves `github`'s entry unchanged by comparing the lock file before & after rather
      than through a report row, & expects `removed` rows without a name column, as does
      `TestRemoveDryRunWritesNothing`. `TestAddTheOfficialGoPlugin` expects 4 lines (the `added go` row, the `added`
      lock rows of `github` & `go`, & `wrote <config> & <lock>`). Verify with `pixi run -- go vet
      ./projects/doup_cli/tests/...`.
- [x] 2.4 Update the `### Add report` & `### Remove report` sections of `projects/doup_cli/README.md`: the examples lose
      the `wrote <config>` line & the `kept` rows (so the remove example's `removed` row has no name column), & the text
      describes the one last line & its three forms. Verify with `pixi run -- dprint check projects/doup_cli/README.md`.

## 3. Checks

- [x] 3.1 Run `pixi run -- task lint` & `pixi run -- task test:unit test:integration`, & fix what they find.
- [x] 3.2 Run the CLI's end to end tests (`pixi run -- task test:e2e`, or the `doup_cli` e2e package alone if the full
      run is too slow), & fix what they find. Where an e2e test needs something unavailable (eg: registry access),
      record which tests ran & which couldn't. Ran: the whole `doup_cli` e2e package (`go test -count=1 ./e2e/` in
      `projects/doup_cli/tests`), passing against ghcr.io. Not run: the other projects' e2e tests, which this change
      doesn't touch.
