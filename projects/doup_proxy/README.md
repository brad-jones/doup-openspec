# doup_proxy

The doup proxy: the HTTP(S) forward proxy that every plugin of a doup invocation reaches the network through. Plugins
only ever see placeholders, never secrets
([ADR-0005](../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md)). One proxy serves every plugin,
each in a session of its own ([ADR-0006](../../docs/decisions/0006-share-one-proxy-across-plugins.md)), & swaps
placeholders & secrets in headers, URLs & bodies, as a stream
([ADR-0013](../../docs/decisions/0013-replace-and-scrub-secrets-in-bodies-as-a-stream.md)). The host controls it with
JSON-RPC over the proxy's stdin & stdout, described by an extended OpenRPC document
([ADR-0023](../../docs/decisions/0023-control-the-proxy-with-json-rpc-over-its-stdio.md)).

It is a library with an executable. The library is the host's side: it starts a proxy in process (for tests) & drives
one through the generated peer bindings. The executable serves the management interface on its stdio, & ships as a `FROM
scratch` image.

It shares only leaf modules with config: `doup_netrule` (the rule grammar & matching) & `doup_jsonrpc` (the bindings'
runtime), never `doup_config` ([ADR-0018](../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md)).

## The management interface

[`proxy.openrpc.yaml`](proxy.openrpc.yaml) is the single source of truth, over `stdio` + `content-length` + `json`. Its
Go bindings are generated into `gen/management` (see [Generated code](#generated-code)).

| Direction | Method           | What it does                                                                         |
| --------- | ---------------- | ------------------------------------------------------------------------------------ |
| export    | `initialize`     | Creates the CA, opens the cache (or none) & listens, with the bot-wide allow & deny. |
| export    | `sessions.open`  | Admits a plugin on its network, returning a minted placeholder per secret.           |
| export    | `sessions.close` | Closes a session's connections & forgets it. Closing an unknown session is fine.     |
| export    | `cache.stats`    | Whether the cache is on, its entries & their total size.                             |
| export    | `cache.clear`    | Empties the cache, keeping its salt.                                                 |
| export    | `rpc.discover`   | The document, answered by the runtime.                                               |
| import    | `host.log`       | A notification for each of the proxy's own log records.                              |
| import    | `host.request`   | A notification reporting each of a plugin's requests, once it is done.               |
| import    | `host.idToken`   | Asks the host for an OIDC ID token for a session & an audience.                      |

- Every method but `initialize` & `rpc.discover` fails with `NotInitialized` (-32010) until `initialize` succeeds. A
  second `initialize` fails with `AlreadyInitialized` (-32011). An invalid bot-wide rule fails `initialize` with -32602
  (Invalid params), naming it, & leaves the proxy uninitialized.
- `sessions.open` fails with `InvalidSession` (-32012) for an invalid rule, a network the proxy has no address on (with
  that prefix length), a secret without hosts or two secrets with one name, & with `SessionConflict` (-32013) for an ID
  that's already open or a network overlapping an open one's.
- Every declared error carries `data: { problems: [string] }`. No error, log or report ever holds a secret's value.
- The proxy stops when the host's end closes: it stops listening, closes every connection, & `Serve` returns nil.

### Driving it from the host

```go
import doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"

// stream is the proxy container's stdin & stdout, joined into one io.ReadWriteCloser.
conn := doupproxy.NewPeer(stream, func(proxy *doupproxy.ExportsClient) doupproxy.Imports {
	return &host{} // implements HostLog, HostRequest & HostIDToken
})
defer conn.Close()

started, err := client.Initialize(ctx, doupproxy.InitializeParams{
	Cache:   &doupproxy.CacheLimits{MaxSize: 1 << 30, MaxEntrySize: 100 << 20},
	Network: doupproxy.BotNetwork{Allow: doupproxy.Rules{}, Deny: doupproxy.Rules{}},
})
// started.CaCertPem is the CA every plugin must trust.

opened, err := client.SessionsOpen(ctx, doupproxy.SessionsOpenParams{Session: doupproxy.Session{
	ID: "plugin-1", Network: "172.18.0.2/16", Allow: doupproxy.Rules{"registry.npmjs.org"}, Cache: true,
	Secrets: []doupproxy.Secret{{Value: &doupproxy.ValueSecret{
		Name: "npm_token", Hosts: []string{"registry.npmjs.org"}, Value: token,
	}}},
}})
// opened.Placeholders["npm_token"] is what the plugin is given instead of the token.
```

In process, eg: in tests, `doupproxy.New(Options{...})` makes a proxy & `proxy.Serve(stream)` serves it over any stream,
eg: one end of a `net.Pipe` whose other end is given to `NewPeer`.

## Sessions & attribution

A session is opened on the proxy's own address on the plugin's network, with the network's prefix, eg: `172.18.0.2/16`.
The proxy listens on port 3128 on every address (including ones it gains later) & a connection only belongs to a session
when it arrived on the session's address **and** its peer is on the session's network (ADR-0006 safeguard 1). Any other
connection is closed before it is read. Every request, in a `CONNECT` tunnel or not, takes its session from its
connection, never from anything in the request. Sessions' networks never overlap.

A session's secrets, placeholders & rules only ever apply to its own connections: another session's placeholder is
ordinary text. Closing a session closes its connections & cancels their requests.

The proxy never connects to any of its own addresses (ADR-0006 safeguard 4): every interface address, read afresh on
each dial, every loopback address & the unspecified addresses. The check sits in the dialer, so it also guards OIDC
exchanges & can't be bypassed by a rule or DNS answer; such requests are reported as `denied`. Injecting
`Options.Interfaces` doesn't change that loopback is the proxy's own; only `Options.AllowLoopbackDestinations` does,
which exists for tests that run their destinations on loopback & is never set otherwise.

## Network policy

- Deny wins: a destination matching the session's or the bot's deny list is denied.
- An empty session allow list allows every public destination, a non-empty one only what it matches. The bot's allow
  list, when not empty, is a ceiling every destination must also match.
- Host rules match the host a request is addressed to, IP & CIDR rules the address it is sent to, & rules with a port
  only that port (a request's port is 80 or 443 unless explicit). See [doup_netrule](../doup_netrule/README.md).
- Non-public addresses (loopback, private, link-local, unique local, reserved; mapped IPv6 as IPv4) are denied unless an
  allow list permits them with an IP, CIDR or non-wildcard host rule. A secret's non-wildcard hosts also permit their
  own non-public addresses, eg: a GitHub Enterprise server, but never add to the allow lists.
- The proxy resolves the host itself & sends the request to the first allowed address, so a second lookup can't send it
  elsewhere. A `CONNECT` the rules can already refuse is answered `403` before any TLS handshake.

Refusals are answered by the proxy itself with the reason in a `text/plain` body & `X-Doup-Reason`: `403` denied, `400`
malformed (origin form outside a tunnel, `https://` without `CONNECT`, several `Host`s), `421` a tunnel request naming
another host, `501` upgrades (eg: websockets), `502` upstream failures (including TLS that doesn't verify). A
destination failing after the response started closes the plugin's connection. Timeouts: 30 s to connect, 5 minutes for
the headers & 5 minutes between bytes of the body. Hop-by-hop headers are dropped both ways. HTTP/2 is offered to
plugins in tunnels & used with destinations that offer it.

## Secrets

The proxy mints each secret's placeholder when its session opens: `doup_` & random base62 characters, as long as the
value when that is 40 characters or more, else 40 (always 40 for OIDC secrets). A placeholder only holds `[A-Za-z0-9_]`,
so it is its own URL & JSON escaped form. Values are held as a type that formats, logs & encodes as `<redacted>`.

In a request to one of a secret's hosts, its placeholder is swapped for its value:

- **in headers**, as written & inside base64 or base64url runs (eg: `Authorization: Basic ...`);
- **in the URL's path & query**, as written, replaced by the value escaped for that part (`a/b&c` becomes `a%2Fb%26c` in
  a query). The report & logs keep the URL as the plugin sent it, with placeholders;
- **in the body**, as written only, decoding & re-encoding gzip, deflate, brotli & zstd bodies. `Content-Length` is kept
  when every such placeholder is as long as its value, else the body is streamed without one.

A request whose headers or URL hold a placeholder is denied when the destination isn't one of the secret's hosts, or is
plain HTTP to a public address. Bodies aren't swapped over plain HTTP to a public address.

**Bodies only swap placeholders as written** (design D8). An encoded placeholder, eg: base64, isn't a fixed string: the
characters at each end also carry bits of its neighbours & everything after it shifts when its length differs from the
value's. Swapping it means decoding, replacing & re-encoding the whole base64 run, which is cheap in a short header but
unbounded in a body, & guessing where runs start & end would corrupt bodies that hold no secret. So a base64 encoded
placeholder in a body is sent on unchanged: put encoded secrets in a header. The value is also inserted into a body raw,
eg: into JSON without escaping, which is fine for the tokens APIs use.

In a response from one of a secret's hosts, every known value (minted OIDC tokens included) is swapped back for its
placeholder: in headers as is & URL escaped (eg: a `Location` echoing a query token), & in the body as is, URL & JSON
escaped & as the core of its base64 & base64url encodings at all 3 byte alignments. Compressed bodies are decoded & sent
on without `Content-Encoding` (any encoding but gzip, deflate, br & zstd is a `502`), & these responses never have a
`Content-Length`. `Accept-Encoding` sent to secret hosts is limited to those encodings. Other hosts' bodies are passed
through untouched. Bodies stream through a replacer holding one chunk plus the longest string searched for, so memory
doesn't grow with a body's size.

## OIDC

An OIDC secret (`azure`, `jfrog`, `aws`, `cloudsmith` or `gcp`) is minted by token exchange the first time a request
carrying its placeholder goes to one of its hosts, then used & scrubbed like any other value. The ID token comes from
the host (`host.idToken`) with the session's ID & the audience: the credential's own, or `api://AzureADTokenExchange`,
`sts.amazonaws.com` or `//iam.googleapis.com/<workload identity provider>`. A token is reused until it is within 5
minutes of expiring (4 for `gcp` without impersonation), & concurrent requests share one mint. A failed mint answers
`502`, reported as `error` with a reason that never holds a token. Exchanges are the proxy's own requests: no session
policy applies & they aren't reported, but they never reach the proxy's own addresses.

## Cache

A shared RFC 9111 cache of `GET` responses, kept in `--cache-dir` & safe for several proxies at once.

- Entries are **partitioned by credential** (design D14). A response to a request carrying placeholders is stored under
  the identities of their secrets, & only ever answers requests carrying the same secrets, from any session or run. A
  request carrying no secret, or others, never sees it. An OIDC secret's identity is its credential, so entries outlive
  each minted token.
- A secret's identity is `argon2id` (19 MiB, 2 passes) of its value (or canonical credential), salted with 32 random
  bytes in `<cache dir>/salt`, so even a short value can't be brute forced from the cache dir. It is computed once per
  secret when a session opens.
- The cache only sees a **view** of each request with every placeholder (in the URL & headers) replaced by
  `doup-secret-<identity>`, so no file in the cache dir holds a value or a placeholder.
- The empty partition follows shared cache rules (a plugin's own `Authorization` needs `public`, cookies are never
  replayed, `Vary: *` is never stored). Other partitions follow private cache rules, so eg: GitHub's `private,
  max-age=60` is cached & revalidated with `If-None-Match`.
- A response in which a secret was scrubbed is never stored. Requests with a body, requests mixing a placeholder with
  the plugin's own `Authorization` or `Cookie`, & sessions opened with caching off bypass the cache.
- Responses are stored as the plugin received them, once read to their end, up to `maxEntrySize`, & the least recently
  used are evicted beyond `maxSize`. On disk: `entries/<sha256>.json` (the policy & headers), `bodies/<random>` &
  `salt`.

Reports say how the cache answered: `hit`, `revalidated`, `miss` or `bypass`.

A cache dir can also be read & cleared on disk, without a proxy (& so without its container), eg: by `doup cache`:

```go
usage, err := doupproxy.StatCache(dir) // usage.Entries responses, of usage.Size bytes in all
err = doupproxy.ClearCache(dir)
```

- `StatCache` counts the entries that parse & sums their sizes. It never creates, changes or removes anything: entry
  files it can't read or parse are skipped, not removed, & a missing dir holds 0 responses of 0 bytes.
- `ClearCache` removes every file in `entries/`, then in `bodies/`, & stops at the first it can't remove, naming it. It
  keeps `salt` (so responses stored after a clear still answer the same secrets) & the two dirs, & creates nothing when
  the dir doesn't exist.
- A running proxy keeps working when its cache is cleared under it: a cleared response is a `miss`, then stored again.

## The executable

```text
doup_proxy [--cache-dir /cache] [--port 3128]
```

It serves the management interface on stdin & stdout (nothing else is ever written to stdout) & logs to stderr as well
as `host.log`. It exits 0 when stdin closes or on `SIGINT`/`SIGTERM`, 1 when the connection breaks (eg: bad framing) & 2
for bad flags. `task build:doup_proxy` cross compiles it for linux on amd64 & arm64 into `bin/` (`VERSION=1.2.3` sets
its version, `0.0.0-dev` by default). Only those two are built, rather than every platform: the proxy only ever runs in
its linux image, whatever the host's OS, & nothing installs the executable on its own. The module still builds (CGO
free) everywhere, as the host imports it.

## The image

`task build:doup_proxy:image` packages the linux binary of the host's architecture into
`ghcr.io/brad-jones/doup-openspec/proxy:<VERSION>`, a `FROM scratch` image running as `65534:65534`. With no system
roots in the image, destinations are verified against Mozilla's roots (`golang.org/x/crypto/x509roots/fallback`). The
host runs it with `docker run -i` & the cache dir mounted at `/cache`.

## Generated code

`gen/management` is generated by `doup_bindgen` from `proxy.openrpc.yaml`: run `pixi run -- task generate:doup_proxy`
after changing the document (or doup_bindgen). Never edit it by hand. `tests/freshness_test.go` fails when it's stale.

## Layout

```text
proxy.openrpc.yaml   the management interface
lib.go               New, Options, Serve & the re-exported peer bindings
cmd/main.go          the executable
gen/management/      generated bindings
src/                 proxy.go & management.go (the interface), server.go & registry.go (connections & sessions),
                     session.go (each request), policy.go, secrets.go, stream.go & bodies.go, oidc.go, cache*.go
Dockerfile           the image
tests/               integration tests, through lib.go only (tests/e2e/ holds the 1 GiB one)
```

## Testing

`pixi run -- task test:unit` runs the unit tests in `src/`, against `httptest` destinations reached through a fake
resolver, fake interfaces & a test CA. Tests named or commented after each spec scenario cover the policy, sessions
(including attribution over real loopback sockets, Linux only), interception, secrets (with ADR-0013's property test),
OIDC, the cache & the management interface over `net.Pipe`.

`pixi run -- task test:integration` runs `tests/`, through `lib.go` only: two sessions on `127.0.1.1/24` &
`127.0.2.1/24`, clients bound to addresses in them, destinations on `127.0.9.x`, ADR-0006's Confirmation, an end to end
HTTPS request with secrets in a header, query & body. `pixi run -- task test:e2e` runs `tests/e2e/`, the 1 GiB bounded
memory test. Both need Linux, where every `127.0.0.0/8` address is local.
