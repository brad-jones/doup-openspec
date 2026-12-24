# config/repo-config Specification

## Purpose

Defines the repo config (`doup.*`), which sits in each repo being updated. It says which platform plugin opens pull
requests, which ecosystem plugins update dependencies, & what config, secrets & network each plugin gets.

## Requirements

### Requirement: Platform & ecosystem plugins

A repo config SHALL have exactly one `platform` plugin & at least one plugin in `ecosystems`. Each plugin SHALL have a
`use` (see the plugin-references capability) & optional `with` & `network`.

#### Scenario: No ecosystems

- **WHEN** a repo config has a `platform` & `ecosystems: []`
- **THEN** loading fails with a schema error at `/ecosystems`

#### Scenario: Plugins in order

- **WHEN** a repo config's plugins are listed
- **THEN** the platform comes first, then each ecosystem in the order written

### Requirement: Plugin config

A plugin's `with` SHALL be an object of scalar values, strings, numbers & booleans, handed to the plugin as is. Every
key SHALL be snake_case (`[a-z][a-z0-9_]*`). A value that is null, an object or an array SHALL be rejected, & a setting
without a value is left out. The plugin, not doup, validates the values.

#### Scenario: Scalar plugin config

- **WHEN** a plugin has `with: { repository: acme/app, retries: 3, draft: true }`
- **THEN** the config is valid & the plugin's `with` holds those three values unchanged

#### Scenario: Nested plugin config

