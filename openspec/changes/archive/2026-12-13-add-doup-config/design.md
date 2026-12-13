# Design

## Context

See proposal.md (Why). The repo has no Go modules yet (`go.work` is empty). There is a complete, tested reference
implementation in [doup-go's `doup_config`](https://github.com/brad-jones/doup-go/tree/master/projects/doup_config),
written for the same Go version (1.27) & the same module layout rules. Most of its code carries over unchanged:

- finding files;
- env overrides & `${env:}` references;
- schema validation;
- YAML saving that keeps comments;
- SSH keys & concurrency.

Its plugin references (`wkg` packages, `.wasm` paths), its lock file & `ResolvePlugin` don't carry over. doup-go
imported `doup_proxy` for network rules, secret sources, cache defaults & placeholders. That module doesn't exist here,
& this version deliberately doesn't import it (D3).

Relevant ADRs:

- [ADR-0001](../../../docs/decisions/0001-build-the-host-in-go.md): Go.
- [ADR-0002](../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md): OCI image plugins.
- [ADR-0005](../../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md) &
  [ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md): secrets only through the shared proxy.
- [ADR-0010](../../../docs/decisions/0010-script-plugins-declare-dependencies-inline.md): script plugins.
- [ADR-0011](../../../docs/decisions/0011-log-with-slog-and-trace-with-opentelemetry.md): slog & redaction.
- [ADR-0016](../../../docs/decisions/0016-describe-config-files-with-json-schema.md) (new, proposed): JSON Schema
  described, snake_case JSON/YAML config.
- [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md) (new, accepted): plugin
  reference syntax & lock pinning.

## Goals / Non-Goals

**Goals:**

- A `projects/doup_config` library that every later module (CLI, plugin host, proxy launcher, `lock`/`add`/`remove`) can
  build on, with doup-go's public API shape kept wherever it still applies, so porting later doup-go modules stays
  mechanical.
- `doup_config` & `doup_proxy` never import each other. `doup_config` defines only the shape of config data & enough
  logic to validate it. Logic that would otherwise be identical in both lives in a leaf module both can import, starting
  with `doup_netrule` (D9, [ADR-0018](../../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md)).

**Non-Goals:**

- Matching a request against a rule (doup-go's `Rule.Matches` & `IsNonPublicIP`). The proxy change adds it to
  `doup_netrule`.
- Turning secret references into placeholders, or building proxy sessions (doup-go's `ResolvePlugin`, `NetworkAccess` &
  `OIDCNeedsProxyError`). That is the proxy / plugin host change.
- Listing registry tags or fetching digests. The module only picks the best tag from a list it is given.
- Choosing the runtime image for a script plugin (eg: `oven/bun`, `astral/uv`). The module only reports the language.
- CLI commands. This change adds no executable, so there is no `build:` task.

## Decisions

### D1. Module layout & public API

A library project, following the repo's Go module layout rules:

```text
projects/doup_config/
├── go.mod      # module github.com/brad-jones/doup-openspec/projects/doup_config
├── lib.go      # package doupconfig, re-exports only
├── README.md
├── src/        # package src, implementation + unit tests
│   └── schemas/{bot,repo}.schema.json   # embedded with //go:embed
└── tests/      # own module: file system & end to end tests via lib.go
```

The directory is `doup_config`, not `config`, to match the names already used in the Taskfile & origin story
(`doup_cli`, `doup_proxy`, `doup_openrpc`). The public API keeps doup-go's shape:

- `Load[T](opts...)` returns a `*Loaded[T]{File, Merged}`.
- `Load` takes the options `WithStartDir`, `WithEnvScope`, `WithEnvAllow` & `WithEnviron`.
- `LoadBotOrDefault`, `LocateFile`, `FromFile`, `FromJSON`, `FromYAML`, `FromEnv`, `Save`, `ToFile`, `ToJSON` &
  `ToYAML`.
- `ConfigFile` is the type set `DoupBotConfigFile | DoupRepoConfigFile`.

Alternative: redesign the API. Rejected: doup-go's API was itself ported from Rust & has worked through two ports.

### D2. Port doup-go's code, change only what the architecture changed

Copy these doup-go source files, & their tests, as the starting point:

- `yaml.go`, `value.go`, `env.go`, `interpolate.go`, `schema.go`;
- `config_file.go`, `ssh.go`, `bot.go`, `errors.go`.

Then make these changes:

- Repoint the module path & the schema `$id`s at
  `https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_config/src/schemas/<name>.schema.json`.
- Replace `DoupRepoPlugin`'s `registry` field & `wkg` parsing with the new references (D4).
- Replace the lock file (D6).
- Drop `resolve.go`, but keep the secret reference syntax & checks it held (D5).
- Change the errors: drop `OIDCNeedsProxyError` & `InvalidVersionRequirementError`, & add `InvalidPluginRefError`,
  `ScriptNotFoundError`, `ScriptOutsideRepoError` & `UnsupportedScriptError`.

Libraries, all pure Go (CGO free) & already proven in doup-go:

| Need                      | Library                                                 |
| ------------------------- | ------------------------------------------------------- |
| JSON Schema draft 2020-12 | `github.com/santhosh-tekuri/jsonschema/v6`              |
| YAML, keeping comments    | `go.yaml.in/yaml/v4` (node API)                         |
| JSON                      | `encoding/json/v2` (stdlib in Go 1.27, no GOEXPERIMENT) |
| Lock file                 | `github.com/pelletier/go-toml/v2`                       |
| SSH key checks            | `golang.org/x/crypto/ssh`                               |
| Version ranges            | `github.com/Masterminds/semver/v3`, wrapped (D4)        |

### D3. doup_config & doup_proxy stay uncoupled

See [ADR-0018](../../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md). `doup_config` describes what the config
file holds & checks that it is valid, nothing more:

- **Network rules** stay the strings written in the config (`[]string`). They are validated on load with
  `doupnetrule.ParseRule` (D9), & a failure is wrapped in config's `InvalidNetworkRuleError`. No `doupnetrule` type
  appears in config's public API.
- **Secrets** are a plain `BotSecret{Value SecretValue, OIDC *OIDCCredential, Hosts []string}` in `src/secret.go`, with
  one plain struct per OIDC provider (`azure`, `jfrog`, `aws`, `cloudsmith` & `gcp`). Not leaking secrets is config's
  own job, so `SecretValue` implements `String`, `GoString` & `slog.LogValuer`, & all three return `<redacted>`. That is
  on top of the redacting slog handler in ADR-0011.
- **The proxy cache** is `ProxyCache{Off, MaxSize, MaxEntrySize}`, with config's own default constants (1 GiB & 100
  MiB). No method returns a proxy type.
- **The proxy image**: an unset `proxy.image` stays empty in the merged view. Whoever launches the proxy applies the
  per-version default.

Where config meets the proxy (the future `doup_host` or `doup_core`), that module maps config types onto `doup_proxy`'s
own types:

- it parses rule strings with the same `doupnetrule.ParseRule`;
- it turns `BotSecret`s into session secrets with placeholders;
- it turns `ProxyCache` into the proxy's cache options.

Alternatives:

- Config imports the proxy, as in doup-go. Rejected: it couples the two.
- A shared module of config & proxy types. Rejected: it tends to grow into a catch-all that couples everything. A leaf
  module for one concept whose logic would be identical in both (D9) is different, & is allowed by ADR-0018.
- The proxy imports config. Rejected: the proxy is a separate executable & must not depend on config file loading.

### D4. Plugin references

`DoupRepoPlugin.Reference()` gives a `PluginRef{Use, Image *ImageRef, Script *ScriptRef}`, with exactly one of `Image`
or `Script` set:

- `ImageRef{Repository, Official, Tag, Digest, Range *Range}`:
  - `Repository` has short names already expanded;
  - `Tag` is `latest` by default;
  - `Range` is set only for an `@<range>`.
- `ScriptRef{Path, Language}`:
  - `Path` is absolute & resolved;
  - `Language` is `typescript` or `python`.

The role (platform or ecosystem) is known from where the plugin sits in the config & sets a short name's prefix. Parsing
follows doup-bun's `parseImageRef` (see ADR-0017). Every `use` is parsed during `hydrate`, so a bad reference fails on
load, in both views. `use` may not hold `${env:}` references, so both views always agree.

`Range` wraps Masterminds/semver/v3 to give npm semantics where they differ:

- Tags are parsed with `StrictNewVersion`, so `v1.2.3`, `1.2` & `latest` are never exact versions.
- An exact version is detected before parsing a range, so `@1.2.3` is the tag `1.2.3`, not `=1.2.3`.
- Pre-releases: Masterminds lets any pre-release through once a constraint names one. The wrapper only keeps a
  pre-release when the range names a pre-release with the same major, minor & patch.
- `HighestMatchingTag(tags)` picks from exact-version tags only.

Masterminds also accepts `,` as AND. That is a harmless superset of npm & is accepted.

Alternatives:

- `aquasecurity/go-npm-version` has exact npm semantics but is small & lightly maintained.
- `blang/semver` has a different range syntax.

### D5. Secret references are checked on load, against the bot config

A new option, `WithBotConfig(bot *DoupBotConfigFile)`, is used when loading a repo config. After `hydrate`, it walks
every plugin's merged `with` & fails with `UnknownSecretError` or `SecretsNeedNetworkError`.

Env access stays a separate option, as in doup-go:

- In bot mode the caller also passes `WithEnvAllow(bot.RepoEnv.Allows)`.
- Local mode passes only `WithBotConfig(LoadBotOrDefault(...))`, so any env var may be referenced.

Without `WithBotConfig`, only the syntax of references is checked, eg: for an editor or `doup lint` that has no bot
config. Env values inserted into a repo config escape `${secret:` (unchanged from doup-go).

Alternative: keep the check in a later resolve step, as in doup-go. Rejected: a config that will fail every run should
fail on load, & `lock`/`add` shouldn't succeed on such a config.

### D6. Lock file

TOML, `version = 1`, `[[images]]` with `name` & `[[images.versions]]` with `requirement?`, `tag` & `digest`, as in
doup-bun. Its API:

- `ParseLock` / `LoadLock` (nil for a missing file).
- `Find(ref) (LockedVersion, bool)`.
- `Insert(ref, LockedVersion)`.
- `Retain(refs []PluginRef)` prunes entries no reference uses.
- `MarshalTOML` sorts images by name & versions by `(requirement, tag)`.
- `Write(path)` writes to a temp file in the same dir, `fsync`s it & renames it over the lock.

A requirement matches with whitespace collapsed (`strings.Fields` joined by one space), not by meaning. Masterminds
can't put two ranges into one canonical form, & an extra re-lock after rewriting a range is harmless.

The digest is whatever the registry reports for the tag. For multi-arch images, that is the index digest, so one lock
works on every platform. The lock module just stores it.

### D7. Script plugin checks

A script path is resolved against the repo config file's dir. With no file, it is resolved against the start dir. The
repository root is the dir where `LocateFile` stopped (the one containing `.git`), or the base dir if there is none.
`hydrate` then:

1. checks the extension;
2. resolves symlinks with `filepath.EvalSymlinks`;
3. requires a regular file;
4. requires `filepath.Rel(root, real)` not to start with `..`.

Absolute paths are not script references. They fail as invalid image names. Unit tests cover syntax & extensions; the
`tests/` module covers existence, symlinks & escapes on a real temp dir.

### D8. Testing

- `src/*_test.go`: pure, no disk access.
  - Ported doup-go tests are adapted.
  - There are new tables for every `use` form, range semantics, lock matching & sorting, & secret checks.
- `tests/`: locating files, saving YAML that keeps comments, atomic lock writes, SSH key files & script paths, through
  `lib.go`.
- `go.work` registers all three modules (`doup_config`, its `tests` & `doup_netrule`). `task lint`, `task tidy` & `task
  test` cover them automatically.
- `go list -deps ./...` in `doup_config` lists no `projects/` module other than `doup_netrule` (D3).

### D9. `doup_netrule`, the shared rule grammar

A small library module that both config & (later) the proxy import, following the repo's Go module layout rules:

```text
projects/doup_netrule/
├── go.mod      # module github.com/brad-jones/doup-openspec/projects/doup_netrule
├── lib.go      # package doupnetrule: re-exports Rule, ParseRule & RuleError
├── README.md   # the grammar, with a table of rule forms
└── src/        # package src: rule.go & rule_test.go
```

- `Rule` is the parsed form: one of host, wildcard, IP or CIDR (`netip.Addr` / `netip.Prefix`), & an optional port.
  `ParseRule` normalizes case & trailing dots. `RuleError` names the rule & the reason.
- Its parsing code is ported from doup-go's `doup_proxy` rule parser, without the matching logic (see Non-Goals).
- It uses the standard library only (`net/netip`, `strconv`, `strings`) & imports no other doup module. It is pure, so
  it has no `tests/` module.
- `doup_config` requires it through a `replace` pointing at `../doup_netrule`, as doup-go's modules did. `task tidy`
  keeps both modules' `go.mod` complete.
- The proxy change later adds `Rule.Matches` & `IsNonPublicIP` here, with matching requirements added to the
  `network-rules` capability.

Alternative: separate parsers in config & the proxy, plus a conformance test between them. Rejected: the grammar would
be identical, so duplicating it only adds drift risk.

### D10. Plugin ids & repeated plugins

The same `use` may appear more than once in a repo config, eg: a generic regex plugin that updates different
dependencies depending on its `with`. That is an edge case, but a legitimate one, so it is allowed.

Like a GitHub Actions step's `id`, any plugin may have an optional `id`:

- The schema limits it to `[a-z][a-z0-9-]*`, so it is safe in branch names.
- `Name()` returns the `id` when set, otherwise the name derived from `use` (D4).
- `hydrate` checks that no two plugins share an `id`, & that no `id` equals another plugin's name. Repeated plugins
  without ids may share a derived name.

**For the later update / branch change** (not built here): a plugin's update branches should be named from its name plus
a hash of its merged `with`, so repeated plugins without ids still get distinct branches. An `id` gives them readable,
stable names instead.

Alternatives:

- Reject repeated plugins. Rejected: it rules out generic plugins configured by `with`.
- Make `id` required when a `use` is repeated. Rejected: the `with` hash already keeps branches apart, so it would only
  add friction.

## Risks / Trade-offs

- [Leaf modules grow into a catch-all of shared types] → ADR-0018 limits each to one concept, with no config or proxy
  types & no other doup imports.
- [Mapping boilerplate where config meets the proxy] → Accepted as the cost of keeping the modules independent
  (ADR-0018).
- [Masterminds isn't exactly npm] → The wrapper covers the known gaps (pre-releases, exact versions, strict tags), &
  table tests are written from npm's own documentation examples. Any other gap can be fixed in the wrapper alone.
- [Schema & Go types drift apart] → Every field has a round-trip test, & example configs are validated against the
  embedded schema (ADR-0016's Confirmation).
- [A script changes between load & mount (TOCTOU)] → Config only checks it. The plugin host must mount the resolved real
  path read-only. Recorded for the plugin host change.
- [YAML save drops blank lines & normalizes indentation] → The behavior is inherited from doup-go & documented in the
  README.
- [A short name hides Docker Hub library images] → Documented in ADR-0017. Use `docker.io/library/<name>`.

## Migration Plan

Nothing to migrate: this is the first module. Rollback is removing `projects/doup_config` & `projects/doup_netrule` &
their `go.work` entries. ADR-0016 moves from `proposed` to `accepted` once this change is implemented & reviewed.

## Open Questions

- The official namespace becomes `ghcr.io/brad-jones/doup` if the repo moves. It is one constant.
