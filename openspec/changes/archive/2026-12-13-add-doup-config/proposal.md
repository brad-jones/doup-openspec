# Proposal

## Why

Every other part of doup (the CLI, the plugin host, the proxy & the `lock`, `add`, `remove` & `update` commands) needs
to know which repos to update, how to reach them, which plugins to run & which secrets & network those plugins may use.
That all comes from config. So config is the first stage to build: nothing else can be specified or tested end to end
without it.

The [origin story](../../../docs/origin-story.md) asks for the config to be ported almost as is from
[doup-go](https://github.com/brad-jones/doup-go/tree/master/projects/doup_config). But doup-go's config was built for
WASI plugins. Its plugin references are `wkg` packages & `.wasm` paths. Plugins are now OCI images
([ADR-0002](../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md)) or inline-dependency scripts
([ADR-0010](../../../docs/decisions/0010-script-plugins-declare-dependencies-inline.md)), so plugin references & the
lock file must change.

## What Changes

- A new Go library module, `projects/doup_config`, that loads, validates & saves doup's config files. The rest of doup
  reads config only through this module. It ports doup-go's `doup_config` & keeps its behavior wherever that still
  applies.
- **Bot config** (`doupbot.{json,yaml,yml}`): the repos to update & their git auth, concurrency limits, the env vars a
  repo config may reference (`repo_env`), the secrets plugins may use (a static `value` or a proxy-minted `oidc`
  credential, each tied to the `hosts` it may be sent to), bot-wide network rules & proxy settings.
- **Repo config** (`doup.{json,yaml,yml}`): exactly one `platform` & at least one `ecosystems` plugin. Each plugin has a
  `use`, optional `with` config that is shared or per plugin & may hold `${secret:NAME}` references, & optional
  `network` rules.
- **Plugin references (new, replacing `wkg`/`.wasm`)**. A `use` is one of:
  - an OCI image reference: `ghcr.io/acme/foo`, `:tag` for an exact tag, or `@sha256:…` to pin a digest;
  - an npm-style semver range after `@`, eg: `ghcr.io/acme/foo@^1.2.3`, which `doup lock` resolves to a tag & digest. A
    `:` always gives a literal OCI tag. The range syntax only applies after `@`;
  - a short name for an official plugin, eg: `bun` for `ghcr.io/brad-jones/doup-openspec/ecosystem-bun`;
  - a local script path, eg: `./.doup/ecosystems/apm.ts`. Its language comes from its extension.
- **Lock file (new format)**: `doup.lock` (TOML, next to the repo config) records, for each image, the tag a range
  resolved to & the image's `sha256` digest. The module reads, queries, updates & atomically writes it. Resolving ranges
  against a registry is out of scope; that is the later `doup lock` work.
- **Env vars**, as in doup-go:
  - `DOUP_BOT_*` & `DOUP_REPO_*` (plus per-repo `DOUP_REPO_<n>_*`) override any value, using `__` path separators.
  - `${env:NAME}` & `${env:NAME:-default}` references are resolved in the merged view & left as written in the literal
    view.
  - A repo config may only reference the env vars the bot config's `repo_env` allows.
- Keys are snake_case, as in doup-go & the Rust version.
- Saving a YAML config keeps its comments, quoting & key order.
- Error messages never contain a config value, as a value may be a secret.
- `doup_config` & `doup_proxy` never import each other. `doup_config` holds only data shapes & validation, & mapping
  onto proxy types happens later, in the module that runs plugins. The network rule grammar, which both need
  identically, goes in a new leaf module, `projects/doup_netrule`, that both can import. It holds parsing only for now;
  the proxy change adds matching.
- **Out of scope, deferred to the proxy & plugin host changes**:
  - replacing `${secret:...}` with placeholders, & proxy session types (doup-go's `ResolvePlugin`);
  - choosing the runtime image for a script plugin;
  - talking to registries.

  This change only checks that secret references, network rules & OIDC credentials are well formed & refer to things
  that exist.

## Capabilities

### New Capabilities

- `config/loading`: finding config files, reading & writing JSON/YAML, schema validation, the literal & merged views,
  env var overrides & `${env:...}` references, saving that keeps comments, & errors that never leak values.
- `config/bot-config`: what the bot config holds & how it is checked: repos & git auth (shared & per repo), SSH keys,
  concurrency limits, `repo_env`, secret definitions (`value`/`oidc` + `hosts`), bot-wide network rules & proxy
  settings.
- `config/repo-config`: what the repo config holds & how it is checked: the platform & ecosystem plugins, shared &
  per-plugin `with`, `${secret:NAME}` references to the bot's secrets, per-plugin network rules, plugin names & where
  the lock file lives.
- `config/plugin-references`: how a plugin's `use` is read: OCI image references, exact tags, digests, `@` semver
  ranges, short names for official plugins & local script paths.
- `config/lock-file`: the `doup.lock` format & how entries are found, inserted & written deterministically.
- `network-rules`: the grammar of a network rule (hosts, wildcards, IPs, CIDRs & ports), shared by config & later the
  proxy, which will add matching to it.

### Modified Capabilities

None. There are no existing specs.

## Impact

- **New modules**:
  - `projects/doup_config` (library) with a `tests` module for file-system & end-to-end tests;
  - `projects/doup_netrule` (library, standard library only), the shared rule grammar;
  - all registered in `go.work`, so `task lint`, `task tidy` & `task test` pick them up.
- **New dependencies** (pure Go, CGO free): a JSON Schema (draft 2020-12) validator, a YAML library with a node API that
  keeps comments, a TOML library, a semver range library & `golang.org/x/crypto/ssh` for SSH key checks.
- **New JSON Schemas** for the bot & repo configs, embedded in the binary & published at stable URLs for editors.
- **ADRs**: lasting decisions get ADRs. These are how config files are described & validated, the `@` range syntax
  (which changes the `:^1.2.3` form in the origin story), & keeping `doup_config` & `doup_proxy` uncoupled. See
  design.md.
