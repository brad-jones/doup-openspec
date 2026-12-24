# core/add Specification

## Purpose

Defines how doup adds ecosystem plugins to a repo config: how each requested plugin is read & pinned, when it is already
present or can't be added, & how the edited config is locked into `doup.lock` without leaving either file half done.

## Requirements

### Requirement: Adding finds the repo config

Adding SHALL find the repo config from a start directory (the current directory by default) the same way locking does, &
edit that file. With no repo config it SHALL fail with a "no config" error saying where it looked, & write nothing.

#### Scenario: From a subdirectory

- **GIVEN** a repo with `doup.yaml` at its root
- **WHEN** `go` is added starting from its `src/` directory
- **THEN** that `doup.yaml` is edited & locked into the `doup.lock` beside it

#### Scenario: No config

- **WHEN** a plugin is added in a repo without a repo config
- **THEN** it fails with a "no config" error, & nothing is written

### Requirement: Adding reads & keeps the config as written

Adding SHALL read the repo config as it is written in its file, ignoring every env override, & SHALL save it the way
saving a config keeps a file's comments & formatting. Only the new ecosystems SHALL be added, after the existing ones.

#### Scenario: Comments kept

- **GIVEN** a `doup.yaml` with comments & one ecosystem `go@^0.1`
- **WHEN** `bun@^0.1` is added
- **THEN** the file holds every original comment, `go@^0.1` & then `bun@^0.1`

#### Scenario: Env override ignored

- **GIVEN** `doup.yaml` with ecosystem `go@^0.1` & `DOUP_REPO_ECOSYSTEMS__0__USE=go@^0.2` set
- **WHEN** `bun@^0.1` is added
- **THEN** the file still has `go@^0.1`, & the lock pins `go@^0.1`

### Requirement: Each plugin is a plugin reference

Each plugin to add SHALL be read as an ecosystem's `use` is (see the plugin-references capability), so a short name
expands to an official ecosystem plugin. A plugin that isn't a valid reference SHALL fail naming it & why, before any
registry is reached.

#### Scenario: Short name

- **WHEN** `bun` is added
- **THEN** it is the official ecosystem plugin `ghcr.io/brad-jones/doup-openspec/ecosystem-bun`

#### Scenario: Invalid reference

- **WHEN** `ghcr.io/acme/foo:^1` is added
- **THEN** it fails saying a version range must follow `@`, no registry is reached & nothing is written

### Requirement: A plugin without a version is pinned to a caret range

A plugin given without a tag, range or digest SHALL be written with a caret range on the highest tag of its image that
is a released semver version, eg: `^0.1.7`. Pre-releases & tags that aren't versions SHALL be ignored.

#### Scenario: Short name pinned

- **GIVEN** `ecosystem-go` tags `0.1.6`, `0.1.7`, `0.2.0-beta.1` & `latest`
- **WHEN** `go` is added
- **THEN** it is written as `use: go@^0.1.7`

#### Scenario: Third-party image pinned

- **GIVEN** `ghcr.io/acme/doup-foo` tags `1.0.0` & `1.2.0`
- **WHEN** `ghcr.io/acme/doup-foo` is added
- **THEN** it is written as `use: ghcr.io/acme/doup-foo@^1.2.0`

### Requirement: An image without versions is added as latest

A plugin given without a tag, range or digest whose image has no tag that is a released semver version SHALL be written
as given, ie: as `latest`, & reported as having no version tags.

#### Scenario: Only latest

- **GIVEN** `ghcr.io/acme/doup-foo` with only the tag `latest`
- **WHEN** `ghcr.io/acme/doup-foo` is added
- **THEN** it is written as `use: ghcr.io/acme/doup-foo`, & reported as having no version tags

### Requirement: A plugin with a version is written as given

A plugin given with a tag, range or digest SHALL be written exactly as given.

#### Scenario: Range

- **WHEN** `go@^0.2` is added
- **THEN** it is written as `use: go@^0.2`

#### Scenario: Exact tag

- **WHEN** `ghcr.io/acme/doup-foo:1.0.0` is added
- **THEN** it is written as `use: ghcr.io/acme/doup-foo:1.0.0`

### Requirement: A plugin already present is left alone

