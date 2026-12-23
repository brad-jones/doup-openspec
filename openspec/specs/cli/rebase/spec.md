# cli/rebase Specification

## Purpose

Defines the `doup rebase` command: how a user, or a workflow, asks doup to bring one of its pull requests up to date,
what they see while it runs & at its end, & what its exit status means.

## Requirements

### Requirement: Rebase takes one pull request's URL

`doup rebase PR_URL` SHALL bring the doup pull request at `PR_URL` up to date, as the `core/rebase` capability defines,
using the bot config, found & merged with its env overrides as config loading defines. Exactly one argument SHALL be
accepted. A bot config that can't be loaded, or has no repos, SHALL fail the command before any repo is cloned.

#### Scenario: Rebase a pull request

- **GIVEN** a `doupbot.yaml` with the repo `https://github.com/acme/app.git`
- **WHEN** `doup rebase https://github.com/acme/app/pull/42` is run
- **THEN** only pull request #42 of `acme/app` is brought up to date

#### Scenario: No argument

- **WHEN** `doup rebase` is run
- **THEN** it fails with a usage error & a non-zero status, & nothing is run

#### Scenario: Two arguments

- **WHEN** `doup rebase https://github.com/acme/app/pull/42 https://github.com/acme/app/pull/43` is run
- **THEN** it fails with a usage error & a non-zero status, & nothing is run

#### Scenario: No bot config

- **GIVEN** no `doupbot.*` file & no `DOUP_BOT_*` env vars
- **WHEN** `doup rebase https://github.com/acme/app/pull/42` is run
- **THEN** it fails with an error saying the bot config has no repos & how to add the pull request's repo, without
  suggesting `--local`, & nothing is cloned

#### Scenario: URL of no repo

- **GIVEN** a bot config whose only repo is `https://github.com/acme/app.git`
- **WHEN** `doup rebase https://github.com/acme/api/pull/42` is run
- **THEN** it fails saying no repo of the bot config has that pull request, exits with a non-zero status, & no report is
  written

### Requirement: A rebase dry run changes nothing

`doup rebase --dry-run PR_URL` SHALL work out what would be done to the pull request & report it as planned or skipped,
& nothing SHALL be pushed, deleted, opened, updated or closed.

#### Scenario: Dry run of a behind pull request

- **GIVEN** a doup pull request whose branch is behind its default branch
- **WHEN** `doup rebase --dry-run` is run with its URL
- **THEN** the report lists its update as planned, & its branch & pull request don't change on the remote

### Requirement: A rebase shows its progress & report as an update does

While it runs, `doup rebase` SHALL show its progress on standard error, & once it ends SHALL write its report to
standard output, both as `doup update` does, with its quiet flag, its error chains & its redaction of secrets,
credentials & passwords.

#### Scenario: Rebuilt

- **GIVEN** a doup pull request whose branch is behind
- **WHEN** `doup rebase` is run with its URL
- **THEN** standard error shows its progress as it happens, & the report shows the pull request's update as done, saying
  it is rebuilt on the latest default branch, with its URL

#### Scenario: Quiet

- **WHEN** `doup rebase -q` is run with a pull request's URL
- **THEN** no progress is written, & the report is still written to standard output

### Requirement: The rebase exit status says whether it succeeded

`doup rebase` SHALL exit with status `0` when its repo succeeded: the pull request was found, every action on it was
done or skipped, & its dependency had no error. Otherwise it SHALL exit with a non-zero status.

#### Scenario: Up to date

- **GIVEN** a doup pull request that is already up to date
- **WHEN** `doup rebase` is run with its URL
- **THEN** the report shows it skipped as up to date, & `doup rebase` exits with status `0`

#### Scenario: Not a doup pull request

- **WHEN** `doup rebase` is run with the URL of an open pull request that isn't from a doup branch
- **THEN** the report shows the repo's error saying it isn't an open doup pull request, & `doup rebase` exits with a
  non-zero status

#### Scenario: Push rejected

- **GIVEN** a doup pull request whose rebuild is refused by the remote
- **WHEN** `doup rebase` is run with its URL
- **THEN** the report shows the failed action & git's reason, & `doup rebase` exits with a non-zero status

### Requirement: Interrupting a rebase cancels it cleanly

An interrupt or termination signal SHALL cancel the rebase as it cancels `doup update`: doup SHALL wait for everything
it created to be removed, write the report & exit with a non-zero status, & a second interrupt SHALL make it exit
straight away.

#### Scenario: Ctrl+C mid-rebase

- **GIVEN** a rebase applying its update
- **WHEN** the user presses Ctrl+C once
- **THEN** the rebase stops, its containers & clone are removed, the report shows the repo as cancelled, & doup exits
  with a non-zero status
