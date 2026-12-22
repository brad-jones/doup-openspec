---
status: accepted
date: 2026-12-20
decision-makers: Brad Jones
tags:
  - plugins
  - ecosystems
  - languages
---

# Write the Cargo ecosystem plugin in Go, editing manifests in place & refreshing locks with Cargo in a tool container

## Context and Problem Statement

Issue #39 asks for the Cargo ecosystem plugin of the original Rust doup to be ported. That plugin was written in Rust,
for a WASM host, & leaned on crates that understand Cargo: `toml_edit` to change a manifest while keeping its
formatting, `semver` for Cargo's requirement rules & `ignore` to walk the checkout. The owner's instruction was to write
official plugins in Go (as [ADR-0001](0001-build-the-host-in-go.md) does the host &
[ADR-0027](0027-discover-go-modules-natively-and-apply-with-the-go-toolchain.md) the Go plugin) unless Rust crates make
the plugin materially easier, in which case the work waits for `doup_bindgen` to generate Rust bindings. So: in which
language is the plugin written, & how does it discover, version & update Cargo projects?

## Decision Drivers

- Official plugins are written in Go, & manual JSON-RPC code is to be avoided where generated bindings exist
  ([ADR-0008](0008-generate-plugin-bindings-with-our-own-generator.md)), which for now means Go.
- A manifest edit must keep the author's formatting & comments.
- A lock file must be what Cargo itself would write: re-implementing its resolver would never be exact.
- Renovate & Dependabot, which have updated Cargo projects for years, both refresh locks with `cargo update` & edit
  manifests textually, so there is a proven shape to follow.
- Builds must work with `CGO_ENABLED=0` ([ADR-0001](0001-build-the-host-in-go.md)) & the image stays `FROM scratch`.
- Tools run through `host.run` in the sandbox
  ([ADR-0025](0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)), so the plugin ships no
  toolchain.

## Considered Options

- A Rust plugin, deferred until `doup_bindgen` supports Rust
- A Go plugin that reads & edits manifests itself & runs Cargo in a tool container for lock files
- A Go plugin that also resolves lock files itself
- A Go plugin that asks Cargo for everything (`cargo metadata`, `cargo update`) in a tool container

## Decision Outcome

Chosen option: "A Go plugin that reads & edits manifests itself & runs Cargo in a tool container for lock files",
because everything the Rust crates gave the original plugin is small enough to write & test in Go, so Rust isn't
materially easier & the plugin can ship now with generated Go bindings.

- **Discovery is offline & native.** Manifests, `Cargo.lock` & Cargo config are TOML, read with
  [go-toml](https://github.com/pelletier/go-toml) v2, which `doup_config` already uses. Offline discovery needs no
  toolchain & no network, as `discoverDeps` must not run tools.
- **Manifests are edited in place.** go-toml's parser reports the byte range of each value, so the plugin replaces only
  the requirement string & keeps every other byte, which is what `toml_edit` gave the original plugin.
- **Cargo's requirement rules are written in Go** (~200 lines: parse, match, bump keeping style), tested against Cargo's
  documented semantics. Go's semver libraries don't share them: `1.2` is `^1.2` to Cargo but `1.2.x` to
  Masterminds/semver.
- **Lock files are refreshed by Cargo**, run through `host.run` in a Rust image as `cargo update --workspace` & `cargo
  update --package <spec> --precise <version>`, as Renovate & Dependabot do, then verified by reading the lock.
- **Versions come from the sparse index** over HTTP (crates.io's by default), & the repository of a crate for release
  notes from crates.io's API, both through the sandbox's proxy.
- **Release notes are delegated** to the `notes-github` plugin
  ([ADR-0047](0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)), declared by an image label
  ([ADR-0048](0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)).

We rejected "A Rust plugin, deferred until `doup_bindgen` supports Rust", because the crates it would gain are replaced
by small, well tested Go code & delaying would leave doup unable to update Rust projects for no gain. Revisit if Cargo's
needs grow beyond that (eg: resolving features or `cargo metadata` natively).

We rejected "A Go plugin that also resolves lock files itself", because Cargo's resolver (features, yanking, `precise`
semantics, lock file versions) can't be reproduced exactly, & a wrong lock file is worse than a missing one.

We rejected "A Go plugin that asks Cargo for everything", because discovery would then need a toolchain & workspace
network access, which `discoverDeps` & `lookupVersions` don't have: only `applyUpdates` may call `host.run`.

### Consequences

- Good, because the plugin is Go like every other official plugin, a `FROM scratch` image with no toolchain, & uses the
  generated bindings.
- Good, because lock files are exactly what Cargo writes, with whatever lock file version the project already uses.
- Good, because manifests keep their formatting & comments.
- Bad, because Cargo's requirement semantics exist twice (Cargo's & ours), so a divergence is possible. The unit tests
  pin the documented behavior & the tool-run lock checks catch a manifest Cargo reads differently.
- Bad, because updates need a Rust image & Cargo's network access through the proxy (crates.io, `static.crates.io`).
- Bad, because the image's Cargo must be new enough for the project: a project that needs a newer toolchain fails its
  update until `cargo_image` is set.

## More Information

Accepted as part of the OpenSpec change `add-ecosystem-cargo-plugin` (issue #39), produced unattended by
`openspec-factory`. It takes effect when that change is merged. Prior art: the original doup's Cargo plugin, Renovate's
[`cargo` manager](https://github.com/renovatebot/renovate/tree/main/lib/modules/manager/cargo) &
[Dependabot's `cargo` ecosystem](https://github.com/dependabot/dependabot-core/tree/main/cargo). The owner's condition
for stopping & deferring to a Rust plugin was not met.
