# Proposal

## Why

`doup update` only runs plugin images pinned by digest, & `doup.lock` is what pins them
([ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)). `doup_config` can read,
match, update & write the lock, & pick the highest tag in a range, but nothing in doup can ask a registry for an image's
tags or a tag's digest, so nothing can write `doup.lock`. `doup_host` left registry access out on purpose (its design's
Non-Goals). Until this exists, every plugin must be written as `image@sha256:…` by hand, which blocks `doup lock` & so
the update flow (`doup_core`), the next change.

## What Changes

- **A new library module**, `projects/doup_registry`, a host-side leaf that only does what `doup lock` needs from an OCI
  registry:
  - **List a repository's tags**: every tag, across every page the registry returns.
  - **Resolve a tag to its digest**: the digest docker pins `image@digest` to, ie: the image index's for a
    multi-platform image, so one lock works on every platform. A registry that doesn't send the digest has the manifest
    hashed instead.
  - **Repository names as docker reads them**, with `docker.io` (or no registry) served by Docker Hub's registry & its
    one-component names in `library/`, so an image is locked from the same place the runtime pulls it.
  - **Credentials as docker reads them**, from the docker config (`docker login`, credential stores & helpers), the same
    way `doup_sandbox` pulls images, so whatever `doup lock` can resolve the runtime can pull. A registry without
    credentials, or a docker config that can't be read, is used anonymously.
  - **One client per run**: its connections & auth tokens are reused across calls, so locking many plugins from one
    registry authenticates once per repository.
  - **HTTPS only, except for loopback registries** (`localhost` & loopback addresses), which may fall back to plain
    HTTP, as docker allows by default, so local test registries work.
  - **Typed errors** for an invalid repository, unauthorized, not found & any other failure, never holding a credential
    or token. Unauthorized says a repository that doesn't exist or isn't public may answer that way (eg: ghcr.io).
  - **Traced** per [ADR-0011](../../../docs/decisions/0011-log-with-slog-and-trace-with-opentelemetry.md), every call a
    span, cancelled by its context.
- **Talking to registries with `google/go-containerregistry`**. A new ADR records why over regclient, oras-go & a
  hand-rolled client like doup-bun's `@doup/registry`.
- **Out of scope**:
  - The lock flow itself: walking a repo config, choosing tags with `doup_config`'s ranges & writing `doup.lock`. That
    is `doup_core`'s, which joins `doup_config` & this module. This module never imports `doup_config`.
  - The `doup lock` command & the rest of the CLI.
  - Re-verifying digests that are already locked, & checking which platforms an image has.
  - Pulling images, which stays `doup_sandbox`'s, & any change to how it reads credentials.
  - Anything a plugin might use, eg: a future docker ecosystem plugin picks its own registry library.

## Capabilities

### New Capabilities

- `registry/images`: listing a repository's tags & resolving a tag to its digest. Covers how repository names are read,
  pagination, which digest a multi-platform image resolves to, registries that don't send a digest, HTTPS & loopback
  registries, & the errors.
- `registry/auth`: how doup authenticates to a registry. Covers where credentials come from, the anonymous fallback,
  reusing a run's authentication across calls, & keeping credentials & tokens out of logs, spans & errors.

### Modified Capabilities

None. `config/lock-file` & `config/plugin-references` already describe the lock & choosing a tag for a range; this
change only supplies the tags & digests they are given.

## Impact

- **New module** `projects/doup_registry` (a library: `lib.go`, `src/`, `README.md`) & its tests module
  `projects/doup_registry/tests`, both registered in `go.work`, so `task lint`, `task tidy` & `task test` pick them up.
- **New dependencies** (in `doup_registry` only): `github.com/google/go-containerregistry`,
  `github.com/docker/go-sdk/config` (already used by `doup_sandbox`) & OpenTelemetry. All are pure Go & CGO free.
- **ADRs**: one new ADR, talking to OCI registries with go-containerregistry, & the index updated.
