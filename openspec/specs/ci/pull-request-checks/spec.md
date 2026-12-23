# ci/pull-request-checks Specification

## Purpose

Defines what every pull request run checks before it can be merged, & the order in which its deterministic checks, its
conflict watch & its paid AI reviews run.

## Requirements

### Requirement: A docs-only pull request runs no tests

When every file a pull request changes is documentation, its run SHALL lint its commit messages & the formatting of its
files, & SHALL run no unit, integration or end to end tests. Documentation is Markdown anywhere in the repository
(including agent skills & instructions), an OpenSpec change's `.openspec.yaml`, the license, & the agent harness's
generated lock file.

#### Scenario: Plans & decision records only

- **GIVEN** a pull request that only adds OpenSpec plans & ADRs
- **WHEN** its run starts
- **THEN** its commit messages & formatting are linted, & no unit, integration or end to end test runs

#### Scenario: Agent skill change

- **GIVEN** a pull request that changes an agent skill's Markdown & the harness's generated lock file
- **WHEN** its run starts
- **THEN** it is checked as docs-only

#### Scenario: Docs & code

- **GIVEN** a pull request that changes a README & a Go file
- **WHEN** its run starts
- **THEN** it is linted & tested in full, as a code change

#### Scenario: Badly formatted docs

- **GIVEN** a docs-only pull request whose Markdown isn't formatted
- **WHEN** its run lints it
- **THEN** the run fails on the formatting

### Requirement: Documentation that tests read counts as code

Markdown that a test reads SHALL count as code, so a pull request that changes it is tested in full. That is the OpenRPC
specification's `SPEC.md` & `README.md`, whose embedded documents are validated by the unit tests, & any file under a
`testdata/` directory.

#### Scenario: OpenRPC spec edited

- **GIVEN** a pull request that only changes `projects/doup_openrpc/SPEC.md`
- **WHEN** its run starts
- **THEN** it is linted & tested in full

#### Scenario: Test fixture edited

- **GIVEN** a pull request that only changes a Markdown file under a `testdata/` directory
- **WHEN** its run starts
- **THEN** it is linted & tested in full

### Requirement: A docs-only pull request is still reviewed

A docs-only pull request SHALL be reviewed by the AI reviewers & approved as any other pull request is, once its lint
has passed.

#### Scenario: Reviewed after the lint

- **GIVEN** a docs-only pull request whose lint passes
- **WHEN** its run continues
- **THEN** the AI reviewers are asked to review it, & it is approved if they are all happy
