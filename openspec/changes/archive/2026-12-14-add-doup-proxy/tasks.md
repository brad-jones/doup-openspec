# Tasks

## 1. Decisions

- [x] 1.1 Use the `adr` skill to record **ADR-0023, "Control the proxy with JSON-RPC over its stdio, described in
      extended OpenRPC"** (tags: proxy, interface), as `accepted`, per design D13. It records:
  - the proxy is a component of its own extended OpenRPC document (`projects/doup_proxy/proxy.openrpc.yaml`), spoken
    over the proxy container's stdin & stdout, with Go bindings from `doup_bindgen`;
  - the proxy mints placeholders & returns them from `sessions.open`;
  - the proxy asks the host for OIDC ID tokens with `host.idToken`, so CI tokens never enter its container;
  - the proxy stops when the host's end closes.

  Options: a line of JSON config on stdin & events on stdout (doup-go); an HTTP control API on another port; a mounted
  config file or env. Verify the file exists & `pixi run -- dprint check docs/decisions/*.md` passes.
- [x] 1.2 Use the `adr` skill to amend [ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md) in
      place, per design D13 & D14: safeguard 3 becomes "a response to a request that carries a secret is only ever
      served to requests carrying the same secret, & is never stored when it echoes one"; reword the consequence about
      always fetching upstream & the Confirmation's cache bullet to match; record in More Information why (the proof of
      concept's leak was a shared entry, & authenticated `GET`s need caching for rate limits) & that `add-doup-proxy`
      covers safeguards 1, 3 & 4 with in-process tests over several local addresses, while the end to end container test
      (raw socket & spoofed connection) lands with the container runtime change. Verify `dprint check` passes.
- [x] 1.3 Add tagged unions to the supported subset listed in
      [ADR-0022](../../../docs/decisions/0022-map-json-schema-to-native-types-with-our-own-mapper.md)'s Decision
      Outcome, as the ADR allows. Add ADR-0023's row to `docs/decisions/README.md`. Verify `dprint check` passes & the
      index lists 0000–0023 in order.
- [x] 1.4 Add a note to the More Information of
      [ADR-0013](../../../docs/decisions/0013-replace-and-scrub-secrets-in-bodies-as-a-stream.md), per design D13:
      placeholders are also swapped in request URLs (path & query, the value escaped for its part), & request bodies
      only swap placeholders as written. Record D8's reasoning (base64 needs whole runs re-encoded; buffering, a
      streaming heuristic & core swapping were rejected) & that responses don't share the problem, as scrubbing only
      needs to destroy the secret. Update its sentence on responses to requests carrying a secret never being cached:
      responses in which a secret was scrubbed are never stored (design D14). Verify `dprint check` passes.

## 2. Rule matching (`network-rules`)

- [x] 2.1 In `projects/doup_netrule/src`, add `Destination{Host, Port, IP}` & `Rule.Matches(Destination) bool`, ported
      from doup-go's `rules.go` (design D6): host rules match the host (case & trailing dot insensitive), wildcards only
      subdomains, IP/CIDR rules the IP (or the host when it is an IP literal), ports only their port, & 4-in-6 addresses
      unmapped on both sides. Re-export both from `lib.go`. Table tests cover every scenario of the delta spec. Verify
      `pixi run -- gotestsum -- ./projects/doup_netrule/...` passes & `go list -deps ./projects/doup_netrule/...` shows
      the standard library only.
- [x] 2.2 Update `projects/doup_netrule/README.md`: drop "It only parses rules, for now", document matching & add
      `Destination` & `Matches` to the public API table. Verify `dprint check` passes.

## 3. Tagged unions (`bindings/types`)

- [x] 3.1 In `projects/doup_bindgen/src/model.go`, detect tagged unions per design D12 (non-null members resolving to
      objects with `properties`, a property required in all with a distinct single string `const`/one-value `enum`,
      first qualifying property wins), & add the `Union` kind & `ImpliedTag` on variant records. A nullable union is
      nullable like any other kind. Anything else keeps the raw JSON fallback & warning. Name inline unions after where
      they are used & inline variants `<Union><Tag value>`. Unit tests cover detection, both naming rules, `$ref` &
      inline variants, nullable unions & each near-miss that falls back (no shared tag, duplicate tag values, a
      non-object member). Verify `pixi run -- gotestsum -- ./projects/doup_bindgen/src/...` passes.
