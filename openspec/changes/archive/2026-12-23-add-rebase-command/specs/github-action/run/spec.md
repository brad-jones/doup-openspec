# Spec Delta

## MODIFIED Requirements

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
