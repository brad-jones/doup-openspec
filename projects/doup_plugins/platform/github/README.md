# doup_platform_github

doup's official GitHub platform plugin. It manages doup's pull requests & inspects doup's branches on GitHub & GitHub
Enterprise Server, implementing every method of the [platform interface](../../../doup_plugin/platform.openrpc.yaml),
including the optional `inspectBranches`. Like every plugin, it is an OCI container speaking JSON-RPC over its stdio
([ADR-0002](../../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md)), served by
[`doup_plugin`](../../../doup_plugin/)'s SDK.

It talks to GitHub through its REST API with [go-github](https://github.com/google/go-github), never hand-built requests
& no GraphQL ([ADR-0026](../../../../docs/decisions/0026-talk-to-github-through-its-rest-api-with-go-github.md)).

It is an executable only: nothing imports it, so there is no `lib.go` or `src/`. The code is in [`cmd/`](cmd/).

## Using it

Its image is `ghcr.io/brad-jones/doup-openspec/platform-github`, which the short name `github` expands to:

```yaml
# doup.yaml
platform:
  use: github@^1
  with:
    github_repository: ${env:GITHUB_REPOSITORY}
    github_token: ${secret:github_token}
```

## Settings

A plugin is configured by env vars, one per entry of its `with`, its key upper-cased
([ADR-0025](../../../../docs/decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)):

| Setting             | Env var             | Required | What it is                                                                          |
| ------------------- | ------------------- | -------- | ----------------------------------------------------------------------------------- |
| `github_repository` | `GITHUB_REPOSITORY` | yes      | The repository, as `owner/name`, each of letters, digits, `-`, `_` & `.`.           |
| `github_token`      | `GITHUB_TOKEN`      | yes      | The token to authenticate with: printable ASCII without whitespace.                 |
| `github_api_url`    | `GITHUB_API_URL`    | no       | The base URL of GitHub's API, `http` or `https`. `https://api.github.com` if unset. |

- The names match GitHub Actions' own env vars, so a repo config can pass `${env:GITHUB_REPOSITORY}` straight through, &
  a shared `with` can give `github_token` & `github_api_url` to ecosystem plugins that talk to GitHub too.
- With the proxy on, `GITHUB_TOKEN` holds the proxy's placeholder, which the proxy swaps for the token on the way to the
  secret's hosts. The plugin can't tell one from a real token & doesn't need to.
- **GitHub Enterprise Server**: set `github_api_url` to its API's URL, eg: `https://ghe.example.com/api/v3`. It is used
  as given, with or without a trailing `/`.
- **Invalid config**: the plugin keeps serving, & fails every call with `InvalidConfig` without sending anything to
  GitHub. Its causes name each setting that is wrong & why, one per setting, & never hold the token.

## Pull requests

| Method          | What it does on GitHub                                                                                      |
| --------------- | ----------------------------------------------------------------------------------------------------------- |
| `createPr`      | Opens a pull request from a branch of the repository itself into the base branch.                           |
| `updatePr`      | Replaces the title, body & base branch. The head branch never changes.                                      |
| `closePr`       | Posts the comment, unless it is blank, then closes the pull request without merging it.                     |
| `listOpenPrs`   | Every open pull request whose head branch starts with the prefix, through every page.                       |
| `listClosedPrs` | Every pull request **closed without being merged** whose head branch is exactly one of the branches given.  |
| `listNewPrs`    | Every pull request, open, closed or merged, whose head branch starts with the prefix, created since a time. |

- **Version & fingerprint** are kept in two hidden comments at the very top of the body, eg: `<!-- doup:version=1.4.0
  -->` & `<!-- doup:fingerprint=abc123 -->`. GitHub doesn't render them, & they survive a person editing the title or
  the rest of the body. Only the first marker of each counts, so marker-like text further down, eg: quoted release
  notes, can't stand in for one. A missing or malformed first marker reads as `""`, as for a pull request doup didn't
  make.
- **Checks**: before sending anything, the head branch (`createPr`), base branch & title must not be blank, the version
  & fingerprint must be non-empty without whitespace or `-->`, & a pull request number must be positive. Otherwise the
  call fails with `InvalidInput`.
- **Truncation**: a body, markers included, & a closing comment are each at most 65,536 characters, GitHub's limit. A
  longer one is cut on a character boundary & ends with a note saying so. The markers come first, so they are never cut.
- **Comment first**: when `closePr`'s comment can't be posted, eg: the conversation is locked, the call fails & the pull
  request is left open. Closing a closed pull request just returns it.
- **Forks** are ignored: a pull request only counts when its head branch is in the configured repository.
- **Merged pull requests** are left out of `listClosedPrs`: a closed, unmerged pull request means someone declined that
  update, while a merged one says nothing the dependency's version doesn't. A branch given twice is looked up once, & no
  branches return `[]` without asking GitHub.
- **New pull requests** are read newest first, a page at a time, & `listNewPrs` stops at the first one created before
  `since`, so a busy repository costs a page or two, not its whole history. `since` must be an RFC 3339 time, eg:
  `2026-12-24T10:00:00Z`, or the call fails with `InvalidInput` before asking GitHub.

### Errors

| What happened                                                                                               | Error kind        |
| ----------------------------------------------------------------------------------------------------------- | ----------------- |
| The config can't be used                                                                                    | `InvalidConfig`   |
| A check failed, or GitHub rejected the content (`422`), eg: a pull request from that branch is already open | `InvalidInput`    |
| The repository or pull request doesn't exist, or the token can't see it (`404`)                             | `NotFound`        |
| GitHub's answer can't be decoded                                                                            | `InvalidResponse` |
| Anything else: other statuses (eg: `401 Bad credentials`), rate limits & the network                        | `Http`            |

Each error's message says what the plugin was doing, eg: `failed to create the pull request`, & its causes hold what
GitHub answered: the request, the status, GitHub's message & each of its error details.

## Inspecting branches

`inspectBranches` returns the default branch & the commit at its tip, & every branch whose name starts with the prefix
(a plain prefix: `doup/cargo-` finds `doup/cargo-serde`), each with its tip & how it compares to the default branch.
doup uses it to decide whether a branch is safe to rebuild or delete, so it errs on the side of caution:

1. The repository gives the default branch, & its ref gives the tip. A repository without one, eg: an empty one, fails
   with `NotFound`.
2. GitHub's matching refs give every branch under the prefix & its tip, in one request.
3. Each branch is compared to the default branch **by commit IDs**, 4 at a time, through every page of commits.

Comparing commit IDs rather than names means every comparison is against the one default tip returned, & describes the
branch at exactly the tip returned for it, even when either moves during the inspection. A branch deleted meanwhile is
still compared at the tip it was found at, which the host's leased pushes keep safe.

A comparison's `authors` are the author emails of every commit on the branch that isn't on the default tip, sorted &
without duplicates, & `behind` says whether the branch lacks the default tip. A comparison is **null**, so doup never
touches the branch, when:

- GitHub can't compare them (`404`), eg: their histories are unrelated, or GitHub no longer has the branch's commits;
- any of the branch's own commits has no author email, as anyone could have written it;
- GitHub lists fewer commits than it counts, so an author could be missing.

## Behaviour towards GitHub

- **Caching**: the plugin leaves GitHub's cache policy to the proxy. A fresh cached response may be used without a round
  trip; once stale, it may be revalidated or fetched again.
- **At most 4 requests in flight**, across every call the plugin is handling. Branches are looked up 4 at a time.
- **Secondary rate limits** are waited out: the request is sent again after GitHub's `Retry-After`, or a minute when it
  doesn't say, up to 3 times, each retry logged at `warn`. A wait over a minute, a 4th limit, or the call being
  cancelled fails the call with `Http`, saying GitHub rate limited the plugin.
- **An exhausted rate limit fails fast** with `Http`, saying when it resets. Until then, later requests fail the same
  way without reaching GitHub: waiting up to an hour inside a call helps no one.
- **User agent**: `doup-platform-github/<version>`. go-github's default `X-GitHub-Api-Version` is sent too.
- **The token** is only ever sent in the `Authorization` header of requests to `github_api_url`, never in a URL, & is
  never logged. Any text from GitHub that holds it, eg: an error echoing a header, has it replaced with `***` before the
  plugin reports it.
- **Logs**: each request is logged at debug through `host.log`, within the call it was made for (so with its trace
  context), with its `method`, `path`, `status`, `duration` & `rate_limit_remaining`. Never its headers or body.
- **Trust**: with the proxy on, the container trusts the proxy's CA through `SSL_CERT_FILE`. Without it, the `scratch`
  image has no CA roots, so the binary embeds Mozilla's (`golang.org/x/crypto/x509roots/fallback`).

## Building

```sh
pixi run -- task plugins:compile:plugin PLUGIN=platform/github  # bin/doup_platform_github-linux-{amd64,arm64}
pixi run -- task plugins:build:image PLUGIN=platform/github     # ghcr.io/brad-jones/doup-openspec/platform-github:0.0.0-dev
```

- Both are built with `CGO_ENABLED=0`, & `VERSION` (eg: `VERSION=1.2.3 task ...`) sets the version in the user agent &
  the image's tag. `task build` builds the binaries too.
- **Only linux, amd64 & arm64**: unlike most executables in this repo, the binary only ever runs in its image, as the
  proxy's does, so it isn't built for darwin or windows.
- The image is `FROM scratch` with nothing but the binary, run as `65534:65534`.

## Tests

- `cmd/*_test.go` (unit): config, markers, content checks & truncation, error mapping & masking, the transport (cache
  directives, the in-flight limit, the user agent, logs), the secondary rate limit retries, & folding comparisons, with
  small `httptest` handlers standing in for GitHub.
- `tests/e2e/` (e2e, as it runs a binary built from the source tree): `TestMain` builds the binary, & each test runs it
  with its env pointed at an in-memory fake of the GitHub endpoints it uses ([`fake_test.go`](tests/e2e/fake_test.go)),
  driving it over its stdio as the host does ([`harness_test.go`](tests/e2e/harness_test.go)). There is a test per
  scenario of the `platform-github/*` specs.
- `tests/e2e/image_test.go`: runs the image through [`doup_host`](../../../doup_host/), offline, to prove it starts,
  reads its env, speaks JSON-RPC & maps errors. It needs a docker daemon & the image, which `task test:e2e` builds
  first, & is skipped without them, unless `CI` is set. `DOUP_TEST_DOCKER=false` always skips it, as CI does on runners
  that can't run Linux containers
  ([ADR-0032](../../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)).

```sh
pixi run -- task test:e2e
```

### The live test

`tests/e2e/live_test.go` runs every method against a real repository, to check what the fake can only assume: GitHub's
matching-refs prefix rule, paging through a comparison's commits, its `404` for unrelated histories, the merged &
unmerged split, & that a maximal multi-byte body is accepted. It is skipped unless `DOUP_TEST_GITHUB_TOKEN` is set:

| Env var                    | What it is                                                                          |
| -------------------------- | ----------------------------------------------------------------------------------- |
| `DOUP_TEST_GITHUB_TOKEN`   | A token that can create, write to & delete repositories of its own user, see below. |
| `DOUP_TEST_GITHUB_API_URL` | Optional, the API of a GitHub Enterprise Server.                                    |

It needs nothing set up. It creates a private, throwaway repository of the token's user, `doup-live-test-<nanoseconds>`,
with two commits, makes its own branches with GitHub's Git Data API, opens & merges pull requests between them, &
deletes the repository when it ends, even when it fails. If the deletion itself fails, the test fails, naming the
repository to delete by hand.

The token needs:

- a **classic token**: the `repo` & `delete_repo` scopes. The test checks them before creating anything. gh's own token
  gets `delete_repo` with `gh auth refresh -h github.com -s delete_repo`;
- a **fine-grained token**: access to all of its user's repositories, with Administration, Contents & Pull requests read
  & write. GitHub doesn't report these, so they can't be checked up front.

```sh
DOUP_TEST_GITHUB_TOKEN=$(gh auth token) pixi run -- go test -run TestLive -v ./projects/doup_plugins/platform/github/tests/e2e
```

Run it before a release & after upgrading go-github.
