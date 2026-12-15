# Spec Delta

## ADDED Requirements

### Requirement: Values are checked against a method's schemas

A loaded document SHALL check a JSON value against the schema of a method's result or of one of its params, & report
every problem with the JSON pointer of where it is in the value. A method whose result is declared null SHALL accept
only null. A method without a result SHALL have no result to check.

#### Scenario: Valid result

- **WHEN** `[{ "name": "serde", "registry": null, "occurrences": [], "currentVersion": "1.0.0" }]` is checked against
  `discoverDeps`'s result
- **THEN** no problem is reported

#### Scenario: Missing required member

- **WHEN** `{ "latest": "2.0.0" }` is checked against `lookupVersions`'s result, whose `next` is required
- **THEN** a problem is reported at the value's root, naming `next`

#### Scenario: Value outside an enum

- **WHEN** `{ "level": "fatal", "message": "x" }` is checked against `host.log`'s params, whose `level` is an enum
- **THEN** a problem is reported at `/level`
