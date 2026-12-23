# Spec Delta

## MODIFIED Requirements

### Requirement: Unused entries are removed

Entries that none of the plugins locked uses any more (the repo config's, & the implicit `doup` ecosystem of a release,
see the doup-ecosystem capability) SHALL be removed from the lock, except the implicit `doup` ecosystem's exact-tag
entries, which a build of doup that isn't a release keeps while no ecosystem the repo config lists is named `doup`.

#### Scenario: Plugin removed

- **GIVEN** a lock with entries for `bun@^0.1` & `npm@^1`, & a config that only uses `bun@^0.1`
- **WHEN** it is locked
- **THEN** only the `bun@^0.1` entry remains

#### Scenario: Implicit doup ecosystem in a development build

- **GIVEN** doup `0.0.0-dev`, a lock with entries for `bun@^0.1` & `ecosystem-doup` at `0.1.6`, & a config that only
  uses `bun@^0.1`
- **WHEN** it is locked
- **THEN** both entries remain, & nothing is reported removed
