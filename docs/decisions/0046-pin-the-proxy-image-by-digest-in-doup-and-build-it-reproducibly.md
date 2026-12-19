---
status: accepted
date: 2026-12-19
decision-makers: Brad Jones
tags:
  - architecture
  - ci
  - release
---

# Pin the proxy image by digest in doup, built before doup & built again reproducibly when it is released

## Context and Problem Statement

Every `doup` runs the proxy image, which holds every plugin's network access, secrets & CA. By default that was
`proxy:<version>`, a tag, which the registry can move. We want a release of `doup` to run exactly one proxy image, named
by its digest, so what it runs is fixed & verifiable
([ADR-0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)
already says a `doup` version names exactly one proxy image).

A digest is only known once the image is built, but the image is published when the release PR is merged, after `doup`
was built & tested. How does `doup` get its proxy image's digest baked in without a chicken & egg problem?

## Decision Drivers

- A release's `doup` must run exactly the proxy image published with it, by digest.
- ADR-0035's drivers still hold: what's published is what CI built & tested, & a release is a reviewable step.
- The proxy image holds only the proxy binary, which doesn't depend on `doup`, so there is no real cycle.
- A release must never ship a `doup` that points at a digest that doesn't exist.
- Local & development builds must still work without a registry or a multi-platform builder.

## Considered Options

- Build the proxy image before `doup`, bake its digest in, & build the image again, reproducibly, at release time
- Push the proxy image by digest on every master build, bake that in, & retag it at release time
- Keep the tag, & pin the digest in a follow up change after the release

## Decision Outcome

We chose "Build the proxy image before `doup`, bake its digest in, & build the image again, reproducibly, at release
time". Everything ADR-0035 decided still stands. It already builds the images from the built binaries when it publishes
them, so this makes that build reproducible, & checks it.

- **Built before `doup`.** The `build` job builds the proxy binaries, then the proxy image for both platforms without
  pushing it, & reads its digest. Then it builds `doup` with the digest, set with `-ldflags` like the version. A
  development build, with no `VERSION`, bakes in no digest, so it runs `proxy:<version>`, the image built locally.
- **Built the same way, twice.** `scripts/image-build.ts` builds every image, for the digest & for the push. The same
  binaries, Dockerfile, labels & platforms always give the same digest, as `SOURCE_DATE_EPOCH` is `0` & buildx rewrites
  the layers' timestamps to it, so neither the time of the build nor the files' times leak in. Both ways of exporting
  are told to use OCI media types, as their defaults differ in some buildkit versions. The one build function is how the
  two can't drift apart.
- **Checked before anything is published.** The `release` job's `verify` builds the proxy image again from the
  downloaded binaries, & fails unless the `doup` of every platform's archive holds that digest. It does that before
  pushing, so a mismatch, eg: a buildkit upgrade between the build & the release, publishes nothing. Rerunning the
  workflow on master builds both again, as it does for any other failure of the artifacts.
- **Run by digest.** The host runs `proxy@<digest>` when it has one, unless the bot config's `proxy.image` says
  otherwise. Attestations are made for the published digest, so they verify against the one `doup` runs.

We rejected "Push the proxy image by digest on every master build", because it pushes an unreleased image to the
registry for every push to master, which then needs cleaning up, & it contradicts "publish exactly what the release PR's
run built, after it is merged".

We rejected "Keep the tag, & pin the digest in a follow up change", because the digest then lags a release behind, & a
release of `doup` would still run a tag that can be moved.

### Consequences

- Good, because a `doup` release runs the one proxy image, by digest, it was published with, & nothing can move it.
- Good, because a `doup` that doesn't match its proxy image fails the release before anything is published.
- Good, because every image is now reproducible from its binaries, whatever time & place it is built.
- Bad, because every image has the Unix epoch as its created time.
- Bad, because building `doup` with a version now needs a buildx builder that builds several platforms & rewrites
  timestamps, & so a Docker daemon.
- Bad, because the digest depends on buildkit's output, so a buildkit upgrade between the build & the release fails the
  release until the workflow is rerun.

### Confirmation

`task build:doup_proxy:digest` & `scripts/image-build.ts` are the implementation. The release job's check that the
`doup` it downloaded holds the digest of the proxy image it would publish, is the fitness function.

## More Information

- Tested before deciding: building the same binaries with a fixed `SOURCE_DATE_EPOCH` & `rewrite-timestamp=true` gave
  the same index digest after the binaries' times changed, whether exported as an OCI archive or pushed to a registry.
  Without them, the pushed digest differed.
- Decided while closing the second half of [#41](https://github.com/brad-jones/doup-openspec/issues/41).
