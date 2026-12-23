# Spec Delta

## MODIFIED Requirements

### Requirement: A report is written at the end

Once adding succeeds, `doup add` SHALL write a report to standard output:

- one line per plugin asked for, in the order asked, saying added (or would add) or present, with its name & `use`, &
  noting an image without version tags;
- when the config was or would be edited, the lock's lines for added, upgraded & removed entries, as `doup lock` lists
  them;
- & last, one line saying what became of the config & the lock file.

Logs & errors SHALL never be written to standard output.

#### Scenario: Added & present

- **GIVEN** a config with ecosystem `go@^0.1`, locked
- **WHEN** `doup add bun go` is run
- **THEN** standard output shows `bun` added with its `use`, `go` present with `go@^0.1`, the lock's line with `bun`
  added, & a last line saying `doup.yaml` & `doup.lock` were written, & has no lock line for `go`

#### Scenario: Config written but the lock up to date

- **GIVEN** a config with ecosystem `go@^0.1`, locked
- **WHEN** `doup add ghcr.io/acme/doup-foo@sha256:ab…` is run
- **THEN** standard output shows it added, & a last line saying `doup.yaml` was written & `doup.lock` is up to date

#### Scenario: Everything present

- **GIVEN** a config with ecosystem `go@^0.1`
- **WHEN** `doup add go` is run
- **THEN** standard output shows `go` present & that `doup.yaml` is unchanged, with no lock lines, & neither file is
  written

#### Scenario: No version tags

- **GIVEN** an image `ghcr.io/acme/doup-foo` with only the tag `latest`
- **WHEN** `doup add ghcr.io/acme/doup-foo` is run
- **THEN** its line says it has no version tags & is using `latest`

#### Scenario: Quiet

- **WHEN** `doup add bun -qq` is run
- **THEN** no log is written, & the report is still written to standard output

## ADDED Requirements

### Requirement: The report's last line says what became of both files

The last line of `doup add`'s report SHALL say, with each file's path, that the config is unchanged when every plugin is
present, that nothing was written in a dry run, & otherwise that the config was written together with whether the lock
file was written, is up to date, or has no plugins to lock. The config SHALL NOT get a line of its own.

#### Scenario: Both written

- **GIVEN** a config with ecosystem `go@^0.1`, locked
- **WHEN** `doup add bun` is run
- **THEN** the report's last line is `wrote <config> & <lock>`, & no other line says the config was written

#### Scenario: Lock up to date

- **GIVEN** a config with ecosystem `go@^0.1`, locked
- **WHEN** `doup add ghcr.io/acme/doup-foo@sha256:ab…` is run
- **THEN** the report's last line is `wrote <config>, <lock> is up to date`

#### Scenario: Nothing to lock

- **GIVEN** a config whose only ecosystem is `ghcr.io/acme/doup-bar@sha256:cd…`, & no `doup.lock`, run by a doup that
  isn't a release (so no implicit `doup` ecosystem is locked)
- **WHEN** `doup add ghcr.io/acme/doup-foo@sha256:ab…` is run
- **THEN** the report's last line is `wrote <config>, no plugins to lock`, & no `doup.lock` is written

#### Scenario: Unchanged

- **GIVEN** a config with ecosystem `go@^0.1`
- **WHEN** `doup add go` is run
- **THEN** the report's last line is `<config> is unchanged`

#### Scenario: Dry run ending

- **WHEN** `doup add bun --dry-run` is run
- **THEN** the report's last line is `dry run: nothing written`
