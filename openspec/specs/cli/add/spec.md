# cli/add Specification

## Purpose

Defines the `doup add` command: how a user adds ecosystem plugins to a repo config & locks them in one step, & what the
command reports & exits with.

## Requirements

### Requirement: Add adds the given plugins

`doup add PLUGIN...` SHALL add each `PLUGIN` to the repo config found at, or above, the current directory, & lock it
into the `doup.lock` beside it, as adding defines. `--dir DIR` SHALL start the search from `DIR` instead. A script
`PLUGIN` SHALL be read from the repo config's dir, as `doup remove` reads one, not from the current dir or `DIR`. With
no repo config, it SHALL fail saying where it looked, & write nothing.

#### Scenario: Add an official plugin

- **GIVEN** a repo whose `doup.yaml` uses `github@^0.1` & `go@^0.1`
- **WHEN** `doup add bun` is run at the repo's root
- **THEN** `doup.yaml` gains an ecosystem `bun@^<highest release>`, & `doup.lock` pins it to a tag & its digest

#### Scenario: Add a script plugin

- **GIVEN** a repo with `doup.yaml` & `.doup/ecosystems/apm.ts` at its root
- **WHEN** `doup add ./.doup/ecosystems/apm.ts` is run at the repo's root
- **THEN** `doup.yaml` gains an ecosystem with `use: ./.doup/ecosystems/apm.ts`, the report shows it as added, &
  `doup.lock` has no entry for it

#### Scenario: Script with a given directory

- **GIVEN** a repo at `../app` with `doup.yaml` at its root & `tools/apm.ts`
- **WHEN** `doup add ./tools/apm.ts --dir ../app/tools` is run
- **THEN** `../app/doup.yaml` gains an ecosystem with `use: ./tools/apm.ts`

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

### Requirement: Failures leave both files as they were

When any plugin can't be added or locked (eg: it is rejected, no tag is in its range, or its registry refuses or can't
be reached), `doup add` SHALL fail with an error naming the plugin & showing its whole chain of causes. Both the repo
config & the lock file SHALL be left as they were. No error or log SHALL show a credential or token.

#### Scenario: Image that doesn't exist

- **WHEN** `doup add ghcr.io/acme/does-not-exist` is run anonymously
- **THEN** it fails naming the plugin & saying the registry refused access, the image may not exist or may not be
  public, & `doup.yaml` & `doup.lock` are unchanged

#### Scenario: Script plugin

- **WHEN** `doup add ./.doup/ecosystems/custom.py` is run
- **THEN** it fails saying Python script plugins are not supported yet, & nothing is written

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
