---
status: accepted
date: 2026-12-19
decision-makers: Brad Jones
tags:
  - release
  - security
  - proxy
---

# Push the proxy image as `next` before building doup, so doup pins its digest

## Context and Problem Statement

The proxy holds the real secrets ([ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md)), so the image doup
runs for it should be one fixed, verifiable image, not a tag that can move. Until now doup ran `proxy:<version>`, a tag
the release job pushed after doup was already built. How does doup hold the proxy's digest, when the digest is only
known once the image is pushed, without a chicken & egg problem for the release that publishes it
([ADR-0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md))?

## Decision Drivers

- doup's own runs should use a fixed, verifiable proxy image, whose attestation can be checked against its digest.
- A release must publish exactly what was built & tested for it, never rebuild it.
- The proxy's own binary must not depend on doup, so the build has no cycle.
- Few moving parts: no reproducible-build machinery, no second pin to keep current.

## Considered Options

- Keep running the `<version>` tag.
- Build the image reproducibly & compute its digest before pushing it.
- Pin the proxy in `doup.lock`.
- Push the proxy image as `next` on every build, & bake its digest into doup.

## Decision Outcome

Chosen option: "Push the proxy image as `next` on every build, & bake its digest into doup".

Every push to master builds the proxy binaries first, pushes the multi-platform image as
`ghcr.io/brad-jones/doup-openspec/proxy:next`, & builds doup with that digest (`-ldflags -X` on the host package), so
doup runs `proxy@sha256:...` by default. The bot config's `proxy.image` still overrides it. A build without a digest,
eg: a development build, runs `proxy:<version>` as before, the image `task build:doup_proxy:image` builds locally.

`next` moves with every push, so only the digest is ever relied on. The digest is uploaded with the run's other
artifacts. At release time nothing is rebuilt: the release checks the released doup holds that digest, then adds the
tags `latest` & `<version>` to the image already at that digest (`docker buildx imagetools create`), so the digest, & so
every pin of it, is unchanged. The other images are still built & pushed at release.

### Consequences

- Good, because doup runs exactly the proxy image built beside it, & that is the image the release tags. The build
  attests it, so its provenance names the run & commit that built it.
- Good, because no build has to be reproducible: the image is built once & pushed once.
- Good, because the release only adds tags, so the proxy it publishes is the one doup was tested with.
- Bad, because every push to master pushes an image, including pushes that never become a release. Their images are
  untagged once `next` moves on, & can be garbage collected.
- Bad, because the build job needs `packages: write`, & the digest is only known after a registry push, so doup can't be
  built entirely offline with a release digest.

## More Information

The release process is described in [docs/releasing.md](../releasing.md).
