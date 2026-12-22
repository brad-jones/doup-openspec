# core/init Specification

## Purpose

Defines how doup sets up a repo to have its dependencies updated: what it discovers about the repo, which official
plugins it knows, the repo config, lock & CI workflow it writes for a set of answers, & how it avoids leaving any of
them half written.

## Requirements

### Requirement: Discovery finds the checked out repo

Discovery SHALL find the git working tree containing a start directory (the current directory by default), from any of
its subdirectories, & report its root & its `origin` URL with any password removed. A repo without an `origin` SHALL
still be discovered, without one. A directory outside any working tree SHALL fail with a "not a repo" error.

#### Scenario: From a subdirectory

- **GIVEN** a checkout of `https://github.com/acme/app` with an `origin`
- **WHEN** discovery starts from its `src/` directory
- **THEN** the root is the top of the working tree & the origin is `https://github.com/acme/app`

#### Scenario: Password removed

- **GIVEN** a checkout whose `origin` is `https://user:secret@git.example.com/a/b`
- **WHEN** it is discovered
- **THEN** its origin is reported as `https://user@git.example.com/a/b`

#### Scenario: No origin

- **GIVEN** a working tree with no `origin` remote
- **WHEN** it is discovered
- **THEN** discovery succeeds with its root & no origin

#### Scenario: Not a repo

- **WHEN** discovery starts from a directory outside any working tree
- **THEN** it fails with a "not a repo" error naming the directory

### Requirement: Official platforms are detected from the origin's host

doup SHALL know the official platform GitHub (short name `github`), detected for an origin whose host is `github.com`,
ignoring case & whatever the transport. Any other host, eg: a GitHub Enterprise Server, SHALL detect no platform, as
SHALL a repo without an origin or with a local path as its origin.

#### Scenario: github.com over SSH

- **WHEN** the origin is `git@github.com:acme/app.git`
- **THEN** GitHub is detected, & the origin's path is `acme/app`

#### Scenario: Another host

- **WHEN** the origin is `https://github.example.com/acme/app` or `https://gitlab.com/acme/app`
- **THEN** no platform is detected

### Requirement: Official ecosystems are detected from their manifests

doup SHALL know the official ecosystems Go (short name `go`), detected by a `go.mod` or `go.work` file anywhere in the
working tree, & Cargo (short name `cargo`), detected by a `Cargo.toml` file anywhere in the working tree. Only files git
sees SHALL count: tracked or untracked, but never ignored nor under `.git`. Each detected ecosystem SHALL list its
manifests relative to the root, shallowest first, then by path.

#### Scenario: Nested modules

- **GIVEN** a repo with `go.work`, `b/go.mod`, `a/go.mod` & `.gitignore` ignoring `build/`, which holds `build/go.mod`
- **WHEN** it is discovered
- **THEN** Go is detected with the manifests `go.work`, `a/go.mod` & `b/go.mod`

#### Scenario: Rust crates

- **GIVEN** a repo with `Cargo.toml` & `crates/a/Cargo.toml`
- **WHEN** it is discovered
- **THEN** Cargo is detected with the manifests `Cargo.toml` & `crates/a/Cargo.toml`

#### Scenario: No manifests

- **GIVEN** a repo with only `README.md` & `main.c`
- **WHEN** it is discovered
- **THEN** no ecosystem is detected

### Requirement: Discovery finds an existing repo config

Discovery SHALL report the repo config already at the root of the working tree, if any, under any of the names a repo
config may have.

#### Scenario: Existing JSON config

- **GIVEN** a repo with `doup.json` at its root
- **WHEN** it is discovered
- **THEN** its existing config is `doup.json`

### Requirement: A plan needs a platform & at least one ecosystem

A plan SHALL have a platform & at least one ecosystem, each from the official catalogs. An ecosystem given more than
once SHALL be used once. A plan without a platform or ecosystems, or with an ecosystem the catalog doesn't have, SHALL
fail before any registry is reached, & write nothing.

#### Scenario: No ecosystems

- **WHEN** a repo is set up with no ecosystems
- **THEN** it fails saying at least one ecosystem is needed, & nothing is written

#### Scenario: Duplicate ecosystem

- **WHEN** a repo is set up with `go` twice
- **THEN** the config has one ecosystem, `go`

#### Scenario: No platform

- **WHEN** a repo is set up without a platform
- **THEN** it fails saying a platform is needed, & nothing is written

#### Scenario: Unknown ecosystem

- **WHEN** a repo is set up with the ecosystem `bun`, which the catalog doesn't have
- **THEN** it fails naming `bun` & the official ecosystems, & nothing is written

