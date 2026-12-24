## ADDED Requirements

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
