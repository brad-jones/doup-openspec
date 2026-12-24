# core/remove Specification

## Purpose

Defines how doup removes ecosystem plugins from a repo config: how each requested plugin is matched, when it is not
present or can't be removed, & how the edited config is locked into `doup.lock` without leaving either file half done.

## Requirements

### Requirement: Removing finds the repo config

Removing SHALL find the repo config from a start directory (the current directory by default) the same way locking does,
& edit that file. With no repo config it SHALL fail with a "no config" error saying where it looked, & write nothing. A
repo config that doesn't load (eg: one of its script plugins' files is missing) SHALL fail with the error loading gives,
& write nothing.

#### Scenario: From a subdirectory

- **GIVEN** a repo with `doup.yaml` at its root, with ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `go` is removed starting from its `src/` directory
- **THEN** that `doup.yaml` is edited & locked into the `doup.lock` beside it

#### Scenario: No config

- **WHEN** a plugin is removed in a repo without a repo config
- **THEN** it fails with a "no config" error, & nothing is written

#### Scenario: Script file deleted first

- **GIVEN** ecosystems `go@^0.1` & `./.doup/ecosystems/apm.ts`, & that script's file deleted
- **WHEN** `apm` is removed
- **THEN** it fails saying the script `./.doup/ecosystems/apm.ts` was not found, & nothing is written

### Requirement: Removing reads & keeps the config as written

Removing SHALL read the repo config as it is written in its file, ignoring every env override, & SHALL save it the way
saving a config keeps a file's comments & formatting. Only the removed ecosystems SHALL be taken out. Every other
ecosystem SHALL stay where it was, with its own comments, even one whose values are saved in another form than written
(eg: `network: true` or `network: "false"`).

#### Scenario: Comments kept

- **GIVEN** a `doup.yaml` with a comment above each of the ecosystems `go@^0.1`, `bun@^0.1` & `npm@^0.1`
- **WHEN** `bun` is removed
- **THEN** the file holds `go@^0.1` & then `npm@^0.1`, each under its own comment, & `bun`'s comment is gone

#### Scenario: Comments kept on a value saved in another form

- **GIVEN** a `doup.yaml` with a comment above each of the ecosystems `go@^0.1` with `network: true`, `bun@^0.1` &
  `npm@^0.1`
- **WHEN** `bun` is removed
- **THEN** the file holds `go@^0.1` & then `npm@^0.1`, each under its own comment, & `bun`'s comment is gone

#### Scenario: Env override ignored

- **GIVEN** `doup.yaml` with ecosystems `go@^0.1` & `bun@^0.1`, & `DOUP_REPO_ECOSYSTEMS__0__USE=npm@^0.1` set
- **WHEN** `bun` is removed
- **THEN** the file still has `go@^0.1`, & the lock pins `go@^0.1`

### Requirement: A plugin is matched by name

A plugin to remove SHALL match the ecosystem whose name (see the repo-config capability) is exactly that plugin, whether
the name is its `id` or derived from its `use`. A name match SHALL be used before any other match.

#### Scenario: Derived name

- **GIVEN** ecosystems `go@^0.1` & `ghcr.io/acme/doup-npm:1.0.0`
- **WHEN** `acme-doup-npm` is removed
- **THEN** the `ghcr.io/acme/doup-npm:1.0.0` ecosystem is removed

#### Scenario: Named by id

- **GIVEN** ecosystems `go@^0.1` & one with `id: go-frontend` & `use: go@^0.2`
- **WHEN** `go-frontend` is removed
- **THEN** only the ecosystem with `id: go-frontend` is removed

#### Scenario: Script plugin by name

- **GIVEN** ecosystems `go@^0.1` & `./.doup/ecosystems/apm.ts`
- **WHEN** `apm` is removed
- **THEN** the script ecosystem is removed

### Requirement: A plugin is otherwise matched by reference

A plugin that matches no name SHALL be read as an ecosystem's `use` is (see the plugin-references capability). It SHALL
then match the ecosystem with the same image, whatever that ecosystem's version or `id`, or for a script the ecosystem
with the same script path. A plugin that isn't a valid reference SHALL fail naming it & why.

#### Scenario: Same image

