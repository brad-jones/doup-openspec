# github-action/run Specification

## Purpose

Defines how the GitHub Action runs doup: its inputs, the env vars it sets up so doup updates the workflow's repo with
the workflow's token, how the user's own env vars & bot config take precedence, how the token is kept out of the log &
what the step's outcome is.

## Requirements

### Requirement: The args input is the doup command line

The `args` input SHALL be the arguments doup is run with, defaulting to `update`. It SHALL be split into arguments as a
shell would, honouring single & double quotes & backslash escapes, without running a shell. Empty `args`, or `args` with
an unterminated quote, SHALL fail the step without running doup.

#### Scenario: Default

- **WHEN** the action runs with no `args` input
- **THEN** it runs `doup update`

#### Scenario: Any command

- **WHEN** the action runs with `args: update --dry-run`
- **THEN** it runs doup with the two arguments `update` & `--dry-run`

#### Scenario: Quoted argument

- **WHEN** the action runs with `args: update --local "my dir"`
- **THEN** doup's third argument is `my dir`

#### Scenario: Unterminated quote

- **WHEN** the action runs with `args: update "oops`
- **THEN** the step fails with an error about the unterminated quote, & doup isn't run

### Requirement: The token input is doup's GitHub token

The `token` input SHALL default to the workflow's own token. When it isn't empty it SHALL be given to doup as
`GITHUB_TOKEN`, replacing any `GITHUB_TOKEN` already in the environment.

#### Scenario: GitHub App token

- **WHEN** the action runs with `token` set to a GitHub App's installation token
- **THEN** doup runs with that token as `GITHUB_TOKEN`

### Requirement: The token is masked

The action SHALL mask the token in the workflow's log before running doup, so no output of the step shows it.

#### Scenario: Token echoed

- **GIVEN** a run whose output would contain the token
- **WHEN** the step's log is viewed
- **THEN** the token is shown masked

### Requirement: doup updates the workflow's repo

When there is neither a bot config file, at or above the working directory, nor any `DOUP_BOT_REPOS*` env var, the
action SHALL give doup one repo: the workflow's repository on the workflow's GitHub server, as an HTTPS git origin. When
the workflow's repository isn't known, it SHALL fail without running doup.

#### Scenario: Repo of the workflow

- **GIVEN** a workflow in `acme/app` on github.com, with no bot config file & no `DOUP_BOT_REPOS*` env var
- **WHEN** the action runs `doup update`
- **THEN** doup updates the one repo `https://github.com/acme/app.git`

#### Scenario: Rebase a pull request of the workflow's repo

- **GIVEN** a workflow in `acme/app` on github.com, with no bot config file & no `DOUP_BOT_REPOS*` env var
- **WHEN** the action runs with `args: rebase https://github.com/acme/app/pull/42`
- **THEN** doup brings pull request #42 of `https://github.com/acme/app.git` up to date, & changes no other pull request

#### Scenario: Bot config file

- **GIVEN** a `doupbot.yaml` in the working directory listing two repos
- **WHEN** the action runs `doup update`
- **THEN** doup updates the bot config's two repos & not the workflow's repo

#### Scenario: Repos in the env

- **GIVEN** a step with `DOUP_BOT_REPOS__0__ORIGIN` set in its `env`
- **WHEN** the action runs `doup update`
- **THEN** doup updates the repo in that env var & not the workflow's repo

#### Scenario: Not in a workflow

- **WHEN** the action runs where the workflow's repository isn't set
- **THEN** the step fails saying it must run inside a GitHub Actions workflow, & doup isn't run

### Requirement: Git authenticates with the token

The action SHALL give doup shared HTTPS git auth whose user is `x-access-token` & whose password is the token, so every
HTTPS repo without its own auth is cloned & pushed with the token. A user or password the user already set in the
environment SHALL be kept.

#### Scenario: Cloning the workflow's repo

- **WHEN** the action runs `doup update` with no git auth env vars set
- **THEN** doup clones & pushes the workflow's repo authenticated as `x-access-token` with the token

#### Scenario: User's own auth

- **GIVEN** a step whose `env` sets the shared HTTPS auth's password to another token
- **WHEN** the action runs `doup update`
- **THEN** git authenticates with that other token

### Requirement: Plugins are offered the token as the github_token secret

Unless any `DOUP_BOT_SECRETS__GITHUB_TOKEN*` env var is set, the action SHALL define the `github_token` secret as the
token, limited to the workflow's GitHub server. On github.com that is `api.github.com`, `github.com` &
`*.githubusercontent.com`. On GitHub Enterprise Server it is the server's host.

#### Scenario: github.com

- **GIVEN** a repo config whose platform's `with` has `github_token: ${secret:github_token}`
- **WHEN** the action runs `doup update` in a workflow on github.com
- **THEN** the platform plugin authenticates to `api.github.com` with the token, through the proxy

#### Scenario: Enterprise Server

- **WHEN** the action runs in a workflow on `https://ghe.example.com`
- **THEN** the `github_token` secret is only sent to `ghe.example.com`

#### Scenario: User's own secret

- **GIVEN** a step whose `env` sets `DOUP_BOT_SECRETS__GITHUB_TOKEN__VALUE`
- **WHEN** the action runs `doup update`
- **THEN** the `github_token` secret is the one from the user's env vars, with the hosts they set

### Requirement: The step's outcome is doup's

The action SHALL run doup with the step's working directory & environment, its output going straight to the step's log.
The step SHALL succeed when doup exits with status `0`, & otherwise fail with an error giving doup's exit status.

#### Scenario: Update with a failed repo

- **WHEN** the action runs `doup update` & doup exits with status `1`
- **THEN** the step fails with an error saying doup exited with code `1`, & doup's report is in the step's log

#### Scenario: Success

- **WHEN** the action runs `doup update` & doup exits with status `0`
- **THEN** the step succeeds
