# config/loading Specification

## Purpose

Defines how doup finds, reads, validates, overrides & saves its config files, so the bot & repo configs behave the same
way wherever they come from (a file, the environment or both).

## Requirements

### Requirement: Config file names & formats

The bot config SHALL be read from `doupbot.json`, `doupbot.yaml` or `doupbot.yml` & the repo config from `doup.json`,
`doup.yaml` or `doup.yml`. The format SHALL be chosen by the file's extension. Any other extension SHALL be rejected.

#### Scenario: YAML repo config

- **WHEN** a repo config is read from `doup.yml`
- **THEN** it is parsed as YAML

#### Scenario: Unsupported extension

- **WHEN** a config is read from `doup.toml`
- **THEN** loading fails with an error that names the file & says the extension is unsupported

### Requirement: Locating a config file

doup SHALL look for a config file in a start directory (the current directory by default), then in each parent
directory, & use the first one it finds. Within one directory, `.json` SHALL win over `.yaml`, which SHALL win over
`.yml`. A directory that has a config file's name SHALL be skipped.

#### Scenario: Nearest directory wins

- **GIVEN** `doupbot.yaml` in both `/a` & `/a/b`
- **WHEN** the bot config is located from `/a/b/c`
- **THEN** `/a/b/doupbot.yaml` is used

#### Scenario: Extension precedence

- **GIVEN** `doup.yaml` & `doup.json` in the same directory
- **WHEN** the repo config is located from that directory
- **THEN** `doup.json` is used

### Requirement: The repo config is never found outside its repository

The search for a repo config SHALL stop at the first directory that contains `.git`, whether that is a directory or a
file (as in a linked worktree). The bot config search SHALL continue to the filesystem root.

#### Scenario: Config above the repo is ignored

- **GIVEN** `/tmp/doup.yaml` & a clone at `/tmp/clone` (containing `.git`) with no repo config
- **WHEN** the repo config is located from `/tmp/clone`
- **THEN** no repo config is found

### Requirement: Schema validation

Every config SHALL be validated against its published JSON Schema before it is used, however it was built (from a file,
from env vars or both). Keys the schema doesn't define SHALL be rejected, except inside a plugin's free-form `with`.

#### Scenario: Unknown key

- **WHEN** a bot config contains `concurency: {}` (a typo)
- **THEN** loading fails with a schema error at `/concurency`

#### Scenario: Plugin `with` is free-form

- **WHEN** a plugin's `with` contains keys the schema doesn't define
- **THEN** the config is valid

### Requirement: Keys are snake_case

Every key that doup defines SHALL be snake_case, eg: `key_path`, `repo_env` & `plugin_calls`.

#### Scenario: camelCase key rejected

- **WHEN** a bot config sets `repoEnv`
- **THEN** loading fails with a schema error

### Requirement: Literal & merged views

Loading SHALL give two views of a config. The literal view is exactly what is in the file, with `${env:...}` references
kept as written, & is the only view that can be saved. The merged view applies env var overrides, resolved references &
config-wide defaults, & is the one doup reads config from.

#### Scenario: Merged view resolves references, literal view does not

- **GIVEN** `pass: ${env:GITHUB_TOKEN}` in a file, with `GITHUB_TOKEN=abc`
- **WHEN** the config is loaded
- **THEN** the merged view's `pass` is `abc` & the literal view's `pass` is `${env:GITHUB_TOKEN}`

#### Scenario: Merged view can't be saved

- **WHEN** saving the merged view is attempted
- **THEN** it fails with an error saying the config has no source file

#### Scenario: No file, env only

- **GIVEN** no config file but `DOUP_BOT_REPOS__0__ORIGIN` is set
- **WHEN** the bot config is loaded
- **THEN** there is no literal view & the merged view is built from the env alone

### Requirement: Env var overrides

