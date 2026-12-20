# doup_registry

Lists an OCI image repository's tags & resolves a tag to its digest. That is all `doup lock` needs from a registry to
pin plugin images in `doup.lock`
([ADR-0017](../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)). It talks to registries with
[go-containerregistry](https://github.com/google/go-containerregistry), with credentials read from the docker config the
same way images are pulled ([ADR-0029](../../docs/decisions/0029-talk-to-oci-registries-with-go-containerregistry.md)).

It is a host-side leaf library: it imports no other doup module, & plugins never use it. `doup_core` joins it with
[`doup_config`](../doup_config/)'s plugin references, ranges & lock file
([ADR-0018](../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md)).

## Layout

| Path               | What it holds                                                                               |
| ------------------ | ------------------------------------------------------------------------------------------- |
| `lib.go`           | The public API, re-exported from `src`.                                                     |
| `src/client.go`    | `Options`, `New`, `Client`, `ListTags`, `Resolve` & `Labels`.                               |
| `src/reference.go` | Reading repositories & tags.                                                                |
| `src/keychain.go`  | Credentials from the docker config.                                                         |
| `src/transport.go` | Refusing plain HTTP to anything but loopback registries.                                    |
| `src/errors.go`    | The errors, & mapping the registry's answers onto them.                                     |
| `src/telemetry.go` | Spans & debug logs.                                                                         |
| `tests/`           | Credentials end to end against local registries; `tests/e2e/` reaches ghcr.io & Docker Hub. |

## Usage

```go
import doupregistry "github.com/brad-jones/doup-openspec/projects/doup_registry"

// One client per run, shared by every goroutine: it reuses connections & each repository's authentication.
client := doupregistry.New(doupregistry.Options{Logger: logger, UserAgent: "doup/1.2.3"})

// Every tag, across every page.
tags, err := client.ListTags(ctx, "ghcr.io/brad-jones/doup-openspec/ecosystem-bun")

// ...pick one, eg: with doup_config's `Range.HighestMatchingTag(tags)`...

// The digest `image@digest` pins: the image index's for a multi-platform image.
digest, err := client.Resolve(ctx, "ghcr.io/brad-jones/doup-openspec/ecosystem-bun", tag)
```

This snippet is compiled in [tests/example_test.go](./tests/example_test.go).

| `Options`   | Default                     | What it is                                              |
| ----------- | --------------------------- | ------------------------------------------------------- |
| `Logger`    | discarded                   | Each call's debug record, & warnings about credentials. |
| `UserAgent` | `doup` (`DefaultUserAgent`) | Sent with every request, eg: `doup/1.2.3`.              |

`New` reads nothing, not even the docker config, until the first call. A `Client` is safe for concurrent use & needs no
closing: drop it to drop its connections & tokens.

### Repositories & tags

A repository is an image reference without a tag or digest, read exactly as docker reads it, so an image is locked from
the same place it is pulled:

- The first component is the registry when it holds a `.` or `:`, or is `localhost`, eg: `localhost:5000/acme/plugin`.
- Anything else, & `docker.io`, is Docker Hub (served from `registry-1.docker.io`), where a one-component name is in
  `library/`: `docker.io/busybox` is `docker.io/library/busybox`.

A tag must match OCI's grammar (`[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}`), so a range like `^1.2` is not a tag. A repository
with a tag or digest, or anything that doesn't parse, fails with an `*InvalidReferenceError` before any request.

### Listing tags

`ListTags` returns every tag, following the registry's `Link` header from page to page (1,000 at a time), in the
registry's order. A repository without tags gives an empty slice, never `nil`.

### Resolving a tag

`Resolve` asks for every manifest & index media type (OCI & docker), so it gives the digest docker pins `image@digest`
to: the image index's for a multi-platform image, so one lock works on every platform.

It sends a `HEAD` first, as Docker Hub doesn't count those against its pull rate limit. When the `HEAD` fails without an
HTTP status, eg: the registry left out `Docker-Content-Digest`, it falls back to a `GET`, whose digest is the `sha256`
of the manifest's exact bytes. A `HEAD` failing with a status fails the call, as a `GET` would fail alike.

### Reading labels

`Labels` returns the labels of the image a tag points at, from its config, eg: `org.opencontainers.image.source`. For an
image index it reads the first image's, as every platform of an image built together has the same labels. An image
without labels gives an empty map.

## Credentials

Credentials are found as docker finds them, & as [`doup_sandbox`](../doup_sandbox/) finds them to pull, through
`docker/go-sdk/config`: in `DOCKER_AUTH_CONFIG`, else `$DOCKER_CONFIG/config.json`, else `~/.docker/config.json`, from
the registry's credential helper (`credHelpers`), else the credential store (`credsStore`), else its `auths` entry.
Docker Hub is found under any of its names, eg: the legacy `https://index.docker.io/v1/`. go-containerregistry's own
`authn.DefaultKeychain` is never used, so lock & pull never disagree.

Anything that can't give credentials means the registry is used anonymously:

| Docker config                                     | Logged                                                 |
| ------------------------------------------------- | ------------------------------------------------------ |
| None (incl. a `DOCKER_CONFIG` dir that's missing) | Nothing                                                |
| No credentials for the registry                   | Nothing                                                |
| Can't be read                                     | A warning naming the registry & why                    |
| A credential helper that fails                    | A warning naming the registry, helper & the error type |
| A credential helper that isn't installed          | A warning naming the registry & helper                 |

Each registry is warned about once per client. A credential helper's error holds its output, which may hold a secret, so
its message is never logged.

Credentials only go to their registry & the token service its challenge names, which is only asked for `pull` access to
the one repository. A client authenticates to each repository once, reusing the token for every later call, renewing it
when the registry no longer accepts it. A failed authentication isn't kept: the next call tries again.

### Plain HTTP

Registries are spoken to over HTTPS. Only `localhost` & loopback addresses (`127.0.0.0/8`, `::1`) may fall back to plain
HTTP, as docker allows by default, eg: for a test registry. go-containerregistry would also use plain HTTP for private
network addresses (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`) & `*.localhost` names, so the client's transport
refuses those requests without sending them (a `*PlainHTTPRefusedError` inside a `*RequestError`). A registry there must
serve TLS, as the runtime would refuse to pull from it otherwise anyway.

## Errors

| Error                    | When                                                                                    |
| ------------------------ | --------------------------------------------------------------------------------------- |
| `*InvalidReferenceError` | The repository or tag doesn't parse, or the repository has a tag or digest. No request. |
| `*UnauthorizedError`     | A `401` or `403`, from the registry or its token service.                               |
| `*NotFoundError`         | A `404`, or the registry's `NAME_UNKNOWN` or `MANIFEST_UNKNOWN` codes.                  |
| `*RequestError`          | Anything else: the network, other statuses, refused plain HTTP & unexpected answers.    |
| the context's error      | The call's context is done, wrapped so `errors.Is(err, context.Canceled)` matches.      |

Each holds `Repository`, `Tag` (empty for `ListTags`) & its cause (`Unwrap`). An `*UnauthorizedError` says the
repository may not exist or may not be public, & that `docker login` gives credentials, as ghcr.io answers a repository
that doesn't exist that way. No error, log record or span ever holds a credential or token.

Requests that may pass on a retry (eg: a dropped connection, `408`, `429` or a `5xx`) are tried up to 3 times, waiting
1s, then 3s. Cancelling a call's context stops it & its retries.

## Telemetry

Spans come from OpenTelemetry's global tracer provider, under this module's path, as
[ADR-0031](../../docs/decisions/0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md) asks. This
module never installs a provider.

| Span                 | Attributes                                                            |
| -------------------- | --------------------------------------------------------------------- |
| `registry.list_tags` | `registry.repository`, & `registry.tag_count` on success              |
| `registry.resolve`   | `registry.repository`, `registry.tag`, & `registry.digest` on success |

A failure records its error & sets an error status. Each call also logs one debug record (`registry list_tags`,
`registry resolve`, or `… failed` with its `error`) with the same attributes & its `duration`. HTTP requests aren't
traced one by one.

## Tests

```sh
task test:unit        # src/: an in-memory registry on 127.0.0.1, no network
task test:integration # tests/: credentials end to end against local registries
task test:e2e         # tests/e2e/: ghcr.io & Docker Hub over the network
```

- `src/` drives the client against go-containerregistry's in-memory registry under `httptest`, wrapped to page with a
  `Link` header, drop `Docker-Content-Digest`, fail once, or sit behind a bearer token service that counts its tokens.
  The keychain is tested over in-memory docker configs, & the plain HTTP guard over a recording transport.
- `tests/` points `DOCKER_CONFIG` at temp dirs, with a fake `docker-credential-*` script on `PATH`, against local
  registries requiring basic auth.
- `tests/e2e/` lists & resolves `ghcr.io/oras-project/oras` & `docker.io/library/busybox` anonymously.