- **GIVEN** ecosystems `bun@^0.1` & `go@^0.1`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-go` is removed
- **THEN** `go@^0.1` is removed

#### Scenario: Same image under an id

- **GIVEN** ecosystems `bun@^0.1` & one with `id: go-frontend` & `use: go@^0.1`
- **WHEN** `go` is removed
- **THEN** the ecosystem with `id: go-frontend` is removed

#### Scenario: Script path

- **GIVEN** ecosystems `go@^0.1` & `./.doup/ecosystems/apm.ts`
- **WHEN** `./.doup/ecosystems/apm.ts` is removed
- **THEN** the script ecosystem is removed

#### Scenario: Invalid reference

- **WHEN** `ghcr.io/acme/foo:^1` is removed
- **THEN** it fails saying a version range must follow `@`, & nothing is written

### Requirement: A script path is read from the config's directory

A script path to remove SHALL be read relative to the repo config's directory, as a `use` is, whatever the start
directory. It SHALL match a script whose `use` is the same path once both are cleaned (eg: `./x/../apm.ts` is
`./apm.ts`).

#### Scenario: Script path from a subdirectory

- **GIVEN** a repo with `doup.yaml` at its root, with ecosystems `go@^0.1` & `./.doup/ecosystems/apm.ts`
- **WHEN** `./.doup/ecosystems/apm.ts` is removed starting from its `src/` directory
- **THEN** the script ecosystem is removed, as the path is read from the config's directory

#### Scenario: Script path not clean

- **GIVEN** ecosystems `go@^0.1` & `./.doup/ecosystems/apm.ts`
- **WHEN** `./.doup/../.doup/ecosystems/apm.ts` is removed
- **THEN** the script ecosystem is removed

### Requirement: A plugin is removed by name alone

A plugin to remove that gives a tag, range or digest SHALL be rejected, saying plugins are removed by name alone,
without writing anything.

#### Scenario: Range given

- **GIVEN** an ecosystem `go@^0.1`
- **WHEN** `go@^0.1` is removed
- **THEN** it fails saying plugins are removed by name alone, eg: `go`, & nothing is written

### Requirement: A plugin not present is reported & skipped

A plugin that matches no ecosystem SHALL be reported as not present, & SHALL NOT fail removing. The other plugins SHALL
still be removed.

#### Scenario: One not present

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `bun` & `npm` are removed
- **THEN** `bun` is removed, `npm` is reported as not present, & the config is written

#### Scenario: Asked for twice

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `bun` & `bun` are removed
- **THEN** `bun` is removed once, & both are reported as removed with `bun@^0.1`

#### Scenario: Script path not present

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`, & no file at `./.doup/ecosystems/missing.ts`
- **WHEN** `bun` & `./.doup/ecosystems/missing.ts` are removed
- **THEN** `bun` is removed & `./.doup/ecosystems/missing.ts` is reported as not present, without checking for its file

### Requirement: Plugins that can't be removed are rejected

Removing SHALL reject, without writing anything:

- a plugin that is the platform's name, image or script path, or an official platform plugin, saying only ecosystem
  plugins can be removed;
- a reference whose image more than one ecosystem uses, saying it is ambiguous & naming each of those ecosystems.

#### Scenario: Name of the platform

- **GIVEN** a platform with `use: github@^0.1`
- **WHEN** `github` is removed
- **THEN** it fails saying only ecosystem plugins can be removed, & nothing is written

#### Scenario: Script path of the platform

- **GIVEN** a platform with `use: ./.doup/platform.ts`
- **WHEN** `./.doup/platform.ts` is removed
- **THEN** it fails saying only ecosystem plugins can be removed, & nothing is written

#### Scenario: Official platform plugin

- **WHEN** `ghcr.io/brad-jones/doup-openspec/platform-github` is removed
- **THEN** it fails saying only ecosystem plugins can be removed, & nothing is written

#### Scenario: Image of the platform

- **GIVEN** a platform with `use: ghcr.io/acme/doup-platform:1.0.0`
- **WHEN** `ghcr.io/acme/doup-platform` is removed
- **THEN** it fails saying only ecosystem plugins can be removed, & nothing is written

#### Scenario: Ambiguous image

- **GIVEN** ecosystems with `id: go-frontend` & `id: go-backend`, both with `use: go@^0.1`
- **WHEN** `go` is removed
- **THEN** it fails saying `go` is ambiguous & naming `go-frontend` & `go-backend`, & nothing is written

### Requirement: The last ecosystem can't be removed

When removing would leave the repo config without an ecosystem, it SHALL fail saying the config needs at least one, &
write nothing.

#### Scenario: Only ecosystem

- **GIVEN** a repo config with the single ecosystem `go@^0.1`
- **WHEN** `go` is removed
- **THEN** it fails saying the config needs at least one ecosystem, & nothing is written