A value SHALL be settable or overridable by an env var named `<PREFIX>_<PATH>`, where `<PREFIX>` is `DOUP_BOT` or
`DOUP_REPO`. `<PATH>` is the value's path in the config, uppercased, with `__` between segments & array indexes as
numbers. A single `_` SHALL always be part of a key.

#### Scenario: Nested override

- **WHEN** `DOUP_BOT_CONCURRENCY__REPOS=8` is set
- **THEN** the merged view's `concurrency.repos` is 8

#### Scenario: Array item override

- **WHEN** `DOUP_BOT_REPOS__0__AUTH__KEY_PATH=./id` is set
- **THEN** the merged view's `repos[0].auth.key_path` is `./id`

### Requirement: Env overrides merge with the file

Env values SHALL be merged over the file: objects by key & arrays by index. A var can therefore change one field of an
existing item or add a new item. Env values are always strings, so every numeric & boolean setting SHALL also accept the
equivalent string.

#### Scenario: Override one field of an existing repo

- **GIVEN** a file with `repos[0]` that has an `origin` & `auth`
- **WHEN** `DOUP_BOT_REPOS__0__AUTH__PASS=x` is set
- **THEN** `repos[0]` keeps its `origin` & other `auth` fields & only `pass` changes

#### Scenario: Boolean from the env

- **WHEN** `DOUP_BOT_PROXY__DISABLED=true` is set
- **THEN** the proxy is disabled

### Requirement: Malformed env var names are rejected

An env var with the config's prefix SHALL be rejected if any path segment is empty or starts or ends with `_`. An index
above 65535 SHALL be treated as an object key, not an array index. Vars with the prefix that match no known key SHALL
fail schema validation rather than be ignored.

#### Scenario: Empty segment

- **WHEN** `DOUP_BOT_X___Y=1` is set
- **THEN** loading fails with an error that names the var but not its value

#### Scenario: Huge index

- **WHEN** `DOUP_BOT_REPOS__99999999__ORIGIN=x` is set
- **THEN** `99999999` is read as an object key, so the config fails schema validation

#### Scenario: Unrelated var with the prefix

- **WHEN** `DOUP_BOT_LOG=debug` is set
- **THEN** loading fails with a schema error at `/log`

### Requirement: Per-repo env overrides

When loading the repo config for the bot's `repos[<n>]`, vars prefixed `DOUP_REPO_<n>_` SHALL be applied over the
`DOUP_REPO_` vars, so that one repo can be configured differently. A var of the form `DOUP_REPO_<n>_...` SHALL only be
read as a per-repo override.

#### Scenario: Per-repo override wins

- **GIVEN** `DOUP_REPO_PLATFORM__USE=gitlab` & `DOUP_REPO_0_PLATFORM__USE=github`
- **WHEN** the repo configs of `repos[0]` & `repos[1]` are loaded
- **THEN** `repos[0]` gets `github` & `repos[1]` gets `gitlab`

### Requirement: Env var references

String values SHALL support `${env:NAME}`, replaced by the value of env var `NAME` (`[A-Za-z_][A-Za-z0-9_]*`), &
`${env:NAME:-default}`, which uses `default` when `NAME` is unset or empty. `$${env:` SHALL give a literal `${env:`.
References SHALL be resolved in one pass, only in values & only in the merged view.

#### Scenario: Default used

- **WHEN** a value is `${env:API_URL:-https://api.github.com}` & `API_URL` is unset
- **THEN** the merged value is `https://api.github.com`

#### Scenario: Unset var with no default

- **WHEN** a value at `/with/token` is `${env:TOKEN}` & `TOKEN` is unset
- **THEN** loading fails with an error that names `TOKEN` & `/with/token`

#### Scenario: Escaped reference

- **WHEN** a value is `costs $${env:CASH}`
- **THEN** the merged value is `costs ${env:CASH}`

#### Scenario: Values are not rescanned

- **WHEN** `A` is set to `${env:B}` & a value is `${env:A}`
- **THEN** the merged value is the literal text `${env:B}`

#### Scenario: Other `${` syntaxes are left alone

