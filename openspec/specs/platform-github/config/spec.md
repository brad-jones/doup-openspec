# platform-github/config Specification

## Purpose

Defines the settings of doup's official GitHub platform plugin, how it checks them & how it reports config it can't use,
so a repo config knows exactly what to give it.

## Requirements

### Requirement: Settings

The plugin SHALL read three settings from its config: `github_repository`, the repository its pull requests & branches
are in, as `owner/name`; `github_token`, the token it authenticates to GitHub with; & `github_api_url`, the base URL of
GitHub's API. `github_repository` & `github_token` SHALL be required. `github_api_url` SHALL default to
`https://api.github.com`.

#### Scenario: Minimal config

- **GIVEN** a container started with `GITHUB_REPOSITORY=acme/app` & `GITHUB_TOKEN=abc`
- **WHEN** `listOpenPrs` is called
- **THEN** the plugin lists the pull requests of `acme/app` from `https://api.github.com`, authenticated with `abc`

#### Scenario: Missing token

- **GIVEN** a container started with `GITHUB_REPOSITORY=acme/app` & no `GITHUB_TOKEN`
- **WHEN** any method is called
- **THEN** it fails with an "invalid config" error naming `github_token`

### Requirement: Repository format

`github_repository` SHALL be exactly one owner & one name joined by a `/`, each made only of letters, digits, `-`, `_` &
`.`.

#### Scenario: Valid repository

- **WHEN** `github_repository` is `brad-jones/doup.config_x`
- **THEN** the config is valid

#### Scenario: Invalid repositories

- **WHEN** `github_repository` is `acme`, `acme/app/extra`, `/app` or `acme/my app`
- **THEN** every call fails with an "invalid config" error naming `github_repository`

### Requirement: Token format

`github_token` SHALL be non-empty & made only of printable, non-whitespace ASCII characters. The plugin SHALL accept any
such value, including a proxy placeholder, as it can't tell one from a real token.

#### Scenario: Placeholder token

- **WHEN** `github_token` is a 40 character proxy placeholder
- **THEN** the config is valid

#### Scenario: Blank token

- **WHEN** `github_token` is ` ` or holds a newline
- **THEN** every call fails with an "invalid config" error naming `github_token`, without its value

### Requirement: Enterprise Server API URL

`github_api_url` SHALL be an absolute `http` or `https` URL, & SHALL be used as the base of every API request as given,
with or without a trailing `/`. A GitHub Enterprise Server is reached by giving its API's URL.

#### Scenario: Enterprise Server

- **GIVEN** `github_api_url` is `https://ghe.example.com/api/v3`
- **WHEN** `createPr` is called
- **THEN** the pull request is created through `https://ghe.example.com/api/v3/repos/<owner>/<name>/pulls`

#### Scenario: Invalid URL

- **WHEN** `github_api_url` is `ftp://ghe.example.com` or `ghe.example.com`
- **THEN** every call fails with an "invalid config" error naming `github_api_url`

### Requirement: Invalid config fails every call

A plugin started with config it can't use SHALL keep serving, & SHALL fail every call with an "invalid config" error
whose causes name each setting that is wrong & why. The error SHALL never hold the token's value.

#### Scenario: Two problems

- **GIVEN** a container started with `GITHUB_REPOSITORY=acme` & no `GITHUB_TOKEN`
- **WHEN** `inspectBranches` is called
- **THEN** it fails with an "invalid config" error whose causes name both `github_repository` & `github_token`, & the
  plugin keeps answering later calls the same way
