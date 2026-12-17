# git/repositories Specification

## Purpose

Defines how doup gets hold of a git repository: cloning a remote, discovering one already checked out, & telling remote
URLs apart. It also covers how git is isolated so it runs the same unattended on any machine.

## Requirements

### Requirement: Clone a remote

doup SHALL clone a remote URL into a destination directory, which becomes the clone's `origin`. The clone SHALL check
out `origin`'s default branch. A depth of 0 SHALL clone every commit & a positive depth SHALL make a shallow clone of
that many commits.

#### Scenario: Full clone

- **WHEN** a remote is cloned with depth 0
- **THEN** the clone has every commit of the default branch, & its `origin` is the remote URL

#### Scenario: Shallow clone

- **WHEN** a remote is cloned with depth 1
- **THEN** the clone has only the default branch's tip commit

### Requirement: Clone options are checked before git runs

A clone SHALL fail before running git when:

- its URL is empty or not a URL git accepts;
- its depth is negative;
- its auth doesn't suit the URL's transport;
- its destination exists & isn't an empty directory.

A relative destination SHALL be made absolute against the current directory.

#### Scenario: Destination not empty

- **WHEN** the destination is a directory holding a file
- **THEN** the clone fails with a destination-not-empty error naming the destination, & nothing is written to it

#### Scenario: Negative depth

- **WHEN** a clone has depth -1
- **THEN** it fails without running git

#### Scenario: Relative destination

- **WHEN** a remote is cloned to `repo` & the process later changes directory
- **THEN** later operations on the clone still act on the original `repo` directory

### Requirement: Remote failures are reported by cause

A failure to reach `origin` SHALL be reported as one of: authentication failed, repository not found, or remote
unreachable (with git's reason). Any other git failure SHALL be reported with git's arguments, exit code & error output,
& any URL in them redacted. Cancelling an operation SHALL stop git & report the cancellation.

#### Scenario: Repository not found

- **WHEN** the remote URL names a repository that doesn't exist
- **THEN** the clone fails with a repository-not-found error naming the redacted URL

#### Scenario: Cancelled

- **WHEN** an operation is cancelled while git is running
- **THEN** git is stopped & the operation fails with the cancellation as its cause

#### Scenario: git missing

- **WHEN** no `git` executable can be found
- **THEN** every operation fails with a git-not-installed error

### Requirement: Discover a local checkout

doup SHALL find the git working tree containing a directory, & report the working tree's root & its `origin` URL,
without changing anything. A relative local-path `origin` SHALL be made absolute against the root.

#### Scenario: From a subdirectory

- **WHEN** a repo is discovered from a subdirectory of its working tree
- **THEN** its root is the top of the working tree & its origin is the `origin` remote's URL

#### Scenario: From a linked worktree

- **WHEN** a repo is discovered from inside a linked worktree
- **THEN** its root is the linked worktree's top directory

#### Scenario: Relative origin

- **WHEN** the checkout's `origin` is `../origin.git`
- **THEN** the reported origin is the absolute path of `origin.git` beside the root

#### Scenario: Not a repository

- **WHEN** the directory is not inside a working tree, or is inside a bare repository
- **THEN** discovery fails with a not-a-repo error naming the directory

#### Scenario: No origin

- **WHEN** the working tree has no `origin` remote
- **THEN** discovery fails with a no-origin error naming the root

### Requirement: Compare remote URLs whatever the transport

Two HTTP(S) or SSH remote URLs (scp-like included) SHALL name the same repo when their hosts match, ignoring case, &
their paths match. The user, port & scheme SHALL NOT matter. Any other URL (eg: a local path) SHALL be compared as
written. In every case a trailing `/` or `.git` SHALL be ignored.

#### Scenario: Same repo over different transports

- **WHEN** `git@github.com:a/b.git`, `ssh://git@github.com/a/b` & `https://GitHub.com/a/b/` are compared
- **THEN** they all name the same repo

#### Scenario: Different repo

- **WHEN** `https://github.com/a/b` & `https://github.com/a/c` are compared
- **THEN** they name different repos

### Requirement: Parse a remote's location

doup SHALL give the host & repository path of an HTTP(S) or SSH remote URL (scp-like included), without any trailing `/`
or `.git`. Any other URL SHALL have no location.

#### Scenario: scp-like URL

- **WHEN** the location of `git@github.com:a/b.git` is parsed
- **THEN** its host is `github.com` & its path is `a/b`

#### Scenario: Local path

- **WHEN** the location of `/srv/git/repo.git` is parsed
- **THEN** it has no location

### Requirement: Redact remote URLs

Any password in a remote URL SHALL be replaced before the URL is shown in an error or log. A URL without one SHALL be
shown unchanged.

#### Scenario: URL with a password

- **WHEN** `https://user:secret@example.com/a/b.git` is redacted
- **THEN** the result doesn't contain `secret` & still names the user, host & path

### Requirement: git runs unattended & predictably

git SHALL never prompt for input. Missing or wrong credentials SHALL fail instead. Error output SHALL be in English
whatever the machine's locale, so failures are always classified. No git hook SHALL run during any operation, whether
from the user's config or the repository.

#### Scenario: No credentials

- **WHEN** a private remote is cloned without auth & no credential helper is set up
- **THEN** the clone fails with an authentication-failed error, & no prompt or askpass program is run

#### Scenario: Non-English locale

- **WHEN** the machine's locale is not English & a clone fails because the repo doesn't exist
- **THEN** the failure is still reported as repository not found

#### Scenario: User hooks

- **WHEN** the user's global git config sets a hooks path containing a `pre-commit` & a `pre-push` hook
- **THEN** neither hook runs when doup commits or pushes

### Requirement: Operations may run concurrently

Every operation SHALL be safe to start from many callers at once. Operations that only push to or delete from `origin`,
& isolated branch status checks, SHALL be able to run concurrently on the same clone for different branches. Callers
SHALL serialise the other operations on a clone, which write to its refs or index.

#### Scenario: Concurrent pushes

- **WHEN** worktrees for several different branches of one clone are pushed at the same time
- **THEN** every push succeeds

### Requirement: List a checkout's files

doup SHALL list the regular files of a working tree that git sees: tracked, & untracked but not ignored by any of git's
standard excludes (`.gitignore` files, `.git/info/exclude` & the user's global excludes). Paths SHALL be relative to the
root, use `/`, & be sorted. Nothing under `.git`, & no tracked file missing from the working tree, SHALL be listed.
Listing SHALL change nothing.

#### Scenario: Ignored & untracked files

- **GIVEN** a working tree with a committed `a/go.mod`, an untracked `b/go.mod`, & `.gitignore` ignoring `build/`, which
  holds `build/go.mod`
- **WHEN** its files are listed
- **THEN** the list is `.gitignore`, `a/go.mod` & `b/go.mod`

#### Scenario: Deleted file

- **GIVEN** a committed `old.txt` deleted from the working tree but not from the index
- **WHEN** the files are listed
- **THEN** `old.txt` is not listed

#### Scenario: Not a repository

- **WHEN** the files of a directory outside any working tree are listed
- **THEN** listing fails with a not-a-repo error naming the directory
