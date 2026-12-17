# cli/init Specification

## Purpose

Defines the `doup init` command: the guided, interactive onboarding that asks a user how to set up the repo they are in,
suggesting answers from what it finds, writes the files, offers a dry run & says what is left to do.

## Requirements

### Requirement: Init needs a terminal

`doup init` SHALL only run when both standard input & standard error are terminals. Otherwise it SHALL fail before
reading or asking anything, saying it asks questions so needs a terminal, & that `doup.yaml` can be written by hand.

#### Scenario: Piped

- **WHEN** `doup init < /dev/null` is run
- **THEN** it fails with a non-zero status saying it needs a terminal & to write `doup.yaml` by hand, & nothing is
  written

### Requirement: Init sets up the checked out repo

`doup init` SHALL set up the repo checked out at, or above, the current directory, or `DIR` with `--dir DIR`. Outside a
working tree it SHALL fail with the "not a repo" error. It SHALL take no arguments.

#### Scenario: Given directory

- **WHEN** `doup init --dir ../app/src` is run, & `../app` is a checkout
- **THEN** it sets up `../app`, writing its files at `../app`

#### Scenario: Not a repo

- **WHEN** `doup init` is run outside any working tree
- **THEN** it fails with a non-zero status saying the directory isn't in a git repo, & nothing is asked

#### Scenario: Argument given

- **WHEN** `doup init ../app` is run
- **THEN** it fails with a usage error & a non-zero status, & nothing is asked

### Requirement: An existing config is only replaced if the user agrees

When the repo already has a repo config, `doup init` SHALL first ask whether to replace it, defaulting to no. Declining
SHALL end `doup init` successfully, writing nothing, & saying `doup add` & `doup remove` change its plugins.

#### Scenario: Existing config kept

- **GIVEN** a repo with `doup.yaml`
- **WHEN** `doup init` is run & the user declines to replace it
- **THEN** nothing is written & it exits with status `0`

### Requirement: The platform question

`doup init` SHALL ask which platform hosts the repo, from the official platforms, preselecting the one detected. It
SHALL say which platform it detected from the origin, or warn that the origin's platform couldn't be told, or that the
repo has no origin.

#### Scenario: Platform detected

- **GIVEN** a checkout whose origin is `git@github.com:acme/app.git`
- **WHEN** `doup init` asks for the platform
- **THEN** it says GitHub was detected from the origin, & GitHub is preselected

#### Scenario: Unknown host

- **GIVEN** a checkout whose origin is `https://ghe.example.com/acme/app`
- **WHEN** `doup init` asks for the platform
- **THEN** it warns the origin's platform couldn't be told & lists the supported platforms

#### Scenario: Platform without an origin

- **GIVEN** a checkout without an origin
- **WHEN** `doup init` asks for the platform
- **THEN** it warns the repo has no origin so its platform couldn't be detected, & nothing is preselected

### Requirement: The GitHub questions

For GitHub, `doup init` SHALL ask for the repository pull requests are opened in, defaulting to the origin's path when
it is a valid `owner/name`. It SHALL then work out the API: none for an origin on github.com; else ask for an Enterprise
Server's API URL, suggesting `https://<host>/api/v3`; with no origin, or one with no host (eg: a local path), first ask
whether the repo is on github.com.

#### Scenario: github.com

- **GIVEN** a checkout whose origin is `https://github.com/acme/app`
- **WHEN** `doup init` asks the GitHub questions
- **THEN** the repository defaults to `acme/app`, & no API URL is asked for

#### Scenario: Enterprise Server

- **GIVEN** a checkout whose origin is `git@ghe.example.com:acme/app.git`
- **WHEN** `doup init` asks the GitHub questions
- **THEN** it asks for the API URL, suggesting `https://ghe.example.com/api/v3`

#### Scenario: GitHub questions without an origin

- **GIVEN** a checkout without an origin
- **WHEN** `doup init` asks the GitHub questions
- **THEN** the repository has no default, & it asks whether the repo is on github.com, defaulting to yes

#### Scenario: Local path origin

