---
status: accepted
date: 2026-12-19
decision-makers: Brad Jones
tags:
  - architecture
  - proxy
  - security
  - release
---

# Pin the proxy image in the lock file, from the bot config's reference

## Context and Problem Statement

Until now a doup of version `X` ran the proxy image tagged `X`, unless the bot config's `proxy.image` named another one,
as an image the container runtime pulled by tag. So doup's own runs didn't use a fixed, verifiable proxy image, & a
custom image was only as pinned as its tag. Plugins already are: `doup.lock` records the tag & digest each one resolved
to ([ADR-0017](0017-reference-plugins-by-image-with-ranges-after-at.md)). Pinning the proxy by writing a digest into the
repo's config has a chicken & egg problem: the proxy image is published by the release that ships the doup using it, so
the release's own digest can't be known beforehand. Where is the proxy image pinned, & what says which image it is?

## Decision Drivers

- The proxy holds the real secrets ([ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md)), so whoever chooses
  its image must be trusted with them: the bot's admin, not a repo that is only being updated.
- One proxy serves every repo of a run ([ADR-0006](0006-share-one-proxy-across-plugins.md)).
- A doup release must not need its own proxy image to exist before it can run.
- A custom proxy image should be pinned the same way as the official one.
- Backwards compatibility is of no concern.

## Considered Options

- Pin the proxy in `doup.lock` as `proxy.image`'s resolution, defaulting to the official image's `latest`
- A digest written into the bot config or the action's workflow, kept current by hand or by doup
- A digest of the official image baked into doup at build time
- Keep running the image tagged with doup's version

## Decision Outcome

Chosen option: "Pin the proxy in `doup.lock`", because it reuses the lock that pins every plugin, works for any image, &
is resolved from a registry rather than baked into a build.

- The bot config's `proxy.image` stays the _reference_: written as a plugin's `use` is (a tag, a `@range` or a
  `@digest`, but no short name), defaulting to the official proxy image's `latest`. The admin chooses the image.
- `doup lock` resolves it to a tag & digest & records it as a `[proxy]` table of `doup.lock`, apart from the plugin
  `images`. The lock only says which tag & digest of that image runs, so a repo can't swap the proxy for another image.
  An image pinned to a digest, or a disabled proxy, needs no entry.
- `doup update` runs the image the lock pins for the repo, & fails the repo when the reference isn't locked, as it does
  for a plugin. `--allow-unlocked` runs an exact tag the runtime already has, for locally built images.
- The default isn't tied to doup's version. A release only needs the proxy image of an earlier release locked, & the
  lock is then upgraded with `doup lock --upgrade`, so there is no chicken & egg problem.
- There is one proxy per run, so the first repo to load a plugin that needs it chooses, & a repo whose lock pins another
  image runs on that proxy, with a warning.

### Consequences

- Good, because doup's own runs, & custom proxy images, use a fixed digest that can be verified against its attestation.
- Good, because the bot config stays the only place that says which proxy image is trusted with secrets.
- Good, because no release needs its own digest before it exists.
- Bad, because a doup may run a proxy of another release, so the proxy's protocol must stay compatible with the doup
  that drives it, or the lock be upgraded together with doup.
- Bad, because `doup lock` now reads the bot config, & a repo's first `doup update` after upgrading doup needs a `doup
  lock` for the new `[proxy]` entry.
- Neutral, because in a multi repo run whose locks pin different proxy digests, one of them wins.

## More Information

Supersedes nothing. [ADR-0033](0033-release-every-artifact-under-one-version-published-by-merging-a-release-pr.md) said
a `doup` version names exactly one proxy image. That still holds for the host's own default (a host without a pinned
image runs the proxy tagged with its version), but doup now pins the proxy through the lock.
