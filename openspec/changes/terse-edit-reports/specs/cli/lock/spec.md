# Spec Delta

## MODIFIED Requirements

### Requirement: A report is written at the end

Once locking succeeds, `doup lock` SHALL write a report to standard output, one line each for:

- every plugin added or upgraded, in config order, saying which, with its name, image, tag & digest;
- every removed entry;
- & last, the lock file's path, saying whether it was written or already up to date.

Plugins whose entry was kept as it was SHALL NOT be listed, at any log level. Logs & errors SHALL never be written to
standard output.

#### Scenario: Added, kept & removed

- **GIVEN** a lock pinning `github@^0.1` & an unused `bun@^0.1`, & a config using `github@^0.1` & `go@^0.1`
- **WHEN** `doup lock` is run
- **THEN** standard output shows `go` added with its image, tag & digest, the `bun@^0.1` entry removed, & that the lock
  was written, & has no line for `github`

#### Scenario: Upgraded

- **GIVEN** a lock pinning `github@^0.1` & `go@^0.1`, & a newer tag of `go` published
- **WHEN** `doup lock --upgrade` is run
- **THEN** standard output shows `go` upgraded with its new tag & digest, & that the lock was written, & has no line for
  `github`

#### Scenario: Upgrade with nothing newer

- **GIVEN** a lock pinning every plugin at the newest tag in its range, & no tag since moved
- **WHEN** `doup lock --upgrade` is run
- **THEN** standard output only says that the lock is up to date, & the file isn't written

#### Scenario: Up to date

- **GIVEN** a lock that already pins every plugin & has no unused entries
- **WHEN** `doup lock` is run
- **THEN** standard output only says that the lock is up to date, & the file isn't written

#### Scenario: Rewritten with every entry kept

- **GIVEN** a lock that pins every plugin & has no unused entries, but whose file differs from what doup would write
  (eg: it was reformatted by hand)
- **WHEN** `doup lock` is run
- **THEN** standard output only says that the lock was written

#### Scenario: Kept plugins at a verbose log level

- **GIVEN** a lock that already pins every plugin & has no unused entries
- **WHEN** `doup lock -vv` is run
- **THEN** standard output only says that the lock is up to date

#### Scenario: Nothing to lock

- **GIVEN** a repo config whose only plugins are pinned to digests or are scripts, & no `doup.lock`, run by a doup that
  isn't a release (so no implicit `doup` ecosystem is locked)
- **WHEN** `doup lock` is run
- **THEN** standard output says there are no plugins to lock, & no `doup.lock` is written

#### Scenario: Quiet

- **WHEN** `doup lock -qq` is run
- **THEN** no log is written, & the report is still written to standard output