- **GIVEN** a checkout whose origin is `/srv/git/app.git`
- **WHEN** `doup init` asks the GitHub questions
- **THEN** the repository has no default, & it asks whether the repo is on github.com, defaulting to yes

### Requirement: The GitHub Actions questions

`doup init` SHALL ask whether to run doup on a schedule with GitHub Actions, defaulting to yes. When
`.github/workflows/doup.yaml` or `doup.yml` exists it SHALL ask to replace it, defaulting to no, & declining SHALL keep
it & write no workflow. It SHALL then ask for the schedule, the time zone & the token.

#### Scenario: Existing workflow kept

- **GIVEN** a repo with `.github/workflows/doup.yaml`
- **WHEN** the user chooses GitHub Actions but declines to replace it
- **THEN** no schedule, time zone or token is asked for, & the workflow is left as it is

### Requirement: The schedule questions

`doup init` SHALL ask how often doup runs: daily (the default), weekly, hourly, or a custom cron expression. Daily &
weekly SHALL ask for the hour, 0 to 23, defaulting to 4, & saying doup picks the minute. Weekly SHALL first ask for the
day, defaulting to Monday.

#### Scenario: Weekly

- **WHEN** the user picks weekly, Friday & hour 22
- **THEN** the workflow runs at the repo's minute past 22 on Fridays

#### Scenario: Invalid hour

- **WHEN** the user answers the hour with `24`
- **THEN** it says to pick an hour from 0 to 23, & asks again

### Requirement: The time zone question

`doup init` SHALL ask which IANA time zone the schedule is in, defaulting to the machine's when it can be told, else
`UTC`. `UTC` & `Etc/UTC` SHALL mean no time zone is written.

#### Scenario: Machine's time zone

- **GIVEN** a machine whose time zone is `Australia/Sydney`
- **WHEN** `doup init` asks for the time zone
- **THEN** it defaults to `Australia/Sydney`

#### Scenario: UTC

- **WHEN** the user answers the time zone with `Etc/UTC`
- **THEN** the workflow written has no `timezone`

### Requirement: The token question

`doup init` SHALL ask whether doup opens pull requests as a GitHub App, defaulting to yes only when an existing
workflow's app was found, which it SHALL say. Yes SHALL ask for the client ID & private key references, defaulting to
the found app's, else `secrets.DOUP_APP_CLIENT_ID` & `secrets.DOUP_APP_PRIVATE_KEY`.

#### Scenario: Existing app

- **GIVEN** a workflow minting tokens with `secrets.RENOVATE_CLIENT_ID` & `secrets.RENOVATE_PRIVATE_KEY`
- **WHEN** `doup init` asks for the token
- **THEN** it says it found that app, defaults to using an app, & suggests those two references

#### Scenario: Workflow's own token

- **WHEN** the user declines a GitHub App
- **THEN** it warns that pull requests opened with the workflow's own token don't run their checks, & that a GitHub App
  fixes that

### Requirement: The ecosystems question

`doup init` SHALL ask which ecosystems to keep up to date, from the official ecosystems, needing at least one &
preselecting those detected. A detected ecosystem SHALL show where it was found, eg: `found go.work & 2 more`. With none
detected it SHALL warn so.

#### Scenario: Ecosystems detected

- **GIVEN** a repo with `go.work`, `a/go.mod` & `b/go.mod`
- **WHEN** `doup init` asks for the ecosystems
- **THEN** Go is preselected, showing `found go.work & 2 more`

#### Scenario: None chosen

- **WHEN** the user unselects every ecosystem
- **THEN** it says at least one is needed, & asks again

### Requirement: Answers are checked as they are given

`doup init` SHALL check every answer typed (repository, API URL, cron, time zone & secret references) as setting up
defines, & SHALL ask again with the reason until it is valid. Leading & trailing spaces SHALL be ignored.

#### Scenario: Invalid repository

- **WHEN** the user answers the repository with `acme`
- **THEN** it says `acme` is not an `owner/name`, eg: `brad-jones/doup`, & asks again

#### Scenario: Spaces ignored