A plugin SHALL be present, & left as it is whatever its `use`, when an ecosystem of the repo config, or a plugin added
earlier in the same request, has the same name (see the repo-config capability), the same image or the same script file.
Its existing `use` SHALL be reported. A present plugin SHALL NOT reach any registry.

#### Scenario: Same name

- **GIVEN** an ecosystem with `use: go@^0.1`
- **WHEN** `go@^0.2` is added
- **THEN** it is present with `go@^0.1`, & the config is unchanged

#### Scenario: Same image under an id

- **GIVEN** an ecosystem with `id: go-frontend` & `use: go@^0.1`
- **WHEN** `go` is added
- **THEN** it is present with `go@^0.1`, & no second `go` is added

#### Scenario: Asked for twice

- **WHEN** `bun` & `bun@^0.1` are added together to a config without `bun`
- **THEN** `bun` is added once, & `bun@^0.1` is present with the `use` written for `bun`

#### Scenario: Same script

- **GIVEN** an ecosystem with `id: custom` & `use: ./.doup/ecosystems/apm.ts`
- **WHEN** `./.doup/../.doup/ecosystems/apm.ts` is added starting from the repo's root
- **THEN** it is present with `./.doup/ecosystems/apm.ts`, & the config is unchanged

### Requirement: Plugins that can't be added are rejected

Adding SHALL reject, before any registry is reached & without writing anything:

- a Python script plugin, saying Python script plugins are not supported yet;
- an official platform plugin, saying only ecosystem plugins can be added;
- a plugin that isn't present but whose name is the platform's, saying so & that it must be added by hand with an `id`.

#### Scenario: Script plugin

- **WHEN** `./.doup/ecosystems/custom.py` is added
- **THEN** it fails saying Python script plugins are not supported yet, & nothing is written

#### Scenario: Official platform plugin

- **WHEN** `ghcr.io/brad-jones/doup-openspec/platform-github` is added
- **THEN** it fails saying only ecosystem plugins can be added, & nothing is written

#### Scenario: Name of the platform

- **GIVEN** a platform with `use: github@^0.1`
- **WHEN** `github` is added, ie: the ecosystem `ghcr.io/brad-jones/doup-openspec/ecosystem-github`
- **THEN** it fails saying `github` is the platform's name & to add it by hand with an `id`, & nothing is written

### Requirement: Adding locks the whole edited config

Once the config is edited, adding SHALL lock it as locking defines, without upgrading: every plugin already locked is
kept, every plugin without an entry, added or not, is resolved, & entries no plugin uses are removed.

#### Scenario: Added & kept

- **GIVEN** `github@^0.1` & `go@^0.1` locked, & `bun` added
- **WHEN** adding ends
- **THEN** the lock keeps `github@^0.1` & `go@^0.1` as they were, & pins `bun`'s range to a tag & its digest

#### Scenario: Another plugin not yet locked

- **GIVEN** a config whose `go@^0.1` has no lock entry
- **WHEN** `bun` is added
- **THEN** both `go@^0.1` & `bun` are locked

### Requirement: Nothing is written unless everything resolves

Every plugin to add, & the lock of the edited config, SHALL be resolved before anything is written. When any of it
fails, the repo config & the lock file SHALL be left as they were. Only once both are resolved SHALL the config be
written, then the lock.

#### Scenario: One plugin fails

- **GIVEN** `bun` & `ghcr.io/acme/does-not-exist` to add
- **WHEN** the second's registry refuses access
- **THEN** adding fails naming that plugin, & neither `doup.yaml` nor `doup.lock` is changed

#### Scenario: Another plugin fails to lock

- **GIVEN** a config whose `go@^9` has no lock entry & no tag in range
- **WHEN** `bun` is added
- **THEN** adding fails naming `go` & `^9`, & neither file is changed

### Requirement: Nothing to add writes nothing

When every plugin is present, adding SHALL write nothing & reach no registry.

#### Scenario: All present

- **GIVEN** an ecosystem with `use: go@^0.1`
- **WHEN** `go` is added
- **THEN** neither file is written & no registry is reached

### Requirement: A dry run writes nothing

A dry run SHALL resolve every plugin & the lock of the edited config as adding does, & report what would be added &
locked, but SHALL write neither file.

#### Scenario: Dry run

