# Spec Delta

## Purpose

Defines the settings of the GitHub notes plugin: how it reaches GitHub or GitHub Enterprise Server, what it sends & what
it does with a config it can't use.

## ADDED Requirements

### Requirement: GitHub settings

The plugin SHALL accept the settings `github_api_url`, the base URL of GitHub's API, `https://api.github.com` by
default, with enterprise base paths such as `https://ghe.example.com/api/v3` & with or without a trailing `/`, & an
optional `github_token`. It SHALL ignore unknown settings, so the config of the ecosystem that declared it can be given
whole.

#### Scenario: Public defaults

- **WHEN** it is given no settings
- **THEN** it reads `https://api.github.com` without credentials & links to `https://github.com`

#### Scenario: Enterprise

- **WHEN** `github_api_url` is `https://ghe.example.com/api/v3/`
- **THEN** it reads that API, accepts repositories on `https://ghe.example.com` & links changelogs there

### Requirement: GitHub's web address

The plugin SHALL accept `github_server_url`, the web address of GitHub, used to recognise repository URLs & to link to
changelogs. Without it, it SHALL be the API's host without a leading `api.`, or the API's origin when the API's path
ends with `/api/v3`, else `https://github.com`.

#### Scenario: Explicit address

- **WHEN** `github_api_url` is `https://git.example.com:8443/internal/api` & `github_server_url` is
  `https://git.example.com`
- **THEN** changelog links are on `https://git.example.com`

### Requirement: The token goes only to the API

The plugin SHALL send the token only to the configured GitHub API, & SHALL NOT include it in any log or error.

#### Scenario: Token in a failure

- **GIVEN** a token & a failed request
- **WHEN** the call fails
- **THEN** the error & the logs don't hold the token

### Requirement: Invalid config

A malformed `github_api_url` or `github_server_url`, an absolute URL that isn't `http` or `https`, has credentials, a
query or a fragment, or has none, & a `github_token` that is empty or has whitespace or unprintable characters, SHALL
fail every call with `InvalidConfig` naming each invalid setting, without its value, before sending anything.

#### Scenario: Several invalid settings

- **WHEN** `github_api_url` is `ftp://x` & `github_token` has whitespace
- **THEN** every call fails with `InvalidConfig` naming `GITHUB_API_URL` & `GITHUB_TOKEN`, without their values

### Requirement: Runs with no workspace or tools

The plugin SHALL NOT need a workspace, tools or anything beyond the network, & SHALL exit successfully once its standard
input closes.

#### Scenario: Idle

- **WHEN** the plugin starts & its standard input closes
- **THEN** it exits with status 0
