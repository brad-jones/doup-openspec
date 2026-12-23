# Spec Delta

## MODIFIED Requirements

### Requirement: Every image plugin is re-resolved

Upgrading SHALL re-resolve every image plugin of the repo config, the platform's included, as locking's upgrade of every
plugin does: a range to its highest matching tag, an exact tag to its digest now. Plugins pinned to a digest & scripts
SHALL be left out, & SHALL NOT reach any registry. Entries no plugin uses SHALL be removed from the lock, as locking's
"Unused entries are removed" defines.

#### Scenario: Upgrade within range

- **GIVEN** `use: go@^0.1` locked to `0.1.3`, & a newer tag `0.1.4`
- **WHEN** the plugins are upgraded
- **THEN** `go` is locked to `0.1.4`, & `doup.yaml` is unchanged

#### Scenario: Platform upgraded too

- **GIVEN** `platform.use: github@^0.1` locked to `0.1.0`, & a newer tag `0.1.1`
- **WHEN** the plugins are upgraded
- **THEN** `github` is locked to `0.1.1`

#### Scenario: Pinned digest

- **GIVEN** an ecosystem with `use: ghcr.io/acme/doup-npm@sha256:ab…`
- **WHEN** the plugins are upgraded
- **THEN** it is left out of the report & no registry is asked about it