### Requirement: Plugins are pinned to their highest release

The platform & every ecosystem SHALL be written by short name with a caret range on the highest tag of its official
image that is a released semver version, as adding a plugin pins one, eg: `go@^0.1.7`. An image with no such tag SHALL
be written by its short name alone.

#### Scenario: Pinned

- **GIVEN** `platform-github` tags `0.1.0` & `0.1.1`, & `ecosystem-go` tags `0.1.1`, `0.2.0-beta.1` & `latest`
- **WHEN** a repo is set up with GitHub & Go
- **THEN** its config uses `github@^0.1.1` & `go@^0.1.1`

#### Scenario: No release

- **GIVEN** `ecosystem-go` with only the tag `latest`
- **WHEN** a repo is set up with GitHub & Go
- **THEN** its config uses `use: go` for the ecosystem

### Requirement: The repo config written

doup SHALL write `doup.yaml` at the root: a comment linking to doup, a `$schema` of the repo config schema at the given
doup release, a top-level `with` sharing `github_token: ${secret:github_token}`, the platform, then the ecosystems in
the order given, each section with a comment. A value YAML would misread SHALL be quoted.

#### Scenario: github.com

- **GIVEN** doup release `0.2.0`, repository `acme/app` on github.com, & the plugins `github@^0.1.1` & `go@^0.1.1`
- **WHEN** the repo is set up
- **THEN** `doup.yaml` is exactly:

  ```yaml
  # The doup config of this repo, see https://github.com/brad-jones/doup-openspec
  $schema: https://raw.githubusercontent.com/brad-jones/doup-openspec/v0.2.0/projects/doup_config/src/schemas/repo.schema.json

  # Shared with every plugin. Secrets are referenced as ${secret:NAME}, plugins only ever see a placeholder.
  with:
    github_token: ${secret:github_token}

  # Where doup opens pull requests with the updates it finds.
  platform:
    use: github@^0.1.1
    with:
      github_repository: acme/app

  # The kinds of dependencies doup keeps up to date, `doup add` & `doup remove` change them.
  ecosystems:
    - use: go@^0.1.1
  ```

#### Scenario: Enterprise Server

- **WHEN** the repo is set up with the API URL `https://ghe.example.com/api/v3`
- **THEN** the platform's `with` also has `github_api_url: https://ghe.example.com/api/v3`, after `github_repository`

#### Scenario: Valid config

- **WHEN** any repo is set up
- **THEN** the written `doup.yaml` loads as a valid repo config

### Requirement: Existing configs are replaced

When the repo already has a repo config, doup SHALL replace it: `doup.yaml` is overwritten, & every other repo config at
the root (eg: `doup.json` or `doup.yml`) SHALL be removed, so the new `doup.yaml` is the one found.

#### Scenario: JSON config replaced

- **GIVEN** a repo with `doup.json` at its root
- **WHEN** it is set up
- **THEN** `doup.yaml` is written, `doup.json` is removed, & the report names `doup.json` as removed

### Requirement: The GitHub Actions workflow written

When GitHub Actions is chosen, doup SHALL write `.github/workflows/doup.yaml`, replacing any file there & removing any
`.github/workflows/doup.yml`. It SHALL run doup's GitHub Action at the given doup release on a schedule, & on demand,
one run at a time, with the chosen token. When GitHub Actions isn't chosen, no workflow SHALL be written.

#### Scenario: GitHub App token

- **GIVEN** doup release `0.2.0`, a weekly schedule on Monday at 4 in `Australia/Sydney` whose minute is `17`, & a
  GitHub App whose client ID is `vars.APP_CLIENT_ID` & private key is `secrets.APP_KEY`
- **WHEN** the repo is set up
- **THEN** `.github/workflows/doup.yaml` is exactly:

  ```yaml
  # Keeps the dependencies of this repo up to date with doup, see https://github.com/brad-jones/doup-openspec
  name: Update Dependencies

  on:
    workflow_dispatch:
    schedule:
      - cron: "17 4 * * 1"
        timezone: Australia/Sydney

  # One run at a time, as overlapping runs would race on the same doup/... branches.
  concurrency:
    group: doup
    cancel-in-progress: false

  permissions: {}

  jobs:
    update:
      runs-on: ubuntu-latest
      timeout-minutes: 60
      steps:
        - name: 🔑 Authenticate as GitHub App
          uses: actions/create-github-app-token@v3
          id: app-token
          with:
            client-id: ${{ vars.APP_CLIENT_ID }}
            private-key: ${{ secrets.APP_KEY }}
            permission-attestations: read
            permission-contents: write
            permission-pull-requests: write

        - name: 🚀 Update Dependencies with Doup
          uses: brad-jones/doup-openspec@v0.2.0
          with:
            token: ${{ steps.app-token.outputs.token }}
  ```

