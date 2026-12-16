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
run, saying each present plugin would be removed. When the config would be edited, the report SHALL end saying nothing
was written, in place of saying the config & the lock file were written.

#### Scenario: Dry run

- **WHEN** `doup remove bun --dry-run` is run
- **THEN** standard output shows `bun` as would remove with its `use` & the lock's entries, & that nothing was written,
  & neither `doup.yaml` nor `doup.lock` is changed

### Requirement: A report is written at the end

Once removing succeeds, `doup remove` SHALL write a report to standard output:

- one line per plugin asked for, in the order asked, saying removed (or would remove) with its name & `use`, or not
  present with its name;
- the config file's path, saying whether it was written or is unchanged;
- & then, when the config was or would be edited, the lock's report, as `doup lock` writes it.

Logs & errors SHALL never be written to standard output.

#### Scenario: Removed & not present

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `doup remove bun npm` is run
- **THEN** standard output shows `bun` removed with `bun@^0.1`, `npm` not present, that `doup.yaml` was written, & the
  lock's report with `bun`'s entry removed & that the lock was written

#### Scenario: Nothing present

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `doup remove npm` is run
- **THEN** standard output shows `npm` not present & that `doup.yaml` is unchanged, with no lock report, & neither file
  is written

#### Scenario: Quiet

- **WHEN** `doup remove bun -qq` is run
- **THEN** no log is written, & the report is still written to standard output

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
