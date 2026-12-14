# Design

## Context

See proposal.md (Why). The relevant decisions are already accepted:

- [ADR-0005](../../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md) &
  [ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md): one proxy per doup invocation, one session
  per plugin network, & the four safeguards. Safeguard 2 (dropping capabilities) belongs to whoever starts containers,
  so it isn't in this change.
- [ADR-0013](../../../docs/decisions/0013-replace-and-scrub-secrets-in-bodies-as-a-stream.md): streaming body
  replacement & scrubbing, encoded forms, compression & lengths.
- [ADR-0018](../../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md): the proxy owns its types & shares only
  leaf modules (`doup_netrule`) with config. Matching was deferred to "once the proxy is built", ie: now.
- [ADR-0007](../../../docs/decisions/0007-describe-the-plugin-interface-with-extended-openrpc.md),
  [ADR-0014](../../../docs/decisions/0014-describe-the-protocol-in-a-top-level-object.md),
  [ADR-0021](../../../docs/decisions/0021-generated-bindings-import-a-per-language-runtime-library.md) &
  [ADR-0022](../../../docs/decisions/0022-map-json-schema-to-native-types-with-our-own-mapper.md): the document format,
  `stdio` + `content-length` + `json`, the `doup_jsonrpc` runtime & the type mapper, whose subset "may grow without a
  new ADR".
- [ADR-0011](../../../docs/decisions/0011-log-with-slog-and-trace-with-opentelemetry.md) &
  [ADR-0012](../../../docs/decisions/0012-plugins-log-through-a-host-log-notification.md): slog, & components the host
  runs log through a `host.log` notification with stderr as a fallback.

Prior art, both by the same author & free to copy (there are no users to stay compatible with):

- **doup-go** `projects/doup_proxy` (~3,100 lines of Go + tests) has the core this change ports: `goproxy` based MITM
  with a throwaway CA, the policy & resolver, header placeholder handling incl. base64 runs, an RFC 9111 shared cache
  safe for several processes, OIDC exchanges for 5 providers, upstream connection reuse & HTTP/2. But it is **one
  sidecar per plugin**, configured by a line of JSON on stdin, & stores some responses to authenticated requests.
- **doup-bun** `projects/doup-proxy` has the **shared session model** & a JSON-RPC control interface described in
  OpenRPC 1.2.4 (`openrpc.json`): `initialize`, `sessions.open`/`close`, `cache.stats`/`clear`, a `log` notification &
  `host.idToken`. It attributes connections by local address only, & takes placeholders from the host.

`doup_bindgen`'s mapper has no unions: `oneOf`/`anyOf` other than "nullable" falls back to `json.RawMessage`. doup-bun's
`Session` schema has two unions (a secret is a value or an OIDC credential; an OIDC credential is one of 5 providers
tagged by `provider`). The user chose to grow the mapper rather than shape the schema around it.

## Goals / Non-Goals

**Goals:**

- The proxy's management document is the single source of truth: the proxy implements generated `Exports`, & the host
  (later) drives it through the generated `ExportsClient`.
- Every ADR-0006 safeguard the proxy owns (1, 3 & 4) & each ADR-0013 test (split matches, compression, encoded forms,
  bounded memory) is covered by a test in this change.
- Port doup-go's code where it is good, rather than rewriting it.

**Non-Goals:**

- Running in containers, creating networks or dropping capabilities. The proxy is exercised in-process & as a plain
  executable. ADR-0006's container end to end test comes with the container runtime change (task 1.2 notes this in
  ADR-0006).
- A stable Go API for code outside this repo.
- Encoded forms (eg: base64) of placeholders in request bodies & URLs. Only headers swap encoded forms, as doup-go does;
  URLs & bodies swap a placeholder as written, see D8 for why.
- Windows/macOS specific behavior. The module builds everywhere, but the executable is only built for the linux image, &
  the multi-address tests skip off Linux.

## Decisions

### D1. Module layout

