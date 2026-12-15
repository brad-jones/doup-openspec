# core/local-mode Specification

## Purpose

Defines local mode: running doup's whole update pipeline for the one repo checked out at, or above, a directory, so a
change to its doup config can be tried out before it is committed.

## Requirements

### Requirement: Local mode updates the checked out repo

Local mode SHALL update only the repo whose working tree holds a given directory (the current directory by default),
found from that directory or any of its subdirectories, including a linked worktree. It SHALL fail before anything runs
when the directory isn't in a working tree, or the repo has no `origin` remote.

#### Scenario: From a subdirectory

- **GIVEN** a checkout of `github.com/acme/app` with an `origin`
- **WHEN** local mode is run from its `src/` directory
- **THEN** only `github.com/acme/app` is updated

#### Scenario: Not a repo

- **WHEN** local mode is run from a directory outside any working tree
- **THEN** it fails with a "not a repo" error, & nothing is cloned or started

#### Scenario: No origin

- **WHEN** local mode is run in a repo with no `origin` remote
- **THEN** it fails with a "no origin" error, & nothing is cloned or started

### Requirement: A bot config is optional in local mode

Local mode SHALL run without a bot config file. The bot config's settings SHALL still apply when given, by file or env
vars, eg: its concurrency, secrets, network & proxy. Its `repos` SHALL NOT be required.

#### Scenario: No bot config

- **GIVEN** no `doupbot.*` file & no `DOUP_BOT_*` env vars
- **WHEN** local mode is run in a checkout with a valid repo config & lock file
- **THEN** the repo is updated with the default concurrency limits

### Requirement: Local config comes from the checkout as it is

The repo config & lock file SHALL be read from the checkout as they are, uncommitted changes included, without any git
operation, & before anything is cloned. Its `${env:...}` references SHALL be able to read any env var. A config that
can't be loaded SHALL fail local mode before anything is cloned.

#### Scenario: Uncommitted change

- **GIVEN** a checkout whose `doup.yaml` has an uncommitted new ecosystem plugin, locked in its uncommitted `doup.lock`
- **WHEN** local mode is run
- **THEN** that plugin discovers & updates dependencies

#### Scenario: Broken config fails fast

- **GIVEN** a checkout whose `doup.yaml` is invalid
- **WHEN** local mode is run
- **THEN** it fails with a config error, & nothing is cloned

### Requirement: Local mode works on a fresh clone

Every stage after loading the config SHALL run in a fresh clone of `origin`'s default branch, exactly as for the bot's
repos. Unpushed commits & files only in the checkout SHALL never end up in an update, & the checkout SHALL never be
changed.

#### Scenario: Stray file

- **GIVEN** a checkout with an untracked file & an unpushed commit
- **WHEN** local mode updates a dependency
- **THEN** the pushed update has neither the file nor the commit, & the checkout is unchanged

### Requirement: Local mode reuses the bot config's matching repo

When the bot config has a repo that is the same repo as the checkout's `origin`, compared by host & path whatever the
transport, local mode SHALL clone that repo's `origin` with its auth, & apply its `DOUP_REPO_<index>_*` env overrides.
Otherwise it SHALL clone the checkout's `origin` with the bot config's shared auth for its transport, if any, else the
user's own git setup, & only the `DOUP_REPO_*` env overrides SHALL apply.

#### Scenario: SSH checkout, HTTPS bot repo

- **GIVEN** a checkout whose `origin` is `git@github.com:acme/app.git`, & a bot config whose `repos[2]` is
  `https://github.com/acme/app` with a token
- **WHEN** local mode is run
- **THEN** it clones `https://github.com/acme/app` with the token, & applies the `DOUP_REPO_2_*` overrides

#### Scenario: No matching bot repo

- **GIVEN** a bot config without the checkout's repo, & no shared auth
- **WHEN** local mode is run
- **THEN** it clones the checkout's `origin` with the user's own git setup, & only `DOUP_REPO_*` overrides apply

### Requirement: Local mode really changes pull requests unless dry

Local mode SHALL execute its actions, creating, updating & closing pull requests & pushing & deleting branches, unless
it is a dry run. A local dry run SHALL change nothing, like any dry run.

#### Scenario: Local dry run

- **WHEN** local mode is run as a dry run on a repo with an update available
- **THEN** the report plans the update, & no branch or pull request changes on the remote
