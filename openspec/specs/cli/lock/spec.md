# cli/lock Specification

## Purpose

Defines the `doup lock` command: how a user pins the image plugins of a repo config into `doup.lock`, upgrades every or
some of them, & what the command reports & exits with.

## Requirements

### Requirement: Lock locks the repo config's plugins

`doup lock` SHALL lock the repo config found at, or above, the current directory into the `doup.lock` beside it, as
locking defines: plugins already locked are kept, new ones are resolved & unused entries are removed. `--dir DIR` SHALL
start the search from `DIR` instead. With no repo config, it SHALL fail saying where it looked, & write nothing.

#### Scenario: First lock

- **GIVEN** a repo whose `doup.yaml` uses `github@^0.1` & `go@^0.1`, & no `doup.lock`
- **WHEN** `doup lock` is run at the repo's root
- **THEN** a `doup.lock` is written beside `doup.yaml`, pinning both plugins to a `0.1.x` tag & its digest

#### Scenario: Given directory

- **GIVEN** a repo at `../app` with `doup.yaml` at its root
- **WHEN** `doup lock --dir ../app/src` is run
- **THEN** `../app/doup.yaml` is locked into `../app/doup.lock`

#### Scenario: No config

- **WHEN** `doup lock` is run in a repo without a repo config
- **THEN** it fails with an error saying no repo config was found & where it looked, & nothing is written

### Requirement: Upgrade re-resolves every or the named plugins

`doup lock --upgrade` SHALL re-resolve every plugin, & `doup lock --upgrade NAME...` only the plugins named, as
locking's upgrade defines. A plugin is named by its id, or else by its reference's name (eg: `go` for `use: go@^0.1`).
Upgrading SHALL never change the repo config.

#### Scenario: Upgrade every plugin

- **GIVEN** a lock with `go@^0.1` pinned to `0.1.0`, & a newer `0.1.1` published
- **WHEN** `doup lock --upgrade` is run
- **THEN** `go@^0.1` is pinned to `0.1.1`, & `doup.yaml` is unchanged

#### Scenario: Upgrade one plugin

- **GIVEN** a lock pinning `github@^0.1` & `go@^0.1`, & newer tags of both published
- **WHEN** `doup lock --upgrade go` is run
- **THEN** only `go@^0.1` is re-resolved, & `github@^0.1` is kept as it was

#### Scenario: Unknown name

- **WHEN** `doup lock --upgrade nope` is run & the repo config has no plugin named `nope`
- **THEN** it fails naming `nope`, nothing is resolved & the lock is unchanged

### Requirement: Names need --upgrade

`doup lock` SHALL accept plugin names only with `--upgrade`. Names without it SHALL be a usage error, & nothing SHALL be
resolved or written.

#### Scenario: Name without --upgrade

- **WHEN** `doup lock go` is run
- **THEN** it fails with a usage error saying names need `--upgrade`, & nothing is resolved or written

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

### Requirement: Failures leave the lock as it was

When locking any plugin fails (eg: no tag in its range, or its registry refuses or can't be reached), `doup lock` SHALL
fail with an error naming the plugin & showing its whole chain of causes, & the lock file SHALL be left as it was. No
error or log SHALL show a credential or token.

#### Scenario: No tag in range

- **GIVEN** a config using `go@^9`, & no published tag in that range
- **WHEN** `doup lock` is run
- **THEN** it fails naming `go`, its image & `^9`, & `doup.lock` is unchanged

#### Scenario: Image that doesn't exist

- **GIVEN** a config using `ghcr.io/acme/does-not-exist@^1`
- **WHEN** `doup lock` is run anonymously
- **THEN** it fails naming the plugin & saying the registry refused access, the image may not exist or may not be
  public, & `doup.lock` is unchanged

### Requirement: The exit status says whether locking succeeded

`doup lock` SHALL exit with status `0` when every plugin was locked, whether or not the lock was written. Otherwise it
SHALL exit with a non-zero status, as it SHALL when it is given invalid flags or arguments.

#### Scenario: Success

- **WHEN** `doup lock` locks every plugin
- **THEN** it exits with status `0`

#### Scenario: Failure

- **WHEN** `doup lock` fails to lock a plugin
- **THEN** it exits with a non-zero status & writes no report

### Requirement: Interrupting cancels locking

An interrupt or termination signal SHALL cancel locking: every registry request SHALL stop, the lock file SHALL be left
as it was, & doup SHALL exit with a non-zero status.

#### Scenario: Ctrl+C while resolving

- **GIVEN** `doup lock` waiting on a slow registry
- **WHEN** the user presses Ctrl+C
- **THEN** doup exits with a non-zero status, & `doup.lock` is unchanged
