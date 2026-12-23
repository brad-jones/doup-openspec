# cli/self-update Specification

## Purpose

Defines the `doup self-update` command: how a user updates doup to its latest release & upgrades the plugins of the repo
they're in, how it asks before changing anything, hands over to the new doup, & what it reports & exits with.

## Requirements

### Requirement: Self-update updates doup, then upgrades the plugins

`doup self-update` SHALL first update doup to its latest release, as `self-update/releases` & `self-update/install`
define, & then upgrade the plugins of the repo config found at, or above, the current directory, as `core/upgrade`
defines. `--dir DIR` SHALL start the search from `DIR` instead. The plugins SHALL be upgraded whether or not doup was
updated. It SHALL take no positional arguments.

#### Scenario: Both updated

- **GIVEN** doup `0.1.2`, a latest release `0.2.0`, & a repo whose `doup.yaml` uses `go@^0.2` locked to `0.2.0`, with a
  newer `0.2.1` published
- **WHEN** `doup self-update --yes` is run at the repo's root
- **THEN** doup is replaced by `0.2.0`, & `go` is locked to `0.2.1`

#### Scenario: Already up to date

- **GIVEN** doup `0.2.0`, the latest release
- **WHEN** `doup self-update --yes` is run in a repo
- **THEN** doup isn't replaced, & the repo's plugins are still upgraded

#### Scenario: Given directory

- **GIVEN** a repo at `../app` with `doup.yaml` at its root
- **WHEN** `doup self-update --yes --dir ../app/src` is run
- **THEN** the plugins of `../app/doup.yaml` are upgraded into `../app/doup.lock`

#### Scenario: Positional argument

- **WHEN** `doup self-update go` is run
- **THEN** it fails with a usage error, & nothing is checked, downloaded or written

### Requirement: No repo config is nothing to upgrade

When no repo config is found, `doup self-update` SHALL say there are no plugins to upgrade, & succeed. A repo config
that is found but can't be read SHALL fail.

#### Scenario: Outside a repo

- **GIVEN** a directory with no repo config at or above it
- **WHEN** `doup self-update --yes` is run there
- **THEN** doup is updated as needed, the report says there are no plugins to upgrade, & it exits with status `0`

#### Scenario: Unreadable config

- **GIVEN** a repo whose `doup.yaml` isn't valid YAML
- **WHEN** `doup self-update --yes` is run there
- **THEN** it fails naming `doup.yaml`, exits with a non-zero status, & neither `doup.yaml` nor `doup.lock` is changed

### Requirement: Latest raises plugin ranges

`doup self-update --latest` SHALL upgrade the plugins with `latest`, raising each range that doesn't reach its image's
newest release, as `core/upgrade` defines. Without it, the repo config SHALL never be changed.

#### Scenario: Past the range

- **GIVEN** a `doup.yaml` that uses `go@^0.1`, & a published `0.2.0`
- **WHEN** `doup self-update --yes --latest` is run
- **THEN** `doup.yaml` has `go@^0.2.0`, & `doup.lock` pins `go` to `0.2.0`

### Requirement: Self-update asks before changing anything

Unless `--yes` is given, `doup self-update` SHALL ask on standard error, & read the answer from standard input, before
replacing doup & before writing `doup.yaml` or `doup.lock`. Before asking to write them, it SHALL show what would
change, as its report would, & a yes SHALL write exactly what it showed. When nothing would be written, it SHALL NOT
ask. `--yes` SHALL answer yes to every question.

#### Scenario: Asked to update doup

- **GIVEN** doup `0.1.2` & a latest release `0.2.0`
- **WHEN** `doup self-update` is run in a terminal
- **THEN** it asks whether to update doup `0.1.2` to `0.2.0` before downloading anything

#### Scenario: Asked to write the files

- **GIVEN** a repo whose `go@^0.1` is locked to `0.1.3`, & a newer `0.1.4`
- **WHEN** `doup self-update` is run in a terminal
- **THEN** it shows `go` would be upgraded from `0.1.3` to `0.1.4`, & asks before writing `doup.lock`

#### Scenario: Nothing to write

- **GIVEN** a repo whose plugins are all locked to their highest tags
- **WHEN** `doup self-update` is run in a terminal
- **THEN** it doesn't ask about the plugins, & reports every plugin up to date

### Requirement: Answers

An answer of `y` or `yes` SHALL be yes, & `n` or `no` SHALL be no, in any case. An empty answer SHALL be the question's
default, & any other answer SHALL ask again. The default SHALL be yes, except to update a package managed install, when
it SHALL be no. Reaching the end of standard input SHALL be no.

#### Scenario: Default

- **GIVEN** doup isn't package managed & a newer release is out
- **WHEN** the user just presses Enter at the update question
- **THEN** doup is updated

#### Scenario: Package managed default

- **GIVEN** doup at `/opt/homebrew/bin/doup` & a newer release
- **WHEN** the user just presses Enter at the update question
- **THEN** doup is kept as it is

### Requirement: Declining keeps things as they are

Answering no to updating doup SHALL keep it, report it as kept, & go on to upgrade the plugins. Answering no to writing
the files SHALL leave both as they were & report that the plugins were left as they were. Either SHALL exit with status
`0`.

#### Scenario: Keep doup

- **WHEN** the user answers `n` to updating doup
- **THEN** doup isn't downloaded or replaced, the report says it was kept, & the plugins are still upgraded