```text
projects/doup_proxy/                 library with an executable
├── proxy.openrpc.yaml               the management interface document (D3)
├── lib.go                           New/Serve, Options, & the re-exported peer bindings & types (D2)
├── cmd/main.go                      the doup_proxy executable (D10)
├── gen/management/                  doup_bindgen output, package management (committed)
├── src/                             the implementation (D4-D9)
├── Dockerfile                       FROM scratch image of cmd (D10)
└── tests/                           integration tests, own module (D11)
```

Dependencies: `doup_netrule` (rules & matching, a leaf module), `doup_jsonrpc` (the runtime generated code imports,
ADR-0021), & third party modules. **Never `doup_config`** (ADR-0018). `doup_jsonrpc` isn't a config/proxy leaf module in
ADR-0018's sense, but it imports no doup module & holds no config or proxy types, so it doesn't couple the two.

### D2. `lib.go` re-exports the peer side of the bindings

The host (a later change) & this change's integration tests drive the proxy as the generated **peer**. Per the Go module
rules, consumers import only the module root, so `lib.go` re-exports, as aliases & thin wrappers, `NewPeer`,
`ExportsClient`, the `Imports` interface the host implements, the params/result/schema types & the `Err*` errors. The
component side (`NewComponent`, `Exports`) stays internal: only `src` implements it.

Public API, as a sketch:

```go
p, err := doupproxy.New(doupproxy.Options{CacheDir: dir}) // Port, Interfaces, Resolver, UpstreamRoots, Timeouts,
                                                         // AllowLoopbackDestinations: for tests
err = p.Serve(stream)                                    // serves the management interface until stream ends
conn := doupproxy.NewPeer(stream, func(c *doupproxy.ExportsClient) doupproxy.Imports { ... }) // the host side
```

Alternative: the host generates its own bindings from `proxy.openrpc.yaml`. Rejected, as both would then be generated
from the same document twice & could drift in version; re-exporting is what the module rules prescribe.

### D3. The management interface document

`projects/doup_proxy/proxy.openrpc.yaml`, `openrpc: "2.0.0-rc1"`, `protocol: { transport: stdio, framing:
content-length, serialization: json }`, every method `paramStructure: by-name` (ADR-0015). Ported from doup-bun's
`openrpc.json`, changed where the specs differ:

| Direction | Method           | Params → Result                                                                     |
| --------- | ---------------- | ----------------------------------------------------------------------------------- |
| export    | `initialize`     | `cache: CacheLimits \| null`, `network: { allow, deny }` → `{ version, caCertPem }` |
| export    | `sessions.open`  | `session: Session` → `{ placeholders: { <secret name>: <placeholder> } }`           |
| export    | `sessions.close` | `id` → `null`                                                                       |
| export    | `cache.stats`    | → `{ enabled, entries, size }`                                                      |
| export    | `cache.clear`    | → `null`                                                                            |
| export    | `rpc.discover`   | answered by the runtime                                                             |
| import    | `host.log`       | notification: `level`, `message`, `attributes` (same shape as the plugin example)   |
| import    | `host.request`   | notification: `report: RequestReport`                                               |
| import    | `host.idToken`   | `sessionId`, `audience` → string                                                    |

Schemas (abbreviated):

```yaml
Session:      { id, network, allow: [rule], deny: [rule], cache: bool, secrets: [Secret] }  # network: "172.18.0.2/16"
Secret:       { oneOf: [$ref ValueSecret, $ref OIDCSecret] }                                # tagged by kind
ValueSecret:  { kind: { const: value }, name, hosts: [rule] (minItems 1), value }
OIDCSecret:   { kind: { const: oidc },  name, hosts: [rule] (minItems 1), credential: OIDCCredential }
OIDCCredential: { oneOf: [Azure, Jfrog, Aws, Cloudsmith, Gcp] }                             # tagged by provider
RequestReport: { sessionId, requestId, time, method, url, status|null, decision: allowed|denied|error,
                 reason|null, cache: hit|revalidated|miss|bypass, durationMs, secretsUsed: [name] }
                 # url is as the plugin sent it, with placeholders, never secrets
```

