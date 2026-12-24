# config/bot-config Specification

## Purpose

Defines the bot config (`doupbot.*`): how doup itself is set up. It covers the repos to update & how to authenticate to
them, how much work to do at once, & the secrets, network & proxy that plugins work within.

## Requirements

### Requirement: Repos to update

The bot config SHALL list the repos to update in `repos`, each with a git `origin` & optional `auth`. `repos` SHALL have
at least one repo, except in local mode.

#### Scenario: No repos

- **WHEN** a bot config file has `repos: []`
- **THEN** loading fails with a schema error at `/repos`

### Requirement: Local mode needs no bot config

For local mode, loading SHALL succeed when there is no bot config file & no `DOUP_BOT_REPOS__*` var. It SHALL give a
config with no repos that still applies the other `DOUP_BOT_*` vars & defaults.

#### Scenario: No file in local mode

- **GIVEN** no bot config file & `DOUP_BOT_CONCURRENCY__GIT_OPERATIONS=1`
- **WHEN** the bot config is loaded for local mode
- **THEN** it has no repos & `concurrency.git_operations` is 1

### Requirement: Repo auth matches its origin

A repo with an `http://` or `https://` origin SHALL take `auth` with `user` & `pass`. Any other origin (`ssh://` or
`user@host:path`) SHALL take `auth` with exactly one of `key` or `key_path`. Auth of the wrong kind SHALL be rejected.

#### Scenario: SSH auth on an https origin

- **WHEN** a repo with origin `https://github.com/o/r.git` has `auth: { key_path: ./id }`
- **THEN** loading fails with a schema error

#### Scenario: Both key & key_path

- **WHEN** a repo with origin `git@github.com:o/r.git` sets both `key` & `key_path`
- **THEN** loading fails with a schema error

### Requirement: Shared auth

A top-level `auth` SHALL have optional `https` & `ssh` entries. In the merged view, every repo without its own `auth`
SHALL get `auth.https` if its origin is `http(s)://`, otherwise `auth.ssh` (when given). A repo's own `auth` SHALL
replace the shared one whole, never merge with it.

#### Scenario: Shared https auth applied

- **GIVEN** a top-level `auth.https` & a repo with an https origin & no `auth`
- **WHEN** the config is loaded
- **THEN** that repo's merged `auth` is a copy of `auth.https`

#### Scenario: Own auth wins whole

- **GIVEN** a top-level `auth.https` with `user: a` & a repo whose `auth` has `user: b` & `pass: c`
- **WHEN** the config is loaded
- **THEN** that repo's merged auth is `user: b`, `pass: c` & nothing from the shared auth

### Requirement: SSH keys are checked on load

Every SSH key SHALL be an OpenSSH private key without a passphrase. A key given by `key_path` SHALL be read on load. A
relative `key_path` SHALL be looked for next to the config file first, then in the current directory. A key found in
neither SHALL fail, & the error SHALL list where doup looked.

#### Scenario: Encrypted key

- **WHEN** a repo's key has a passphrase
- **THEN** loading fails with an error saying the key is encrypted

#### Scenario: Relative key_path next to the config

- **GIVEN** `/cfg/doupbot.yaml` with `key_path: id_ed25519` & `/cfg/id_ed25519` exists
- **WHEN** the config is loaded from another directory
- **THEN** the key is read from `/cfg/id_ed25519`

#### Scenario: Missing key

- **WHEN** `key_path: ./nope` exists neither next to the config nor in the current directory
- **THEN** loading fails with an error listing both paths it tried

### Requirement: Concurrency limits

`concurrency` SHALL have optional limits `repos` (4), `plugin_calls` (8), `apply_updates` (2) & `git_operations` (4),
with the defaults shown. Every limit SHALL be 1 or more, & a missing limit SHALL get its default.

#### Scenario: Default filled in

- **WHEN** `concurrency` sets only `repos: 1`
- **THEN** the merged view has `repos: 1`, `plugin_calls: 8`, `apply_updates: 2` & `git_operations: 4`

#### Scenario: Zero rejected

- **WHEN** `concurrency.repos` is 0
- **THEN** loading fails with a schema error

### Requirement: Env vars a repo config may reference

`repo_env` SHALL list the env vars a repo config may reference in bot mode. It defaults to none. It MAY instead be
`allow_any`, which allows every var.

#### Scenario: Allow list from the env

- **WHEN** `DOUP_BOT_REPO_ENV__0=GITHUB_API_URL` is set
- **THEN** repo configs may reference `GITHUB_API_URL` & no other var

#### Scenario: allow_any

- **WHEN** `repo_env: allow_any`
- **THEN** repo configs may reference any env var

### Requirement: Secret definitions