- [x] 3.2 In the `go` emitter's templates, emit a union as a struct with one pointer field per variant (named
      `goName(tag value)`), with `MarshalJSON` (exactly one variant, else an error) & `UnmarshalJSON` (by tag; missing
      or unknown tag is an error naming the tag & value). Variant structs get no tag field, & `MarshalJSON` writing the
      tag first & `UnmarshalJSON` checking it. Unit tests over the emitter's output cover each. Verify the `src` tests
      pass & generated code is `gofmt` clean.
- [x] 3.3 Extend `projects/doup_bindgen/tests/testdata/types.openrpc.yaml` with a `$ref` tagged union, an inline-variant
      one, a nullable one & an untagged `oneOf`. Run `pixi run -- task generate:doup_bindgen` & commit `tests/gen/`. Add
      end to end tests for every scenario of the delta spec: field names, tag first on encode, unknown & missing tag,
      two variants, null, round trips & the untagged fallback warning. Verify `pixi run -- task test` passes, including
      the freshness test.
- [x] 3.4 Update `projects/doup_bindgen/README.md`: a "tagged union" row in the types table, the narrowed
      `oneOf`/`anyOf` bullet in "outside the subset", & a short example of the Go union struct. Verify `dprint check`
      passes.

- [x] 3.5 Support schemas that only allow `null` (`type: "null"`, `const: null`, `enum: [null]`) in the mapper, as the
      user chose while implementing 4.2: a request whose result only allows `null` returns only an error in Go, &
      anywhere else the type is a generated `Null`. Add the requirements to the `bindings/types` & `bindings/calls`
      delta specs, ADR-0022's subset & the README. Verify the proxy document generates with no warnings.

## 4. Scaffolding `doup_proxy`

- [x] 4.1 Create the module per design D1: `go mod init github.com/brad-jones/doup-openspec/projects/doup_proxy`,
      `src/`, `gen/`, `cmd/`, & the `tests` module (`.../projects/doup_proxy/tests`, replacing `..`), both registered
      with `go work use`. Add `replace`s for `doup_netrule` & `doup_jsonrpc`. Verify `pixi run -- go work edit -json`
      lists both modules.
- [x] 4.2 Write `projects/doup_proxy/proxy.openrpc.yaml` per design D3: info, protocol, the five exports, the three
      imports, the schemas (incl. the `Secret` & `OIDCCredential` tagged unions & the 5 providers' fields from the
      config spec, in camelCase), the four errors with `problems` data, & one example per method. Verify it loads with
      `pixi run -- go run ./projects/doup_bindgen/cmd --target go --out $(mktemp -d)
      projects/doup_proxy/proxy.openrpc.yaml` exiting 0 **with no raw JSON warnings**.
- [x] 4.3 Add the `generate:doup_proxy` task (sources: the document & doup_bindgen/doup_openrpc sources, as
      `generate:doup_bindgen` lists them; generates: `projects/doup_proxy/gen/**`), writing `gen/management`. Run it &
      commit the output. Verify running it twice leaves `git status` clean & `CGO_ENABLED=0 go build
      ./projects/doup_proxy/...` succeeds.
- [x] 4.4 Add a freshness test in `projects/doup_proxy/tests` that regenerates into a temp dir with
      `doupbindgen.Generate` & compares it with `gen/management`, failing with a hint to run `task generate:doup_proxy`.
      Run `pixi run -- task tidy`. Verify the test passes, & fails after hand-editing a generated file.

## 5. Network policy & interception (`proxy/network-policy`, `proxy/interception`)