- **WHEN** a plugin has `with: { registries: [{ url: https://x }] }`
- **THEN** loading fails with a schema error at `/platform/with/registries` (or the ecosystem's own pointer)

#### Scenario: Null value

- **WHEN** a plugin has `with: { token: null }`
- **THEN** loading fails with a schema error at the value

#### Scenario: Key not snake_case

- **WHEN** a plugin has `with: { gitHubToken: a }`
- **THEN** loading fails with a schema error at the key

### Requirement: Shared plugin config

A top-level `with`, an object of scalar values like a plugin's, SHALL be shared by every plugin. In the merged view, it
is merged into the `with` of the platform & of each ecosystem, & a plugin's own key SHALL replace the shared key.

#### Scenario: Shared key applied

- **GIVEN** top-level `with: { github_token: a }` & a plugin with no `with`
- **WHEN** the config is loaded
- **THEN** that plugin's merged `with` is `{ github_token: a }`

#### Scenario: Shallow merge

- **GIVEN** top-level `with: { retries: 1, draft: true }` & a plugin with `with: { retries: 3 }`
- **WHEN** the config is loaded
- **THEN** that plugin's merged `with` is `{ retries: 3, draft: true }`

### Requirement: Secret references

A string in `with` SHALL be able to reference a bot config secret as `${secret:NAME}`, anywhere in the string & any
number of times. `NAME` SHALL match `[a-z][a-z0-9_]*`, & `$${secret:` SHALL give a literal `${secret:`. Loading SHALL
keep references as written in both views. Only the repo config treats `${secret:` as special.

#### Scenario: Reference kept on load

- **WHEN** a plugin has `with: { auth: "Bearer ${secret:github_token}" }`
- **THEN** both views hold `Bearer ${secret:github_token}`

#### Scenario: Malformed reference

- **WHEN** a plugin has `with: { t: "${secret:Bad-Name}" }`
- **THEN** loading fails with an error naming where the reference is

#### Scenario: Not special in the bot config

- **WHEN** a bot config value contains `${secret:x}`
- **THEN** it is kept as plain text

### Requirement: Env vars can't inject secret references

When an `${env:...}` reference or a `DOUP_REPO_*` var puts an env var's value into a repo config, any `${secret:` in
that value SHALL be escaped. An env var's value can then never be read as a secret reference.

#### Scenario: Smuggled reference

- **GIVEN** `X='${secret:github_token}'` & a plugin with `with: { t: "${env:X}" }`
- **WHEN** the config is loaded
- **THEN** the merged `t` is the literal text `${secret:github_token}`, not a reference

### Requirement: Secret references must exist

A repo config SHALL be checked against the bot config it runs under. Loading SHALL fail when:

- a `${secret:NAME}` reference names a secret the bot config doesn't define;
- a plugin with `network: false` references any secret.

Both errors SHALL name the plugin & where the reference is.

#### Scenario: Unknown secret

- **GIVEN** a bot config with no `npm_token` secret
- **WHEN** a repo config references `${secret:npm_token}`
- **THEN** loading fails with an error naming the plugin & `npm_token`

#### Scenario: Secret without network

- **WHEN** a plugin with `network: false` references `${secret:github_token}`
- **THEN** loading fails with an error saying secrets need network access

### Requirement: Env vars a repo config may reference

In bot mode, a repo config's `${env:...}` references SHALL only read the vars the bot config's `repo_env` allows. A
reference to any other var SHALL use its default if it has one, & otherwise fail. A var that is not allowed SHALL never
be read. In local mode, a repo config may reference any var.

#### Scenario: Var not allowed, no default

- **GIVEN** `repo_env: [GITHUB_API_URL]`
- **WHEN** a repo config references `${env:AWS_SECRET_ACCESS_KEY}`
- **THEN** loading fails with an error saying the var is not allowed

#### Scenario: Var not allowed, with default

- **GIVEN** `repo_env` is empty & `FOO=bar` is set
- **WHEN** a repo config has `${env:FOO:-x}`
- **THEN** the merged value is `x`

### Requirement: Plugin network access

A plugin's `network` SHALL be one of:

- left out, or `true`: the default, every public destination, with the proxy cache on;
- `false`: no network at all;
- an object with optional `allow` & `deny` network rules & `cache` (default `true`).

Every rule SHALL be checked as in the bot config.

#### Scenario: Network off

- **WHEN** a plugin has `network: false`
- **THEN** that plugin's network access is none

#### Scenario: Allow list

- **WHEN** a plugin has `network: { allow: [registry.npmjs.org] }`
- **THEN** that plugin's allow list is `registry.npmjs.org` & its cache is on

### Requirement: Plugin names

Each plugin SHALL have a short name that doesn't change with its version. A plugin with an `id` SHALL be named by its
`id`. Otherwise its name SHALL be derived from its `use`:

- an official plugin: its short name, eg: `bun`;
- a script plugin: its file name without the extension;
- any other image: its repository without the registry, with `/` turned into `-`.

#### Scenario: Named by id

- **WHEN** a plugin has `id: npm-frontend` & `use: npm`
- **THEN** its name is `npm-frontend`

#### Scenario: Official plugin name

- **WHEN** a plugin's `use` is `bun@^1` or `ghcr.io/brad-jones/doup-openspec/ecosystem-bun:1.2.3`
- **THEN** its name is `bun`

#### Scenario: Third-party image name

- **WHEN** a plugin's `use` is `ghcr.io/acme/doup-npm:1.0.0`
- **THEN** its name is `acme-doup-npm`

#### Scenario: Script plugin name

- **WHEN** a plugin's `use` is `./.doup/ecosystems/apm.ts`
- **THEN** its name is `apm`

### Requirement: Plugin ids

Any plugin MAY have an `id`, matching `[a-z][a-z0-9-]*`. No two plugins in a repo config SHALL have the same name (see
Plugin names), whether the name comes from an `id` or is derived from `use`. A clash SHALL fail loading with an error
naming both plugins.

#### Scenario: Two ids for the same plugin

- **GIVEN** two ecosystems with `use: regex-replace`, different `with` & the ids `plugin1` & `plugin2`
- **WHEN** the config is loaded
- **THEN** it is valid & their names are `plugin1` & `plugin2`

#### Scenario: Duplicate id

- **WHEN** two plugins both have `id: npm`
- **THEN** loading fails with an error naming both plugins

#### Scenario: id clashes with a derived name

- **WHEN** one plugin has `use: bun` & another has `id: bun`
- **THEN** loading fails with an error naming both plugins

#### Scenario: id is the plugin's own derived name

- **WHEN** a plugin has `id: bun` & `use: bun`, & no other plugin is named `bun`
- **THEN** it is valid & its name is `bun`

#### Scenario: Invalid id

- **WHEN** a plugin has `id: My_Plugin`
- **THEN** loading fails with a schema error

### Requirement: The same plugin may be used more than once

A repo config SHALL accept the same `use` more than once, eg: a generic plugin configured differently by each `with`, as
long as every plugin's name is unique. Repeated plugins without ids share a derived name, so loading SHALL fail with an
error naming both plugins & saying to give each an `id`.

#### Scenario: Repeated plugin without ids

- **GIVEN** two ecosystems with `use: regex-replace`, different `with` & no `id`
- **WHEN** the config is loaded
- **THEN** loading fails with an error naming both plugins & saying to give each an `id`

#### Scenario: Different uses with the same derived name

- **GIVEN** one ecosystem with `use: bun@^1` & another with `use: ghcr.io/brad-jones/doup-openspec/ecosystem-bun:1.2.3`,
  neither with an `id`
- **WHEN** the config is loaded
- **THEN** loading fails with an error naming both plugins

#### Scenario: Only one repeated plugin has an id

- **GIVEN** two ecosystems with `use: regex-replace`, one with `id: regex-docs` & one without
- **WHEN** the config is loaded
- **THEN** it is valid & their names are `regex-docs` & `regex-replace`

### Requirement: Where the lock file lives

The lock file of a repo config loaded from a file SHALL be `doup.lock` in the same directory. A repo config with no file
has no lock file.

#### Scenario: Lock path

- **WHEN** the repo config is loaded from `/repo/doup.yaml`
- **THEN** its lock file is `/repo/doup.lock`

### Requirement: Pull request limits

A repo config SHALL have an optional `pull_requests` object with optional limits `max_open` (default `10`) &
`max_new_per_hour` (default `0`), with the defaults shown. Each limit SHALL be a whole number, `0` or more, & `0` SHALL
turn that limit off. A missing limit SHALL get its default in the merged view.

#### Scenario: Defaults filled in

- **WHEN** a repo config has no `pull_requests`
- **THEN** the merged view has `pull_requests.max_open: 10` & `pull_requests.max_new_per_hour: 0`

#### Scenario: One limit set

- **WHEN** a repo config has `pull_requests: { max_new_per_hour: 2 }`
- **THEN** the merged view has `max_open: 10` & `max_new_per_hour: 2`

#### Scenario: Turned off

- **WHEN** a repo config has `pull_requests: { max_open: 0 }`
- **THEN** the config is valid & `max_open` is `0`, so doup opens as many pull requests as it has updates

#### Scenario: Negative rejected

- **WHEN** `pull_requests.max_open` is `-1`
- **THEN** loading fails with a schema error at `/pull_requests/max_open`

#### Scenario: Unknown key rejected

- **WHEN** `pull_requests` has `max_hourly: 2`
- **THEN** loading fails with a schema error at `/pull_requests/max_hourly`

#### Scenario: Set from the env

- **WHEN** `DOUP_REPO_PULL_REQUESTS__MAX_OPEN=5` is set
- **THEN** every repo's merged `pull_requests.max_open` is `5`

### Requirement: Dependency rules

A repo config SHALL have an optional `dependency_rules` list. Each rule SHALL have a `group` & an optional `match`, an
object with optional `ecosystems`, `names` & `kinds`, each a non-empty list. `kinds` SHALL only hold `next` & `latest`,
`names` SHALL hold non-empty patterns, & no other key SHALL be accepted. Rules SHALL keep the order they are written in.

#### Scenario: Group rule

- **WHEN** a repo config has `dependency_rules: [{ match: { ecosystems: [go], names: ["golang.org/x/*"] }, group:
  golang-x }]`
- **THEN** the config is valid & its one rule groups `go`'s `golang.org/x/*` updates as `golang-x`

#### Scenario: No rules

- **WHEN** a repo config has no `dependency_rules`
- **THEN** the config is valid & no update is grouped

#### Scenario: Unknown kind

- **WHEN** a rule has `match: { kinds: [major] }`
- **THEN** loading fails with a schema error at `/dependency_rules/0/match/kinds/0`

#### Scenario: Empty criterion

- **WHEN** a rule has `match: { names: [] }`
- **THEN** loading fails with a schema error at `/dependency_rules/0/match/names`

#### Scenario: Rule without a group

- **WHEN** a rule has only `match: { names: ["@types/*"] }`
- **THEN** loading fails with a schema error at `/dependency_rules/0`

#### Scenario: Unknown key

- **WHEN** a rule has `group_name: types`
- **THEN** loading fails with a schema error at `/dependency_rules/0/group_name`

#### Scenario: Set from the env

- **WHEN** `DOUP_REPO_DEPENDENCY_RULES__0__GROUP=all` is set & the repo config has no rules
- **THEN** every repo's merged config has one rule, without `match`, grouping every update as `all`

### Requirement: Group names are safe in branch names

A rule's `group` SHALL match `[a-z][a-z0-9-]*`, so it can name a branch as written.

#### Scenario: Valid group

- **WHEN** a rule has `group: golang-x`
- **THEN** the config is valid

#### Scenario: Invalid group

- **WHEN** a rule has `group: Golang_X`
- **THEN** loading fails with a schema error at `/dependency_rules/0/group`

### Requirement: Rules name ecosystems of the config

Every name in a rule's `match.ecosystems` SHALL be the name of one of the config's ecosystem plugins (see Plugin names),
or `doup`, the ecosystem doup adds itself. Any other name SHALL fail loading with an error naming the rule & the name.

#### Scenario: Unknown ecosystem

- **GIVEN** a repo config whose ecosystems are `go` & `bun`
- **WHEN** a rule has `match: { ecosystems: [npm] }`
- **THEN** loading fails with an error naming rule 0 & `npm`

#### Scenario: Named by id

- **GIVEN** an ecosystem with `id: go-tools` & `use: go`
- **WHEN** a rule has `match: { ecosystems: [go-tools] }`
- **THEN** the config is valid

#### Scenario: doup's own ecosystem

- **WHEN** a rule has `match: { ecosystems: [doup] }` & no ecosystem in the config is named `doup`
- **THEN** the config is valid
