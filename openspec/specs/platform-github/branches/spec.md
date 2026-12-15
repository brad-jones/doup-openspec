# platform-github/branches Specification

## Purpose

Defines how doup's official GitHub platform plugin inspects branches: which branches it finds, what it compares them to
& when it refuses to vouch for one, as doup relies on the answer to decide whether a branch is safe to rebuild or
delete.

## Requirements

### Requirement: The default branch & its tip

`inspectBranches` SHALL return the configured repository's default branch & the full ID of the commit at its tip. A
repository without a default branch tip, eg: an empty one, SHALL fail with a "not found" error.

#### Scenario: Default branch

- **GIVEN** a repository whose default branch is `main`, at commit `4b825d…`
- **WHEN** `inspectBranches` is called
- **THEN** it returns default branch `main` & default tip `4b825d…`

#### Scenario: Empty repository

- **GIVEN** a repository with no commits
- **WHEN** `inspectBranches` is called
- **THEN** it fails with a "not found" error

### Requirement: Branches are found by a plain prefix

`inspectBranches` SHALL return every branch of the configured repository whose full name starts with the given prefix,
compared character by character, however many there are. Each SHALL be named without `refs/heads/` & have the full ID of
the commit at its tip.

#### Scenario: Prefix inside a name

- **GIVEN** branches `doup/cargo-serde`, `doup/cargo/x` & `feature/x`
- **WHEN** `inspectBranches` is called with `doup/cargo-`
- **THEN** only `doup/cargo-serde` is returned

#### Scenario: Many branches

- **GIVEN** 250 branches under `doup/`
- **WHEN** `inspectBranches` is called with `doup/`
- **THEN** all 250 are returned

### Requirement: Every branch is compared to one tip

Every branch SHALL be compared to the returned default tip, even when the default branch moves during the inspection.
Each branch's comparison SHALL describe the branch at the tip returned for it.

#### Scenario: Default branch moves

- **GIVEN** the default branch moves from `A` to `B` while `inspectBranches` compares its branches
- **WHEN** it returns
- **THEN** its default tip is `A`, & every comparison is against `A`

### Requirement: Authors are complete

A comparison's authors SHALL be the author email of every commit on the branch that isn't on the default tip, sorted &
without duplicates, however many commits there are. They SHALL be empty when the branch has no commits of its own.

#### Scenario: Two authors over many commits

- **GIVEN** a branch with 300 commits of its own, 299 by `bot@doup.dev` & one by `dev@acme.com`
- **WHEN** it is inspected
- **THEN** its authors are `["bot@doup.dev", "dev@acme.com"]`

#### Scenario: Merged branch

- **GIVEN** a branch whose commits are all on the default branch
- **WHEN** it is inspected
- **THEN** its authors are empty

### Requirement: Behind the default branch

A comparison SHALL say the branch is behind when it doesn't contain the default tip.

#### Scenario: Behind

- **GIVEN** a branch made from an older commit of the default branch
- **WHEN** it is inspected
- **THEN** it is behind

#### Scenario: Up to date

- **GIVEN** a branch made from the default tip, with one commit of its own
- **WHEN** it is inspected
- **THEN** it isn't behind

### Requirement: A comparison that can't be trusted is null

A branch's comparison SHALL be null, so doup never touches the branch, when its history is unrelated to the default
branch's, when any of its own commits has no author email, or when GitHub lists fewer of its commits than it counts.

#### Scenario: Unrelated histories

- **GIVEN** a branch whose history is unrelated to the default branch
- **WHEN** it is inspected
- **THEN** it is returned with its tip & a null comparison

#### Scenario: Commit without an author email

- **GIVEN** a branch with one commit of its own whose author has no email
- **WHEN** it is inspected
- **THEN** its comparison is null

### Requirement: A branch deleted during inspection isn't an error

A branch deleted while `inspectBranches` runs SHALL either be left out or be returned as it was when found. It SHALL NOT
fail the call.

#### Scenario: Deleted mid-inspection

- **GIVEN** a branch under the prefix that is deleted after it is found but before it is compared
- **WHEN** `inspectBranches` returns
- **THEN** the call succeeds, & the branch is either missing or returned at the tip it was found at