- [x] 5.1 Port doup-go's `ca.go`, `target.go`, `upstream.go`, `resolver.go` & `server.go` into `src/` (design D4), with
      `Timeouts` (30 s connect, 5 min first byte, 5 min between bytes) & injectable upstream roots, & `ErrorResponse`
      (`text/plain` body & `X-Doup-Reason`). Unit tests port doup-go's for the CA, targets & error responses. Verify
      `pixi run -- gotestsum -- ./projects/doup_proxy/src/...` passes.
- [x] 5.2 Port `policy.go` using `doup_netrule.Rule.Matches`, keeping `IsNonPublicIP`, adding the bot-wide allow ceiling
      & deny list, secret hosts permitting their own non-public addresses, & pinning the first allowed address. Add the
      own-address check to the upstream dialer (design D5): interface addresses, `127.0.0.0/8`, `::1` & unspecified,
      read on every dial, through an injectable `Interfaces` func. Unit tests cover every `proxy/network-policy`
      scenario & the sessions spec's "never connects to itself" scenarios (incl. an address gained after start). Verify
      the `src` tests pass.
- [x] 5.3 Port doup-go's `Session.Send` pipeline minus secrets & cache (added in groups 7 & 9): upgrades `501`, several
      `Host`s `400`, absolute & origin form, `CONNECT` precheck `403` before TLS, `421` for a wrong host in a tunnel,
      upstream failures `502`/close, hop-by-hop headers dropped, HTTP/2 both ways. Unit tests over `httptest` servers
      cover each `proxy/interception` scenario, with timeouts shortened through `Timeouts`. Verify the `src` tests pass.

## 6. Sessions (`proxy/sessions`)

- [x] 6.1 Add the session registry (design D5): open by ID & `network` (the address must be an interface address with
      the same prefix, else `InvalidSession`; a duplicate ID or overlapping prefix is `SessionConflict`), close (closes
      tracked connections, unknown ID is fine), & lookup by `(local, peer)` requiring the peer inside the prefix. Unit
      tests with fake `Interfaces` cover each `proxy/sessions` scenario & the `InvalidSession`/`SessionConflict`
      scenarios of `proxy/management`. Verify the `src` tests pass.
- [x] 6.2 Add the attributing listener & `ConnContext`, so every request (including in tunnels) takes its session from
      its connection, & unattributed connections are closed unread. Unit tests over real loopback sockets (Linux only,
      skipped elsewhere) show a peer from another session's network is closed & never served. Verify the `src` tests
      pass.

## 7. Secrets (`proxy/secrets`)

- [x] 7.1 Mint placeholders per design D7 (`doup_` + base62 from `crypto/rand`, length `max(40, len(value))`, 40 for
      OIDC) & add a redacting secret value type. Unit tests cover the length rules, the alphabet, uniqueness across
      sessions & that formatting a value never prints it. Verify the `src` tests pass.
- [x] 7.2 Port doup-go's header handling (`usedSecrets`, `checkHosts`, `injectSecrets`, `scrubSecrets`, base64 runs),
      scrubbing URL-escaped values from response headers too, & add the same for request URLs (design D8): placeholders
      as written in the escaped path & query, replaced by the value escaped for its part. Add the refusals for both: a
      placeholder to a non-secret host, or over plain HTTP to a public address. Unit tests cover the header & URL
      scenarios (bearer, basic, query token, value needing escaping, report URL, refusals, echoed header, redirect).
      Verify the `src` tests pass.
- [x] 7.3 Add `src/stream.go`, the streaming multi-string replacer of design D8 (one chunk + longest-1 carried,
      leftmost-longest). Unit tests include ADR-0013's property test (2,000 random bodies × 5 chunk sizes vs whole-body
      replacement, matches split across chunks). Verify the `src` tests pass.
