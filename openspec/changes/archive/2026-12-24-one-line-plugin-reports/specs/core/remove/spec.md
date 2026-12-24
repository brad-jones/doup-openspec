# Spec Delta

## MODIFIED Requirements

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