Errors, in the implementation-defined range: `NotInitialized` (-32010), `AlreadyInitialized` (-32011), `InvalidSession`
(-32012) & `SessionConflict` (-32013), each with `data: { problems: [string] }`. Malformed params are the runtime's
`-32602`. Every method has an example, so the document also reads as documentation.

Changes from doup-bun, & why:

- `network` (CIDR form) replaces `localAddress`, for safeguard 1 (D5).
- **The proxy mints placeholders** & returns them (D7), so the ADR-0013 length rule & the 160 bit minimum live in one
  place, & the host can never hand two sessions the same one.
- Bot-wide allow & deny go in `initialize`, not every session: they are bot-wide, & the host can't then forget them.
- Secrets carry `kind` & credentials `provider` as tags, so both are tagged unions (D12).
- `log` becomes `host.request` & `host.log` is added, matching ADR-0012's convention for components the host runs.

Bot-wide rules, session rules & secret hosts are plain strings, parsed with `doup_netrule`; a bad one is
`InvalidSession` naming it, or in `initialize` a `-32602` (Invalid params) `*doupjsonrpc.Error` naming it.

### D4. Ported from doup-go

| doup-go `src/`                                   | Here                                                                                                 |
| ------------------------------------------------ | ---------------------------------------------------------------------------------------------------- |
| `rules.go`                                       | **Moves to `doup_netrule`** as `Destination` & `Rule.Matches` (D6). `IsNonPublicIP` stays in `src/`. |
| `policy.go`, `resolver.go`                       | As is, plus the bot-wide lists from `initialize` & the own-address check (D5).                       |
| `secrets.go`                                     | Header handling as is (incl. base64 runs). URLs & bodies are new (D8).                               |
| `cache.go`, `cache_policy.go`                    | As is, plus per-credential partitions & the cache's view of requests (D14).                          |
| `oidc.go`                                        | Exchanges as is. `IDTokenSource` becomes a call to `host.idToken` (D9).                              |
| `ca.go`, `server.go`, `upstream.go`, `target.go` | As is, plus per-connection session attribution (D5).                                                 |
| `session.go`                                     | `Send` as is; `Session` gains placeholder minting & body streams. `Trace` becomes `host.request`.    |
| `spec.go`, `sidecar.go`                          | **Dropped**: the generated types & the management interface replace them.                            |

### D5. Session attribution & the proxy's own addresses

- One listener, `:3128` on every address (dual stack), opened by `initialize`. A wrapping `net.Listener` looks up each
  accepted connection's session by `(LocalAddr, RemoteAddr)`: the local address must be a session's address & the peer
  inside its prefix, or the connection is closed before it is read (safeguard 1). The session rides in the connection's
  context (`http.Server.ConnContext`), so every request, including those inside `CONNECT` tunnels, reads it from
  `req.Context()`. A request never chooses its session.
- Sessions are kept in a registry under a lock, keyed by ID & by address. Each tracks its live connections, so
  `sessions.close` closes them.
- `sessions.open` checks the session's address against the proxy's **interfaces** (`net.Interfaces` → addresses with
  their prefixes): the address must be one of them, with the same prefix, else `InvalidSession`. Overlap with an open
  session's prefix (either containing the other) is `SessionConflict`.
- **Own addresses** (safeguard 4) are every interface address plus `127.0.0.0/8`, `::1` & the unspecified addresses,
  read afresh on each dial, as networks are attached after `initialize`. The check sits in the upstream **dialer**, so
  it also guards OIDC exchanges & can't be bypassed by a rule.
- `Options.Interfaces` & `Options.Resolver` are injectable for tests (D11), defaulting to the system's. Injecting
  interfaces never weakens the own-address check: loopback addresses always count as the proxy's own, unless
  `Options.AllowLoopbackDestinations` is set. Only tests set it, so their destinations can run on loopback; the
  addresses `Interfaces` lists are still refused.