- [x] 7.4 Wire bodies into `Send` (design D8): request bodies to secret hosts replaced as written only (decoded &
      re-encoded when compressed), `Content-Length` kept only when every relevant placeholder is as long as its value;
      responses from secret hosts decoded (gzip, deflate, br, zstd; others `502`), scrubbed of the raw, URL, JSON &
      base64/base64url (3 alignments) forms & sent without `Content-Encoding` or `Content-Length`; `Accept-Encoding` to
      them replaced. Unit tests cover every remaining `proxy/secrets` scenario except the 1 GiB one, including a base64
      encoded placeholder in a body passing unchanged. Run `pixi run -- task tidy` for the new compression dependencies.
      Verify the `src` tests pass & `CGO_ENABLED=0 go build ./projects/doup_proxy/...` succeeds.

## 8. OIDC (`proxy/oidc`)

- [x] 8.1 Port doup-go's `oidc.go` (exchanges, audiences, `OIDCToken` reuse & refresh buffers, single mint for
      concurrent callers), with the ID token source a function given the session ID & audience (design D9), & exchange
      requests sent through the own-address-checking dialer without session policy or reports. Hook minting into `Send`
      on first use of an OIDC placeholder; failures answer `502` with a reason that holds no token. Unit tests against
      `httptest` servers cover each provider & every `proxy/oidc` scenario. Run `pixi run -- task tidy`. Verify the
      `src` tests pass.

## 9. Cache (`proxy/cache`)

- [x] 9.1 Port doup-go's `cache.go` & `cache_policy.go` into `src/`, & wire them into `Send` (design D4 & D8): requests
      with a body, & sessions with caching off, bypass the cache entirely; stored responses are what the plugin
      received; complete bodies only; size limits & LRU eviction; persistence & multi-process safety as doup-go. Unit
      tests port doup-go's & cover the `proxy/cache` scenarios for requests without secrets. Verify the `src` tests
      pass.