- **WHEN** the user answers the repository with `acme/app` preceded & followed by spaces
- **THEN** it is accepted as `acme/app`

### Requirement: The user confirms before anything is written

`doup init` SHALL show a summary of the answers, the platform & its settings, the ecosystems, the files to be written &
any config to be removed, & ask whether to write them, defaulting to yes. Declining SHALL write nothing, say so, & exit
with status `0`.

#### Scenario: Writing declined

- **WHEN** the user declines to write the files
- **THEN** it says nothing was written, & exits with status `0`

### Requirement: Init writes the files

Once confirmed, `doup init` SHALL set up the repo, pinned to doup's own release, or the latest doup release when it is a
development build, ie: any version that isn't a released version. While resolving it SHALL show it is working. It SHALL
then list the files written & removed (`doup.lock` only when it was written, as it is left alone when unchanged), & the
plugins. A failure SHALL show its whole chain of causes, & exit with a non-zero status.

#### Scenario: Written

- **WHEN** doup `0.2.0` writes the files for GitHub with GitHub Actions & Go
- **THEN** it says it wrote `doup.yaml`, `doup.lock` & `.github/workflows/doup.yaml` with `github@^…` & `go@^…`, & the
  workflow uses `brad-jones/doup-openspec@v0.2.0`

#### Scenario: Development build

- **GIVEN** a development build of doup, & `0.2.0` the latest doup release
- **WHEN** it writes the files
- **THEN** the `$schema` & the workflow are pinned to `v0.2.0`

#### Scenario: Latest release unreachable

- **GIVEN** a development build of doup, & GitHub's API can't be reached
- **WHEN** it writes the files
- **THEN** it fails naming the cause, with a non-zero status, & nothing is written

#### Scenario: Registry fails

- **WHEN** a plugin's registry refuses access while writing
- **THEN** it fails naming the plugin, with a non-zero status, & nothing is written

### Requirement: Init offers a dry run

After writing, `doup init` SHALL offer a dry run, defaulting to yes, the same as `doup update --local --dry-run`,
showing its progress & report. Without an origin it SHALL skip it with a warning. A dry run that fails SHALL be
reported, with a hint to retry with `doup update --local --dry-run -v`, & `doup init` SHALL still succeed. The clone
SHALL use the user's own git setup, as `doup update --local` does.

#### Scenario: Dry run

- **WHEN** the user accepts the dry run
- **THEN** the repo's dependencies are worked out in a fresh clone, nothing is pushed, no pull request is touched, & its
  report is shown

#### Scenario: Dry run without an origin

- **GIVEN** a checkout without an origin
- **WHEN** the files have been written
- **THEN** it warns the dry run is skipped as there is no origin to clone, & no dry run is offered

#### Scenario: Dry run fails

- **GIVEN** a dry run whose repo fails, eg: its clone is refused
- **WHEN** the dry run ends
- **THEN** it reports the failure with the hint `doup update --local --dry-run -v`, shows the next steps, & exits with
  status `0`

### Requirement: The dry run's token

The dry run SHALL use the bot config's `github_token` secret when it has one. Otherwise `doup init` SHALL say why a
token is needed & where it is sent, then offer in turn `GITHUB_TOKEN`, `GH_TOKEN` & the GitHub CLI's token for the host,
then ask for one to be pasted, hidden. An empty answer SHALL skip the dry run.

#### Scenario: From the GitHub CLI

- **GIVEN** no `GITHUB_TOKEN` or `GH_TOKEN`, & a logged in GitHub CLI
- **WHEN** the user agrees to use the GitHub CLI's token
- **THEN** the dry run authenticates to GitHub with it, sent only to GitHub's hosts through the proxy

#### Scenario: Skipped

- **WHEN** no token is found & the user pastes nothing
- **THEN** it warns the dry run was skipped as it needs a token

#### Scenario: Never shown

- **WHEN** a token is used for the dry run
- **THEN** no question, message, log or error shows its value

### Requirement: Init ends with the next steps