### D6. Matching in `doup_netrule`

Add `Destination{Host string; Port uint16; IP netip.Addr}` & `Rule.Matches(Destination) bool`, ported from doup-go's
`rules.go`, with 4-in-6 addresses unmapped on both sides. Standard library only, as now. `IsNonPublicIP` & the policy
stay in the proxy: they are where requests may go, not the rule grammar.

### D7. Placeholders

`doup_` followed by random base62 characters from `crypto/rand`, to a total length of `max(40, len(value))` for a value
secret & 40 for an OIDC secret (whose value is unknown until minted). 35 base62 characters hold ~208 bits, over
ADR-0006's 160. They hold only `[A-Za-z0-9_]`, so their URL & JSON escaped forms are themselves, & they can sit in a
header, URL or JSON string as is.

### D8. URLs & streaming bodies

**URLs.** In a request to a secret's host, the placeholder is found as written in the escaped path & query
(`req.URL.EscapedPath()` & `RawQuery`); its alphabet is unreserved, so it is never percent-encoded there. Each one is
replaced by the value escaped for that part, `url.PathEscape` in the path & `url.QueryEscape` in the query, & the
request line rebuilt. A placeholder in the URL to any other host, or over plain HTTP to a public address, is refused
like one in a header. The `host.request` report & logs use the URL as the plugin sent it. The host & fragment are never
touched: the host is what the policy checks, & a fragment isn't sent. Encoded forms aren't looked for in URLs, as a
base64 credential in a URL is itself percent-encoded & practically unheard of.

**Bodies.** A `src/stream.go` replacer wraps an `io.Reader` with a fixed set of `from → to` pairs. It holds at most one
read chunk plus `longest(from) - 1` bytes: everything before the last possible partial match is emitted, the rest
carried. Matches are leftmost-longest, so overlapping forms resolve deterministically. This is the shape ADR-0013's
proof of concept validated; the test suite repeats its property test (random bodies × chunk sizes vs whole-body
replacement).

- **Requests** to a secret's host: `placeholder → value` for each secret of the session whose `hosts` match, as written
  only (see below). A compressed body is decoded, replaced & re-encoded in the same encoding. `Content-Length` is kept
  only when every such secret's placeholder is as long as its value; else it is dropped & the body streamed (chunked on
  HTTP/1.1). Over plain HTTP to a public address the body is passed on untouched, as a secret in it could be read on the
  way; a placeholder in the headers or URL is refused there instead, see above.
- **Responses** from a secret's host: `value → placeholder` for the raw value; `url.QueryEscape` & `url.PathEscape` &
  JSON-escaped forms (with & without HTML escaping) of the value → the placeholder, where they differ from the raw
  value; & for base64 & base64url at each of the 3 alignments, the value's "core" (the encoded characters determined
  only by the value's bytes) → the placeholder's core at the same alignment. Bodies with `Content-Encoding` gzip,
  deflate, br or zstd are decoded first & sent on decoded, without `Content-Encoding` or `Content-Length`. Any other
  encoding is a `502`. `Accept-Encoding` sent to such hosts is replaced with `gzip, deflate, br, zstd`.
- Response headers are scrubbed as doup-go does, plus the URL-escaped forms of each value, so a `Location` redirect that
  echoes a URL token is caught. Bodies of other hosts are passed through untouched.
- The response cache stores a response **as the plugin received it**, ie: after scrubbing & decoding, & never one in
  which anything was scrubbed (D14). Requests with any body never use the cache, as a body isn't read until after the
  cache is checked.

Decoders: `compress/gzip` & `compress/flate`, `andybalholm/brotli` & `klauspost/compress/zstd`, all pure Go.

