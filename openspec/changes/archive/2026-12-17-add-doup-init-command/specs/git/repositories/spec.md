# Spec Delta

## ADDED Requirements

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