`doup init` SHALL end with numbered next steps: commit the files written; with a GitHub App, set its two references (eg:
with `gh secret set NAME`), unless they are the found app's, & give it Contents & Pull requests write & Attestations
read; with the workflow's own token, allow Actions to create pull requests; run the workflow (a kept one too, by its
file name, without the token steps); & read more about doup.

#### Scenario: GitHub App

- **GIVEN** a GitHub App with `vars.APP_CLIENT_ID` & `secrets.APP_KEY`
- **WHEN** `doup init` ends
- **THEN** its next steps include `gh variable set APP_CLIENT_ID` & `gh secret set APP_KEY`, & running the workflow with
  `gh workflow run doup.yaml`

#### Scenario: Enterprise Server next steps

- **GIVEN** a repo on `ghe.example.com`, set up with GitHub Actions
- **WHEN** `doup init` ends
- **THEN** its next steps include setting `GITHUB_DOT_COM_TOKEN` to a github.com token, eg: with `gh secret set
  GITHUB_DOT_COM_TOKEN`, so the action can verify doup's provenance

#### Scenario: No GitHub Actions

- **WHEN** `doup init` ends without GitHub Actions
- **THEN** its next steps say to run doup somewhere, eg: with its GitHub Action

#### Scenario: Workflow kept

- **GIVEN** the user kept an existing `.github/workflows/doup.yml`
- **WHEN** `doup init` ends
- **THEN** its next steps say to commit the files & run the existing workflow with `gh workflow run doup.yml`, with no
  step about a GitHub App or the workflow's token

#### Scenario: Found app kept

- **GIVEN** the user kept the found app's `secrets.RENOVATE_CLIENT_ID` & `secrets.RENOVATE_PRIVATE_KEY`
- **WHEN** `doup init` ends
- **THEN** its next steps say those references are already used by an existing workflow, with no `gh secret set` step, &
  still say to give the app Contents & Pull requests write & Attestations read

### Requirement: Init writes to standard error only

Every question, message, summary & report of `doup init` SHALL be written to standard error. Nothing SHALL be written to
standard output.

#### Scenario: Stdout

- **WHEN** `doup init` runs to the end
- **THEN** standard output is empty

### Requirement: Cancelling before writing writes nothing

Cancelling a question before the files are written (eg: Ctrl+C or Esc), or an interrupt or termination signal before
writing starts, SHALL stop every registry request & end `doup init` saying it was cancelled, once resolving has stopped,
writing nothing, & exiting with a non-zero status. Once everything is resolved & writing has started, a signal SHALL NOT
stop it: every file is written, & `doup init` carries on as cancelling after writing defines.

#### Scenario: Ctrl+C at a question

- **WHEN** the user presses Ctrl+C while asked for the ecosystems
- **THEN** it says it was cancelled, nothing is written, & it exits with a non-zero status

#### Scenario: Ctrl+C while resolving

- **GIVEN** the user confirmed writing & a plugin's registry is slow
- **WHEN** the user presses Ctrl+C
- **THEN** it says it was cancelled only once resolving has stopped, nothing is written, & it exits with a non-zero
  status

#### Scenario: Ctrl+C as the files are written

- **GIVEN** everything is resolved & the files are being written
- **WHEN** the user presses Ctrl+C
- **THEN** every file is still written, the dry run is skipped with a warning, the next steps are shown, & it exits with
  status `0`

### Requirement: Cancelling after writing skips the dry run

Once the files are written, cancelling the dry run's questions, or an interrupt or termination signal during the dry
run, SHALL skip (or stop) the dry run with a warning. `doup init` SHALL still show the next steps & exit with status
`0`, as the files are written.

#### Scenario: Ctrl+C during the dry run

- **GIVEN** the files are written & the dry run is running
- **WHEN** the user presses Ctrl+C
- **THEN** the dry run stops, it warns the dry run was cancelled, shows the next steps & exits with status `0`

#### Scenario: Esc at the token question

- **WHEN** the user presses Esc while asked to paste a token
- **THEN** the dry run is skipped with a warning, the next steps are shown & it exits with status `0`
