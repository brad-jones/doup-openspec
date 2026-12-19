---
status: accepted
date: 2026-12-19
decision-makers: Brad Jones
tags:
  - plugins
  - config
  - security
---

# Declare plugin dependencies as image labels pinned by digest

## Context and Problem Statement

An ecosystem plugin may depend on notes plugins
([ADR-0047](0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)), & doup's plugin system had no way to
say that one plugin depends on another. Plugins are OCI images run by digest
([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)), & a repo config's plugins are pinned by `doup.lock`
([ADR-0017](0017-reference-plugins-by-image-with-ranges-after-at.md)). Where does a plugin declare its dependencies, &
how are they pinned so that a run stays reproducible?

## Decision Drivers

- What a run executes must be pinned, as every repo config plugin already is.
- A user shouldn't have to know, or configure, the internals of the plugins they use.
- The lock file should stay one entry per plugin the repo config names.
- The dependency must be visible before the plugin runs, & not up to the plugin's answers at runtime.
- Locally built plugins must be easy to try out.

## Considered Options

- Image labels holding a tag or range, resolved & recorded by `doup lock`
- Declared in the repo config, next to the ecosystem
- Returned by the plugin at runtime
- Image labels holding an image pinned by digest

## Decision Outcome

Chosen option: "Image labels holding an image pinned by digest", because the depending plugin's own digest then pins its
dependencies, so nothing else needs locking, & the declaration is part of the image a user reviewed & locked.

- A plugin's image declares each dependency as a label, `dev.doup.<kind>.<name>`: a notes plugin is
  `dev.doup.notes.<name>`. `<name>` matches `[a-z][a-z0-9-]*` & is what the plugin calls it by.
- A label's value is an image pinned by digest (`<image>@sha256:...`, a short name expanding like any other, eg:
  `github@sha256:...` to the official `notes-github`), or a local image ID (`sha256:` & 64 hex chars), which is a
  content digest too & never pulled. A tag or range is rejected.
- The host reads the labels from the runtime's copy of the plugin's image, & loads a dependency only when it is first
  needed.
- `doup.lock` & a pull request's fingerprint are unchanged: a different dependency means a different digest of the
  plugin that declares it.

We rejected "Image labels holding a tag or range, resolved & recorded by `doup lock`", because locking would have to
follow labels transitively & record entries the repo config never names, & a plugin author couldn't test the exact
dependencies their users would run.

We rejected "Declared in the repo config, next to the ecosystem", because every user would have to know & wire up which
notes plugins each ecosystem needs, & keep them in step with the ecosystem.

We rejected "Returned by the plugin at runtime", because the images a run executes would then be decided by a plugin's
untrusted answers, invisible until it runs & impossible to review or lock.

### Consequences

- Good, because what a run executes is still fully pinned by `doup.lock`, & the lock file's format doesn't change.
- Good, because users configure nothing: the ecosystem brings its own notes plugins.
- Good, because a locally built plugin can declare a locally built dependency by its image ID.
- Bad, because updating a dependency means rebuilding & releasing the plugin that declares it. Official plugins are all
  released together
  ([ADR-0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)),
  so their builds must build a dependency's image before the plugins that declare it.
- Bad, because a user can't swap or update a dependency without a new image of the plugin.

## More Information

Accepted as part of the OpenSpec change `add-notes-plugins` (issue #32), produced unattended by `openspec-factory`. It
takes effect when that change is merged. The issue's owner suggested OCI labels; pinning them by digest rather than
locking a range was decided on their behalf, for review.
