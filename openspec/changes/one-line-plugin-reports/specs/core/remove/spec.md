# Spec Delta

## MODIFIED Requirements

### Requirement: Removing reports what it did

Removing SHALL report the repo config's path, every plugin asked for in the order asked, with its name, & for a removed
plugin its `use` & the lock entry its `use` referred to (none for a script or a plugin pinned to a digest), & whether it
was removed or not present, whether the config was written, & the report of locking the edited config.

#### Scenario: Report

- **GIVEN** a config with ecosystems `go@^0.1` & `bun@^0.1`
- **WHEN** `bun` & `npm` are removed
- **THEN** the report has `bun` removed with `bun@^0.1` & the entry
  `ghcr.io/brad-jones/doup-openspec/ecosystem-bun@^0.1`, `npm` not present, the config written, & the lock's report
