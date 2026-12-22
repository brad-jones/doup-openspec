## Context

doup has one ecosystem plugin, Go (`doup_ecosystem_go`, "the Go plugin" below). Issue #39 asks for the Cargo ecosystem
of the original doup (`brad-jones/doup`, `projects/plugins/ecosystem/cargo`, "the Rust prototype") to be ported. The
interface is fixed (`ecosystem.openrpc.yaml`): `discoverDeps`, `lookupVersions`, `fetchReleaseNotes`, the optional
`resolveSources` & `applyUpdates`, which alone may call `host.run`. The notes role & `notes-github` have merged (#62)
but nothing uses them yet.

Prior art read for this change: the Rust prototype (discover, lookup, registry, manifest, requirement, apply,
release_notes), Renovate's `cargo` manager & Dependabot's `cargo` updater. What they agree on:

- Manifests are edited textually (Renovate & Dependabot by regex, the prototype by `toml_edit`), never regenerated.
- Lock files are refreshed by Cargo: Renovate runs `cargo update --workspace` for bumped ranges & `cargo update
  --package name@locked --precise new` otherwise, retrying without a dependency that is already current when Cargo
  complains about a package ID spec; Dependabot runs `cargo update -p`, retries with `--precise` & verifies the lock.
- `workspace = true`, path & git entries aren't registry updates; `package = "x"` renames; `[patch]` is skipped.
- Registries come from `.cargo/config.toml` (`registries.<n>.index`, `source.<n>.replace-with`), with
  `CARGO_REGISTRIES_<N>_INDEX` overriding; Renovate skips (not fails) a dependency whose registry it can't resolve.
- Dependabot refuses a manifest that is a workspace member but not its root: the lock lives at the workspace root.

The prototype's lessons: the lock is attributed by the nearest lock file upward (wrong for nested non-members), it fails
discovery on an unresolvable registry alias, & it had no notes plugin.

## Goals / Non-Goals

**Goals:** an official Go plugin, image & release wiring, that discovers, versions, notes & updates Cargo dependencies
with real Cargo refreshing the locks, tests of every spec scenario, & a README.

**Non-Goals:** the Rust toolchain as a dependency (`rust-version`, `rust-toolchain.toml`: Go's `go`/`toolchain`
equivalent, a follow-up); git dependencies; `[patch]`/`[replace]`; git-index registries; vendored crates; MSRV-aware
version choice; GitHub Enterprise Server or GitLab release notes for crates; lock file maintenance (refreshing
transitive dependencies); cargo-edit style `cargo add`.

## Decisions

### D1: Go, not Rust

Recorded in
[ADR-0052](../../../docs/decisions/0052-write-the-cargo-ecosystem-plugin-in-go-with-cargo-in-a-tool-container.md). The
issue's condition to stop & wait for Rust bindings was assessed: the crates the prototype used (`toml_edit`, `semver`,
`ignore`) are replaced by go-toml's parser (byte ranges, already a dependency of `doup_config`), ~200 lines of
requirement code & `filepath.WalkDir`. That isn't materially harder, so the plugin is Go.

### D2: One project, laid out like the Go plugin

`projects/doup_ecosystem_cargo`: executable only (`cmd/*.go`, `package main`, split by concern: `main.go`, `config.go`,
`manifest.go` (TOML walk & edits), `requirement.go` (Cargo requirements), `discovery.go`, `registry.go` (sparse index,
Cargo config), `versions.go`, `notes.go`, `apply.go`), unit tests beside them, `Dockerfile` (`FROM scratch`, the static
binary & unprivileged user), README, & a `tests` module whose `e2e` package builds the binary & drives it over the
interface like the Go plugin's. Registered in `go.work`; `build:doup_ecosystem_cargo` &
`build:doup_ecosystem_cargo:image` tasks like the Go plugin's, wired into `build` & `build:doup_plugins`.

### D3: Reading & editing manifests