- [x] 9.2 Partition the cache by credential (design D14): the salt file created atomically in the cache dir; secret
      identities with `argon2id` (value secrets by value, OIDC secrets by canonical credential), computed once per
      secret when a session opens; the cache's view of a request (placeholders in the URL & headers replaced by
      `doup-secret-<identity>`) for keys, stored URLs & `Vary`; private cache rules in non-empty partitions; entries
      abandoned when the scrubber replaced anything; mixed credentials bypass. Run `pixi run -- task tidy` for
      `golang.org/x/crypto`. Unit tests cover every remaining `proxy/cache` scenario: same token across sessions & a new
      proxy hits, no or a different token misses, `Vary: Authorization`, a re-minted OIDC token hits, GitHub's `private,
      max-age=60` hit then `304` revalidation, echoes not stored, no file in the cache dir holding a value or
      placeholder (incl. short values), & two proxies racing to create the salt agree on it. Also tune the `argon2id`
      parameters so opening a session with 12 secrets takes well under a second. Verify the `src` tests pass.

## 10. The management interface (`proxy/management`)

- [x] 10.1 Implement the generated `Exports` in `src/` (design D3): `initialize` (bot-wide rules checked with `-32602`,
      CA, cache, listener on the port, `AlreadyInitialized`), `sessions.open`/`close` (placeholders returned, cache
      identities computed per design D14), `cache.stats`/`clear`, & `NotInitialized` for everything but `initialize` &
      `rpc.discover`. Send `host.request` for every request & route the session's OIDC ID tokens to `host.idToken`. Add
      the `slog` handler sending `host.log` & writing stderr (design D10). Stop everything when the connection ends.
      Unit tests over `net.Pipe` with the generated peer cover each `proxy/management` scenario. Verify the `src` tests
      pass. (This also fixed a race in `doup_jsonrpc`, where a handler calling back before `NewConn` returned saw no
      connection, with a regression test in its `conn_test.go`.)
- [x] 10.2 Write `lib.go` per design D2: `New`, `Options` (`CacheDir`, `Port`, `Interfaces`, `Resolver`,
      `UpstreamRoots`, `Timeouts`), `Proxy.Serve`, & the re-exported peer side (`NewPeer`, `ExportsClient`, `Imports`,
      types & errors). Verify `go doc ./projects/doup_proxy` lists them & nothing from `src` is exposed otherwise.
- [x] 10.3 Separate loopback protection from `Options.Interfaces` (design D5): add `Options.AllowLoopbackDestinations`,
      so injecting interfaces alone still counts every loopback address as the proxy's own. Move the tests that run
      destinations on loopback (`src` & `tests`) onto it, & document it in the README. A unit test shows a proxy with
      injected interfaces still refuses a loopback destination. Verify `pixi run -- task test` passes.

## 11. Executable, image & docs

- [x] 11.1 Write `cmd/main.go` per design D10 (`--cache-dir`, `--port`, stdio, exit 0 on EOF, `SIGINT`/`SIGTERM`, only
      messages on stdout) & `src.Version`. Add `build:doup_proxy` (`linux-amd64` & `linux-arm64` into
      `projects/doup_proxy/bin/`, `CGO_ENABLED=0`, `-ldflags -X ...src.Version={{.VERSION}}`, `VERSION` defaulting to
      `0.0.0-dev`, depending on `generate:doup_proxy`) & register it in `build`. Verify `pixi run -- task build` writes
      both binaries.
- [x] 11.2 Add `projects/doup_proxy/Dockerfile` (`FROM scratch`, `ARG TARGETARCH`, copy
      `doup_proxy-linux-${TARGETARCH}`, `USER 65534:65534`, `ENTRYPOINT ["/doup_proxy"]`) & a `build:doup_proxy:image`
      task (context `bin/`, host arch, tag `ghcr.io/brad-jones/doup-openspec/proxy:{{.VERSION}}`, depending on
      `build:doup_proxy`). Verify the task builds the image & `docker run -i --rm <tag>` answers an `rpc.discover` sent
      on stdin, then exits 0 when stdin closes.
- [x] 11.3 Write `projects/doup_proxy/README.md`: what it is & the ADRs it implements, the management interface & a
      host-side usage example, sessions & attribution, network policy, secrets (headers, URLs & bodies, the
      raw-value-in-bodies caveat, encoded forms, & why request bodies don't swap encoded placeholders, per design D8),
      OIDC, cache (incl. per-credential partitions & what is on disk), the executable's flags & exit codes, the image,
      how `gen/` is regenerated (`task generate:doup_proxy`, from `proxy.openrpc.yaml`), the layout & testing. Verify
      `dprint check` passes.

## 12. Integration checks

- [x] 12.1 In `projects/doup_proxy/tests`, through `lib.go` only (design D11): a proxy served over `net.Pipe` & driven
      by the generated peer, two sessions on `127.0.1.1/24` & `127.0.2.1/24` (fake `Interfaces`), clients binding source
      addresses in them, & upstreams on `127.0.9.x` via an injected resolver & upstream CA. Cover ADR-0006's
      Confirmation: attribution & refusing a peer from the other network, another session's placeholder sent as is, a
      response to a request carrying session `b`'s secret only ever served to a session holding the same secret (session
      `a` without it, or with another, misses), & the proxy refusing its own other address. Also an end to end HTTPS
      request with a secret in a header, a query string & a body, its echo scrubbed, & the `host.request` report holding
      the placeholder URL. Linux only. Verify `pixi run -- task test:integration` passes.
- [x] 12.2 Add the 1 GiB gzip bounded-memory test (ADR-0013's Confirmation), skipped under `-short`, asserting the
      sampled peak heap stays under 64 MiB. Verify it passes under `pixi run -- task test:integration`.
- [x] 12.3 Run `pixi run -- task tidy`, `pixi run -- task lint` & `pixi run -- task test`, & `CGO_ENABLED=0 go build
      ./...` in every touched module. Check ADR-0018's Confirmation: `go list -deps ./...` in `projects/doup_proxy`
      lists no `projects/` module other than `doup_netrule` & `doup_jsonrpc`. Verify all pass.
- [x] 12.4 Run `pixi run -- openspec validate add-doup-proxy --strict` & check every scenario in the change's specs is
      covered by a test named or commented after it. Verify validation passes & no scenario is uncovered.

## Workflow follow-up

- Archive the change once implemented & verified, checking that design D13's ADRs are recorded & the ADR index is
  current.