**Why request bodies only swap placeholders as written.** A placeholder's URL & JSON escaped forms are the placeholder
itself (D7), so those are already covered. Base64 is not: an encoded placeholder isn't a fixed string. The characters at
each end of its encoding also carry bits of the neighbouring bytes, & when the value's length differs from the
placeholder's, every character after it in the run shifts. Swapping it so the destination gets a working credential
means decoding the whole base64 run, replacing, & re-encoding it. In a header that's cheap, as the run is short & whole,
so headers do it. In a body, a run can be the whole body (eg: a base64 upload or a JSON field holding a file). The
options were:

- **Buffer each run until it ends.** Rejected: a run's length is unbounded, breaking ADR-0013's rule that a body is
  never held in memory.
- **Re-encode runs as a stream**, guessing where base64 starts & ends. Rejected: base64's alphabet covers ordinary words
  & identifiers, & line-wrapped base64 breaks runs, so a wrong guess silently corrupts a body that had nothing to do
  with secrets.
- **Swap only the core**, as responses do. Rejected: the edge characters would still hold the placeholder's bits, so the
  destination would get a corrupted credential. That is fine when scrubbing, where the aim is only that no secret
  survives, but not when injecting, where the aim is a working one.

So a plugin that needs an encoded secret must put it in a header (as practically every API expects, eg: `Authorization:
Basic`), & a base64 encoded placeholder in a body is passed on unchanged, which the `proxy/secrets` spec makes explicit.

### D9. OIDC & `host.idToken`

doup-go's `Exchange` & `OIDCToken` are kept. The ID token source is a function that calls the host's `host.idToken`
through the generated imports client, with the session's ID. Each session's OIDC secret has one `OIDCToken`, so
concurrent first uses share one mint (singleflight, as doup-go). Exchange requests go through a client whose dialer has
the own-address check (D5) but no session policy, & aren't reported.

### D10. Executable, logging & image

- `cmd/main.go`: flags `--cache-dir` (default `/cache`) & `--port` (default 3128); serves on `doupjsonrpc.Stdio()`;
  exits 0 when the connection ends, or on `SIGINT`/`SIGTERM`. Nothing but messages on stdout.
- Logging: a `slog.Handler` that sends `host.log` (when the connection is up) **and** writes to stderr. Secret values
  are a type that formats as redacted, as in doup-go, so logs & errors can't print them.
- `Version` is a `src` var, default `0.0.0-dev`, set with `-ldflags -X` by the build task's `VERSION` var.
- `build:doup_proxy` cross-compiles `linux-amd64` & `linux-arm64`, the image's platforms, into
  `projects/doup_proxy/bin/`, depending on `generate:doup_proxy`. The proxy only runs in its image, so the other
  platforms of the Go module rules aren't built, as its README says.
- `build:doup_proxy:image` runs `docker build` with `projects/doup_proxy/bin` as context & `--build-arg TARGETARCH=<host
  arch>`, tagging `ghcr.io/brad-jones/doup-openspec/proxy:{{.VERSION}}`. The Dockerfile is `FROM scratch`, copies
  `doup_proxy-linux-${TARGETARCH}`, `USER 65534:65534`, `ENTRYPOINT ["/doup_proxy"]`. It trusts Mozilla's roots via
  `golang.org/x/crypto/x509roots/fallback`, as doup-go's does.

### D11. Testing

- **Unit tests** in `src/`: policy (each network-policy scenario), placeholders, header & body replacement (the property
  test, every encoded form, every encoding), cache policy & partitions (D14), OIDC exchanges against `httptest` servers,
  session registry (attribution, overlap, foreign networks with fake `Interfaces`).
- **Integration tests** in `tests/`, through `lib.go` only: a proxy served over `net.Pipe`, driven by the generated
  peer. On Linux, every `127.0.0.0/8` address is local, so fake `Interfaces` give each session a `/24` (eg:
  `127.0.1.1/24`, `127.0.2.1/24`) & clients bind their source address in it, which exercises real cross-session
  attribution. Upstreams run on `127.0.9.x`, reached through an injected resolver & explicit allow rules, with an
  injected upstream CA & `AllowLoopbackDestinations` set. Loopback & own-address denial use the default own-address set
  in unit tests instead. The 1 GiB bounded-memory test samples the heap & is skipped with `-short`.
