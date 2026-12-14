# git/worktrees Specification

## Purpose

Defines how doup makes a change on a branch: checking it out in a clean temporary worktree, committing every change as
doup's bot identity, & pushing it without ever overwriting work someone else pushed.

## Requirements

### Requirement: Branch names are checked

Every operation that takes a branch to check out, push or delete SHALL check the name before reaching `origin`. A blank
name SHALL fail with an empty-branch error. A name git refuses for a branch, including one starting with `-` & `HEAD`,
SHALL fail with an invalid-branch error naming it.

#### Scenario: Invalid name

- **WHEN** a worktree is added for `doup/a..b`, `-x` or `HEAD`
- **THEN** it fails with an invalid-branch error naming the branch, & nothing is created

### Requirement: Add a worktree

doup SHALL check a branch out in a new linked worktree, in its own temporary directory, created at the clone's `HEAD`
(the default branch) or reset to it if the clone already has the branch. The clone's own working tree SHALL NOT change.
This SHALL work from a shallow clone.

#### Scenario: New branch at HEAD

- **WHEN** a worktree is added for `doup/foo` on a depth 1 clone
- **THEN** its directory holds the default branch's files on `doup/foo`, & the clone's working tree is unchanged

#### Scenario: Existing local branch reset

- **WHEN** a worktree is added for a branch the clone already has at another commit
- **THEN** the worktree's branch is reset to the clone's `HEAD`

### Requirement: Commit every change

A worktree SHALL commit every change in it (added, modified & deleted files) with the given message, & report the new
commit's id. Commits SHALL be authored & committed as `doup[bot] <doup[bot]@users.noreply.github.com>`, whatever the
user's git config says, & SHALL NOT be signed.

#### Scenario: Commit

- **WHEN** a file is added & another deleted in a worktree, & it is committed
- **THEN** one new commit holds both changes, with `doup[bot]` as author & committer & no signature

#### Scenario: User config ignored

- **WHEN** the user's git config sets another name & email & turns on commit signing
- **THEN** the commit is still made as `doup[bot]` & is unsigned

#### Scenario: Nothing to commit

- **WHEN** a worktree with no changes is committed
- **THEN** it fails with a nothing-to-commit error

#### Scenario: Empty message

- **WHEN** a worktree is committed with a blank message
- **THEN** it fails with an empty-commit-message error, without running git

### Requirement: Push with a lease

A worktree SHALL push its branch to the same name on `origin`, replacing what is there. The push SHALL succeed only when
`origin`'s branch is still at the lease: its tip when the worktree was added (or absent if it didn't exist), then the
commit this worktree last pushed. Otherwise it SHALL fail with a stale-lease error & leave `origin` unchanged.

#### Scenario: New branch

- **WHEN** a worktree for a branch `origin` doesn't have is committed & pushed
- **THEN** `origin` has the branch at the new commit

#### Scenario: Overwrites doup's own branch

- **WHEN** a worktree is added for a branch on `origin`, & its commit is pushed
- **THEN** `origin`'s branch is replaced with the new commit

#### Scenario: Branch moved meanwhile

- **WHEN** someone pushes to the branch after the worktree was added, then the worktree pushes
- **THEN** the push fails with a stale-lease error naming the branch, & `origin` keeps their commit

#### Scenario: Branch created meanwhile

- **WHEN** someone creates the branch on `origin` after a worktree was added for it while it didn't exist
- **THEN** the worktree's push fails with a stale-lease error

#### Scenario: Pushing again

- **WHEN** a worktree pushes, commits again & pushes again
- **THEN** both pushes succeed

### Requirement: A given lease

A worktree MAY be added with a given lease instead of `origin`'s current tip: the commit the branch was vetted at, or
absent when it must not exist. Its first push SHALL then succeed only when `origin`'s branch is still at that lease.

#### Scenario: Branch moved since it was vetted

- **WHEN** a worktree is added with the tip a branch was vetted at, & someone pushed to it after vetting
- **THEN** the worktree's push fails with a stale-lease error

### Requirement: Rejected pushes

A push `origin` refuses for any reason other than the lease (eg: a protected branch) SHALL fail with a push-rejected
error naming the branch & `origin`'s reason.

#### Scenario: Protected branch

- **WHEN** `origin` refuses a push with a reason of its own
- **THEN** the push fails with a push-rejected error holding that reason

### Requirement: Remove a worktree

Removing a worktree SHALL delete its directory & unregister it from the clone, so the branch can be checked out again.
It SHALL be safe to call more than once, & SHALL still delete both when git fails to remove the worktree.

#### Scenario: Remove twice

- **WHEN** a worktree is removed, then removed again
- **THEN** its directory no longer exists, the second removal succeeds, & a new worktree can be added for the branch
