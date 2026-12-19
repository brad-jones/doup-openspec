# Spec Delta

## MODIFIED Requirements

### Requirement: Short names for official plugins

A short name SHALL expand to an official plugin's image, `ghcr.io/brad-jones/doup-openspec/<role>-<name>`. `<role>` is
`platform` for the platform plugin, `ecosystem` for an ecosystem plugin & `notes` for a notes plugin an ecosystem
declares. A short name MAY take a tag, digest or range like any image. An image hosted under that namespace SHALL also
count as official.

#### Scenario: Ecosystem short name

- **WHEN** an ecosystem's `use` is `bun`
- **THEN** its image is `ghcr.io/brad-jones/doup-openspec/ecosystem-bun:latest`

#### Scenario: Platform short name with range

- **WHEN** the platform's `use` is `github@^1`
- **THEN** its image is `ghcr.io/brad-jones/doup-openspec/platform-github` with the range `^1`

#### Scenario: Notes short name with digest

- **WHEN** an ecosystem's image declares the notes plugin `github@sha256:<64 hex>`
- **THEN** its image is `ghcr.io/brad-jones/doup-openspec/notes-github` pinned to that digest
