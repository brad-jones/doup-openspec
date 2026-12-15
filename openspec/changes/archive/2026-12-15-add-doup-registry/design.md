# Design

## Context

See proposal.md (Why). This change builds on these accepted ADRs:

- [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md): `doup.lock` records the
  tag each range resolved to & every image's digest, the image index's for a multi-platform image.
- [ADR-0011](../../../docs/decisions/0011-log-with-slog-and-trace-with-opentelemetry.md): libraries log through
  `log/slog` & trace through OpenTelemetry's global tracer provider, & never install one.
- [ADR-0018](../../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md): modules share only leaf modules, & the
  module that needs two of them joins them.

It also creates one, proposed until this change is verified:

- [ADR-0029](../../../docs/decisions/0029-talk-to-oci-registries-with-go-containerregistry.md): talk to OCI registries
  with go-containerregistry, through a keychain over `docker/go-sdk/config`, refusing plain HTTP beyond loopback.

What already exists:

- **`doup_config`**: `ImageRef.Repository` (short names expanded, Docker Hub written in full), `Tag`, `Range`,
  `Range.HighestMatchingTag(tags)` & `DoupLockFile.Find/Insert/Retain/Write`. Everything `doup lock` needs but the
  registry's answers.
- **`doup_sandbox`** pulls through the docker daemon, with credentials from `docker/go-sdk/config`'s
  `AuthConfigForImage`, going anonymous (with a warning) when the config can't be read or a lookup fails
  ([docker_images.go](../../../projects/doup_sandbox/src/docker_images.go)).
- **doup-bun's `@doup/registry`**, by the same author & free to copy for its tests' cases & error wording.

go-containerregistry (`v0.22.x`) facts this design relies on, read from its source:

- `remote.Puller` caches one authenticated reader per repository in a `sync.Map`. A reader whose setup failed is
  evicted, so the next call tries again. Bearer tokens are refreshed with the request's context when the registry
  rejects them.
- `Puller.List` follows the `Link` header from page to page, 1,000 tags at a time.
- `Puller.Head` fails when the registry omits `Docker-Content-Digest`. `Puller.Get` hashes the manifest's bytes &, for a
  tag, deliberately ignores the header, as so many registries get it wrong.
- `name.Registry.Scheme()` allows plain HTTP for `localhost:*`, `*.localhost`, loopback addresses & RFC1918 private
  addresses. The ping races HTTPS & plain HTTP for those, & uses plain HTTP when HTTPS fails.
- `docker.io` is rewritten to `index.docker.io`, which is served from `registry-1.docker.io`, & a one-component Docker
  Hub name gets `library/`, as docker does.

## Goals / Non-Goals

**Goals:**

- Two calls, `ListTags` & `Resolve`, on a client that one `doup lock` run creates once & shares across goroutines.
- The runtime can pull whatever `doup lock` resolved: the same credentials, the same plain HTTP rules as docker's
  defaults.
- Every spec scenario proven against an in-process registry, & the real thing proven against ghcr.io & Docker Hub.

**Non-Goals:**

- Exposing go-containerregistry's types. The API takes & returns strings, so the library can be swapped without touching
  `doup_core`.
- Making credentials pluggable. The docker config is the only source, as it is for pulls. A caller that needs another
  can be served by a later change.
- Sharing the credential adapter with `doup_sandbox`. The two read the same config through the same library in about 20
  lines each. A shared leaf module would cost more than it saves.
- Per HTTP request spans. Two spans per call are enough to see what `doup lock` did, & wrapping the transport in
  `otelhttp` risks recording auth headers.

## Decisions

### D1. A host-side leaf library, `doup_registry`

`projects/doup_registry` is a library (`lib.go`, `src/`, `README.md`) with a `tests` module, per the Go module layout.
It imports neither `doup_config` nor any other doup module, & `doup_core` joins the two later (ADR-0018). Its public
API:

```go
client := doupregistry.New(doupregistry.Options{
	Logger:    logger,       // default: discarded, as doup_host's
	UserAgent: "doup/1.2.3", // default: "doup"
})
tags, err := client.ListTags(ctx, "ghcr.io/brad-jones/doup-openspec/ecosystem-bun")
digest, err := client.Resolve(ctx, "ghcr.io/brad-jones/doup-openspec/ecosystem-bun", "0.1.3") // "sha256:…"
```

`New` can't fail: it builds the keychain, the guarded transport & one `remote.Puller`, & reads nothing until the first
call. A `Client` is safe for concurrent use & holds no resources that need closing, so it has no `Close`: dropping it
drops its connections & tokens.

_Alternatives:_ functions taking a client option (reuse becomes the caller's job), or living in `doup_core` (a later
consumer, eg: an `init` that lists official plugins, would have to import the whole update flow).