- **Freshness**: `tests/` regenerates the bindings into a temp dir with `doup_bindgen` (through its `Generate`) & fails,
  with a hint to run `task generate:doup_proxy`, when `gen/management` differs.

### D12. Tagged unions in `doup_bindgen`

- **Detection** (in the target-neutral model): a `oneOf`/`anyOf` whose non-null members all resolve to objects with
  `properties`, where some property is `required` in every member & has a single string `const` (or one-value `enum`)
  that is distinct per member. If several properties qualify, the first in the first member's order is the tag.
  Otherwise the existing raw JSON fallback & warning apply.
- **Model**: a new `Union{Tag, Variants: [{Value, Type}]}` kind, nullable like any other. Variant types are records with
  an `ImpliedTag{Name, Value}` instead of a field.
- **Go emitter**: the union is a struct with one pointer field per variant, named `goName(tag value)`, plus
  `MarshalJSON` (exactly one non-nil, else an error) & `UnmarshalJSON` (read the tag, decode into that variant, error on
  missing/unknown). Each variant struct gets `MarshalJSON` that writes the tag first then its fields (via an alias type)
  & `UnmarshalJSON` that checks the tag. A nullable union is a pointer, like other nullable records.
- Fixture: `tests/testdata/types.openrpc.yaml` gains a tagged union by `$ref`, one with inline variants, a nullable one,
  & an untagged `oneOf` that still falls back. Bindings are regenerated, & the README's types table gains a row.

Alternatives for the Go shape: an interface with a sealed method & variant types. Rejected: it needs a wrapper type to
decode into anywhere it is used (fields, slices, maps), & a nil interface is an easy mistake; a struct of pointers works
with `encoding/json` everywhere & matches doup-go's `OIDCCredential`.

### D13. ADRs

- **New [ADR-0023](../../../docs/decisions/0023-control-the-proxy-with-json-rpc-over-its-stdio.md), "Control the proxy
  with JSON-RPC over its stdio, described in extended OpenRPC"**: the proxy is a component of its own document; the host
  attaches to the proxy container's stdin & stdout; the proxy mints placeholders & asks the host for OIDC ID tokens; it
  stops when the host's end closes. Options: a line of JSON config on stdin & events on stdout (doup-go); an HTTP
  control API on another port; a mounted config file or env.
