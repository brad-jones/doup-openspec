# cli/add Specification

## Purpose

Defines the `doup add` command: how a user adds ecosystem plugins to a repo config & locks them in one step, & what the
command reports & exits with.

## Requirements

### Requirement: Add adds the given plugins

`doup add PLUGIN...` SHALL add each `PLUGIN` to the repo config found at, or above, the current directory, & lock it
into the `doup.lock` beside it, as adding defines. `--dir DIR` SHALL start the search from `DIR` instead. With no repo
config, it SHALL fail saying where it looked, & write nothing.

#### Scenario: Add an official plugin

- **GIVEN** a repo whose `doup.yaml` uses `github@^0.1` & `go@^0.1`
- **WHEN** `doup add bun` is run at the repo's root
- **THEN** `doup.yaml` gains an ecosystem `bun@^<highest release>`, & `doup.lock` pins it to a tag & its digest

#### Scenario: Given directory

- **GIVEN** a repo at `../app` with `doup.yaml` at its root
- **WHEN** `doup add bun --dir ../app/src` is run
- **THEN** `../app/doup.yaml` is edited & locked into `../app/doup.lock`

#### Scenario: No config

- **WHEN** `doup add bun` is run in a repo without a repo config
- **THEN** it fails with an error saying no repo config was found & where it looked, & nothing is written

### Requirement: At least one plugin is needed

`doup add` SHALL need at least one `PLUGIN`. Without any it SHALL be a usage error, & nothing SHALL be resolved or
written.

#### Scenario: No plugins

- **WHEN** `doup add` is run
- **THEN** it fails with a usage error, & nothing is resolved or written

### Requirement: Dry run

`doup add --dry-run` SHALL add as a dry run: it resolves everything & writes the same report as a real run, saying each
new plugin would be added & that nothing was written.

#### Scenario: Dry run

- **WHEN** `doup add bun --dry-run` is run
- **THEN** standard output shows `bun` as would add with its `use` & lock entry, & that nothing was written, & neither
  `doup.yaml` nor `doup.lock` is changed

### Requirement: A report is written at the end

Once adding succeeds, `doup add` SHALL write a report to standard output:

- one line per plugin asked for, in the order asked, saying added (or would add) or present, with its name & `use`, &
  noting an image without version tags;
- when the config was or would be edited, the lock's lines for added, upgraded & removed entries, as `doup lock` lists
  them;
- & last, one line saying what became of both files, as the next requirement describes.

Logs & errors SHALL never be written to standard output.

#### Scenario: Added & present

- **GIVEN** a config with ecosystem `go@^0.1`, locked
- **WHEN** `doup add bun go` is run
- **THEN** standard output shows `bun` added with its `use`, `go` present with `go@^0.1`, the lock's line with `bun`
  added, & a last line saying `doup.yaml` & `doup.lock` were written, & has no lock line for `go`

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

### Requirement: The report's last line says what became of both files

The last line of `doup add`'s report SHALL say, naming each file by its path, that the config is unchanged when every
plugin is present, that nothing was written in a dry run, & otherwise that the config was written together with whether
the lock file was written, is up to date, or has no plugins to lock. When the config is written, it SHALL NOT get a
separate `wrote <config>` line.

#### Scenario: Both written

- **GIVEN** a config with ecosystem `go@^0.1`, locked
- **WHEN** `doup add bun` is run
- **THEN** the report's last line is `wrote <config> & <lock>`, & no other line says the config was written

#### Scenario: Lock up to date

- **GIVEN** a config with ecosystem `go@^0.1`, locked
- **WHEN** `doup add ghcr.io/acme/doup-foo@sha256:ab…` is run
- **THEN** the report's last line is `wrote <config>, <lock> is up to date`

#### Scenario: Nothing to lock

- **GIVEN** a config whose platform & only ecosystem are pinned to digests, & no `doup.lock`, run by a doup that isn't a
  release (so no implicit `doup` ecosystem is locked)
- **WHEN** `doup add ghcr.io/acme/doup-foo@sha256:ab…` is run
- **THEN** the report's last line is `wrote <config>, no plugins to lock`, & no `doup.lock` is written

#### Scenario: Dry run ending

- **WHEN** `doup add bun --dry-run` is run
- **THEN** the report's last line is `dry run: nothing written`

### Requirement: Failures leave both files as they were

When any plugin can't be added or locked (eg: it is rejected, no tag is in its range, or its registry refuses or can't
be reached), `doup add` SHALL fail with an error naming the plugin & showing its whole chain of causes. Both the repo
config & the lock file SHALL be left as they were. No error or log SHALL show a credential or token.

#### Scenario: Image that doesn't exist

- **WHEN** `doup add ghcr.io/acme/does-not-exist` is run anonymously
- **THEN** it fails naming the plugin & saying the registry refused access, the image may not exist or may not be
  public, & `doup.yaml` & `doup.lock` are unchanged

#### Scenario: Script plugin

- **WHEN** `doup add ./.doup/ecosystems/apm.ts` is run
- **THEN** it fails saying script plugins are not supported yet & must be added by hand, & nothing is written

### Requirement: The exit status says whether adding succeeded

`doup add` SHALL exit with status `0` when every plugin was added or present & the lock succeeded, whether or not
anything was written. Otherwise it SHALL exit with a non-zero status, as it SHALL when it is given invalid flags or
arguments.

#### Scenario: Success

- **WHEN** `doup add` adds every plugin
- **THEN** it exits with status `0`

#### Scenario: Failure

- **WHEN** `doup add` fails to add a plugin
- **THEN** it exits with a non-zero status & writes no report

### Requirement: Interrupting cancels adding

An interrupt or termination signal SHALL cancel adding: every registry request SHALL stop, the repo config & the lock
file SHALL be left as they were, & doup SHALL exit with a non-zero status.

#### Scenario: Ctrl+C while resolving

- **GIVEN** `doup add bun` waiting on a slow registry
- **WHEN** the user presses Ctrl+C
- **THEN** doup exits with a non-zero status, & `doup.yaml` & `doup.lock` are unchanged
