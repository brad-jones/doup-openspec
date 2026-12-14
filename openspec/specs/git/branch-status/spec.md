# git/branch-status Specification

## Purpose

Defines how doup inspects `origin`'s branches: listing every branch tip & the default branch at once. It also reports,
for one branch, who authored its own commits & whether it is behind the default branch, so doup can tell its own
untouched branches from ones a person has changed.

## Requirements

### Requirement: List origin's heads

doup SHALL list `origin`'s default branch, the default branch's tip & the tip of every branch in one request to
`origin`, without changing the clone. It SHALL fail with a no-default-branch error when `origin`'s `HEAD` isn't a
branch.

#### Scenario: Every head at once

- **WHEN** `origin` has the branches `main` (its `HEAD`), `doup/a` & `doup/b`
- **THEN** the default branch is `main`, & the tips of all three branches are listed

#### Scenario: Remote gone

- **WHEN** `origin` no longer exists
- **THEN** listing fails with a repository-not-found or remote-unreachable error

### Requirement: A branch's own authors

A branch's status SHALL list the email addresses of the authors of the commits it has that the default branch does not,
sorted & with no duplicates, without applying a mailmap. This SHALL work whatever the clone's state (shallow,
single-branch, or the branch created or force-pushed since cloning).

#### Scenario: Authors from a shallow clone

- **GIVEN** a depth 1 clone, & a branch with commits by `b@example.com`, `a@example.com` & `b@example.com` on top of the
  default branch
- **WHEN** the branch's status is read
- **THEN** its authors are `a@example.com` & `b@example.com`

#### Scenario: Default branch moved on

- **WHEN** the default branch gains commits by other authors after the branch was created
- **THEN** those authors are not listed

#### Scenario: Branch created after cloning

- **WHEN** a branch is pushed to `origin` after the clone was made & its status is read
- **THEN** its authors are those of its own commits

### Requirement: Only a branch's own commits are fetched

Reading a branch's status SHALL fetch only the commits the branch has on top of the default branch, without file
contents. Because history is fetched only up to the default branch, a merge of the default branch into the branch SHALL
end the walk: the merge's author is listed, & the authors of commits behind it are not.

#### Scenario: Stops at a merge

- **GIVEN** a branch with a commit by `a@example.com`, then a merge of the default branch by `b@example.com`
- **WHEN** the branch's status is read
- **THEN** its authors are `b@example.com` only

### Requirement: Whether a branch is behind

A branch SHALL NOT be behind when its tip is the default branch's tip, or when one of its own commits has the default
branch's tip as a parent (built on it, or merged it in). Every other branch SHALL be behind, including one with no
commits of its own.

#### Scenario: At the default branch's tip

- **WHEN** the status of a branch whose tip is the default branch's tip, or of the default branch itself, is read
- **THEN** it has no authors & isn't behind, & nothing is fetched

#### Scenario: Built on an older default branch

- **WHEN** the default branch gains a commit after the branch was created from it
- **THEN** the branch is behind

#### Scenario: Default branch merged in

- **WHEN** the default branch's latest tip is merged into the branch
- **THEN** the branch isn't behind

#### Scenario: Strictly behind

- **WHEN** a branch's tip is an ancestor of the default branch's tip (eg: it was merged)
- **THEN** it has no authors & is behind, & this is not an error

### Requirement: Unknown & blank branches

Reading the status of a blank branch name SHALL fail with an empty-branch error, & of a branch `origin` doesn't have
with a branch-not-found error naming it.

#### Scenario: Unknown branch

- **WHEN** the status of `doup/missing` is read & `origin` has no such branch
- **THEN** it fails with a branch-not-found error naming `doup/missing`

### Requirement: Isolated branch status

doup SHALL read a branch's status from previously listed heads, fetching into a throwaway repository that uses the
clone's URL, credentials & object format & is deleted afterwards. The clone SHALL be left untouched, so isolated checks
MAY run concurrently with each other & with any operation on the clone.

#### Scenario: Clone untouched

- **WHEN** a branch's isolated status is read
- **THEN** the clone's refs, objects & config are unchanged, & the throwaway repository no longer exists

#### Scenario: Many branches at once

- **WHEN** the isolated statuses of many branches are read concurrently from one listing
- **THEN** each reports the same authors & behind state as reading it on its own

#### Scenario: Branch not in the listing

- **WHEN** the isolated status of a branch the listing doesn't have is read
- **THEN** it fails with a branch-not-found error, without fetching