#### Scenario: Workflow's own token

- **GIVEN** doup release `0.2.0`, a daily schedule at 4 in UTC whose minute is `17`, & the workflow's own token
- **WHEN** the repo is set up
- **THEN** `.github/workflows/doup.yaml` is exactly:

  ```yaml
  # Keeps the dependencies of this repo up to date with doup, see https://github.com/brad-jones/doup-openspec
  name: Update Dependencies

  on:
    workflow_dispatch:
    schedule:
      - cron: "17 4 * * *"

  # One run at a time, as overlapping runs would race on the same doup/... branches.
  concurrency:
    group: doup
    cancel-in-progress: false

  # Lets the workflow's own token push doup's branches & open its pull requests, & verify doup's provenance. Pull
  # requests opened with it don't trigger other workflows though, so their checks won't run. A GitHub App's token fixes
  # that, rerun `doup init` to switch.
  permissions:
    attestations: read
    contents: write
    pull-requests: write

  jobs:
    update:
      runs-on: ubuntu-latest
      timeout-minutes: 60
      steps:
        - name: 🚀 Update Dependencies with Doup
          uses: brad-jones/doup-openspec@v0.2.0
  ```

#### Scenario: Enterprise Server workflow

- **GIVEN** the API URL `https://ghe.example.com/api/v3`
- **WHEN** the repo is set up with GitHub Actions
- **THEN** the doup step of the workflow also has, after its `uses` & any `with`:

  ```yaml
  # The action verifies doup's provenance on github.com, so needs a github.com token there.
  env:
    GH_TOKEN: ${{ secrets.GITHUB_DOT_COM_TOKEN }}
  ```

#### Scenario: No GitHub Actions

- **WHEN** the repo is set up without GitHub Actions
- **THEN** no workflow is written, & an existing `.github/workflows/doup.yaml` is left as it is

#### Scenario: YAML extension replaced

- **GIVEN** a repo with `.github/workflows/doup.yml`
- **WHEN** it is set up with GitHub Actions
- **THEN** `.github/workflows/doup.yaml` is written & `.github/workflows/doup.yml` is removed

### Requirement: Schedules become cron expressions

A schedule SHALL be hourly, daily at an hour (0 to 23), weekly on a day at an hour, or a custom cron expression. Each
SHALL run at the repo's spread minute: hourly `M * * * *`, daily `M H * * *`, & weekly `M H * * D` with Sunday as `0`. A
custom expression SHALL be used as given, trimmed.

#### Scenario: Each kind

- **GIVEN** a spread minute of `7`
- **WHEN** the schedules hourly, daily at 4, weekly on Sunday at 1, & custom `*/30 * * * 1-5` are written
- **THEN** their crons are `7 * * * *`, `7 4 * * *`, `7 1 * * 0` & `*/30 * * * 1-5`

### Requirement: Each repo runs at its own minute

A repo's spread minute SHALL be derived from its repository (`owner/name`): from 0 to 59, always the same for the same
repository, & spread across the hour for different repositories, so repos set up alike don't all run at once.

#### Scenario: Stable & spread

- **WHEN** the spread minutes of `acme/app` (twice) & 200 other repositories are worked out
- **THEN** `acme/app` gets the same minute both times, every minute is from 0 to 59, & more than 30 different minutes
  are used

### Requirement: Answers are checked

doup SHALL check each answer before using it, with a message saying what is wrong & giving an example:

- a repository SHALL be `owner/name`, each of letters, digits, `-`, `_` & `.`;
- an API URL SHALL be an absolute `http` or `https` URL;
- a time zone SHALL be a known IANA time zone;
- a custom cron SHALL have 5 fields of letters, digits, `*`, `/`, `,` & `-`.

#### Scenario: Invalid answers

- **WHEN** the repository `acme`, the API URL `ftp://ghe.example.com`, the time zone `Mars/Base` or the cron `0 4 * *`
  is checked
- **THEN** each is rejected with a message saying why

#### Scenario: Valid answers

- **WHEN** the repository `brad-jones/doup.rs`, the API URL `https://ghe.example.com/api/v3`, the time zone
  `America/Argentina/Buenos_Aires` or the cron `0 9-17 * * MON-FRI` is checked
- **THEN** each is accepted

### Requirement: GitHub Actions secret & variable references

