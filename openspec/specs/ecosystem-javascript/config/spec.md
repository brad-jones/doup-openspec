# ecosystem-javascript/config Specification

## Purpose

Defines how a repo configures the JavaScript plugin: the images its package managers run in & the private registries it
reads from.

## Requirements

### Requirement: Image settings

The plugin SHALL accept `node_image` & `bun_image`, each a valid image reference that overrides the image the matching
package managers are run in during an update: `node_image` for npm, pnpm & Yarn, `bun_image` for Bun. The plugin SHALL
NOT change a project to fit an image that can't run its package manager.

#### Scenario: Custom image

- **WHEN** `node_image` is `registry.example/node:custom` & an npm project & a pnpm project are updated
- **THEN** both are updated with tools run in that image

### Requirement: Default images

Without `node_image` the plugin SHALL run npm, pnpm & Yarn in `docker.io/library/node` at major version 24, the default
set in one place in the plugin. Without `bun_image` it SHALL run Bun in `docker.io/oven/bun` at the version the project
pins in `packageManager` or `.bun-version`, else at the plugin's own default.

#### Scenario: Default node image

- **WHEN** an npm project is updated with no `node_image`
- **THEN** npm is run in `docker.io/library/node:24`

#### Scenario: Defaults

- **WHEN** a repo specifies only `use: javascript` & a Bun project that pins `bun@1.2.3` is updated
- **THEN** `bun` is run in `docker.io/oven/bun` at `1.2.3`

### Requirement: Invalid config

The plugin SHALL ignore settings it doesn't recognise. A malformed image reference SHALL fail every call with
`InvalidConfig` naming the invalid settings by the env vars they reach the plugin as (`NODE_IMAGE`, `BUN_IMAGE`),
without their values, before it reads the workspace, the network or runs a tool.

#### Scenario: Both images invalid

- **WHEN** `node_image` is `NOT AN IMAGE` & `bun_image` is empty
- **THEN** discovery fails with `InvalidConfig` naming `NODE_IMAGE` & `BUN_IMAGE` only

#### Scenario: Shared settings

- **WHEN** the repo's shared config supplies `github_token`
- **THEN** the plugin ignores it & works as without it

### Requirement: Registry configuration

The plugin SHALL read each project's registries & their credentials from the `.npmrc` beside the project's root
`package.json`: `registry`, `@<scope>:registry` & the `//<host>/<path>/:_authToken`, `:_auth`, `:username` &
`:_password` of a registry. User-level & member-level `.npmrc` files are ignored. The default registry SHALL be
`https://registry.npmjs.org`.

#### Scenario: Scoped registry

- **GIVEN** an `.npmrc` with `@acme:registry=https://npm.acme.example/`
- **WHEN** `@acme/ui` is looked up
- **THEN** it is looked up in `https://npm.acme.example`, & `left-pad` in `https://registry.npmjs.org`

#### Scenario: More specific settings win

- **GIVEN** an `.npmrc` with `registry=https://a.example/` & `@acme:registry=https://b.example/`
- **WHEN** `@acme/ui` is looked up
- **THEN** it is looked up in `https://b.example`

### Requirement: Bun & Yarn registry files

The plugin SHALL also read the `bunfig.toml` beside the project's root `package.json` (`install.registry` &
`install.scopes`, each a URL or a table with `url`, `token`, `username` & `password`) & its `.yarnrc.yml`
(`npmRegistryServer`, `npmScopes`, `npmAuthToken` & `npmAuthIdent`), which win over the `.npmrc` for the same scope.

#### Scenario: Bun scope

- **GIVEN** a `bunfig.toml` with `[install.scopes] "@acme" = { url = "https://npm.acme.example/", token = "abc" }`
- **WHEN** `@acme/ui` is looked up
- **THEN** it is looked up in `https://npm.acme.example` with that token

### Requirement: Credentials are scoped

A registry's credentials SHALL be sent only to requests to that registry's host & under its path, & never to another
registry or to anything else.

#### Scenario: Credentials for a registry path

- **GIVEN** an `.npmrc` with `//npm.acme.example/team/:_authToken=abc`
- **WHEN** a package is looked up in `https://npm.acme.example/team/`
- **THEN** the request carries `Authorization: Bearer abc`, & no request to any other registry or path does

### Requirement: Environment references

A `${NAME}` reference in an `.npmrc`, `.yarnrc.yml` or `$NAME` in `bunfig.toml` SHALL read the plugin's env var `NAME`,
which a repo supplies with the `with` entry `name`, eg: `npm_token` for `${NPM_TOKEN}`. The plugin SHALL pass each env
var a project's registry files refer to on to the tools it runs for the project, & no other env var. A reference to a
var that isn't set SHALL read as empty, as npm does.

#### Scenario: Token from a secret

- **GIVEN** an `.npmrc` with `//npm.acme.example/:_authToken=${NPM_TOKEN}` & `with: { npm_token: ... }`
- **WHEN** a dependency of that registry is looked up & then updated
- **THEN** the lookup & the package manager run for the update both see `NPM_TOKEN`, & the plugin's other env vars
  aren't passed to the package manager