- **WHEN** `bun` is added as a dry run
- **THEN** `bun` is reported as it would be written, with its lock entry, & neither file is changed

### Requirement: Adding reports what it did

Adding SHALL report the repo config's path, every plugin asked for in the order asked, with its name, its `use` &
whether it was added or present, whether an added plugin's image had no version tags, whether the config was written, &
the report of locking the edited config.

#### Scenario: Report

- **GIVEN** a config with ecosystem `go@^0.1`, & `ecosystem-bun`'s highest release `0.1.3`
- **WHEN** `bun` & `go` are added
- **THEN** the report has `bun` added with `bun@^0.1.3`, `go` present with `go@^0.1`, the config written, & the lock's
  report

### Requirement: A TypeScript script is added by its path

A plugin to add that starts with `./` or `../` SHALL be a script, read from the repo config's dir as a `use` is (& as
removing reads one), whatever dir adding starts from. It SHALL be added as an ecosystem whose `use` is the path as
given, cleaned of `.` & `..` parts that don't leave the config's dir & with `/` separators. It SHALL be a TypeScript
script that config would accept (see `config/plugin-references`). It SHALL never be locked or reach a registry.

#### Scenario: From the repo's root

- **GIVEN** a repo with `doup.yaml` & `.doup/ecosystems/apm.ts` at its root
- **WHEN** `./.doup/ecosystems/apm.ts` is added starting from the root
- **THEN** `doup.yaml` gains an ecosystem with `use: ./.doup/ecosystems/apm.ts`, & `doup.lock` has no entry for it

#### Scenario: From a subdirectory

- **GIVEN** a repo with `doup.yaml` at its root & `tools/apm.ts`
- **WHEN** `./tools/apm.ts` is added starting from `tools/`
- **THEN** `doup.yaml` gains an ecosystem with `use: ./tools/apm.ts`

#### Scenario: Outside the repository

- **WHEN** `./tools/link.ts` is added & it is a symlink to a file outside the repository
- **THEN** it fails, saying the script must be inside the repository, & nothing is written

#### Scenario: Missing script

- **WHEN** `./.doup/missing.ts` is added & that file doesn't exist
- **THEN** it fails with an error naming the path, & nothing is written

### Requirement: A script's name must be its own

Adding SHALL reject, before any registry is reached & without writing anything, a script whose name is that of an
ecosystem with another script file or an image, or of another plugin asked for in the same request that isn't the same
script file, & a plugin whose name is that of a script ecosystem other than that same script, saying the name is taken &
that it must be added by hand with an `id`. This rule comes before the one for plugins already present.

#### Scenario: Script named like another ecosystem

- **GIVEN** an ecosystem with `use: go@^0.1`
- **WHEN** `./tools/go.ts` is added
- **THEN** it fails saying `go` is already the name of an ecosystem & to add it by hand with an `id`, & nothing is
  written

#### Scenario: Another script of the same name

- **GIVEN** an ecosystem with `use: ./a/apm.ts`
- **WHEN** `./b/apm.ts` is added
- **THEN** it fails saying `apm` is already the name of an ecosystem & to add it by hand with an `id`, & nothing is
  written

#### Scenario: Image named like a script ecosystem

- **GIVEN** an ecosystem with `use: ./tools/go.ts`
- **WHEN** `go` is added
- **THEN** it fails saying `go` is already the name of an ecosystem & to add it by hand with an `id`, & nothing is
  written

#### Scenario: Same script under another spelling

- **GIVEN** an ecosystem with `use: ./.doup/ecosystems/apm.ts` & no `id`
- **WHEN** `./.doup/../.doup/ecosystems/apm.ts` is added
- **THEN** it is present with `./.doup/ecosystems/apm.ts`, & the config is unchanged

#### Scenario: Same script twice in one request

- **WHEN** `./.doup/ecosystems/apm.ts` & `./.doup/../.doup/ecosystems/apm.ts` are added together to a config without it
- **THEN** it is added once, & the second is present with the `use` written for the first

#### Scenario: Script & image of one name in one request

- **WHEN** `go` & `./tools/go.ts` are added together to a config with neither
- **THEN** it fails saying `go` is asked for twice & to add one by hand with an `id`, & nothing is written
