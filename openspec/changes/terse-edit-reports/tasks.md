# Tasks

## 1. Lock report

- [ ] 1.1 In `projects/doup_cli/cmd/lock.go`, make `writeLockEntries` skip plugins whose status is `LockKept` & size the
      name column from the plugins it prints, keeping `lockFileLine`'s `no plugins to lock` check on the whole report.
      Update `lock_test.go` for the `cli/lock` scenarios ("Added, kept & removed" with no `github` line, "Upgraded" with
      no kept line, "Up to date" & "Kept plugins at a verbose log level" printing only the up to date line, "Nothing to
      lock"). Verify with `pixi run -- go test ./projects/doup_cli/cmd/ -run Lock`.
- [ ] 1.2 Update `projects/doup_cli/tests/e2e/lock_test.go` so a second `doup lock` over an up to date lock expects only
      the up to date line (no kept rows). Verify it compiles with `pixi run -- go vet ./projects/doup_cli/tests/...`.
- [ ] 1.3 Update the `### Lock report` section of `projects/doup_cli/README.md`: kept entries aren't listed, & the
      example has no `kept` row. Verify with `pixi run -- dprint check projects/doup_cli/README.md`.

## 2. Add & remove reports

- [ ] 2.1 Add a helper beside `lockFileLine` that builds the last line after a config write (`wrote <config> & <lock>`,
      `wrote <config>, <lock> is up to date`, `wrote <config>, no plugins to lock`), & use it in `writeAddReport` &
      `writeRemoveReport` in place of the separate `wrote <config>` line & `lockFileLine`. Keep the dry run & `<config>
      is unchanged` endings. Verify with `pixi run -- go build ./projects/doup_cli/...`.
- [ ] 2.2 Update `add_test.go` & `remove_test.go` for the `cli/add` & `cli/remove` scenarios ("Added & present" /
      "Removed & not present" with no kept lock lines & one last line naming both files, "Config written but the lock up
      to date", the dry runs, "Everything present" / "Nothing present"). Verify with `pixi run -- go test
      ./projects/doup_cli/cmd/ -run 'Add|Remove'`.
- [ ] 2.3 Update `projects/doup_cli/tests/e2e/add_test.go` & `remove_test.go` for the folded last line & the missing
      kept rows. Verify with `pixi run -- go vet ./projects/doup_cli/tests/...`.
- [ ] 2.4 Update the `### Add report` & `### Remove report` sections of `projects/doup_cli/README.md`: the examples lose
      the `wrote <config>` line & the `kept` rows, & the text describes the one last line & its three forms. Verify with
      `pixi run -- dprint check projects/doup_cli/README.md`.

## 3. Checks

- [ ] 3.1 Run `pixi run -- task lint` & `pixi run -- task test:unit test:integration`, & fix what they find.
- [ ] 3.2 Run the CLI's end to end tests (`pixi run -- task test:e2e`, or the `doup_cli` e2e package alone if the full
      run is too slow), & fix what they find. Where an e2e test needs something unavailable (eg: registry access),
      record which tests ran & which couldn't.
