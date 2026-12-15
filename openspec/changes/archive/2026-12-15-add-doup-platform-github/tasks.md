# Tasks

## 1. Decisions

- [x] 1.1 Use the `adr` skill to record **ADR-0026, "Talk to GitHub through its REST API with go-github"**, per design
      D2 & D13. It covers doup's Go code that talks to GitHub's API, not only this plugin. Its options are REST with
      go-github, REST with go-github & GraphQL with githubv4, GraphQL only, & hand-built requests. It records the
      request table, the revalidation & bounded concurrency mitigations, githubv4's opaque errors (first message only,
      no `type` or `path`), & the trigger for revisiting it: rate limits hit in real use. Add its row to
      `docs/decisions/README.md`. Verify `pixi run -- dprint check docs/decisions/*.md` passes & the index's title
      matches the ADR's.

## 2. The interface: closed without merging (`plugin-interface/platform`)

- [x] 2.1 In `projects/doup_plugin/platform.openrpc.yaml`, say in `listClosedPrs`'s summary & description that only pull
      requests closed without being merged are returned, per design D11. Run `pixi run -- task generate:doup_plugin`.
      Verify `gen/platform`'s doc comments changed, `pixi run -- task test:doup_openrpc` passes, &
      `projects/doup_plugin/tests` (freshness, documents & round trips) passes.

## 3. Module, config & test harness (`platform-github/config`)

- [x] 3.1 Create `projects/doup_platform_github` (`go mod init
      github.com/brad-jones/doup-openspec/projects/doup_platform_github`, with `cmd/` only) & its tests module
      `projects/doup_platform_github/tests` (requiring `doup_plugin`, `doup_jsonrpc` & `doup_host` through `replace`s,
      as `doup_host/tests` does), & register both with `go work use`, per design D1. `go get
      github.com/google/go-github/v93@v93.0.0`, `golang.org/x/sync` & `golang.org/x/crypto/x509roots/fallback` in the
      module, then run `pixi run -- task tidy`. Verify `go work edit -json` lists both & `task lint`'s tidy check
      passes.
- [x] 3.2 Add `cmd/config.go`, per design D3: read `GITHUB_REPOSITORY`, `GITHUB_TOKEN` & `GITHUB_API_URL`, check each
      rule, collect every problem (one cause per setting, never the token's value), & normalise the API URL (default
      `https://api.github.com`, trailing `/`). Verify unit tests cover each valid & invalid example of the spec, a
      placeholder token, two problems at once & that no cause holds the token.
- [x] 3.3 Add `cmd/main.go`, per design D3 & D9: load config, build the slog logger on `PlatformLogHandler` at debug,
      set `version` (default `0.0.0-dev`) & serve with `doupplugin.ServePlatform`. Every export checks the config first
      & fails with `InvalidConfig` when it is invalid. Exports not implemented yet fail with `Other`. Import
      `golang.org/x/crypto/x509roots/fallback`. Verify `CGO_ENABLED=0 go build ./cmd` passes in the module.
- [x] 3.4 In `tests/`, add the harness, per design D12: `TestMain` builds the binary (`CGO_ENABLED=0`) into a temp dir,
      a helper starts it with a given env & wires its stdio to `doupplugin.NewPlatformPeer` with imports answering
      `host.version` & capturing `host.log`, & `fake_test.go` starts an in-memory fake GitHub (`httptest`) serving the
      repository endpoint, recording every request & the peak in flight. Add tests through the binary for the failing
      `platform-github/config` scenarios: "Missing token", "Invalid repositories", "Blank token", "Invalid URL" & "Two
      problems". "Valid repository" & "Placeholder token" are covered by 3.2's unit tests, & "Minimal config" &
      "Enterprise Server" by 6.2, once the methods reach the fake. Verify they pass with `gotestsum -- -race ./...` in
      `tests/`.