### D2. A keychain over `docker/go-sdk/config`

The client's `authn.Keychain` loads the docker config once per client (a `sync.Once`; `go-sdk` then caches each
registry's credentials in that `Config`), & resolves a registry with `AuthConfigForHostname(resource.RegistryStr())`:

| Outcome                                                    | Credentials                                                        |
| ---------------------------------------------------------- | ------------------------------------------------------------------ |
| No docker config (`ErrConfigFileNotFound`)                 | Anonymous, silently                                                |
| No credentials for the registry (`ErrCredentialsNotFound`) | Anonymous, silently                                                |
| A config that can't be read                                | Anonymous, with a warning naming the registry & go-sdk's error     |
| Any other lookup failure, eg: a credential helper failing  | Anonymous, with a warning naming the registry, helper & error type |
| A credential helper the config names that isn't installed  | Anonymous, with a warning naming the registry & helper             |
| Found                                                      | `Username`, `Password`, `Auth`, `IdentityToken`, `RegistryToken`   |

`go-sdk` normalises Docker Hub's names (`index.docker.io`, `docker.io`, `https://index.docker.io/v1/`), which the
"legacy name" scenario proves. A failing credential helper's error holds the helper's stdout & stderr, which may hold a
secret, so a lookup failure's warning only carries the error's Go type, never its message. A config load error only
names the file & what is wrong with it, so its message is logged. `go-sdk` treats a helper that isn't installed as
having no credentials, so the keychain looks the helper up on `PATH` itself when the result is anonymous, to warn about
it. Each registry is warned about once per client. `authn.DefaultKeychain` is never used (ADR-0029).

_Alternative:_ go-containerregistry's `DefaultKeychain`, which reads the docker config through `docker/cli` instead. It
agrees almost always, but "almost" is the bug where `doup lock` succeeds & the pull doesn't.

### D3. One `remote.Puller` per client

The client holds one `remote.Puller` built with the keychain, the guarded transport (D5), the user agent &
go-containerregistry's default retries. Each call passes its own `ctx` to the puller, so cancelling it stops the call &
its retries. The puller's per-repository readers give the reuse `registry/auth` asks for: a repository authenticates
once per client, a failed setup is retried by the next call, & a rejected token is refreshed.

_Alternative:_ caching our own `http.Client` & token per registry. That re-implements what `Puller` already does.

### D4. `Resolve`: `HEAD`, falling back to `GET`

`Resolve` checks `repo` parses as a repository without a tag or digest, then checks `tag` against the OCI tag grammar
(`[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}`), so a range like `^1.2` fails as an invalid reference, & builds the tagged
reference from the two. It then `Head`s the tag, accepting every manifest & index media type, & returns
`Descriptor.Digest`:

- A `HEAD` that fails without an HTTP status, eg: no `Docker-Content-Digest` or `Content-Type`, falls back to `Get`,
  whose digest is the `sha256` of the manifest's bytes.
- A `HEAD` that fails with a status (`*transport.Error`) is mapped (D6) without a `GET`, as a `GET` would fail alike.

`HEAD` comes first because Docker Hub doesn't count it against its pull rate limit, & ghcr.io & Docker Hub both send the
digest on it. A network error that isn't a status also falls back, so it is tried a second time, which is harmless.

`ListTags` checks `repo` the same way, then calls `Puller.List`. A `nil` result becomes an empty slice.

### D5. Plain HTTP only to loopback, as docker allows by default

go-containerregistry would also speak plain HTTP to RFC1918 addresses & `*.localhost` names. docker's default insecure
registries are `127.0.0.0/8` only, so `doup lock` would lock what the runtime refuses to pull, & credentials could cross
a network unencrypted. So the client's transport wraps `remote.DefaultTransport` & fails any `http://` request unless
its host is `localhost` or a loopback IP (`127.0.0.0/8`, `::1`), without sending it:

```text
https://*                    --> sent
http://localhost:5000        --> sent
http://127.0.0.1:5000        --> sent
http://[::1]:5000            --> sent
http://10.0.0.5:5000         --> refused: "plain HTTP is only allowed to loopback registries"
http://registry.localhost    --> refused
```

For a private address the ping races HTTPS & plain HTTP. The plain HTTP racer is refused, so a registry with TLS works &
one without fails with an error naming the refusal.

_Alternative:_ `name.Insecure` for loopback only, & strict otherwise. go-containerregistry has no option to turn its
RFC1918 rule off, so the guard has to sit in the transport anyway.

### D6. Errors

