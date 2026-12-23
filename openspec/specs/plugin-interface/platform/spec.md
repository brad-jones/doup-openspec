# plugin-interface/platform Specification

## Purpose

Defines the platform plugin interface: how a plugin that knows a hosting platform (eg: GitHub) manages doup's pull
requests & reports on doup's branches.

## Requirements

### Requirement: Pull requests carry doup's version & fingerprint

A pull request SHALL have its number, a URL a person can view it at, its head & base branches, the version it updates to
& a fingerprint. A platform SHALL encode the version & fingerprint it was given so that every method returns them
unchanged. A pull request without a fingerprint SHALL return an empty one.

#### Scenario: Round trip

- **GIVEN** a pull request created with version `1.4.0` & fingerprint `abc123`
- **WHEN** it is later listed
- **THEN** it has version `1.4.0` & fingerprint `abc123`

#### Scenario: Not made by doup

- **GIVEN** an open pull request whose fingerprint doup never set
- **WHEN** it is listed
- **THEN** its fingerprint is empty

### Requirement: Pull request content

The content doup controls SHALL be the base branch, the title, the body as markdown, the version & the fingerprint. The
fingerprint SHALL never be empty or hold whitespace. A platform MAY truncate the body to fit its own limits.

#### Scenario: Long body

- **WHEN** a pull request is created with a body longer than the platform allows
- **THEN** it is created with the body truncated

### Requirement: Create a pull request

`createPr` SHALL open a pull request from a head branch that has already been pushed, with the given content, & return
it.

#### Scenario: Created

- **GIVEN** a pushed branch `doup/cargo/serde`
- **WHEN** `createPr` is called with it & base branch `main`
- **THEN** it returns an open pull request from `doup/cargo/serde` into `main`

### Requirement: Update a pull request

`updatePr` SHALL replace the base branch, title, body, version & fingerprint of an open pull request with the given
content, & return it. Its head branch SHALL NOT change.

#### Scenario: Updated

- **WHEN** `updatePr` is called on an open pull request with a new title & version
- **THEN** it returns the pull request with the new title & version, & the same head branch

### Requirement: Close a pull request

`closePr` SHALL close a pull request without merging it & return it. A comment, when given & not blank, SHALL be posted
first, & when it can't be posted the pull request SHALL be left open. Closing a closed pull request SHALL NOT be an
error.

#### Scenario: Closed with a comment

- **WHEN** `closePr` is called with the comment `Superseded by #12`
- **THEN** the comment is posted & the pull request is closed

#### Scenario: Comment fails

- **WHEN** `closePr` is called with a comment the platform refuses
- **THEN** the call fails & the pull request is still open

#### Scenario: Already closed

- **WHEN** `closePr` is called on a closed pull request
- **THEN** it returns the pull request, still closed

### Requirement: List open pull requests

`listOpenPrs` SHALL return every open pull request whose head branch starts with a given prefix.

#### Scenario: By prefix

- **GIVEN** open pull requests from `doup/cargo/serde` & `feature/x`
- **WHEN** `listOpenPrs` is called with `doup/`
- **THEN** it returns only the one from `doup/cargo/serde`

### Requirement: List closed pull requests

`listClosedPrs` SHALL return every pull request closed without being merged whose head branch is exactly one of the
given branches. A merged pull request SHALL NOT be returned.

#### Scenario: Exact branches

- **GIVEN** closed, unmerged pull requests from `doup/cargo/serde` & `doup/cargo/serde-json`
- **WHEN** `listClosedPrs` is called with `["doup/cargo/serde"]`
- **THEN** it returns only the one from `doup/cargo/serde`

#### Scenario: Merged pull request

- **GIVEN** a pull request from `doup/cargo/serde` that was merged, & another from it that was closed without merging
- **WHEN** `listClosedPrs` is called with `["doup/cargo/serde"]`
- **THEN** it returns only the one closed without merging

### Requirement: List new pull requests

`listNewPrs` SHALL return every pull request, open, closed or merged, whose head branch starts with a given prefix &
that was created at or after a given time. The time SHALL be given in RFC 3339 form.

#### Scenario: Since a time

- **GIVEN** pull requests from `doup/cargo/serde` created at 09:59, from `doup/cargo/tokio` created at 10:05 & since
  merged, & from `feature/x` created at 10:10
- **WHEN** `listNewPrs` is called with `doup/` & `10:00`
- **THEN** it returns only the one from `doup/cargo/tokio`

#### Scenario: Created exactly at the time

- **WHEN** a pull request from `doup/cargo/serde` was created exactly at the given time
- **THEN** `listNewPrs` returns it

#### Scenario: Invalid time

- **WHEN** `listNewPrs` is called with a time that isn't in RFC 3339 form
- **THEN** it fails with an "invalid input" error

### Requirement: Inspect branches

`inspectBranches` is optional. It SHALL return the default branch, its tip & every branch whose name starts with a given
prefix, with each branch's tip & how it compares to the default branch. A plugin that doesn't implement it SHALL fail
with "unsupported".

#### Scenario: Branches found

- **GIVEN** branches `doup/cargo/serde` & `feature/x`
- **WHEN** `inspectBranches` is called with `doup/`
- **THEN** it returns the default branch & its tip, & only `doup/cargo/serde` with its tip & comparison

#### Scenario: Not implemented

- **GIVEN** a platform plugin that doesn't implement `inspectBranches`
- **WHEN** it is called
- **THEN** it fails with an "unsupported" error

### Requirement: Branch comparisons are complete

A branch's comparison SHALL list every author email of the commits on the branch that aren't on the default branch,
sorted & without duplicates, & say whether the branch is behind the default branch's tip. It SHALL be null when the two
can't be compared, eg: their histories are unrelated.

#### Scenario: Two authors

- **GIVEN** a branch with commits by `bot@doup.dev` & `dev@acme.com` that aren't on the default branch
- **WHEN** it is inspected
- **THEN** its authors are `["bot@doup.dev", "dev@acme.com"]`

#### Scenario: Merged branch

- **GIVEN** a branch whose commits are all on the default branch
- **WHEN** it is inspected
- **THEN** its authors are empty

#### Scenario: Unrelated histories

- **GIVEN** a branch whose history is unrelated to the default branch
- **WHEN** it is inspected
- **THEN** its comparison is null
