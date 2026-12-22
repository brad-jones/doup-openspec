# ecosystem-cargo/config Specification

## Purpose

Defines how a repo selects the Cargo plugin's tool image, where it looks up crates.io & how it reaches alternate &
private registries.

## Requirements

### Requirement: Settings

The plugin SHALL read each setting from the env var named after it in upper case & ignore unknown settings, so the
shared config of a repo can be given whole. `crates_io_index` & `crates_io_api` SHALL be absolute HTTP or HTTPS URLs, &
a `cargo_registries_<name>_index` an absolute `sparse+http://` or `sparse+https://` URL, as Cargo requires, none with
credentials, query or fragment. The plugin SHALL give a registry index to Cargo unchanged.

#### Scenario: Registry index form

- **WHEN** `cargo_registries_corp_index` is `sparse+https://corp.example/index/` & `crates_io_index` is
  `https://mirror.example/`
- **THEN** both are valid, & a `cargo_registries_corp_index` of `https://corp.example/index/` is invalid

#### Scenario: Unknown settings

- **WHEN** the plugin is given `github_token` as well as its own settings
- **THEN** it ignores `github_token`

### Requirement: crates.io location

`crates_io_index` SHALL be the base URL of crates.io's sparse index, `https://index.crates.io` by default, &
`crates_io_api` the base URL of crates.io's web API, `https://crates.io/api/v1` by default.

#### Scenario: Public defaults

- **WHEN** the repo specifies only `use: cargo`
- **THEN** the plugin looks crates up in `https://index.crates.io`, reads their metadata from `https://crates.io/api/v1`
  & needs no credentials

#### Scenario: Mirror of crates.io

- **WHEN** `crates_io_index` is `https://mirror.example/index/`
- **THEN** versions of crates.io crates are looked up under `https://mirror.example/index` & never on
  `https://index.crates.io`

### Requirement: Tool image

Updates SHALL run Cargo in `docker.io/library/rust:1-slim` unless `cargo_image` is a valid image reference, which SHALL
then be used for every Cargo run. The plugin SHALL NOT change a project to fit the image: a toolchain too old for the
project SHALL fail the update.

#### Scenario: Custom image

- **WHEN** `cargo_image` is `registry.example/rust:1.90`
- **THEN** every Cargo run of an update uses that image

#### Scenario: Toolchain too old

- **WHEN** the image's Cargo can't read the project's lock file or manifest
- **THEN** the update fails with `Container`, & the host discards the worktree

### Requirement: Alternate registry location

An alternate registry's index SHALL be given by the `registries.<name>.index` of the repo's Cargo config or by the
setting `cargo_registries_<name>_index`, which wins, with `-` in `<name>` written `_` in the setting. Only sparse
indexes SHALL be supported.

#### Scenario: Setting wins

- **GIVEN** a Cargo config defining registry `corp` & the setting `cargo_registries_corp_index` naming another index
- **WHEN** a crate from `corp` is looked up
- **THEN** the index of the setting is used

### Requirement: Registry tokens

An optional `cargo_registries_<name>_token` SHALL authenticate requests to that registry only. The plugin SHALL send it,
as Cargo does, in the `Authorization` header of requests to that registry's index & give it to every Cargo run as
`CARGO_REGISTRIES_<NAME>_TOKEN`. It SHALL NOT send a token to crates.io, to another registry or to another origin, nor
put it in a log, error message or file.

#### Scenario: Private registry through the proxy

- **GIVEN** a registry `corp` & `cargo_registries_corp_token` set to a secret's placeholder
- **WHEN** a crate from `corp` is looked up & its lock file updated
- **THEN** the index request & Cargo's own requests both carry the placeholder, which only the proxy replaces with the
  secret

#### Scenario: Redirect

- **WHEN** an authenticated index request is redirected to another origin
- **THEN** it fails with `Http` & the token is not sent there

#### Scenario: Token stays with its registry

- **WHEN** `corp`'s index redirects to another origin, or a crates.io crate is looked up
- **THEN** no request to that origin or to crates.io carries `corp`'s token

### Requirement: Tokens with source replacement

A crates.io index replaced by another registry's index (source replacement) SHALL be authenticated by the token of the
registry defined with that index, if any, & otherwise not at all.

#### Scenario: Mirror without a token

- **WHEN** crates.io is replaced by an index no registry of the config defines
- **THEN** requests to it carry no token

### Requirement: Invalid config

A malformed URL, image reference or registry setting, or an explicitly empty token or one containing whitespace or
non-printable characters, SHALL fail every call with `InvalidConfig`, naming the invalid settings by their env vars
without their values, before reading the workspace or reaching a network or tool.

#### Scenario: Multiple invalid settings

- **WHEN** `crates_io_index` is `sparse+https://x`, `cargo_registries_corp_token` contains a space & `github_token` is
  also set
- **THEN** every call fails naming `CRATES_IO_INDEX` & `CARGO_REGISTRIES_CORP_TOKEN` only, not their values