- [x] 3.5 Write `projects/doup_platform_github/README.md`'s overview & settings section: what the plugin is, `use:
      github`, the three settings with a repo config example using `${secret:github_token}` &
      `${env:GITHUB_REPOSITORY}`, & how invalid config is reported. Verify `pixi run -- dprint check` passes.

## 4. Markers & content

- [x] 4.1 Add `cmd/markers.go`, per design D4: write both markers & read the first marker of each key. Verify unit tests
      cover a round trip, telling keys apart, a marker among other comments, the first marker winning (including an
      empty first one before a spoofed one), & bodies with no valid marker.
- [x] 4.2 Add `cmd/content.go`, per design D4: check the head branch, base branch, title, version & fingerprint
      (returning `InvalidInput` naming the field), build the marked body, & truncate bodies & comments to 65,536 runes
      with the note. Verify unit tests cover each check, a blank caller body, a long body keeping both markers, a body
      of multi-byte runes staying valid UTF-8 & within the limit, & a comment truncated the same way.

## 5. Talking to GitHub

- [x] 5.1 Add `cmd/client.go`, per design D2, D7 & D9: a `*github.Client` built with `WithURLs` (the configured base),
      `WithAuthToken`, `WithUserAgent("doup-platform-github/<version>")` & an `http.Client` whose transport wraps a
      clone of `http.DefaultTransport`. The wrapper limits requests in flight to 4 process-wide (released when the body
      closes), adds `Cache-Control: no-cache` to every `GET`, & logs each request at debug with its ctx (`method`,
      `path`, `status`, `duration`, `x-ratelimit-remaining`). Verify unit tests against `httptest` cover the base URL
      with & without a trailing `/`, no-cache on `GET` only, the user agent, the bearer token in `Authorization` only,
      at most 4 in flight under `-race`, & a log record's fields with no header or token.
- [x] 5.2 Add `cmd/errors.go`, per design D8: map config & check failures, `*github.ErrorResponse` (`404`, `422`,
      others), decode errors, rate limits & network errors onto the plugin error kinds with `doupplugin.NewError`, &
      mask the token in every cause. Verify unit tests cover each row of D8's table & a token echoed in GitHub's
      message.
- [x] 5.3 Add the secondary rate limit retry loop, per design D7: up to 3 retries after `RetryAfter`, or 60 s when
      absent, failing at once when the wait is over 60 s, a 4th limit or the ctx ending, each retry logged at `warn`. A
      primary `*github.RateLimitError` fails at once with the reset time. Verify unit tests with an injectable clock
      cover a retry that succeeds, a wait too long, a 4th limit, a cancelled wait & a primary limit.

## 6. Pull requests (`platform-github/pull-requests`, `plugin-interface/platform`)

- [x] 6.1 Add `cmd/pulls.go`, per design D5: `createPr`, `updatePr`, `closePr` (comment first, blank comments skipped),
      `listOpenPrs` (every page, forks left out) & `listClosedPrs` (unique branches, `head=<owner>:<branch>`, every
      page, unmerged only, exact head branch, same repository, fan-out limited to 4, order kept, `[]` without a request
      when empty). Every array result is non-nil. Verify unit tests cover building a `PullRequest` from GitHub's answer,
      the fork rule (including a null `head.repo`), the unmerged filter & result order.
- [x] 6.2 Extend the fake GitHub with pull requests (list with `state`, `head` & pages, create, edit, issue comments), a
      lockable conversation & injectable statuses. Add tests through the binary for every
      `platform-github/pull-requests` scenario, `platform-github/config`'s "Minimal config" (its default URL checked by
      3.2's unit tests) & "Enterprise Server" (the fake serving under `/api/v3/`), & `plugin-interface/platform`'s
      "Exact branches" & "Merged pull request". Verify they pass with `-race`.
- [x] 6.3 Document the pull request methods in the README: the markers & why, truncation, forks, the unmerged rule & the
      error kinds. Verify `pixi run -- dprint check` passes.

## 7. Behaviour towards GitHub, end to end (`platform-github/requests`)

- [x] 7.1 Extend the fake GitHub to answer with secondary rate limits (`Retry-After`), an exhausted primary limit
      (`X-RateLimit-Remaining: 0` & a reset) & a message echoing the token. Add tests through the binary for every
      `platform-github/requests` scenario. "Pull request opened since the last listing" checks every `GET` carries
      `Cache-Control: no-cache`, with a comment pointing at `doup_proxy`'s "no-cache" cache test for the proxy's side.
      "Retried" uses a 1 s `Retry-After` to keep the test fast. Verify they pass with `-race`.
- [x] 7.2 Document the plugin's behaviour towards GitHub in the README: fresh reads & the free `304`s through the proxy,
      at most 4 requests in flight, both kinds of rate limit, the user agent, & the token never leaving the
      `Authorization` header. Verify `pixi run -- dprint check` passes.

## 8. Branch inspection (`platform-github/branches`)

- [x] 8.1 Add `cmd/branches.go`, per design D6: the default branch, its tip (`404`/`409` → `NotFound`), the matching
      refs filtered by prefix again, & a compare by commit IDs per branch (fan-out limited to 4, `per_page=100`, every
      page until `total_commits`), folded into `behind` & sorted, deduplicated authors, or null on a compare `404`, a
      commit with no author email, or fewer commits than counted. Verify unit tests cover folding (two authors over
      several pages, no commits, `behind`, each null rule) & the prefix filter.
- [x] 8.2 Extend the fake GitHub with the repository's default branch, refs, matching refs & canned comparisons (paged,
      `404` for unrelated histories, a ref that moves mid-inspection, an empty repository answering `409`). Add tests
      for every `platform-github/branches` scenario through the binary. Verify they pass with `-race`.
- [x] 8.3 Document `inspectBranches` in the README: what it returns, comparing by commit IDs, & when a comparison is
      null & why that keeps branches safe. Verify `pixi run -- dprint check` passes.

## 9. Image & build tasks

- [x] 9.1 Add the `Dockerfile` & `Dockerfile.dockerignore`, & the `build:doup_platform_github` (linux amd64 & arm64,
      `CGO_ENABLED=0`, `-trimpath`, `-X main.version`, depends on `generate:doup_plugin`) &
      `build:doup_platform_github:image` (tag `ghcr.io/brad-jones/doup-openspec/platform-github:<VERSION>`) tasks, per
      design D10. Register the build task in `build`, & add the image step to `test:integration` behind `docker info`.
      Verify `pixi run -- task build` produces both binaries in `projects/doup_platform_github/bin/` & `pixi run -- task
      build:doup_platform_github:image` builds the image.
- [x] 9.2 Add `tests/image_test.go`, per design D12: through `doup_host`, with a hand-built `PluginSpec` for the local
      image & `network: false`, a valid config's `listOpenPrs` fails with `Http` & an invalid config's with
      `InvalidConfig`. Skipped without a daemon, unless `CI` is set. Verify it passes against the daemon.
- [x] 9.3 Document building, the image, its two platforms & why, & the tests in the README. Verify `pixi run -- dprint
      check` passes.

## 10. Live test

- [x] 10.1 Add `tests/live_test.go`, per design D12: skipped unless `DOUP_TEST_GITHUB_TOKEN` is set. It creates a
      private, throwaway repository of the token's user (checking a classic token's scopes first), creates its own
      branches with go-github's Git Data API (a normal one, one behind, an orphan, & one merged into a throwaway base),
      runs every export through the binary, checks the matching-refs prefix rule, compare paging, unrelated histories,
      the unmerged split & a maximal multi-byte body, & deletes the repository even on failure. Document how to run it,
      the token it needs, & to run it before a release & after a go-github upgrade, in the README. Verify it is skipped
      without the token, & passes, leaving no repository behind, when it is set.

## 11. Verification

- [x] 11.1 Run `pixi run -- task lint` (tidy check, golangci-lint & dprint over every module) & `pixi run -- task test`.
      Verify both pass.
- [x] 11.2 Run `CGO_ENABLED=0 go build ./...` in `projects/doup_platform_github` & `projects/doup_plugin`. Verify both
      succeed.
- [x] 11.3 Run `pixi run -- openspec validate add-doup-platform-github --strict`, & check every scenario of the delta
      specs is named in, or commented on, a test. Verify validation passes.

## Workflow follow-up

- Archive the change once implemented & reviewed, after checking ADR-0026 is recorded & the ADR index is current.
