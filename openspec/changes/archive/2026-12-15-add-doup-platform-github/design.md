# Design

## Context

See proposal.md (Why). The decisions this change builds on are accepted:

- [ADR-0002](../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md): official plugins are Go,
  compiled to static binaries & shipped in `scratch` images.
- [ADR-0024](../../../docs/decisions/0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md): a Go
  plugin implements `doup_plugin`'s `PlatformExports` & is served by its SDK (`ServePlatform`, `PlatformLogHandler`,
  `NewError`). It depends on `doup_plugin`, `doup_jsonrpc` & `jsonrpc2` only.
- [ADR-0025](../../../docs/decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md): a platform
  container has no workspace & reads its `with` as upper-cased env vars. It either exits with its reason on stderr or
  fails calls with `InvalidConfig`.
- [ADR-0005](../../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md),
  [ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md) &
  [ADR-0013](../../../docs/decisions/0013-replace-and-scrub-secrets-in-bodies-as-a-stream.md): with the proxy on,
  `GITHUB_TOKEN` holds a placeholder that the proxy swaps for the token on the way to the secret's hosts. The container
  gets the standard proxy env vars & `SSL_CERT_FILE` pointing at `/etc/doup/ca.pem`. With the proxy off, it holds the
  real token & talks to GitHub directly.
- [ADR-0012](../../../docs/decisions/0012-plugins-log-through-a-host-log-notification.md) &
  [ADR-0015](../../../docs/decisions/0015-carry-trace-context-in-a-reserved-meta-parameter.md): logs go through
  `host.log`, carrying the call's trace context.

What already exists:

- **`doup_plugin`**: `platform.openrpc.yaml` & its generated `gen/platform` bindings, re-exported from `lib.go` (eg:
  `CreatePrParams`, `PullRequest`, `RemoteBranches`, `ErrNotFound`).
- **The proxy's cache** ([`proxy/cache`](../../specs/proxy/cache/spec.md)) stores `Cache-Control: private` responses per
  credential, revalidates stale ones with `If-None-Match`, honours a request's `no-cache` & persists between runs.
- **`doup_host`** starts a platform container from a hand-built `PluginSpec` too (only `Resolve` enforces locking), so
  the image can be tested through the real host.
- **`doup_proxy`'s image** is the pattern for a `scratch` image: cross-compiled linux amd64 & arm64 binaries in `bin/`,
  a `Dockerfile` with `bin/` as its context, & `golang.org/x/crypto/x509roots/fallback` for CA roots.

