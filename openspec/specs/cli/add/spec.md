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
- the config file's path, saying whether it was written or is unchanged;
- & then, when the config was or would be edited, the lock's report, as `doup lock` writes it.

Logs & errors SHALL never be written to standard output.

#### Scenario: Added & present

- **GIVEN** a config with ecosystem `go@^0.1`
- **WHEN** `doup add bun go` is run
- **THEN** standard output shows `bun` added with its `use`, `go` present with `go@^0.1`, that `doup.yaml` was written,
  & the lock's report with `bun` added & that the lock was written

#### Scenario: Everything present

- **GIVEN** a config with ecosystem `go@^0.1`
- **WHEN** `doup add go` is run
- **THEN** standard output shows `go` present & that `doup.yaml` is unchanged, with no lock report, & neither file is
  written

#### Scenario: No version tags

- **GIVEN** an image `ghcr.io/acme/doup-foo` with only the tag `latest`
- **WHEN** `doup add ghcr.io/acme/doup-foo` is run
- **THEN** its line says it has no version tags & is using `latest`

#### Scenario: Quiet

- **WHEN** `doup add bun -qq` is run
- **THEN** no log is written, & the report is still written to standard output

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
