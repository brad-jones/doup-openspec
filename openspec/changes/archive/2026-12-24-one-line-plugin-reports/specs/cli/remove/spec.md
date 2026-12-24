# Spec Delta

## MODIFIED Requirements

### Requirement: Dry run

`doup remove --dry-run` SHALL remove as a dry run: it checks & resolves everything & writes the same report as a real
run, but each change's line starts `●` & `Would remove` or `Would add` in place of `✔ Removed` or `✔ Added`, & when the
config would be edited the report ends with `Dry run: nothing written`.

#### Scenario: Dry run

- **WHEN** `doup remove bun --dry-run` is run
- **THEN** standard output starts with `● Would remove bun` & ends with `Dry run: nothing written`, & neither
  `doup.yaml` nor `doup.lock` is changed

### Requirement: A report is written at the end

Once removing succeeds, `doup remove` SHALL write a report to standard output: a line per plugin asked for, in the order
asked, then a line, as `doup lock` writes it, per lock entry added or removed other than a removed plugin's own. Kept
entries SHALL get no line, & the report SHALL NOT name the files written, nor say whether they were. Logs & errors SHALL
never be written to standard output.

#### Scenario: Removed & not present

- **GIVEN** a development build of doup (so no `doup` ecosystem is locked), a config with ecosystems `go@^0.1` &
  `bun@^0.1`, & every plugin, the platform included, locked
- **WHEN** `doup remove bun npm` is run
- **THEN** standard output is `✔ Removed bun`, then `○ Skipped npm, not present`, & nothing else

#### Scenario: Nothing present

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `doup remove npm` is run
- **THEN** standard output is `○ Skipped npm, not present` & nothing else, & neither file is written

#### Scenario: Another plugin locked too

- **GIVEN** a config with ecosystems `go@^0.1`, not locked yet, & `bun@^0.1`, locked
- **WHEN** `doup remove bun` is run
- **THEN** standard output starts with `✔ Removed bun`, then has a `✔ Added go@^0.1 (…)` line for the lock entry `go`
  gained

#### Scenario: Unused entry pruned

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.1`, both locked, & a lock with an unused entry for
  `ecosystem-javascript` at `^0.1`
- **WHEN** `doup remove bun` is run
- **THEN** standard output starts with `✔ Removed bun`, then has a `✔ Removed javascript@^0.1 (…)` line, & no line for
  `bun`'s own entry

#### Scenario: Stale entry of the same image

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.2`, locked, & a lock that also has an unused entry for
  `ecosystem-bun` at `^0.1`
- **WHEN** `doup remove bun` is run
- **THEN** standard output starts with `✔ Removed bun`, then has a `✔ Removed bun@^0.1 (…)` line for the stale entry

#### Scenario: Dry run with another plugin locked

- **GIVEN** a config with ecosystems `go@^0.1`, not locked yet, & `bun@^0.1`, locked
- **WHEN** `doup remove bun --dry-run` is run
- **THEN** standard output starts with `● Would remove bun`, has a `● Would add go@^0.1 (…)` line & ends with `Dry run:
  nothing written`

#### Scenario: Quiet

- **WHEN** `doup remove bun -qq` is run
- **THEN** no log is written, & the report is still written to standard output

## ADDED Requirements

### Requirement: Each plugin asked for gets one line

A removed plugin's line SHALL be `✔ Removed` & its name in the config, & the lock entry its `use` referred to SHALL get
no line of its own. A plugin not present's line SHALL be `○ Skipped`, the plugin as it was asked for & `, not present`.

#### Scenario: Removed

- **GIVEN** a config with ecosystems `go@^0.1` & `javascript@^0.1.6`, locked
- **WHEN** `doup remove javascript` is run
- **THEN** standard output has the line `✔ Removed javascript` & no line for its lock entry

#### Scenario: Not present, asked for by image

- **GIVEN** a config with no ecosystem using `ghcr.io/acme/doup-foo`
- **WHEN** `doup remove ghcr.io/acme/doup-foo` is run
- **THEN** standard output is `○ Skipped ghcr.io/acme/doup-foo, not present`

#### Scenario: Removed by id

- **GIVEN** a config with ecosystems `bun@^0.1` & `id: go-frontend` with `use: go@^0.1`, locked
- **WHEN** `doup remove go-frontend` is run
- **THEN** standard output starts with `✔ Removed go-frontend`, & has no line for its lock entry

#### Scenario: Several plugins

- **GIVEN** a config with the platform `github` & ecosystems `bun`, `javascript`, `go` & `cargo`
- **WHEN** `doup remove javascript go cargo` is run
- **THEN** standard output starts with `✔ Removed javascript`, `✔ Removed go` & `✔ Removed cargo`, in that order

### Requirement: The files written are logged

When `doup remove` writes the repo config or the lock file, it SHALL log at `debug` that it wrote each, with its path.

#### Scenario: Verbose

- **WHEN** `doup remove bun -vv` is run
- **THEN** standard error has a debug record for `doup.yaml` & one for `doup.lock`, each with its path, & standard
  output names neither
