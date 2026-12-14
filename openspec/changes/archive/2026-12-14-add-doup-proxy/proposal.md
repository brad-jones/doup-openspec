# Proposal

## Why

Plugins may only reach secrets through a proxy
([ADR-0005](../../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md)), shared by every plugin of a
doup invocation ([ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md)), that also handles secrets
in bodies ([ADR-0013](../../../docs/decisions/0013-replace-and-scrub-secrets-in-bodies-as-a-stream.md)). No proxy exists
in this repo yet, & the host can't run a single plugin safely without one. doup-go has a mature Go proxy core, but it is
one sidecar per plugin, configured by a line of JSON on stdin. doup-bun has the shared session model, controlled over
JSON-RPC, but in TypeScript & without ADR-0006's safeguards. The extended OpenRPC standard & `doup_bindgen` now exist,
so the proxy's management interface can be the first real document described with them. That proves the toolchain on
something real before the plugin interfaces, & gives the host typed bindings to drive the proxy with.

## What Changes

- **A new Go project, `projects/doup_proxy`** (a library with an executable), porting doup-go's proxy core onto
  doup-bun's shared session model:
  - an HTTP(S) forward proxy that intercepts HTTPS with a throwaway CA whose private key never leaves the proxy;
  - **sessions**, one per plugin network, holding that plugin's network rules & secrets. A connection belongs to a
    session only if both of its addresses are on that session's network (ADR-0006 safeguard 1). The proxy never connects
    to any of its own addresses (safeguard 4);
  - **network policy**: per session allow & deny rules under a bot-wide ceiling & deny list, non-public addresses
    refused unless explicitly allowed, & each request pinned to the address the policy checked;
  - **secrets**: the proxy mints each secret's placeholder, swaps placeholders for secrets in the headers, **URLs &
    bodies** of requests to the secret's hosts, & swaps secrets back to placeholders in responses, as a stream in
    bounded memory, through compression & encoded forms (ADR-0013). Requests carrying a placeholder anywhere else are
    refused;
  - **OIDC secrets** minted by token exchange (azure, jfrog, aws, cloudsmith & gcp), with the ID token asked of the
    host;
  - a **shared, persistent HTTP response cache**. A response obtained with a secret is cached per credential: it only
    ever answers requests carrying the same secret, so authenticated `GET`s (eg: to raise GitHub's rate limits) are
    still cached, & a response that echoes a secret is never stored. This refines ADR-0006's safeguard 3;
  - a report to the host of every request a plugin made, which never holds a secret.
- **The proxy's management interface**, `projects/doup_proxy/proxy.openrpc.yaml`, an extended OpenRPC document over
  `stdio` + `content-length` + `json`: `initialize`, `sessions.open`, `sessions.close`, `cache.stats` & `cache.clear`
  exported, & `host.log`, `host.request` & `host.idToken` imported. The proxy's Go bindings are generated from it by
  `doup_bindgen`, & committed under `projects/doup_proxy/gen/`.
- **Tagged unions in `doup_bindgen`**: a `oneOf`/`anyOf` whose members are objects told apart by a shared, required
  string `const` property becomes a native union type rather than raw JSON. The proxy's secrets (a value or an OIDC
  credential, itself one of five providers) need it, & later plugin documents will too.
- **Rule matching in `doup_netrule`**: whether a destination (host, port & IP address) matches a rule, as ADR-0018
  anticipated, so config & proxy keep sharing one rule grammar.
- **The proxy executable & image**: `cmd/` runs the management interface on stdio. A `build:doup_proxy` task cross
  compiles it, & a `build:doup_proxy:image` task packages the linux binaries into a local `FROM scratch` OCI image.
- **ADRs**: a new one for controlling the proxy with JSON-RPC over its stdio, described in extended OpenRPC. ADR-0006
  amended in place: safeguard 3 becomes "only served to requests carrying the same secret, & never stored when it echoes
  one", & a note that its container end to end test arrives with the container runtime. Notes in ADR-0013 on URLs, body
  encodings & caching.
