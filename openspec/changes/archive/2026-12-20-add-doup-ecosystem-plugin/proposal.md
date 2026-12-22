# Proposal

## Why

Issue #40: doup updates a repo's dependencies, but nothing updates the dependencies doup itself has in that repo: the
official plugins named by `use:` in `doup.yaml` (`go@^0.1`, `github@^0.1`) & the digests `doup.lock` pins them to. They
only change when someone runs `doup upgrade` by hand, so a repo that adopts doup slowly falls behind it. An ecosystem
plugin for doup's own pins closes that gap with doup's own machinery: pull requests with release notes, like any other
dependency. The notes plugin that just landed (#62,
[ADR-0047](../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)) is what lets
it show what changed in a plugin release, without writing GitHub release logic a fourth time.

The issue's owner answered its open questions: it is a plugin like any other, written in Go (so it can import
`doup_config` & `doup_registry`), added & installed automatically without being listed in `doup.yaml`; only `doup.yaml`
(& its `doup.lock`) count as "doup" pins, the GitHub Action being the job of a future GitHub Actions ecosystem plugin.

## What Changes

- A new executable project, `doup_ecosystem_doup`, built into the official OCI image `ecosystem-doup` (short name `doup`
  in the `ecosystem` role), published for `linux/amd64` & `linux/arm64` like every official image.
- The plugin treats each image plugin in the repo config (`doup.json`, `doup.yaml` or `doup.yml`) whose `use` has a
  version range or an exact tag as a dependency: `next` is the newest release the declared range (or, for an exact tag,
  a caret range on it) allows, refreshed in `doup.lock`; `latest` is a newer release outside it, which raises the range
  in the config & the lock.
- Release notes come through the notes role. The plugin returns the published versions without bodies & implements
  `resolveSources`, pointing the official `github` notes plugin at the repository named by the plugin image's
  `org.opencontainers.image.source` label. The image declares that notes plugin with a `dev.doup.notes.github` label.
- **The host adds the plugin by itself.** Whenever doup knows its own version, a repo's plugins include `doup:<version>`
  in addition to the ecosystems its config lists, unless the config already names an ecosystem `doup`, which then wins.
  It is locked, upgraded & loaded like any other ecosystem, & never written to `doup.yaml`.
- `doup_registry` can read the labels of an image's config; `doup_config`'s lock file can drop one entry.
- The release pipeline publishes `notes-github` before `ecosystem-doup` & labels `ecosystem-doup` with the notes image's
  digest, as [ADR-0048](../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)
  requires; locally, `build:doup_ecosystem_doup:image` labels it with the local notes image's ID.
- Out of scope: pins outside `doup.yaml` & `doup.lock` (the GitHub Action, workflow files, install scripts), any opt out
  of the implicit plugin other than naming an ecosystem `doup`, & making the Go ecosystem use the notes plugin (the next
  change).

## Capabilities

### New Capabilities

- `ecosystem-doup/discovery`: which plugins of the repo config are dependencies, how they are named, & what an
  occurrence is.
- `ecosystem-doup/versions`: `next` & `latest`, the published versions, & release notes through the notes plugin.
- `ecosystem-doup/updates`: how an update edits the repo config & the lock file, & what it leaves alone.
- `core/doup-ecosystem`: the implicit `doup` ecosystem: when it is added, how it is pinned, locked & loaded.

### Modified Capabilities

- `registry/images`: reading the labels of an image.
- `release/artifacts`: `ecosystem-doup` joins the official images, & an image that depends on a notes plugin is built
  after it & labelled with its digest.

## Impact

- New module `projects/doup_ecosystem_doup` (registered in `go.work`, with a `tests` module for its end to end tests),
  `Dockerfile`, README, `build:doup_ecosystem_doup` / `:image` tasks wired into `build` & `build:doup_plugins`.
- `projects/doup_registry` (labels), `projects/doup_config` (lock entry removal), `projects/doup_core` (the implicit
  ecosystem in locking, upgrading & loading) & `projects/doup_cli` (passing doup's version), with their READMEs.
- `scripts/release-artifacts.ts`, `scripts/release.ts`, `scripts/image-build.ts` & their tests, `Taskfile.yaml`,
  `.github/workflows/ci-cd.yaml` & `docs/releasing.md`: the image, its attestation & the notes label.
- A new ADR, already added with this change,
  [ADR-0051](../../../docs/decisions/0051-keep-doups-own-plugin-pins-current-with-an-implicit-doup-ecosystem.md), & an
  updated ADR index.
- No change to the plugin interfaces: the ecosystem interface already has every method this plugin needs.
