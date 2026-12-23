# Spec Delta

## MODIFIED Requirements

### Requirement: Unused entries are removed

Entries no plugin of the repo config uses any more SHALL be removed from the lock, except the implicit `doup`
ecosystem's entries that a build of doup that isn't a release keeps (see the doup-ecosystem capability).

#### Scenario: Plugin removed

- **GIVEN** a lock with entries for `bun@^0.1` & `npm@^1`, & a config that only uses `bun@^0.1`
- **WHEN** it is locked
- **THEN** only the `bun@^0.1` entry remains

#### Scenario: Implicit doup ecosystem in a development build

- **GIVEN** doup `0.0.0-dev`, a lock with entries for `bun@^0.1` & `ecosystem-doup` at `0.1.6`, & a config that only
  uses `bun@^0.1`
- **WHEN** it is locked
- **THEN** both entries remain, & nothing is reported removed