A reference to a GitHub Actions secret or variable SHALL be read from `NAME` (a secret), `secrets.NAME` or `vars.NAME`,
any of them optionally as an expression `${{ ... }}`. `NAME` SHALL start with a letter or `_` & hold only letters,
digits & `_`. Anything else SHALL be rejected.

#### Scenario: Read

- **WHEN** `KEY`, `secrets.KEY`, `vars._ID`, `${{ secrets.KEY }}` & `${{vars.ID}}` are read
- **THEN** they are `secrets.KEY`, `secrets.KEY`, `vars._ID`, `secrets.KEY` & `vars.ID`

#### Scenario: Rejected

- **WHEN** an empty string, `env.KEY`, `secrets.`, `1KEY`, `MY-KEY` or `${{ secrets.A || secrets.B }}` is read
- **THEN** it is rejected

### Requirement: An existing GitHub App is suggested

doup SHALL find the GitHub App an existing workflow of the repo already mints tokens with: the first step, in the
`.yaml` & `.yml` files of `.github/workflows` taken by file name, that uses `actions/create-github-app-token` with a
`client-id` & a `private-key` that are both secret or variable references. Unreadable workflows SHALL be skipped. A step
with an `app-id` instead of a `client-id` SHALL NOT count, as an app's ID isn't its client ID.

#### Scenario: Found

- **GIVEN** `a.yaml` that isn't valid YAML, `b.yml` without such a step, & `c.yaml` minting a token with `${{
  secrets.GH_APP_CLIENT_ID }}` & `${{ secrets.GH_APP_PRIVATE_KEY }}`
- **WHEN** the app is looked for
- **THEN** it is `secrets.GH_APP_CLIENT_ID` & `secrets.GH_APP_PRIVATE_KEY`

#### Scenario: None

- **GIVEN** a repo without `.github/workflows`
- **WHEN** the app is looked for
- **THEN** none is found

### Requirement: The token a local run needs

For a local run, eg: a dry run, GitHub SHALL need the secret `github_token`, sent only to `api.github.com`, `github.com`
& `*.githubusercontent.com` on github.com, or only to the host (& port) of the API URL on an Enterprise Server.

#### Scenario: Enterprise Server hosts

- **WHEN** the API URL is `https://user@GHE.example.com:8443/api/v3`
- **THEN** the secret is only sent to `ghe.example.com:8443`

#### Scenario: github.com hosts

- **WHEN** the repo is on github.com
- **THEN** the secret is only sent to `api.github.com`, `github.com` & `*.githubusercontent.com`

### Requirement: Setting up locks the plugins

Once written, the config SHALL be locked into `doup.lock` as locking defines, without upgrading: entries the new config
still uses are kept, every other plugin is resolved, & entries no plugin uses are removed. An existing `doup.lock` that
can't be read SHALL fail setting up before anything is written, naming the file & saying to remove it.

#### Scenario: Locked

- **WHEN** a repo is set up with `github@^0.1.1` & `go@^0.1.1`
- **THEN** `doup.lock` pins both ranges to a tag & its digest

#### Scenario: Unreadable lock

- **GIVEN** a repo whose `doup.lock` isn't a valid lock file
- **WHEN** it is set up
- **THEN** it fails naming `doup.lock` & saying to remove it, & nothing is written

### Requirement: Nothing is written unless everything resolves

Every plugin's pin, the config's validity & the lock SHALL be resolved before any file is written. When any of it fails,
or setting up is cancelled before writing starts, no file SHALL be written or removed. Only then SHALL doup write
`doup.yaml`, remove other configs, write the workflow (removing `doup.yml`), & write `doup.lock`, in that order.

#### Scenario: Registry unreachable

- **GIVEN** a repo with an existing `doup.json`
- **WHEN** it is set up & the registry can't be reached
- **THEN** it fails naming the plugin, `doup.json` is still there, & no `doup.yaml`, workflow or `doup.lock` is written

#### Scenario: Writing the lock fails

- **WHEN** `doup.yaml` is written but writing `doup.lock` fails
- **THEN** it fails saying `doup.yaml` was written & that `doup lock` retries

### Requirement: Setting up reports what it did

Setting up SHALL report the config written, every config removed, the `use` of every plugin (the platform first), every
workflow written, & the report of locking the config.

#### Scenario: Report

- **GIVEN** a repo with `doup.json`, set up with GitHub Actions
- **WHEN** setting up ends
- **THEN** the report has `doup.yaml` written, `doup.json` removed, `github@^0.1.1` & `go@^0.1.1`,
  `.github/workflows/doup.yaml` written, & the lock's report