- **WHEN** a value is `${{ secrets.X }}`
- **THEN** it is kept as is

#### Scenario: Malformed reference

- **WHEN** a value is `${env:1BAD}`
- **THEN** loading fails with an error that names where the reference is but not the value

### Requirement: References only where the schema allows them

`${env:...}` references SHALL only be accepted in free-form strings. A value that selects behavior SHALL be rejected
when it holds a reference, so it must be set with a `DOUP_*` env var instead. Such values include a plugin's `use`,
`concurrency` limits, `proxy` settings, secret names & the scheme of a repo's `origin`.

#### Scenario: Reference in `use` rejected

- **WHEN** a plugin's `use` is `${env:PLATFORM}`
- **THEN** loading fails with a schema error

### Requirement: Saving a config

A config loaded from a file SHALL be saveable back to that file. Saving a YAML file SHALL keep its comments, quoting,
flow style & key order, but SHALL drop the quoting of a value saved as another type than written, so it reads back as
saved. Only changed values are rewritten, but blank lines may be dropped & indentation normalized. A JSON file SHALL be
rewritten whole. The file's permissions SHALL be kept.

#### Scenario: Comments survive

- **GIVEN** a `doup.yaml` with comments
- **WHEN** an ecosystem is added to its literal view & it is saved
- **THEN** the file holds the new ecosystem & every original comment

#### Scenario: Quoted boolean

- **GIVEN** a `doup.yaml` with comments, whose ecosystem has `network: "false"`
- **WHEN** an ecosystem is added to its literal view & it is saved
- **THEN** the file has `network: false`, unquoted, the new ecosystem & every original comment

### Requirement: Config round trips

Writing a config & reading it back SHALL give an equal config. A `$schema` key SHALL be kept if present. An SSH key
given by `key_path` SHALL be written back as the path, never as the key. JSON SHALL be written with 2-space indents,
sorted map keys & a trailing newline. YAML SHALL be written in block style with 2-space indents.

#### Scenario: key_path round trips

- **WHEN** a bot config with `key_path: ./id` is loaded & written to a new file
- **THEN** the new file has `key_path: ./id` & no `key`

### Requirement: Errors never contain config values

No error message SHALL contain a config value, since any value may be a secret. File paths (eg: a `key_path` or a script
plugin's path) & network rules are never secret, so errors MAY name them. Errors SHALL say where the problem is (the
file & a JSON pointer, or an env var name) & SHALL be distinguishable by kind so callers can act on them.

#### Scenario: Schema error hides the value

- **WHEN** `repos[0].auth.pass` holds a secret of the wrong type
- **THEN** the error names `/repos/0/auth/pass` & does not contain the value

### Requirement: Saving keeps the comments of a sequence's other items

When items have only been removed from a sequence of a YAML config, saving SHALL drop the removed items along with their
comments. Every other item SHALL keep its own comments, even one whose values are saved in another form than written
(eg: `network: true` saved as `network: {}`, or `network: "false"` saved as `network: false`).

#### Scenario: Item removed from a list

- **GIVEN** a `doup.yaml` with a comment above each of its three ecosystems
- **WHEN** the second ecosystem is removed from its literal view & it is saved
- **THEN** the file holds the first & third ecosystems, each under its own comment, & the second's comment is gone

#### Scenario: Item removed before one saved in another form

- **GIVEN** a `doup.yaml` with a comment above each of its three ecosystems, the first with `network: true`
- **WHEN** the second ecosystem is removed from its literal view & it is saved
- **THEN** the file holds the first & third ecosystems, each under its own comment, & the second's comment is gone

#### Scenario: Item removed before one with a quoted boolean

- **GIVEN** a `doup.yaml` with a comment above each of its three ecosystems, the first with `network: "false"`
- **WHEN** the second ecosystem is removed from its literal view & it is saved
- **THEN** the file holds the first ecosystem, with `network: false`, & the third, each under its own comment, & the
  second's comment is gone
