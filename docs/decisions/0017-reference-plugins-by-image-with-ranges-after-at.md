---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - plugins
  - config
---

# Reference plugins by OCI image, with npm style ranges after `@`, pinned by a lock file

## Context and Problem Statement

Plugins are OCI images ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)) or local scripts
([ADR-0010](0010-script-plugins-declare-dependencies-inline.md)), so `wkg` package references & `.wasm` paths go away. A
repo config's `use` must say which plugin to run. The [origin story](../origin-story.md#no-more-wkg) asks for:

- full OCI references;
- an npm semver range as a convenience, which the lock file resolves to a tag & sha256;
- short names for official plugins (`use: bun`);
- local script paths.

The origin story writes a range as `bar:^1.2.3`. [doup-bun](https://github.com/brad-jones/doup-bun) wrote it as
`bar@^1.2.3`. What should the syntax be, & how is it pinned?

## Decision Drivers

- A `use` must read like a normal OCI reference, so it can be copied from `docker pull` & back.
- A reader must be able to tell at a glance whether a reference is pinned, a tag or a range.
- `doup update` must only ever run exactly what was locked.

## Considered Options

- Ranges after `:` (`bar:^1.2.3`), as in the origin story
- Ranges after `@` (`bar@^1.2.3`), as in doup-bun
- Accept both

## Decision Outcome

Chosen option: "Ranges after `@`". A `:` then always means exactly what it means to OCI, a literal tag, & a version
range only ever follows `@`.

- `image` or `image:tag` is an exact tag (`latest` by default). `image@sha256:…` (optionally after a tag) is pinned.
- `image@<version>` is the tag `<version>`, `image@<npm range>` is a range, & `image@<other tag>` is that tag.
- A name without a `/` is the short name of an official plugin, expanded to
  `ghcr.io/brad-jones/doup-openspec/<role>-<name>`, where `<role>` is `platform` or `ecosystem`. So Docker Hub library
  images must be written in full, eg: `docker.io/library/foo`.
- A `use` starting with `./` or `../` is a script plugin inside the repo.
- `doup.lock` records, per image, the tag each range resolved to & every image's digest. `doup update` only runs images
  by digest, so a range or tag that isn't locked can't run. Digest references & scripts aren't locked.

### Consequences

- Good, because `:` keeps its OCI meaning, so a reference that isn't a range is a valid image reference.
- Good, because the syntax is the one doup-bun proved out.
- Bad, because a mistyped `:^1.2.3` is an error (an invalid tag) rather than a range. The error says to use `@`.
- Neutral, because the official namespace (`ghcr.io/brad-jones/doup-openspec`) will change if the project moves to
  `brad-jones/doup`; it is a single constant.

### Confirmation

The config module's tests cover every form of `use` & the lock's lookup. The `config/plugin-references` &
`config/lock-file` specs of the [add-doup-config](../../openspec/changes/add-doup-config/) change describe the behavior.

## Pros and Cons of the Options

### Ranges after `:`

- Good, because it matches the origin story.
- Bad, because `:` would mean a tag or a range depending on its characters, so references read ambiguously.

### Ranges after `@`

- Good, because `:` always means a tag & `@` a version, range or digest.
- Bad, because `@` is also used for digests, so a digest must be told apart from a version, which is easy as digests
  always start with an algorithm & `:`.

### Accept both

- Bad, because two spellings of the same thing make configs & docs inconsistent, & keep the ambiguity of `:`.
