## ADDED Requirements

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

## MODIFIED Requirements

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
