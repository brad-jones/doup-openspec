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

Once locking succeeds, `doup lock` SHALL write a report to standard output: a line per locked plugin, in config order,
then a line per removed entry, or `No plugins to lock` when there are neither. The report SHALL NOT name the lock file,
nor say whether it was written. Logs & errors SHALL never be written to standard output.

#### Scenario: Added, kept & removed

- **GIVEN** a development build of doup (so no `doup` ecosystem is locked), a lock pinning `github@^0.1` & an unused
  `bun@^0.1`, & a config using `github@^0.1` & `go@^0.1`
- **WHEN** `doup lock` is run
- **THEN** standard output is a `○ Kept github@^0.1 (…)` line, a `✔ Added go@^0.1 (…)` line & a `✔ Removed bun@^0.1 (…)`
  line, each with its pin, & nothing else

#### Scenario: Up to date

- **GIVEN** a development build of doup (so no `doup` ecosystem is locked), a lock that already pins every plugin & has
  no unused entries
- **WHEN** `doup lock` is run
- **THEN** standard output is a `○ Kept` line per plugin & nothing else, & the file isn't written

#### Scenario: Upgraded

- **GIVEN** a lock with `go@^0.1` pinned to `0.1.0`, & a newer `0.1.1` published
- **WHEN** `doup lock --upgrade go` is run
- **THEN** standard output has a `✔ Upgraded go@^0.1 (…:0.1.1@…)` line

#### Scenario: Nothing to lock

- **GIVEN** a repo config whose only plugins are pinned to digests or are scripts, & no `doup.lock`
- **WHEN** `doup lock` is run
- **THEN** standard output is `No plugins to lock`, & no `doup.lock` is written

#### Scenario: Quiet

- **WHEN** `doup lock -qq` is run
- **THEN** no log is written, & the report is still written to standard output

### Requirement: A lock line says what became of an entry

A lock line SHALL be a mark, a verb, the plugin's `use` & its pin in brackets: `✔ Added`, `✔ Upgraded` or `✔ Removed`
for a change, & `○ Kept` for an entry kept as it was. A plugin whose id isn't the name its `use` gives SHALL have `as
<id>` after its `use`. A removed entry SHALL be named as a `use` would name its image (an official plugin's short name,
any other image's repository) & its range or tag.

#### Scenario: Added official plugin

- **GIVEN** a config using `go@^0.1`, & `ecosystem-go`'s highest `0.1.x` tag `0.1.7`
- **WHEN** `doup lock` is run
- **THEN** its line is `✔ Added go@^0.1 (ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.1.7@sha256:<12 hex digits>)`

#### Scenario: Plugin with an id

- **GIVEN** a config with an ecosystem `id: go-frontend` & `use: go@^0.1`, already locked
- **WHEN** `doup lock` is run
- **THEN** its line starts `○ Kept go@^0.1 as go-frontend (`

#### Scenario: Removed entry

- **GIVEN** a lock with an entry for `ghcr.io/brad-jones/doup-openspec/ecosystem-javascript` with requirement `^0.1` &
  tag `0.1.6`, which no plugin uses
- **WHEN** `doup lock` is run
- **THEN** its line is `✔ Removed javascript@^0.1 (ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.1.6@…)`

#### Scenario: Removed exact tag entry

- **GIVEN** a lock with an entry for `ghcr.io/acme/doup-foo` with tag `latest` & no requirement, which no plugin uses
- **WHEN** `doup lock` is run
- **THEN** its line starts `✔ Removed ghcr.io/acme/doup-foo:latest (ghcr.io/acme/doup-foo:latest@`

### Requirement: A pin shows a short digest

A pin in a report SHALL be the image, its tag & its digest, as `<image>:<tag>@<digest>`, with the digest cut to its
algorithm & the first 12 hex digits of its hash. The lock file SHALL still hold every digest in full.

#### Scenario: Short digest

- **GIVEN** `go@^0.1` locked to tag `0.1.7` & digest
  `sha256:9122a7bd9c3588e4db34ada72c8eea8f8d561b3642b48565cd666b6c5c2bb1ec`
- **WHEN** its line is written
- **THEN** its pin is `ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.1.7@sha256:9122a7bd9c35`, & `doup.lock` holds the
  whole digest

### Requirement: The lock file written is logged

When `doup lock` writes the lock file, it SHALL log at `debug` that it wrote it, with its path. Nothing SHALL be logged
about the file when it isn't written.

#### Scenario: Verbose

- **GIVEN** a config with a plugin not yet locked
- **WHEN** `doup lock -vv` is run
- **THEN** standard error has a debug record saying `doup.lock` was written, with its path, & standard output doesn't
  name the file

#### Scenario: Default level

- **WHEN** `doup lock` writes the lock file at the default log level
- **THEN** nothing is logged about it, & standard output doesn't name the file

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
