# cli/remove Specification

## Purpose

Defines the `doup remove` command: how a user removes ecosystem plugins from a repo config & drops them from the lock in
one step, & what the command reports & exits with.

## Requirements

### Requirement: Remove removes the given plugins

`doup remove PLUGIN...` SHALL remove each `PLUGIN` from the repo config found at, or above, the current directory, &
lock the edited config into the `doup.lock` beside it, as removing defines. `--dir DIR` SHALL start the search from
`DIR` instead. With no repo config, it SHALL fail saying where it looked, & write nothing.

#### Scenario: Remove an official plugin

- **GIVEN** a repo whose `doup.yaml` uses `github@^0.1`, `go@^0.1` & `bun@^0.1`, all locked
- **WHEN** `doup remove bun` is run at the repo's root
- **THEN** `doup.yaml` no longer has `bun`, & `doup.lock` no longer has its entry

#### Scenario: Given directory

- **GIVEN** a repo at `../app` with `doup.yaml` at its root
- **WHEN** `doup remove bun --dir ../app/src` is run
- **THEN** `../app/doup.yaml` is edited & locked into `../app/doup.lock`

#### Scenario: No config

- **WHEN** `doup remove bun` is run in a repo without a repo config
- **THEN** it fails with an error saying no repo config was found & where it looked, & nothing is written

### Requirement: At least one plugin is needed

`doup remove` SHALL need at least one `PLUGIN`. Without any it SHALL be a usage error, & nothing SHALL be resolved or
written.

#### Scenario: No plugins

- **WHEN** `doup remove` is run
- **THEN** it fails with a usage error, & nothing is resolved or written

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

### Requirement: Failures leave both files as they were

When any plugin can't be removed, the repo config can't be loaded, or the edited config can't be locked (eg: another
plugin's registry can't be reached), `doup remove` SHALL fail with an error naming the plugin (or, when the config would
be left without an ecosystem, the config) & showing its whole chain of causes. Both the repo config & the lock file
SHALL be left as they were, except when only the lock can't be written. No error or log SHALL show a credential or
token.

#### Scenario: Version given

- **WHEN** `doup remove go@^0.1` is run
- **THEN** it fails saying plugins are removed by name alone, & `doup.yaml` & `doup.lock` are unchanged

#### Scenario: Last ecosystem

- **GIVEN** a config whose only ecosystem is `go@^0.1`
- **WHEN** `doup remove go` is run
- **THEN** it fails saying the config needs at least one ecosystem, & nothing is written

### Requirement: A lock that can't be written after the config is reported

When the repo config was written but the lock file then can't be, `doup remove` SHALL fail saying the config was
written, the lock file wasn't, & that `doup lock` retries, & SHALL leave the config edited.

#### Scenario: Lock write fails

- **GIVEN** a `doup.lock` that can't be written
- **WHEN** `doup remove bun` is run
- **THEN** it exits with a non-zero status saying `doup.yaml` was written & `doup.lock` wasn't, & `doup.yaml` no longer
  has `bun`

### Requirement: The exit status says whether removing succeeded

`doup remove` SHALL exit with status `0` when every plugin was removed or not present & the lock succeeded, whether or
not anything was written. Otherwise it SHALL exit with a non-zero status, as it SHALL when it is given invalid flags or
arguments.

#### Scenario: Success

- **WHEN** `doup remove` removes every plugin, or finds some not present
- **THEN** it exits with status `0`

#### Scenario: Failure

- **WHEN** `doup remove` fails to remove a plugin
- **THEN** it exits with a non-zero status & writes no report

### Requirement: Interrupting cancels removing

An interrupt or termination signal before writing starts SHALL cancel removing: every registry request SHALL stop, the
repo config & the lock file SHALL be left as they were, & doup SHALL exit with a non-zero status. A first interrupt once
writing has started SHALL NOT stop the writes.

#### Scenario: Ctrl+C while locking

- **GIVEN** `doup remove bun` locking another plugin against a slow registry
- **WHEN** the user presses Ctrl+C
- **THEN** doup exits with a non-zero status, & `doup.yaml` & `doup.lock` are unchanged
