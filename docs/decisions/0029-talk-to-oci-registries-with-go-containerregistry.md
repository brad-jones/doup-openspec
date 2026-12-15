---
status: accepted
date: 2026-12-15
decision-makers: Brad Jones
tags:
  - tech-stack
  - plugins
---

# Talk to OCI registries with go-containerregistry

## Context and Problem Statement

`doup lock` pins every image plugin to a tag & digest
([ADR-0017](0017-reference-plugins-by-image-with-ranges-after-at.md)), so doup must ask OCI registries for an image
repository's tags & for the digest a tag points at. Nothing in doup does yet: `doup_sandbox` only pulls through the
docker daemon, which can't list tags. doup-bun's `@doup/registry` hand-rolled the distribution API in TypeScript, & most
of it was authentication: anonymous requests, `WWW-Authenticate` challenges, bearer tokens, identity token refresh
grants & Docker Hub's names. How should doup's Go code talk to registries?

## Decision Drivers

- Don't re-build the world ([origin story](../origin-story.md#primary-tech-stack-go)): a maintained client should handle
  the distribution API, its authentication & its registry quirks (Docker Hub, ghcr.io, ECR, ACR, GAR, …).
- Whatever `doup lock` resolves the runtime must be able to pull, so credentials must be read exactly as `doup_sandbox`
  reads them, through `docker/go-sdk/config`.
- Only `doup lock` needs it, on the host. Plugins don't, so its dependencies don't burden them
  ([ADR-0024](0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md)).
- CGO free, like everything doup ships.

## Considered Options

- [google/go-containerregistry](https://github.com/google/go-containerregistry), with a keychain over
  `docker/go-sdk/config`
- [regclient/regclient](https://github.com/regclient/regclient)
- [oras-project/oras-go](https://github.com/oras-project/oras-go) v2
- Hand-rolled `net/http`, as doup-bun's `@doup/registry`

## Decision Outcome

Chosen option: "go-containerregistry, with a keychain over `docker/go-sdk/config`", because it is the most widely proven
client for exactly these calls (ko, crane & cosign build on it), it already handles Docker Hub's names, paging, bearer &
basic challenges, retries & a `remote.Puller` that reuses a repository's authentication across calls, & its
`authn.Keychain` lets doup supply credentials from the same reader `doup_sandbox` uses.

- doup supplies its own `authn.Keychain`, backed by `docker/go-sdk/config`, & never uses go-containerregistry's
  `authn.DefaultKeychain`, so lock & pull never disagree on credentials.
- go-containerregistry also falls back to plain HTTP for RFC1918 private addresses, which docker doesn't do by default.
  doup refuses plain HTTP to anything but `localhost` & loopback addresses, so credentials never leave the machine
  unencrypted.

### Consequences

- Good, because tag listing, digest resolution, authentication & retries come from one maintained, widely used client.
- Good, because credentials are read once, the docker way, for both locking & pulling.
- Bad, because its `authn` package imports `docker/cli`'s config packages, so `doup_registry`'s `go.mod` is heavier than
  the two calls it makes. All of it is pure Go.
- Neutral, because it is pre-1.0 (`v0.x`), so upgrades are deliberate.

### Confirmation

`projects/doup_registry` imports go-containerregistry & `docker/go-sdk/config`, never `authn.DefaultKeychain`, & sends
no registry request it builds itself. Its unit tests drive it against go-containerregistry's in-memory registry, & its
integration tests list tags & resolve digests anonymously on ghcr.io & Docker Hub.

## Pros and Cons of the Options

### go-containerregistry, with a keychain over `docker/go-sdk/config`

- Good, because it is the most battle-tested across registries, & handles Docker Hub & loopback registries itself.
- Good, because `remote.Puller` reuses connections & tokens per repository.
- Bad, because of its `docker/cli` dependency, & its plain HTTP fallback for private addresses, which doup must guard.

### regclient

- Good, because it is pure Go, actively maintained & aware of registries' rate limits.
- Bad, because it reads the docker config its own way, so credentials would differ from `doup_sandbox`'s unless
  configured per host, & its broad API is far more than two calls need.

### oras-go v2

- Good, because it has the lightest dependencies & a small, clean API.
- Bad, because doup would map `docker.io` to Docker Hub's registry & set plain HTTP per repository itself.

### Hand-rolled `net/http`

- Good, because it has no new dependencies & reads credentials natively, as doup-bun did.
- Bad, because doup would maintain challenges, tokens, paging, retries & every registry's quirks itself.

## More Information

Recorded while planning the `add-doup-registry` OpenSpec change (see its `design.md`). doup-bun's client is
[`projects/doup-registry`](https://github.com/brad-jones/doup-bun/tree/master/projects/doup-registry).

Accepted once the change was implemented & verified: `projects/doup_registry` imports go-containerregistry &
`docker/go-sdk/config`, never `authn.DefaultKeychain`, & builds with `CGO_ENABLED=0`. Its unit tests pass against
go-containerregistry's in-memory registry, & its integration tests pass against local registries requiring credentials &
anonymously against ghcr.io & Docker Hub. Implementing it found two things go-sdk does that the keychain makes up for: a
credential helper's error holds the helper's output, so only its type is logged, & a credential helper that isn't
installed gives no credentials silently, so the keychain warns about it.
