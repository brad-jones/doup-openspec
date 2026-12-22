---
status: accepted
date: 2026-12-20
decision-makers: Brad Jones
tags:
  - plugins
  - config
  - architecture
---

# Keep doup's own plugin pins current with an implicit `doup` ecosystem plugin

## Context and Problem Statement

A repo's `doup.yaml` pins the plugins doup runs (`go@^0.1`, `github@^0.1`,
[ADR-0017](0017-reference-plugins-by-image-with-ranges-after-at.md)), & `doup.lock` pins them to digests. Nothing
updates those pins but `doup upgrade` by hand (issue #40), so a repo falls behind doup's own releases. Who should keep
them current, where does that code live, & how does it get into every repo without each one having to ask for it?

## Decision Drivers

- Plugin updates should reach a repo like any other dependency update: a pull request with release notes.
- The code that understands doup's config & lock file already exists, in Go, in `doup_config` & `doup_registry`.
- A user shouldn't have to know, or configure, the internals of doup, & should be able to override them.
- What a run executes must stay pinned by `doup.lock`
  ([ADR-0017](0017-reference-plugins-by-image-with-ranges-after-at.md),
  [ADR-0048](0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)).
- Plugins stay isolated in containers ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)).

## Considered Options

- Build it into the host, which already has `doup upgrade`
- An ordinary ecosystem plugin that every repo lists in `doup.yaml`
- An ecosystem plugin that the host adds to every repo, pinned to its own version
- An ecosystem plugin whose image digest is baked into doup, as the proxy's is

## Decision Outcome

Chosen option: "An ecosystem plugin that the host adds to every repo, pinned to its own version", as the issue's owner
directed in a comment on issue #40: a plugin like any other, written in Go, "automatically added / installed without
having to explicitly add it to doup.yaml".

- **A plugin, `ecosystem-doup` (short name `doup`)**, in its own executable project, speaking the ecosystem interface.
  The dependencies it reports are the image plugins of the repo config with a range or an exact tag; an update edits the
  repo config & refreshes `doup.lock`. Only those two files count as "doup" pins: the GitHub Action is the job of a
  future GitHub Actions ecosystem.
- **It imports `doup_config` & `doup_registry`** directly to read & write the repo config & the lock, & to resolve tags,
  rather than reimplementing them. It doesn't import `doup_core`, the host or the sandbox.
- **The host adds it**, as `doup:<version>` with doup's own version, to every repo's ecosystems when doup is a release,
  after the listed ones, with the shared `with`, & never writes it to `doup.yaml`. A repo that names an ecosystem `doup`
  itself gets that one instead, pinned & configured as it says. A development build adds nothing.
- **It is locked like any other plugin**, in `doup.lock`, by `doup lock` & `doup upgrade`, so what runs is pinned by
  digest. A new doup needs a lock for its own version, which `doup lock` & `doup self-update` write; until then the run
  skips this plugin with a warning rather than failing the repo.
- **Its release notes come through the notes role**
  ([ADR-0047](0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)): it returns the versions without
  bodies & points `resolveSources` at the repository in the image's `org.opencontainers.image.source` label, & its image
  declares the official GitHub notes plugin as its dependency
  ([ADR-0048](0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)).

We rejected "Build it into the host", because the host doesn't make pull requests: ecosystems do, with their notes,
fingerprints, branches & grouping, so it would need all of that again.

We rejected "An ordinary ecosystem plugin that every repo lists in `doup.yaml`", because every repo would have to know
to add it & keep its version in step with doup's.

We rejected "An ecosystem plugin whose image digest is baked into doup, as the proxy's is"
([ADR-0046](0046-push-the-proxy-image-as-next-before-building-doup-so-doup-pins-its-digest.md)), because it would need
the plugin & its notes dependency pushed before doup is built on every push, & a second pin that the lock file already
provides.

### Consequences

- Good, because plugin updates are pull requests with release notes, from machinery that already exists.
- Good, because it is configured with nothing, & overridable by naming an ecosystem `doup`.
- Good, because `doup.lock` still pins everything that runs, its own plugin included.
- Bad, because a repo gets an extra container in every run, even when it doesn't want doup's pins updated. Only naming
  an ecosystem `doup` (which can't turn it off) changes that, & an opt out is left for when someone asks.
- Bad, because the lock must hold an entry for the running doup's version: when doup is upgraded without locking, the
  plugin is skipped, with a warning, until `doup lock` is run.
- Bad, because the plugin depends on doup's own config & lock formats, so its image must be released with doup
  ([ADR-0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)),
  which also keeps them in step.

## More Information

Accepted as part of the OpenSpec change `add-doup-ecosystem-plugin` (issue #40), produced unattended by
`openspec-factory`. It takes effect when that change is merged. That the plugin is implicit & pinned to doup's version
rather than baked in by digest was decided on the issue owner's behalf, for review.