Prior art, by the same author & free to copy: the Rust version's
[`projects/plugins/platform/github`](https://github.com/brad-jones/doup/tree/master/projects/plugins/platform/github).
It used REST for mutations & hand-built GraphQL for `list-open-prs`, `list-closed-prs` & `inspect-branches`, with 25
aliased fields per query. Its `marker.rs` (version & fingerprint markers), body truncation, config validation, error
kinds & the "incomplete authors means no comparison" rule are ported as is. Its GraphQL is not (D2).

## Goals / Non-Goals

**Goals:**

- Every export of the platform interface, `inspectBranches` included, implemented against github.com & GitHub Enterprise
  Server.
- No hand-built HTTP requests, & one GitHub client library.
- `inspectBranches` is accurate enough to decide whether to delete a branch: every author, one default tip, & null
  whenever in doubt.
- Spec scenarios proven against a fake GitHub through the real binary, & the image proven through the real host.

**Non-Goals:**

- Minimising requests beyond what REST allows (D2). GraphQL is a later performance change if needed.
- Reuse by other platform plugins. The plugin is executable only. If a second platform plugin needs the marker or
  truncation code, it is promoted into a library then (the Go module layout's rule).
- Caching anything inside the plugin. A container lives for one repo run at most, & the proxy already caches.

## Decisions

### D1. Module layout

An executable-only project ([Go module layout](../../../.github/instructions/go-modules.instructions.md)). Nothing
imports a plugin, so there is no `lib.go` or `src/`.

```text
projects/doup_platform_github/
├── go.mod              module .../projects/doup_platform_github
├── README.md           settings, methods, behaviour, build, tests & the live test
├── Dockerfile          FROM scratch, built with bin/ as its context (D10)
├── Dockerfile.dockerignore
├── cmd/
│   ├── main.go         reads config, builds the client, serves with doupplugin.ServePlatform
│   ├── config.go       the three settings & their checks (D3)
│   ├── markers.go      version & fingerprint markers (D4)
│   ├── content.go      body building, checks & truncation (D4)
│   ├── client.go       the go-github client & its transport: limit, no-cache, logging, user agent (D2, D7, D9)
│   ├── errors.go       mapping go-github errors onto plugin error kinds, & masking the token (D8)
│   ├── pulls.go        createPr, updatePr, closePr, listOpenPrs & listClosedPrs (D5)
│   ├── branches.go     inspectBranches (D6)
│   └── *_test.go       unit tests, package main
├── bin/                build output, gitignored
└── tests/
    ├── go.mod          module .../projects/doup_platform_github/tests
    ├── fake_test.go    an in-memory fake of the GitHub endpoints used (D12)
    ├── plugin_test.go  drives the built binary over its stdio against the fake
    ├── image_test.go   runs the image through doup_host
    └── live_test.go    opt-in, against a real repository
```

Both modules are registered in `go.work`. `tests` requires `doup_plugin` & `doup_host` (through `replace`s). It never
imports `cmd`, which it can't: it builds the binary in `TestMain` instead.

### D2. Talk to GitHub through its REST API with go-github

**New ADR-0026** (see D13). Every request goes through one `*github.Client` from `github.com/google/go-github/v93`. No
GraphQL & no hand-built requests: go-github builds URLs, escapes refs, paginates, decodes & types GitHub's errors.

REST does everything the interface needs. What GraphQL would buy is fewer requests for two methods. Per repo run, with B
branches given to `listClosedPrs` & D branches under the prefix:

| Method            | REST (this change)                           | GraphQL, 25 aliases per query (Rust) |
| ----------------- | -------------------------------------------- | ------------------------------------ |
| `listOpenPrs`     | one per 100 open pull requests               | the same                             |
| `listClosedPrs`   | B (one per branch, usually one page)         | ⌈B/25⌉                               |
| `inspectBranches` | 3 + D (repo, default ref, refs, one compare) | 1 + ⌈D/25⌉ + extra commit pages      |
| B = 60, D = 30    | about 95                                     | about 6                              |

We take REST because:

- **Revalidation narrows the gap.** Every read asks caches to revalidate (D7). Through the proxy's persistent cache, an
  unchanged answer, eg: a branch's closed pull requests, comes back as a `304`, which GitHub doesn't count against the
  primary rate limit. Comparisons change whenever the default branch moves, so `inspectBranches` stays about D.
- **Latency is bounded.** Four requests in flight (D7) turn 95 requests into about 24 round trips. That is seconds
  against minutes of updating dependencies.
- **Go's GraphQL client makes accuracy harder.** `shurcooL/githubv4` can build aliased queries with `reflect.StructOf`
  (we checked), but its errors are opaque: only the first message, with no `type` or `path`. So a branch deleted
  mid-query can't be told apart from a real failure, & it fails the whole batch of 25. That would need a per-branch REST
  fallback anyway, so two clients & two code paths for one method.
- **It can change later without touching the interface.** `listClosedPrs` & `inspectBranches` each sit behind one
  internal function. The ADR names the trigger for revisiting it: rate limits hit in real use.

Rejected:

- **REST + GraphQL, as the Rust version** (the user's bar: only with good justification). The request savings are real
  but softened as above, & it doubles the client surface.
- **GraphQL only.** Mutations are no simpler, & it has every problem above.
- **Hand-built requests**, as the Rust version did over `wasi-fetch`. Ruled out by the change's brief: a maintained
  client types errors, rate limits & pagination for us.

### D3. Config

Read once in `main` from the env, as ADR-0025 describes:

| Setting             | Env var             | Rule                                                                    |
| ------------------- | ------------------- | ----------------------------------------------------------------------- |
| `github_repository` | `GITHUB_REPOSITORY` | required, `^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`                           |
| `github_token`      | `GITHUB_TOKEN`      | required, `^[!-~]+$` (any placeholder or token)                         |
| `github_api_url`    | `GITHUB_API_URL`    | optional, absolute `http`/`https` URL, default `https://api.github.com` |

- **Names** follow GitHub Actions' env vars, so a repo config can say `github_repository: ${env:GITHUB_REPOSITORY}`, & a
  shared `with` can hand `github_token` & `github_api_url` to ecosystem plugins that fetch GitHub release notes too. The
  Rust version's `repository` & `api_url` were too generic for a shared `with`.
- **The API URL is used as given.** go-github's `WithEnterpriseURLs` would append `/api/v3/` to anything, including
  `https://api.github.com`. So the base URL is set with `WithURLs` instead, with a trailing `/` added when missing. GHES
  users give `https://ghe.example.com/api/v3`, as the Rust version's config did.
- **Invalid config fails every call** with `InvalidConfig`, rather than exiting. The plugin still serves, so the host
  gets a typed error per call that names every bad setting (one cause each), rather than a "crashed" error with stderr.
  The causes name the setting & the rule, never the value of `github_token`. Every export checks the config first &
  sends nothing to GitHub when it is invalid.

### D4. Markers, content & truncation

Ported from `marker.rs` & `rest.rs`:

- **Markers**: `<!-- doup:version=<v> -->` then `<!-- doup:fingerprint=<f> -->`, each on its own line at the top of the
  body, then a blank line & the caller's body, unless it is blank. Reading takes the first marker of each key. A first
  marker that is empty or holds whitespace reads as `""`, so quoted marker-like text further down never counts.
- **Checks** before any request: head branch (for `createPr`), base branch & title not blank; version & fingerprint
  non-empty, no whitespace, no `-->` (the interface's `^\S+$` pattern, plus not ending the comment). Each failure is an
  `InvalidInput` naming the field.
- **Truncation**: at most 65,536 characters (runes), GitHub's limit. A longer body is cut on a rune boundary, leaving
  room for a note (`_This description was truncated to fit within GitHub's size limit._`). The markers come first, so
  they are never cut. Closing comments are truncated the same way.

### D5. Pull requests

`PullRequest` is built from go-github's `*github.PullRequest`: `number`, `html_url`, `head.ref`, `base.ref` & the
markers read from `body`.

| Export          | Requests                                                                                                        |
| --------------- | --------------------------------------------------------------------------------------------------------------- |
| `createPr`      | `PullRequests.Create` with `head` (a branch of the repository itself), `base`, `title` & the marked body        |
| `updatePr`      | `PullRequests.Edit` with `title`, `body` & `base.ref`. A number `<= 0` is `InvalidInput`                        |
| `closePr`       | `Issues.CreateComment` first, when the comment isn't blank, then `PullRequests.Edit` with `state: closed`       |
| `listOpenPrs`   | `PullRequests.List` with `state=open`, `per_page=100`, every page                                               |
| `listClosedPrs` | `PullRequests.List` with `state=closed`, `head=<owner>:<branch>`, `per_page=100`, every page, per unique branch |

- **Forks** are left out: a pull request counts only when `head.repo.full_name` equals `github_repository`, compared
  case-insensitively. A `head.repo` of null (a deleted fork) doesn't count.
- **`listClosedPrs`** keeps pull requests with no `merged_at` (closed without merging, see the
  `plugin-interface/platform` delta) & whose `head.ref` is exactly the branch. Branches are looked up concurrently
  (`errgroup` with a limit of 4), failing on the first error. Results are in the order the branches were given, newest
  first within a branch. An empty list returns `[]` without a request.
- **Comment first**: when the comment can't be posted, the error is returned before the pull request is touched, so it
  stays open. Closing a closed pull request just returns it, as GitHub accepts the edit.
- **Every array result is non-nil**, as the host checks results against the schema & a Go `nil` slice is `null`.

### D6. Inspecting branches

1. `Repositories.Get` gives `default_branch`.
2. `Git.GetRef("heads/<default>")` gives the default tip. A `404` or `409` ("Git Repository is empty") is `NotFound`.
3. `Git.ListMatchingRefs("heads/<prefix>")` gives every branch under the prefix, unpaginated. GitHub matches refs by
   plain prefix, so `doup/cargo-` finds `doup/cargo-serde`. The results are filtered by the prefix again, in case GitHub
   also returns an exact match's neighbours. Names drop `refs/heads/`.
4. Each branch is compared with `Repositories.CompareCommits(<defaultTip>, <branchTip>)`, by commit IDs rather than
   names, concurrently with a limit of 4 & `per_page=100`, through every page until `total_commits` commits are seen.

Comparing IDs rather than names makes every comparison use the one default tip that is returned, & describe the branch
at exactly the tip that is returned, even when either moves mid-inspection. It also means a branch deleted after step 3
is still compared at its old tip, as GitHub keeps the commits. The spec allows that ("returned as it was when found"), &
the host's force-with-lease on that tip keeps it safe.

For each branch: `behind` is `behind_by > 0`. `authors` are the commits' `commit.author.email`, sorted & deduplicated.
The comparison is **null** when the compare is a `404` (no common ancestor, or commits GitHub no longer has), when any
commit has no author email, or when fewer than `total_commits` commits were listed. Any other failure fails the call.

### D7. Freshness, concurrency & rate limits

The client's `http.Client` uses a transport wrapping a clone of `http.DefaultTransport`. So the standard proxy env vars
& `SSL_CERT_FILE` still apply. The wrapper:

- **Limits requests in flight to 4**, process-wide, with a semaphore held until the response body is closed. GitHub's
  documented ceiling is 100 concurrent requests, but it advises against concurrency, & 4 already hides most latency.
- **Adds `Cache-Control: no-cache` to every `GET`**, so the proxy's cache revalidates before answering (its "Request
  directives are honored" requirement). An unchanged answer is a `304`, which costs no primary rate limit, & a stale one
  is never served.

Rate limits use what go-github already types:

- **Secondary** (`*github.AbuseRateLimitError`): waited out & retried by a small loop around each request, up to 3
  times. It waits `RetryAfter`, or 60 s when GitHub gives none, & fails at once when the wait is over 60 s. The wait
  ends when the call's context does. A rate-limited request wasn't processed, so retrying a `POST` is safe. Each retry
  is logged at `warn`.
- **Primary** (`*github.RateLimitError`): fails at once with `Http`, naming the reset time. go-github then refuses later
  requests until the reset without sending them, which we keep: waiting up to an hour inside a call helps no one.

### D8. Errors

`errors.go` maps every failure onto the declared kinds with `doupplugin.NewError(kind, message, cause)`. The message
says what the plugin was doing (eg: `failed to create the pull request`), & the cause holds GitHub's text.

| Failure                                                                            | Kind              |
| ---------------------------------------------------------------------------------- | ----------------- |
| config (D3)                                                                        | `InvalidConfig`   |
| a check (D4, D5)                                                                   | `InvalidInput`    |
| `*github.ErrorResponse` with `404`                                                 | `NotFound`        |
| `*github.ErrorResponse` with `422` (eg: "A pull request already exists")           | `InvalidInput`    |
| an answer go-github can't decode (`*json.SyntaxError`, `*json.UnmarshalTypeError`) | `InvalidResponse` |
| anything else: other statuses, rate limits, the network                            | `Http`            |

The causes come from go-github's error text (method, URL, status, `message` & each `errors[].message`), never its
headers. Before they're reported, every occurrence of the configured token is replaced with `***`, in case GitHub, or a
server between, echoes it. The proxy already scrubs echoed secrets, but with the proxy off the token is real.

### D9. Logging & identity

- `main` builds `slog.New(doupplugin.PlatformLogHandler(host, &slog.HandlerOptions{Level: slog.LevelDebug}))` & sends
  everything. The host decides what to show.
- The transport logs each request at debug with the request's own ctx, ie: the call's: `method`, `path` (no query, no
  host), `status`, `duration` & `x-ratelimit-remaining`. Headers & bodies are never logged.
- The user agent is `doup-platform-github/<version>`, with `version` set by `-ldflags "-X main.version=..."`, defaulting
  to `0.0.0-dev`. go-github keeps sending its default `X-GitHub-Api-Version` (`2022-11-28`), which GHES supports too.

### D10. Image & build tasks

- **`Dockerfile`**: `FROM scratch`, copies `doup_platform_github-linux-${TARGETARCH}` to `/doup_platform_github`, `USER
  65534:65534`, `ENTRYPOINT ["/doup_platform_github"]`. `Dockerfile.dockerignore` lets only the two linux binaries in.
- **CA roots**: `cmd/main.go` imports `golang.org/x/crypto/x509roots/fallback`. With the proxy on, `SSL_CERT_FILE` is
  the proxy's CA & wins. With it off, the fallback roots let the plugin verify api.github.com in an image with none.
- **`build:doup_platform_github`**: cross-compiles `linux-amd64` & `linux-arm64` only, `CGO_ENABLED=0`, into
  `projects/doup_platform_github/bin/`. Its sources are its own files & `doup_plugin` & `doup_jsonrpc`'s. It depends on
  `generate:doup_plugin` so the bindings are fresh. The README says why there are only two platforms: the binary only
  ever runs in its linux image, as the proxy's does. Registered in the top-level `build`.
- **`build:doup_platform_github:image`**: `docker build` for the host's arch, tagged
  `ghcr.io/brad-jones/doup-openspec/platform-github:<VERSION>` (`0.0.0-dev` by default), the image a `use: github` short
  name expands to.
- **`test:integration`** runs `build:doup_platform_github:image` when a docker daemon is available, as it does for the
  proxy image.

### D11. Clarifying `listClosedPrs` in the interface

`platform.openrpc.yaml`'s `listClosedPrs` summary & description say "closed without being merged", & its example stays
valid. `task generate:doup_plugin` regenerates `gen/platform`, whose doc comments change, & `doup_plugin/tests`'
freshness test proves it. The `doup_plugin` README's platform table is unchanged. `doup_host` doesn't interpret the
result, so nothing else changes.

### D12. Testing

- **Unit (`cmd/*_test.go`)**: markers (round trip, first marker wins, invalid & missing), content checks & truncation
  (runes, multi-byte, markers kept), config (each rule, all problems reported, no token in causes), error mapping (each
  kind, masking), the transport (no-cache on `GET` only, at most 4 in flight under `-race`, user agent, log record
  fields), the secondary-limit retry loop with a fake clock, & comparison folding (authors, `behind`, each null rule).
  Small `httptest` handlers stand in for GitHub where a function needs a client.
- **Binary (`tests/plugin_test.go`)**: `TestMain` builds the binary. Each test starts it with env pointing
  `GITHUB_API_URL` at an in-memory fake GitHub (`tests/fake_test.go`) & drives it with `doupplugin.NewPlatformPeer` over
  its stdio, answering `host.log` into a capture. One test per scenario of the four `platform-github/*` specs & the
  modified `plugin-interface/platform` one. The fake implements only the endpoints of D5 & D6. It holds repositories,
  refs, pull requests & canned comparisons, injects statuses & rate-limit answers, & records requests & the peak in
  flight. "Reads are never answered stale" is tested by checking every `GET` carries `Cache-Control: no-cache`, & by
  `doup_proxy`'s own cache tests for what the proxy does with it.
- **Image (`tests/image_test.go`)**: through `doup_host` with a hand-built `PluginSpec` for the local
  `platform-github:0.0.0-dev` image & `network: false`. A call with valid config fails with `Http` (no network), & with
  invalid config fails with `InvalidConfig`. This proves the image starts, reads its env, speaks JSON-RPC & maps errors.
  Skipped without a daemon, unless `CI` is set, as `doup_host`'s tests are.
- **Live (`tests/live_test.go`)**: opt-in, skipped unless `DOUP_TEST_GITHUB_TOKEN` is set, to a token that can create &
  delete its user's repositories. It creates a private, throwaway repository with two commits, & sets up its own
  branches with go-github's Git Data API: a normal branch, one behind, an orphan (unrelated history) & a merge into a
  throwaway base. Then it runs every export through the binary & deletes the repository, even on failure. It checks what
  the fake can only assume: matching-refs' prefix rule, compare paging & its `404` for unrelated histories, the
  merged/unmerged split & the body limit. The README says how to run it, & that it should run before a release.

### D13. ADRs

- **New ADR-0026, "Talk to GitHub through its REST API with go-github"**, per D2. It is scoped to doup's Go code that
  talks to GitHub's API, so later official plugins, eg: an ecosystem fetching release notes from GitHub, follow it. Its
  options are: REST with go-github; REST with go-github & GraphQL with githubv4; GraphQL only; & hand-built requests. It
  records the request table, the revalidation & concurrency mitigations, githubv4's opaque errors, & the trigger for
  revisiting it: GitHub rate limits hit in real use. Add its row to `docs/decisions/README.md`.
- No other ADR changes. The marker format, config names & error mapping are this plugin's own design, & ADR-0002 &
  ADR-0025 already cover the image & config shape.

## Risks / Trade-offs

- [O(D + B) requests per run could exhaust a token's rate limit across many repos, eg: a 1,000/hour `GITHUB_TOKEN` in
  Actions] → `304`s through the proxy cache are free, & a primary limit fails fast & says when it resets. ADR-0026 names
  this as the trigger to move `listClosedPrs` & `inspectBranches` to GraphQL, behind the same functions.
- [`matching-refs` is unpaginated. A repository with a huge number of matching branches could be truncated without us
  knowing] → The live test checks the prefix rule. doup creates one branch per dependency update, far below any limit
  seen in practice. If it proves a problem, `Repositories.ListBranches` (paginated) filtered by prefix is a local swap.
- [A compare's first page also carries up to 300 changed files, making answers heavy] → Only once per branch. doup's
  branches change few files.
- [A maintainer deleting the markers from a body makes the version & fingerprint empty] → The host then rebuilds or
  replaces the pull request, which is the safe outcome. The Rust version behaved the same.
- [GitHub's 65,536 character limit may not count exactly as runes] → The live test sends a maximal multi-byte body. If
  GitHub counts differently, the limit gets a margin.
- [Secondary-limit retries can hold a call for up to 3 minutes] → Bounded, logged at `warn`, & cut short when the call's
  context ends.
- [go-github releases a new major version often] → Pinned to v93, upgraded deliberately. Only a handful of its services
  are used.
- [The live test isn't run in CI, so API drift goes unnoticed until it is run] → The fake covers behaviour. The README
  says to run the live test before a release & after upgrading go-github.
- [Executable only, so a second platform plugin can't reuse the markers or truncation] → Promote them into a library
  when that plugin arrives, per the module layout rules.

## Migration Plan

A new module & a description fix only. To roll back:

- delete `projects/doup_platform_github`, & remove it & its `tests` from `go.work`;
- remove the `build:doup_platform_github*` tasks, their `build` entry & the `test:integration` step;
- revert `listClosedPrs`'s description in `platform.openrpc.yaml` & regenerate `gen/platform`;
- delete ADR-0026 & its index row.

## Open Questions

- Should the proxy mint GitHub App installation tokens, as it does OIDC tokens, so the plugin can act as an app rather
  than with a token? It would be a new secret kind in the bot config & proxy. The plugin is unchanged, as it only ever
  sees a token.