| Error                    | When                                                                                    |
| ------------------------ | --------------------------------------------------------------------------------------- |
| `*InvalidReferenceError` | The repository or tag doesn't parse, or the repository has a tag or digest. No request. |
| `*UnauthorizedError`     | A `401` or `403`, from the registry or its token service.                               |
| `*NotFoundError`         | A `404`, or the registry's `NAME_UNKNOWN` or `MANIFEST_UNKNOWN` codes.                  |
| `*RequestError`          | Anything else: the network, other statuses, refused plain HTTP & unexpected answers.    |
| `ctx.Err()`              | The call's context is done, returned as is (wrapped, so `errors.Is` matches).           |

Each holds `Repository`, `Tag` (empty for `ListTags`) & the cause (`Unwrap`). `UnauthorizedError`'s message says the
repository may not exist or may not be public & to `docker login` (`registry/images`). Causes are go-containerregistry's
`*transport.Error`s, whose messages hold the URL & the registry's error codes, never a request header, so they never
hold a credential or token. A test asserts it with a token service & registry that require credentials.

### D7. Telemetry

Spans from the global tracer provider, under the instrumentation name
`github.com/brad-jones/doup-openspec/projects/doup_registry` (the module path), as `doup_git` does:

| Span                 | Attributes                                                          |
| -------------------- | ------------------------------------------------------------------- |
| `registry.list_tags` | `registry.repository`, `registry.tag_count` on success              |
| `registry.resolve`   | `registry.repository`, `registry.tag`, `registry.digest` on success |

A failure records its error & sets an error status. Each call logs one `DebugContext` record with the same attributes &
its duration. The keychain's warnings (D2) are the only other records.

### D8. Testing

**Unit (`src/`, no network beyond `127.0.0.1`):** go-containerregistry's in-memory registry (`pkg/registry`) under
`httptest`, which is plain HTTP on loopback & so also proves D5's allowed path. Handlers wrap it where a scenario needs
a registry to misbehave:

- paging: add a `Link` header (the in-memory registry honours `n` & `last` but doesn't send one) & push 2,500 tags;
- a manifest without `Docker-Content-Digest`, on `HEAD` & `GET`;
- `503` once, & `404`/`401` with registry error codes;
- a bearer challenge with a token service that counts token requests & can fail once, & that requires a password;
- a multi-platform index & a single manifest, built with `pkg/v1/random`.

The keychain is unit tested through an unexported seam that takes a loaded `go-sdk` config, covering every row of D2.
The guard is unit tested as a `RoundTripper` over a recording transport, proving refused requests are never sent.
Retries are made fast through an unexported option. Secrets: a capturing `slog` handler, an in-memory span exporter &
the error's whole chain are searched for the password & token.

**Integration (`tests/`):**

- Credentials end to end: a temp `DOCKER_CONFIG` with `credHelpers` naming a fake `docker-credential-*` script put on
  `PATH`, & one with `auths`, against a local registry requiring them. Docker Hub's legacy name can only be served by
  Docker Hub, so the keychain's unit test proves it. A `DOCKER_CONFIG` naming a dir that doesn't exist is no docker
  config, as it is to docker, though go-sdk's `Load` fails it.
- Anonymously, over the network: list & resolve a public multi-platform image on ghcr.io (`ghcr.io/oras-project/oras`) &
  on Docker Hub (`docker.io/library/busybox:stable`), checking the digest is the index's by fetching its manifest's
  media type. A repository that doesn't exist on ghcr.io gives `*UnauthorizedError`. Skipped with `go test -short`, like
  `doup_git`'s GitHub test.

## Risks / Trade-offs

- [go-containerregistry is `v0.x`] → Pin it in `go.mod` & upgrade deliberately. Only two of its calls are used, behind
  string-typed functions.
- [`docker/cli` comes in through `authn`] → It only weighs on `doup_registry` & whatever imports it (the host). Plugins
  never do. It is pure Go, & `task lint` checks the module builds with `CGO_ENABLED=0`.
- [`docker/go-sdk/config` is pre-release (`v0.1.0-alpha…`)] → `doup_sandbox` already depends on it. Both modules move
  together, & `task tidy` keeps them on one version.
- [A private-network registry without TLS can't be locked] → It can't be pulled by default either. Configuring insecure
  registries is a later change if anyone needs it.
- [Docker Hub anonymous rate limits] → `HEAD` first (D4), & the client reuses one token per repository. Listing tags
  still counts, so `doup lock` only lists tags for ranges.
- [Falling back to `GET` on a network error repeats it once] → Accepted. It is one extra request on a call that is
  failing anyway.
- [A registry that answers `HEAD` with the wrong digest] → Not caught: `HEAD` is trusted as docker trusts it. The pull
  of `image@digest` then fails loudly, naming the digest.

## Migration Plan

Rolling this change back: delete `projects/doup_registry` & remove it & its `tests` from `go.work`, delete ADR-0029 &
its row in the ADR index.
