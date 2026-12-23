# Spec Delta

## MODIFIED Requirements

### Requirement: A report is written at the end

Once removing succeeds, `doup remove` SHALL write a report to standard output:

- one line per plugin asked for, in the order asked, saying removed (or would remove) with its name & `use`, or not
  present with its name;
- when the config was or would be edited, the lock's lines for added, upgraded & removed entries, as `doup lock` lists
  them;
- & last, one line saying what became of the config & the lock file.

Logs & errors SHALL never be written to standard output.

#### Scenario: Removed & not present

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.1`, both locked
- **WHEN** `doup remove bun npm` is run
- **THEN** standard output shows `bun` removed with `bun@^0.1`, `npm` not present, the lock's line with `bun`'s entry
  removed, & a last line saying `doup.yaml` & `doup.lock` were written, & has no lock line for `go`

#### Scenario: Config written but the lock up to date

- **GIVEN** a config with ecosystems `go@^0.1`, locked, & `ghcr.io/acme/doup-foo@sha256:ab…`
- **WHEN** `doup remove acme-doup-foo` is run
- **THEN** standard output shows it removed, & a last line saying `doup.yaml` was written & `doup.lock` is up to date

#### Scenario: Nothing present

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `doup remove npm` is run
- **THEN** standard output shows `npm` not present & that `doup.yaml` is unchanged, with no lock lines, & neither file
  is written

#### Scenario: Quiet

- **WHEN** `doup remove bun -qq` is run
- **THEN** no log is written, & the report is still written to standard output

## ADDED Requirements

### Requirement: The report's last line says what became of both files

The last line of `doup remove`'s report SHALL say, with each file's path, that the config is unchanged when no plugin is
present, that nothing was written in a dry run, & otherwise that the config was written together with whether the lock
file was written, is up to date, or has no plugins to lock. The config SHALL NOT get a line of its own.

#### Scenario: Both written

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.1`, both locked
- **WHEN** `doup remove bun` is run
- **THEN** the report's last line is `wrote <config> & <lock>`, & no other line says the config was written

#### Scenario: Lock up to date

- **GIVEN** a config with ecosystems `go@^0.1`, locked, & `ghcr.io/acme/doup-foo@sha256:ab…`
- **WHEN** `doup remove acme-doup-foo` is run
- **THEN** the report's last line is `wrote <config>, <lock> is up to date`

#### Scenario: Nothing to lock

- **GIVEN** a config with ecosystems `ghcr.io/acme/doup-bar@sha256:cd…` & `./.doup/ecosystems/apm.ts`, & no `doup.lock`,
  run by a doup that isn't a release (so no implicit `doup` ecosystem is locked)
- **WHEN** `doup remove apm` is run
- **THEN** the report's last line is `wrote <config>, no plugins to lock`, & no `doup.lock` is written

#### Scenario: Unchanged

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `doup remove npm` is run
- **THEN** the report's last line is `<config> is unchanged`

#### Scenario: Dry run ending

- **WHEN** `doup remove bun --dry-run` is run
- **THEN** the report's last line is `dry run: nothing written`