go-toml v2's `unstable.Parser` walks a manifest, tracking the table path from `[a.b]` headers, dotted keys & inline
tables, & records each string, bool & string-array leaf with its path & the byte range of its raw value (quotes
included). Discovery interprets leaves by path pattern (`[<kind>, <name>]` or `[<kind>, <name>, version|package|
registry|path|git|workspace]`, under the root, `target.<spec>` or `workspace`; kinds with `-` or `_`), so inline, dotted
& table-form declarations share one code path. Editing replaces only the raw range of a requirement string with a
same-quote-style string, leaving every other byte. Rejected: regex editing (Dependabot's `declaration_regex`), which
confuses a crate name appearing in two tables; round-tripping through `toml.Marshal`, which loses comments & ordering.

### D4: Cargo requirements

`requirement.go` implements Cargo's rules: comma separated comparators with `^ ~ = > >= < <=` & wildcards, bare = caret,
prerelease matching only against a comparator naming a prerelease of the same `major.minor.patch`, & the style keeping
`bump` of the prototype (operator & precision kept, wildcards keep shape, multi comparator requirements kept when they
allow the target & replaced otherwise). The prototype's behaviour was ported with its tests, with one fix: a bare `0.x`
requirement is caret-compatible within `0.x` only (`0.8` allows `0.8.5` not `0.9.0`), which the `semver` crate gives for
free & must be written here.

### D5: Workspaces & lock files

The lock path of a manifest is `Cargo.lock` beside its workspace root: its own directory when it has `[workspace]`, else
the nearest ancestor manifest with `[workspace]` whose `exclude` doesn't cover it, else its own directory. Members are
not matched against `members` globs: an ancestor workspace that doesn't list a package it contains is an error in Cargo
itself, so the answer is only different for projects Cargo rejects. The prototype's "nearest lock upward" was rejected
as wrong for an unrelated nested project. Crate names are compared ignoring case with `-` & `_` equal, as Cargo &
crates.io do, for grouping, lock matching & `package` renames. `lockedVersion` is the highest locked package of that
name & source that satisfies the requirement; Cargo locks one version per semver-compatible range, so there is at most
one in practice.

### D6: Registries, sources & credentials

A registry is identified by its normalised sparse index URL (trailing `/`, no `sparse+`), as the prototype did, & the
default registry by null. The lock records crates.io as `registry+https://github.com/rust-lang/crates.io-index` or
`sparse+https://index.crates.io/`; both are "default". Index URLs come from `registries.<n>.index` of the closest
`.cargo/config.toml`/`config` walking up to the checkout root, & `CARGO_REGISTRIES_<N>_INDEX` (the setting
`cargo_registries_<n>_index`) wins, as in Cargo; `source.crates-io.replace-with` & `source.<n>.registry` redirect
lookups only (Renovate's `resolveRegistryIndex`). Unresolvable or git indexes are skipped with a warning (Renovate's
`unknown-registry`, not the prototype's failure): one unsupported dependency mustn't block every other update.

Tokens are settings named as Cargo's env vars lower-cased (`cargo_registries_<n>_token`), so the plugin config & the env
Cargo reads coincide: the plugin sends the token as `Authorization: <token>` (what Cargo sends to a sparse registry that
requires auth) to that registry's index origin only, & puts the same variable in the Cargo tool's env. The value is the
proxy's placeholder, so the real secret never reaches the plugin or the tool
([ADR-0005](../../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md)). `host.run` tools don't
inherit the plugin's env, so the plugin passes exactly the `CARGO_REGISTRIES_*_TOKEN`/`_INDEX` variables it was given.
Go's HTTP client drops `Authorization` on a cross-origin redirect; the plugin refuses cross-origin redirects for
authenticated requests outright, as `notes-github` does, since a token must never leave.

### D7: Versions & notes

`lookupVersions` reads the sparse index entry (NDJSON; `vers`, `yanked`) & chooses `next`/`latest` as the spec says,
with the prototype's eligibility rule (yanked never, prereleases only when already in use). MSRV (`rust_version` of an
index entry) is ignored: Cargo's own resolver only honours it when the project opts in, & `--precise` overrides it.
`fetchReleaseNotes` returns every eligible version after the current through `to`, with a null body & a link (the
version's crates.io page, or an alternate registry's index file): crates.io publishes no notes, & the prototype's
in-plugin GitHub reading is now `notes-github`'s job (ADR-0047). `resolveSources` reads the crate's `repository` from
`crates.io/api/v1/crates/<name>` (the sparse index doesn't carry it) & returns the `github` source with `tagPrefixes:
[name, ""]`, only for github.com repositories, because the plugin can't know a GitHub Enterprise host & `notes-github`
would fail a foreign host with `InvalidInput`. crates.io's data access policy asks for a `User-Agent` & at most one
request a second: the call is made once per dependency per run & concurrency is capped at 4 shared with index requests.

### D8: Declaring `notes-github`, & publishing it first

The image carries the label `dev.doup.notes.github=github@sha256:...`
([ADR-0048](../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)). The digest
is only known once `notes-github` is pushed, so the Dockerfile has no label: every image build adds it with `--label`,
as `pushImage` already does for the OCI labels.

- Locally, `build:doup_ecosystem_cargo:image` depends on `build:doup_notes_github:image` & passes that image's ID (a
  local image ID is a valid label value, ADR-0048).
- In a release, `scripts/release-artifacts.ts` gives each image an optional `notes` map (`{ github: "notes-github" }`
  for `ecosystem-cargo`), `notes-github` is listed before `ecosystem-cargo` (`publishImages` iterates in list order),
  remembers each pushed digest, & `pushImage` takes extra labels, passing `dev.doup.notes.github=github@<digest>`. A
  notes image not yet pushed is an error, so an ordering mistake can't publish an image with a dangling label.
  `smokeImages` needs no label.

### D9: Applying

`applyUpdates` (1) re-discovers the workspace & checks each occurrence still exists as given (stale → `InvalidWorkspace`
naming the manifest; the path checks of `InvalidInput` come first), (2) computes the new requirement of each occurrence,
edits the manifests (byte range replacement, written once per file), (3) per lock path runs, through one `sh
/container-init/cargo.sh` wrapper written to `/container-init`, the Cargo commands of the spec, (4) re-reads each lock &
verifies. The wrapper is the prototype's: pin `RUSTUP_TOOLCHAIN` to the image's default (a `rust-toolchain.toml` would
make rustup download a toolchain, which Cargo's resolution doesn't need), `CARGO_HOME` in `/container-cache` (the
image's isn't writable by the workspace's owner), `CARGO_HTTP_CAINFO` from `SSL_CERT_FILE` (the proxy's CA). Renovate's
retry when `cargo update -p` reports a package ID spec error because an earlier step already moved the package is
covered by re-reading the lock between commands: a package already at the target isn't run again. Only the crate's
locked packages below the target that were an occurrence's `lockedVersion` or satisfy an occurrence's new requirement
are moved with `--precise` (so a resolver that picked another version than the target, eg: a newer patch, is still
brought to it), & each Cargo run is given `--manifest-path /workspace/<lock dir>/Cargo.toml`, so other majors of the
crate (eg: `syn` 1 locked transitively) & packages locked above the target are never touched, & nothing is downgraded.
Verification checks the same set.

### D10: Tests

Unit tests beside the code: requirement parse/match/bump, manifest walk & edits (every form, byte-for-byte
preservation), lock & Cargo config reading, discovery grouping, version selection, `index` path layout. `tests/e2e`
builds the binary & drives it through `NewEcosystemPeer` with a local fake sparse index & crates.io API (the
`crates_io_*` settings), a fake `host.run` that records requests & rewrites the lock as Cargo would, & the image label
check; a docker test runs real Cargo (`rust:1-slim`) on a fixture via the same request the plugin makes, skipped without
Docker like the Go plugin's, required in CI.

## Risks / Trade-offs

- **Requirement semantics diverge from Cargo's** → table tests from Cargo's documentation; the post-update lock check &
  real Cargo in the docker test.
- **`rust:1-slim` moves** → a new Cargo may reject nothing older, but an old project's lock could be rewritten in a
  newer format: Cargo keeps an existing lock file version, & `cargo_image` pins it.
- **A path+version dependency is skipped** (a deliberate choice: the version is the crate's own, resolved locally, & may
  not exist on the registry). A project that wants it updated can drop `path`. Recorded as an assumption for review.
- **crates.io rate limits** → capped concurrency, one metadata call per dependency, a clear `User-Agent`.
- **`cargo update --workspace` may refresh more than the target**: it only changes packages that the bumped requirements
  force, as Renovate's does. Verified by the lock check; the host commits whatever changed.
- **Notes for crates outside github.com** are left without notes until a forge notes plugin exists.

## Migration Plan

Rolling back this change removes the project, its image & its release wiring; nothing else depends on it.

## Open Questions

None. Autopilot decisions for review: Go over Rust (D1), skipping path+version & unresolvable registries (D3, D6),
`rust:1-slim` as the default image, GitHub-only notes sources (D7), the `cargo_*` setting names.
