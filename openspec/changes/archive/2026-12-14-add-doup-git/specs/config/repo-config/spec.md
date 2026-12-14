# Spec Delta

## MODIFIED Requirements

### Requirement: Plugin ids

Any plugin MAY have an `id`, matching `[a-z][a-z0-9-]*`. No two plugins in a repo config SHALL have the same name (see
Plugin names), whether the name comes from an `id` or is derived from `use`. A clash SHALL fail loading with an error
naming both plugins.

#### Scenario: Two ids for the same plugin

- **GIVEN** two ecosystems with `use: regex-replace`, different `with` & the ids `plugin1` & `plugin2`
- **WHEN** the config is loaded
- **THEN** it is valid & their names are `plugin1` & `plugin2`

#### Scenario: Duplicate id

- **WHEN** two plugins both have `id: npm`
- **THEN** loading fails with an error naming both plugins

#### Scenario: id clashes with a derived name

- **WHEN** one plugin has `use: bun` & another has `id: bun`
- **THEN** loading fails with an error naming both plugins

#### Scenario: id is the plugin's own derived name

- **WHEN** a plugin has `id: bun` & `use: bun`, & no other plugin is named `bun`
- **THEN** it is valid & its name is `bun`

#### Scenario: Invalid id

- **WHEN** a plugin has `id: My_Plugin`
- **THEN** loading fails with a schema error

### Requirement: The same plugin may be used more than once

A repo config SHALL accept the same `use` more than once, eg: a generic plugin configured differently by each `with`, as
long as every plugin's name is unique. Repeated plugins without ids share a derived name, so loading SHALL fail with an
error naming both plugins & saying to give each an `id`.

#### Scenario: Repeated plugin without ids

- **GIVEN** two ecosystems with `use: regex-replace`, different `with` & no `id`
- **WHEN** the config is loaded
- **THEN** loading fails with an error naming both plugins & saying to give each an `id`

#### Scenario: Different uses with the same derived name

- **GIVEN** one ecosystem with `use: bun@^1` & another with `use: ghcr.io/brad-jones/doup-openspec/ecosystem-bun:1.2.3`,
  neither with an `id`
- **WHEN** the config is loaded
- **THEN** loading fails with an error naming both plugins

#### Scenario: Only one repeated plugin has an id

- **GIVEN** two ecosystems with `use: regex-replace`, one with `id: regex-docs` & one without
- **WHEN** the config is loaded
- **THEN** it is valid & their names are `regex-docs` & `regex-replace`
