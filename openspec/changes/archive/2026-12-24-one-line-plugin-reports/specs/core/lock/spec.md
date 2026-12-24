# Spec Delta

## MODIFIED Requirements

### Requirement: Locking reports what it did

Locking SHALL report the lock file's path, every locked plugin in config order with its `use`, its id when that isn't
the name its `use` gives, its image, tag, digest & whether it was kept, added or upgraded, every entry removed with its
image named as a `use` would name it, its image, its range or tag, its tag & its digest, & whether the file was written.

#### Scenario: Report

- **GIVEN** a config with `bun@^0.1` already locked & a new `npm@^1`, & a lock with an unused `go@^1` entry
- **WHEN** it is locked
- **THEN** the report has `bun` kept & `npm` added with their `use`, tags & digests, the `go@^1` entry removed with the
  name `go`, its image, `^1`, its tag & digest, & the file written

#### Scenario: Plugin with an id

- **GIVEN** a config with an ecosystem `id: go-frontend` & `use: go@^0.1`, & another with `use: bun@^0.1` & no id
- **WHEN** it is locked
- **THEN** the report has `go@^0.1` with the id `go-frontend`, & `bun@^0.1` with no id