- **ADR-0006**, amended in place (with the `adr` skill), per D14:
  - safeguard 3 becomes "a response to a request that carries a secret is only ever served to requests carrying the same
    secret, & is never stored when it echoes one";
  - its consequence "responses to requests that carry a secret are always fetched upstream" & Confirmation bullet are
    reworded to match;
  - More Information records why: the leak it found was a shared entry, not caching itself, & authenticated `GET`s (eg:
    GitHub's API) need caching for rate limits;
  - a note that this change covers safeguards 1, 3 & 4 with in-process tests, & the end to end container test lands with
    the container runtime.
- **ADR-0022**, its subset list gains tagged unions (it allows growth without a new ADR).
- **ADR-0013**, a note in More Information: placeholders are also swapped in request URLs (path & query), & request
  bodies only swap placeholders as written, with D8's reasoning, as it outlives this change. Its sentence on responses
  to requests carrying a secret never being cached is updated: responses in which a secret was scrubbed are never stored
  (D14).

### D14. Caching per credential

ADR-0006's proof of concept leaked because one plugin's authenticated response sat in an entry **every** session could
read. Caching itself wasn't the leak. Bypassing the cache for every request carrying a secret would lose the cache for
authenticated `GET`s, eg: GitHub's API, where the token is there to raise rate limits. A conditional request answered
`304` doesn't count against GitHub's limit, so revalidating a cached response is close to free. So entries are
partitioned by credential instead.

- **Identity.** At `sessions.open`, each secret gets an identity: `argon2id` (from `golang.org/x/crypto`) of `value:` &
  its value, or of `oidc:` & its credential's canonical JSON, so OIDC entries outlive each minted token. Both use a 32
  byte random salt in `<cache dir>/salt`. The first proxy creates it atomically (written aside then hard linked, so a
  concurrent creator reads the winner's). Argon2id is slow on purpose, so a short secret (eg: a password) can't be brute
  forced from the cache dir. It runs once per secret per session, not per request. A cleared cache keeps its salt.
- **The cache's view of a request.** Before the cache sees a request, every placeholder in its URL & headers is replaced
  by `doup-secret-<identity>`. Keys, stored request URLs & the headers compared for `Vary` (eg: `Authorization`) all use
  this view, so sessions with the same secret match, & no placeholder or value is ever written.
- **Partition.** An entry's key is the hash of its partition (the sorted identities of the secrets the request carried,
  empty for none) & its view URL. A request only ever looks in its own partition.
- **Storing.** The empty partition follows shared cache rules, as now. Other partitions follow private cache rules
  (`pquerna/cachecontrol`'s `PrivateCache`), so `private` responses & `Authorization` are fine. `no-store`, `Vary: *`,
  incomplete bodies & the size limits apply everywhere.
- **Echoes.** The response scrubber counts its replacements, in headers & body. The cache writer abandons the entry when
  the count isn't zero once the body ends.
- **Mixed credentials.** A request carrying a placeholder **and** an `Authorization` or `Cookie` header without one
  bypasses the cache. Its response depends on the plugin's own credential, which the partition doesn't cover.
- **Reports.** `bypass` now only means a body, mixed credentials, caching off, or the cache off.

Alternatives:

- **Bypass the cache for every request carrying a secret**, the earlier plan. Rejected: it loses caching where it pays
  most.
- **Bypass only for methods other than `GET`.** Rejected: only `GET` responses are ever stored, so it would put
  authenticated responses back in the shared entries that leaked.
- **Key by secret name.** Rejected: names aren't identities. A name's value changes between runs & bots, & two names may
  hold one value.
- **Key by a plain hash of the value.** Rejected: a short secret could be brute forced from the cache dir.

## Risks / Trade-offs

- [Re-encoding compressed request bodies costs CPU & may produce different bytes than the plugin's] → Only bodies to a
  secret's hosts are touched, & compressed request bodies are rare.
- [A secret swapped into a URL may land in the destination's access logs] → That's how such APIs work & the plugin chose
  to use one; the proxy itself never reports or logs the swapped URL.
- [A secret containing characters that need escaping is inserted raw into a request body, eg: into JSON] → Tokens are
  practically always URL & JSON safe. Documented in the README; the proxy doesn't parse bodies.
- [Base64 cores leave the 1-2 boundary characters around an encoded secret, which carry a few of its bits] → Accepted;
  ADR-0013 accepts that other transformations aren't caught either, & no usable secret remains.
- [Interface addresses are read on every dial] → A syscall per upstream connection (not per request, as connections are
  reused); cheap next to a TCP & TLS handshake.
- [Multi-address integration tests only run on Linux] → CI & the container target are Linux; unit tests cover the
  attribution logic everywhere.
- [The bound-memory test is slow] → Skipped under `-short`; `task test:integration` runs it.
- [Cached authenticated responses sit on disk, readable by whoever can read the cache dir] → As with any HTTP cache. The
  dir is the host's & only mounted into the proxy's container, never a plugin's; `cache.clear` empties it.
- [Argon2id at `sessions.open` adds latency & memory per secret] → Tens of milliseconds, once per secret per session.
  Parameters are tuned in the unit tests to stay well under a second for a session with a dozen secrets.
- [The tagged union rule could match a `oneOf` the author meant differently] → It only triggers on distinct required
  string consts, which is exactly what a discriminator is; anything else still falls back with a warning.

## Migration Plan

Nothing is deployed. Rolling back is reverting the change's commits: the new modules, the `doup_netrule` &
`doup_bindgen` changes, the tasks & the ADR edits.
