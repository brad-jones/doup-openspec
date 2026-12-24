# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