- **Out of scope**:
  - Running the proxy & plugins in containers: networks, mounts, dropping capabilities (ADR-0006 safeguard 2), & mapping
    config onto proxy types (ADR-0018). That is the container runtime & host's job, in later changes. So is ADR-0006's
    end to end test with real containers (a raw socket & a spoofed connection); this change covers isolation with
    in-process tests over several local addresses instead.
  - Publishing the image to a registry; there is no CI yet.
  - Encoded forms (eg: base64) of placeholders in request bodies. Placeholders are swapped in bodies as written; see
    design D8 for why.
  - TypeScript & Python bindings for the proxy's document.

## Capabilities

### New Capabilities

- `proxy/management`: the proxy's management interface. Covers starting it, the CA certificate, opening & closing
  sessions, the cache's stats & clearing it, its own logs, request reports & the proxy stopping when the host goes.
- `proxy/sessions`: how connections are attributed to sessions & kept apart. Covers networks, refusing connections from
  another network, overlapping networks, closing a session, & the proxy never connecting to itself.
- `proxy/interception`: how the proxy carries requests. Covers plain HTTP, `CONNECT` & intercepted HTTPS, HTTP/2,
  upgrades, upstream failures, timeouts & the responses the proxy answers with itself.
- `proxy/network-policy`: where a session's requests may go. Covers allow & deny lists, the bot-wide ceiling & deny
  list, non-public addresses, secret hosts & pinning a request to the address checked.
- `proxy/secrets`: placeholders & secrets. Covers minting placeholders, swapping them in request headers, URLs & bodies,
  refusing them elsewhere, scrubbing responses, encoded forms, compression & body lengths.
- `proxy/oidc`: minting OIDC secrets. Covers each provider's exchange, the ID token from the host, reusing tokens &
  failures.
- `proxy/cache`: the shared response cache. Covers what is stored, freshness & revalidation, caching responses to
  requests carrying a secret per credential, never storing a secret, per session opt out, limits & eviction, persistence
  & concurrent use.

### Modified Capabilities

- `network-rules`: adds matching a destination (host, port & IP address) against a rule.
- `bindings/types`: adds tagged unions to the supported subset, so `oneOf`/`anyOf` of objects told apart by a `const`
  property no longer falls back to raw JSON.

## Impact

- **New Go modules**, each registered in `go.work`: `projects/doup_proxy` (library + `cmd/` + `gen/`) &
  `projects/doup_proxy/tests` (integration tests over real sockets, loopback upstreams & several local addresses).
- **Changed modules**: `projects/doup_netrule` (matching), `projects/doup_bindgen` (tagged unions in the model & the
  `go` emitter, plus a fixture & its regenerated bindings in `tests/gen/`), `projects/doup_jsonrpc` (a fix for a race
  where a component's handler could call back to the peer before `NewConn` had returned, which the proxy hits by sending
  `host.log` while handling a call).
- **New Go dependencies** in `doup_proxy`, mostly from doup-go: `elazarl/goproxy`, `pquerna/cachecontrol`,
  `hashicorp/golang-lru/v2`, `aws/aws-sdk-go-v2` (SigV4 & STS only), `golang.org/x/net` (HTTP/2),
  `golang.org/x/crypto/x509roots/fallback`, `golang.org/x/crypto` (argon2), `andybalholm/brotli` & `klauspost/compress`
  (zstd), plus `sourcegraph/jsonrpc2` through `doup_jsonrpc`. All pure Go.
- **Taskfile**: new `generate:doup_proxy`, `build:doup_proxy` & `build:doup_proxy:image` tasks, with `build:doup_proxy`
  registered in `build`.
- **ADRs**: one new ADR, ADR-0006 amended, notes in ADR-0013 & ADR-0022, plus the index in `docs/decisions/README.md`.