`secrets` SHALL map snake_case names (`[a-z][a-z0-9_]*`) to secrets. Each secret is either a `value` or an `oidc`
credential, with a non-empty `hosts` list of network rules. The secret is only ever sent to those hosts. Secrets SHALL
only be defined in the bot config.

#### Scenario: Static secret

- **WHEN** `secrets.github_token` has `value: ${env:GITHUB_TOKEN}` & `hosts: [api.github.com]`
- **THEN** the config is valid & the merged value is the env var's value

#### Scenario: Secret with no hosts

- **WHEN** a secret has `hosts: []`
- **THEN** loading fails with a schema error

#### Scenario: Bad secret name

- **WHEN** a secret is named `GitHubToken`
- **THEN** loading fails with a schema error

### Requirement: OIDC secrets

An `oidc` secret SHALL name a `provider` & that provider's required fields:

- `azure`: `tenant_id`, `client_id`.
- `jfrog`: `url`, `provider_name`.
- `aws`: `region`, `account_id`, `role_name`, `domain`, `domain_owner`.
- `cloudsmith`: `namespace`, `service_slug`, `audience`.
- `gcp`: `workload_identity_provider`.

#### Scenario: Missing provider field

- **WHEN** an `oidc` secret has `provider: azure` but no `client_id`
- **THEN** loading fails with a schema error

### Requirement: Secret values are never printed

A secret's value SHALL be redacted whenever the loaded config, or any part of it, is printed or logged.

#### Scenario: Printing a secret

- **WHEN** a loaded secret with `value: abc` is formatted for output
- **THEN** the output shows it as redacted & does not contain `abc`

### Requirement: Network rules are well formed

Every entry of `network.allow`, `network.deny` & a secret's `hosts` SHALL be a valid network rule (see the network-rules
capability), checked on load.

#### Scenario: Invalid rule

- **WHEN** `network.deny` contains `exa mple.com`
- **THEN** loading fails with an error naming the rule & why it is invalid

#### Scenario: Rule from an env reference

- **WHEN** a secret's `hosts` holds `${env:GHE_HOST}`
- **THEN** the rule is only checked in the merged view, once resolved

### Requirement: Bot-wide network rules

`network.allow`, when not empty, SHALL be a ceiling on where any plugin may connect. `network.deny` SHALL hold
destinations no plugin may ever reach. Both are optional.

#### Scenario: Bot-wide rules accepted

- **WHEN** `network: { allow: ["*.github.com"], deny: [169.254.169.254] }`
- **THEN** the config is valid & both lists are available to the plugin host

### Requirement: Proxy settings

`proxy` SHALL be optional, with:

- `disabled` (default `false`);
- `cache`: `true`, `false`, or `max_size` & `max_entry_size` in bytes (defaults 1 GiB & 100 MiB);
- `image`: defaults to the proxy image of the running doup version.

When `disabled` is `true`, `cache` & `image` SHALL be ignored.

#### Scenario: Cache limits

- **WHEN** `proxy.cache: { max_size: 1048576 }`
- **THEN** the effective cache is on, with `max_size` 1 MiB & the default `max_entry_size`

#### Scenario: Cache off from the env

- **WHEN** `DOUP_BOT_PROXY__CACHE=false` is set
- **THEN** the proxy cache is off

### Requirement: Script runtime images

`script_runtimes` SHALL be optional, with `typescript`: the image TypeScript & JavaScript script plugins run in,
defaulting to `docker.io/oven/bun:1-slim`. It SHALL be an image reference with a `/` in its name (eg: `oven/bun`),
optionally with a tag, a digest or both, & SHALL NOT be a version range. It is never locked: a tag runs whatever the
runtime has under it, & a digest pins it. The image SHALL provide `bun` on its `PATH`.

#### Scenario: Default

- **WHEN** the bot config has no `script_runtimes`
- **THEN** TypeScript script plugins run in `docker.io/oven/bun:1-slim`

#### Scenario: Pinned by the admin

- **WHEN** `script_runtimes: { typescript: "docker.io/oven/bun:1.3-slim@sha256:<64 hex>" }`
- **THEN** TypeScript script plugins run that image, pinned to that digest

#### Scenario: From the env

- **WHEN** `DOUP_BOT_SCRIPT_RUNTIMES__TYPESCRIPT=ghcr.io/acme/bun:1` is set
- **THEN** TypeScript script plugins run `ghcr.io/acme/bun:1`

#### Scenario: Range rejected

- **WHEN** `script_runtimes: { typescript: "oven/bun@^1" }`
- **THEN** loading the bot config fails, naming `script_runtimes.typescript` & saying it can't be a version range

#### Scenario: Bare name rejected

- **WHEN** `script_runtimes: { typescript: "bun" }`
- **THEN** loading the bot config fails, naming `script_runtimes.typescript` & saying the image needs a `/` in its name