#### Scenario: Keep the files

- **WHEN** the user answers `n` to writing `doup.lock`
- **THEN** `doup.lock` is unchanged, & it exits with status `0`

### Requirement: Asking needs a terminal

Without `--yes`, `doup self-update` SHALL fail with a usage error saying it asks before changing anything, so needs a
terminal, & that `--yes` skips asking, when standard input or standard error isn't a terminal. It SHALL fail before
contacting anything.

#### Scenario: In CI

- **GIVEN** standard input isn't a terminal
- **WHEN** `doup self-update` is run without `--yes`
- **THEN** it fails with a usage error naming `--yes`, & makes no request

### Requirement: The new doup upgrades the plugins

Once doup has been replaced, the new doup SHALL be run with the same arguments plus `--continue`, & SHALL upgrade the
plugins. `--continue` SHALL skip updating doup, SHALL be accepted by every release from now on, & SHALL NOT be shown in
help. The exit status of `doup self-update` SHALL then be the new doup's.

#### Scenario: Handed over

- **GIVEN** doup `0.2.0` replaced doup `0.1.9`, which ran `doup self-update --yes --dir app`
- **WHEN** the plugins are upgraded
- **THEN** they are upgraded by doup `0.2.0`, run as `doup self-update --yes --dir app --continue`

#### Scenario: Continue

- **WHEN** `doup self-update --continue --yes` is run
- **THEN** no release is looked for, & only the plugins are upgraded

### Requirement: The hand over is checked first

Before handing over, doup SHALL check the new doup accepts it, by running it with the same arguments plus `--continue
--help`. When that can't be started or exits with a non-zero status, doup SHALL fail saying it was updated to the new
version but the plugins weren't upgraded, & to run `doup self-update` again, & SHALL NOT hand over.

#### Scenario: New release without the hand over

- **GIVEN** doup was replaced by a release whose doup has no `self-update` command
- **WHEN** doup would hand over to it
- **THEN** it fails saying doup was updated to that release but the plugins weren't upgraded, & to run `doup
  self-update` again

#### Scenario: New doup can't be run

- **GIVEN** doup was replaced by `0.2.0`, but the new executable can't be started
- **WHEN** doup would hand over to it
- **THEN** it fails saying doup was updated to `0.2.0` but the plugins weren't upgraded, & to run `doup self-update`
  again

### Requirement: A report is written

`doup self-update` SHALL write a report to standard output: a line saying what became of doup (updated from its old to
its new version at its path, up to date, kept, a development build, or no archive for the platform), then, in the line
format `doup lock` uses, every locked plugin, kept ones included, with any raised range & newer release outside its
range, & every removed entry, & last what became of each file. Logs & errors SHALL never be written to standard output.

#### Scenario: Updated

- **GIVEN** doup `0.1.2` at `~/.local/bin/doup` & a latest release `0.2.0`
- **WHEN** `doup self-update --yes` succeeds outside any repo
- **THEN** standard output says doup was updated from `0.1.2` to `0.2.0` at `~/.local/bin/doup`, & that there are no
  plugins to upgrade

#### Scenario: Newer release outside the range

- **GIVEN** a repo whose `go@^0.1` is locked to `0.1.3`, the highest `0.1.x`, & a published `0.2.0`
- **WHEN** `doup self-update --yes` is run
- **THEN** standard output shows `go` kept at `0.1.3`, notes `0.2.0` is outside `^0.1` & that `--latest` upgrades to it,
  & says `doup.lock` is up to date

#### Scenario: Range raised

- **GIVEN** a repo whose `go@^0.1` is locked to `0.1.3`, & a published `0.2.0`
- **WHEN** `doup self-update --yes --latest` is run
- **THEN** standard output shows `go` upgraded from `0.1.3` to `0.2.0`, its `use` changed from `go@^0.1` to `go@^0.2.0`,
  & that `doup.yaml` & `doup.lock` were written

### Requirement: Progress is shown on standard error

`doup self-update` SHALL write a progress line to standard error as it checks for a newer doup, downloads an archive
(naming it & its size), verifies it, & checks the plugins, silenced as `cli/logging` defines. Questions, & what would
change before a question, SHALL be shown whatever the log level.

#### Scenario: Quiet

- **WHEN** `doup self-update -q` is run in a terminal & doup would be updated
- **THEN** no progress line is written, & the update question is still asked

### Requirement: The exit status says whether self-update succeeded

`doup self-update` SHALL exit with status `0` when it finished, whatever was updated, kept or declined. It SHALL exit
with a non-zero status when anything failed, eg: finding the release, verifying or installing it, or upgrading the
plugins, & when it is given invalid flags or arguments.

#### Scenario: Verification fails

- **GIVEN** a latest release whose archive's provenance can't be verified
- **WHEN** `doup self-update --yes` is run
- **THEN** it exits with a non-zero status, doup is unchanged & the plugins aren't upgraded

### Requirement: Interrupting cancels self-update

An interrupt or termination signal SHALL cancel `doup self-update`: every request SHALL stop, doup SHALL be left as it
was unless it was already replaced, `doup.yaml` & `doup.lock` SHALL be left as they were, & doup SHALL exit with a
non-zero status.

#### Scenario: Ctrl+C at a question

- **WHEN** the user presses Ctrl+C while doup asks whether to write `doup.lock`
- **THEN** doup exits with a non-zero status, & `doup.lock` is unchanged
