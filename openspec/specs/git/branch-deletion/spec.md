# git/branch-deletion Specification

## Purpose

Defines how doup deletes branches it no longer needs on `origin`, without ever deleting a branch someone has changed
since doup last looked at it, or `origin`'s default branch.

## Requirements

### Requirement: Delete a branch with a lease

doup SHALL delete a branch on `origin` only while it is still at the lease. The lease is the tip last fetched for it
(eg: when reading its status), or, if never fetched, the tip `origin` reports just before deleting. A branch that moved
SHALL fail with a stale-lease error & be kept.

#### Scenario: Fetched branch

- **WHEN** a branch's status is read, then the branch is deleted
- **THEN** `origin` no longer has the branch

#### Scenario: Never fetched

- **WHEN** a branch that was never fetched into the clone is deleted
- **THEN** `origin` no longer has the branch

#### Scenario: Moved since it was fetched

- **WHEN** a branch's status is read, someone pushes to it, then it is deleted
- **THEN** the deletion fails with a stale-lease error naming the branch, & `origin` keeps it

### Requirement: Delete at a given lease

doup SHALL delete a branch on `origin` at a given lease, eg: the tip from a listing of `origin`'s heads, reaching
`origin` only to push the deletion. It SHALL otherwise behave as a leased deletion, except it does not look up
`origin`'s default branch to refuse deleting it.

#### Scenario: Deleted at the listed tip

- **WHEN** a branch is deleted at the tip a listing of `origin`'s heads reported, & it hasn't moved
- **THEN** `origin` no longer has the branch

#### Scenario: Moved since it was listed

- **WHEN** a branch is deleted at a listed tip, & someone pushed to it after the listing
- **THEN** the deletion fails with a stale-lease error & `origin` keeps it

### Requirement: Missing branches are not an error

Deleting a branch `origin` doesn't have, including one someone else deleted meanwhile, SHALL succeed without changing
anything.

#### Scenario: Already gone

- **WHEN** a branch `origin` doesn't have is deleted
- **THEN** the deletion succeeds

### Requirement: The default branch is never deleted

Deleting `origin`'s default branch SHALL fail with a delete-default-branch error naming it, without reaching `origin` to
push.

#### Scenario: Delete main

- **WHEN** `main` is `origin`'s default branch & it is deleted
- **THEN** the deletion fails with a delete-default-branch error, & `origin` keeps `main`

### Requirement: The clone's tracking ref is removed

Deleting a branch SHALL also remove the clone's remote-tracking ref for it, if there is one. Without one, the clone
SHALL NOT be written to. No `pre-push` hook SHALL run.

#### Scenario: Tracking ref removed

- **WHEN** a branch whose status was read on a depth 1 clone is deleted
- **THEN** the clone no longer has a remote-tracking ref for it
