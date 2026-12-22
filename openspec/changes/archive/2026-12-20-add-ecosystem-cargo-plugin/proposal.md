# Proposal

## Why

doup can only update Go projects. Issue #39 asks for the Cargo ecosystem plugin of the original Rust doup to be ported,
so doup can update Rust projects too. The original plugin is prior art, not something to stay compatible with: it was
written for a WASM host & a different plugin interface, it errors on anything it can't resolve rather than skipping it,
& it has no notes plugin. The notes role
([ADR-0047](../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)) & the
official `notes-github` plugin have since merged (#62), but no ecosystem uses them yet.

## What Changes

- A new executable project, `doup_ecosystem_cargo`, built into the official OCI image `ecosystem-cargo` (short name
  `cargo`) & published for `linux/amd64` & `linux/arm64` by the release pipeline, like `ecosystem-go`. It is written in
  Go
  ([ADR-0052](../../../docs/decisions/0052-write-the-cargo-ecosystem-plugin-in-go-with-cargo-in-a-tool-container.md)).
- **Discovery** reads every `Cargo.toml` & `Cargo.lock` offline: `[dependencies]`, `[dev-dependencies]`,
  `[build-dependencies]`, `[target.*.*]` & `[workspace.dependencies]`, in inline, dotted & table form, with `package`
  renames & alternate registries. Path, git & workspace-inherited dependencies aren't remote updates & are skipped. A
  workspace's members report the workspace root's `Cargo.lock`.
- **Versions** come from the registry's sparse index (crates.io by default, alternate sparse registries as the repo's
  `.cargo/config.toml` defines them, including source replacement), never yanked, with Cargo's requirement semantics.
  `next` satisfies every consumer's requirement; `latest` may leave them.
- **Release notes**: the plugin returns one entry per published version, with a link (its crates.io page, or an
  alternate registry's index file) & no body, & implements `resolveSources`, naming `notes-github` with the repository
  crates.io publishes for the crate & the crate's name as a tag prefix. The image declares `notes-github` by digest
  ([ADR-0048](../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)), so **the
  release pipeline builds & pushes `notes-github` before `ecosystem-cargo`** & stamps its digest into the label.
- **Updates**: the plugin rewrites the requirements in the manifests in place (keeping formatting, comments & the
  precision of each requirement), then runs `cargo update` through `host.run` in a Rust image to refresh `Cargo.lock`,
  the way Renovate & Dependabot do, & checks that each lock file now locks the target.
- **Config**: `cargo_image` for the tool image, `crates_io_index` & `crates_io_api` for where crates.io is, & Cargo's
  own `cargo_registries_<name>_index` & `cargo_registries_<name>_token` for alternate registries, whose tokens reach the
  registry only through the proxy.
- **`doup init`** learns the ecosystem: `cargo` is detected by any `Cargo.toml`, like Go by `go.mod`.
- Out of scope, listed as follow-ups: updating `rust-version` & `rust-toolchain.toml` (the Rust toolchain as a
  dependency, as Go has), git dependencies, `[patch]` & `[replace]` entries, git-index registries, vendored crates, &
  the `notes` of GitLab-hosted crates.

## Capabilities

### New Capabilities

- `ecosystem-cargo/config`: the settings, the tool image & private registry credentials.
- `ecosystem-cargo/discovery`: which manifests, tables & declarations are found, how they are grouped into dependencies
  & occurrences, & how lock files & registries are attributed.
- `ecosystem-cargo/versions`: how the next & latest versions are chosen from a registry index.
- `ecosystem-cargo/release-notes`: the per-version entries & the `resolveSources` source for `notes-github`.
- `ecosystem-cargo/updates`: how manifests & lock files change, & the checks before & after.

### Modified Capabilities

- `core/init`: Cargo is an official ecosystem, detected by `Cargo.toml`.
- `release/artifacts`: `ecosystem-cargo` joins the official images, & an image that declares a notes plugin is published
  after it, carrying its digest.

## Impact

- New module `projects/doup_ecosystem_cargo` (registered in `go.work`, with a `tests` module for end to end tests),
  `Dockerfile`, README, & `build:doup_ecosystem_cargo` / `:image` tasks wired into `build` & `build:doup_plugins`.
- `scripts/release-artifacts.ts`, `scripts/release.ts`, `scripts/image-build.ts` & their tests (publish order & the
  notes label), the CI/CD workflow (image binaries artifact, attestation), `docs/releasing.md`.
- A new dependency, `github.com/pelletier/go-toml/v2`, already used by `doup_config`. No cgo, no other new module.
- `projects/doup_core/src/init_catalog.go` & its tests. The ecosystem interface is unchanged.
