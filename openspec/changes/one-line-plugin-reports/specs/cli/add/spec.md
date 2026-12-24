# Spec Delta

## MODIFIED Requirements

### Requirement: Dry run

`doup add --dry-run` SHALL add as a dry run: it resolves everything & writes the same report as a real run, but each
change's line starts `●` & `Would add` or `Would remove` in place of `✔ Added` or `✔ Removed`, & when the config would
be edited the report ends with `Dry run: nothing written`.

#### Scenario: Dry run

- **WHEN** `doup add bun --dry-run` is run
- **THEN** standard output starts with a `● Would add bun@^<highest release> (…)` line with its pin & ends with `Dry
  run: nothing written`, & neither `doup.yaml` nor `doup.lock` is changed

### Requirement: A report is written at the end

Once adding succeeds, `doup add` SHALL write a report to standard output: a line per plugin asked for, in the order
asked, then a line, as `doup lock` writes it, per lock entry added or removed other than an added plugin's own, a
present plugin's included. Kept entries SHALL get no line, & the report SHALL NOT name the files written, nor say
whether they were. Logs & errors SHALL never be written to standard output.

#### Scenario: Added & present

- **GIVEN** a development build of doup (so no `doup` ecosystem is locked), a config with ecosystem `go@^0.1` & every
  plugin, the platform included, locked
- **WHEN** `doup add bun go` is run
- **THEN** standard output is a `✔ Added bun@^<highest release> (…)` line with its pin, then `○ Skipped go@^0.1, already
  present`, & nothing else

#### Scenario: Everything present

- **GIVEN** a config with ecosystem `go@^0.1`
- **WHEN** `doup add go` is run
- **THEN** standard output is `○ Skipped go@^0.1, already present` & nothing else, & neither file is written

#### Scenario: Another plugin locked too

- **GIVEN** a config with ecosystem `go@^0.1` that isn't locked yet
- **WHEN** `doup add bun` is run
- **THEN** standard output starts with a `✔ Added bun@^<highest release> (…)` line, then has a `✔ Added go@^0.1 (…)`
  line for the lock entry `go` gained

#### Scenario: Present but not yet locked

- **GIVEN** a config with ecosystem `go@^0.1` that isn't locked yet
- **WHEN** `doup add bun go` is run
- **THEN** standard output starts with `✔ Added bun@…`, then `○ Skipped go@^0.1, already present`, then has a `✔ Added
  go@^0.1 (…)` line for the lock entry `go` gained

#### Scenario: Dry run with an entry pruned

- **GIVEN** a lock with an unused entry for `ecosystem-javascript` at `^0.1`
- **WHEN** `doup add bun --dry-run` is run
- **THEN** standard output has a `● Would add bun@…` line, a `● Would remove javascript@^0.1 (…)` line & `Dry run:
  nothing written`

#### Scenario: Unused entry pruned

- **GIVEN** a lock with an unused entry for `ecosystem-javascript` at `^0.1`
- **WHEN** `doup add bun` is run
- **THEN** standard output has the `✔ Added bun@…` line, then a `✔ Removed javascript@^0.1 (…)` line

#### Scenario: No version tags

- **GIVEN** an image `ghcr.io/acme/doup-foo` with only the tag `latest`
- **WHEN** `doup add ghcr.io/acme/doup-foo` is run
- **THEN** its line is `✔ Added ghcr.io/acme/doup-foo (ghcr.io/acme/doup-foo:latest@…), no version tags, using latest`

#### Scenario: Quiet

- **WHEN** `doup add bun -qq` is run
- **THEN** no log is written, & the report is still written to standard output

## ADDED Requirements

### Requirement: Each plugin asked for gets one line

An added plugin's line SHALL be `✔ Added`, the `use` written & its lock pin in brackets, as `doup lock` writes them, or
no brackets when it isn't locked (eg: pinned to a digest). An image without version tags SHALL end its line with `, no
version tags, using latest`. A present plugin's line SHALL be `○ Skipped`, its existing `use` & `, already present`.

#### Scenario: Official plugin

- **GIVEN** `ecosystem-javascript`'s highest release `0.1.6`
- **WHEN** `doup add javascript` is run
- **THEN** its line is `✔ Added javascript@^0.1.6 (ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.1.6@…)`

#### Scenario: Several plugins

- **WHEN** `doup add javascript go cargo` is run on a config with none of them
- **THEN** standard output starts with three `✔ Added` lines, for `javascript`, `go` & `cargo` in that order

#### Scenario: Pinned to a digest

- **WHEN** `doup add ghcr.io/acme/doup-foo@sha256:<digest>` is run
- **THEN** its line is `✔ Added ghcr.io/acme/doup-foo@sha256:<digest>`, with no brackets

### Requirement: The files written are logged

When `doup add` writes the repo config or the lock file, it SHALL log at `debug` that it wrote each, with its path.

#### Scenario: Verbose

- **WHEN** `doup add bun -vv` is run
- **THEN** standard error has a debug record for `doup.yaml` & one for `doup.lock`, each with its path, & standard
  output names neither