#### Scenario: Every ecosystem

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `go` & `bun` are removed
- **THEN** it fails saying the config needs at least one ecosystem, & nothing is written

### Requirement: Removing locks the whole edited config

Once the config is edited, removing SHALL lock it as locking defines, without upgrading: every plugin still locked is
kept, every plugin without an entry is resolved, & entries no plugin uses, including the removed plugins', are removed.
When every remaining plugin is already locked, no registry SHALL be reached.

#### Scenario: Entry pruned

- **GIVEN** `github@^0.1`, `go@^0.1` & `bun@^0.1` locked
- **WHEN** `bun` is removed
- **THEN** the lock keeps `github@^0.1` & `go@^0.1` as they were, `bun`'s entry is removed, & no registry is reached

#### Scenario: Another plugin not yet locked

- **GIVEN** a config whose `go@^0.1` has no lock entry, & ecosystem `bun@^0.1`
- **WHEN** `bun` is removed
- **THEN** `go@^0.1` is locked

### Requirement: Nothing is written unless everything resolves

Every plugin to remove SHALL be matched & checked, & the lock of the edited config resolved, before anything is written.
When any of it fails, or removing is cancelled before writing starts, the repo config & the lock file SHALL be left as
they were. Only once all of it succeeds SHALL the config be written, then the lock. When the config was written but the
lock then can't be, removing SHALL fail saying the config was written & that locking again retries.

#### Scenario: One plugin rejected

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `bun` & `go@^0.1` are removed
- **THEN** removing fails naming `go@^0.1`, & neither `doup.yaml` nor `doup.lock` is changed

#### Scenario: Another plugin fails to lock

- **GIVEN** a config whose `go@^9` has no lock entry & no tag in range, & ecosystem `bun@^0.1`
- **WHEN** `bun` is removed
- **THEN** removing fails naming `go` & `^9`, & neither file is changed

#### Scenario: Lock write fails after the config is written

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`, all locked, & a `doup.lock` that can't be written
- **WHEN** `bun` is removed
- **THEN** `doup.yaml` no longer has `bun`, & removing fails saying `doup.yaml` was written, `doup.lock` wasn't, & that
  locking again retries

### Requirement: Nothing to remove writes nothing

When no plugin to remove is present, removing SHALL write nothing & reach no registry.

#### Scenario: None present

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `npm` is removed
- **THEN** neither file is written & no registry is reached

### Requirement: A dry run writes nothing

A dry run SHALL match & check every plugin & resolve the lock of the edited config as removing does, & report what would
be removed & locked, but SHALL write neither file.

#### Scenario: Dry run

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `bun` is removed as a dry run
- **THEN** `bun` is reported as it would be removed, with the lock's report, & neither file is changed

### Requirement: Removing reports what it did

Removing SHALL report the repo config's path, every plugin asked for in the order asked, with its name, & for a removed
plugin its `use` & the lock entry its `use` matched, when locking the edited config removed that entry (none for a
script, a plugin pinned to a digest, or an entry another ecosystem still uses), & whether it was removed or not present,
whether the config was written, & the report of locking the edited config.

#### Scenario: Report

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.1`, both locked
- **WHEN** `bun` & `npm` are removed
- **THEN** the report has `bun` removed with `bun@^0.1` & the entry
  `ghcr.io/brad-jones/doup-openspec/ecosystem-bun@^0.1`, `npm` not present, the config written, & the lock's report

#### Scenario: Entry another ecosystem still uses

- **GIVEN** ecosystems `id: a` & `id: b`, both with `use: acme/go@^0.1`, locked
- **WHEN** `a` is removed
- **THEN** the report has `a` removed with no entry, & the lock's report has no removed entries

### Requirement: An ecosystem a dependency rule names can't be removed

When an ecosystem to remove is named in any dependency rule's `match.ecosystems`, removing SHALL fail naming the
ecosystem & every rule that names it, by its index, & write nothing, so the config never names an ecosystem it no longer
has.

#### Scenario: Named by a rule

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`, & rule 0 with `match: { ecosystems: [bun] }`
- **WHEN** `bun` is removed
- **THEN** it fails naming `bun` & rule 0, & nothing is written

#### Scenario: Not named by any rule

- **GIVEN** ecosystems `go@^0.1` & `bun@^0.1`, & a rule with `match: { ecosystems: [go] }`
- **WHEN** `bun` is removed
- **THEN** `bun` is removed & the rule is kept as it was
