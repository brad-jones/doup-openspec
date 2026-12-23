# Tasks

## 1. The repo config's pull request limits

- [ ] 1.1 In `projects/doup_config/src/schemas/repo.schema.json`, add a `nonNegativeInteger` def (an integer `0` or
      more, or a string of digits) & an optional `pull_requests` object (`additionalProperties: false`) with `max_open`
      (default `10`) & `max_new_per_hour` (default `0`), each described, saying `0` turns it off. Verify with schema
      tests in `src/schema_test.go` or `src/repo_test.go`: `-1` fails at `/pull_requests/max_open`, an unknown key fails
      at `/pull_requests/max_hourly`, `"5"` & `0` are accepted.
- [ ] 1.2 In `projects/doup_config/src/repo.go`, add `PullRequests PullRequestLimits` (`json:"pull_requests,omitzero"`)
      to `DoupRepoConfigFile`, with `*int` limits filled in with their defaults by `hydrate` in the merged view only,
      `MaxOpen()` / `MaxNewPerHour()` accessors returning the default for a nil, & an `IsZero()`; re-export the type &
      the `DefaultMaxOpen` & `DefaultMaxNewPerHour` constants from `lib.go`. Verify with unit tests for the spec's "Pull
      request limits" scenarios: defaults filled in, one limit set, turned off (`0` kept), &
      `DOUP_REPO_PULL_REQUESTS__MAX_OPEN=5` applied to every repo; & a round trip: a config without `pull_requests`,
      loaded, changed & saved, still has no `pull_requests` & its literal view's limits are nil, while one with
      `max_open: 0` keeps it.
- [ ] 1.3 Document `pull_requests` in `projects/doup_config/README.md` beside the repo config's other settings, & verify
      `pixi run -- task lint` passes for the module.

## 2. The platform interface's `listNewPrs`

- [ ] 2.1 Add `listNewPrs` to `projects/doup_plugin/platform.openrpc.yaml` (params `headBranchPrefix` & `since`, an RFC
      3339 string; result `PullRequest[]`; the shared plugin errors; an example), document it in
      `projects/doup_plugin/README.md`, run `pixi run -- task plugin:generate`, & re-export `ListNewPrsParams` from
      `lib.go`. Verify the bindings regenerate with no further diff on a second run, & `projects/doup_plugin/tests`
      (documents, freshness & round trip, with a `listNewPrs` round trip added) pass.
- [ ] 2.2 In `projects/doup_host/src/calls.go`, add `PlatformContainer.ListNewPrs(ctx, prefix, since time.Time)`,
      sending `since` in UTC as `time.RFC3339`, with a unit test in `calls_test.go` of the method name & params sent.
      Implement `listNewPrs` in the e2e fixture plugin (`projects/doup_host/tests/e2e/fixture/main.go`) & list it among
      its methods. Verify with `pixi run -- task test:unit` for `doup_host` & `CGO_ENABLED=0 go build ./...` of the
      fixture.

## 3. The GitHub platform plugin lists new pull requests

- [ ] 3.1 In `projects/doup_plugins/platform/github/cmd/pulls.go`, implement `ListNewPrs`: parse `since` (an "invalid
      input" error when it isn't RFC 3339), list `state=all`, `sort=created`, `direction=desc`, a page at a time, keep
      pull requests from the repository's own branches under the prefix created at or after `since`, & stop at the first
      one created before it. Verify with unit tests in `pulls_test.go` for the spec's "List new pull requests" scenarios
      (stops after the first page, the hour spanning pages read up to the first older one, merged & closed returned,
      forks left out, exactly at `since` kept) & an invalid `since`.
- [ ] 3.2 Document `listNewPrs` in `projects/doup_plugins/platform/github/README.md`, & add it to the plugin's e2e live
      test beside `listOpenPrs` (`tests/e2e/live_test.go`). Verify `pixi run -- task plugins:compile:plugin
      PLUGIN=platform/github` builds, & the e2e test compiles (`go vet ./...` in `tests`).

## 4. doup counts this hour's pull requests & keeps new ones within the limits

- [ ] 4.1 Add `ListNewPrs` to `PlatformContainer` in `projects/doup_core/src/plugins.go` & to the core test fakes
      (`projects/doup_core/tests/fakes_test.go`, whose `ListNewPrs` returns every pull request under the prefix,
      whatever its state, ignoring `since`, as its pull requests have no creation time). Add `Limits` (the repo's two
      limits) & `NewThisHour` to `RepoState`, & in `observe.go` list the pull requests created since the start of the
      current UTC hour (with `doupgit.BranchPrefix`), concurrently with the other listings & within
      `concurrency.plugin_calls`, only when `max_new_per_hour` is above `0`. Write a minimal `PlatformContainer` fake in
      `src/` (none exists there; it can return no branches, so `inspectBranches` never needs the clone's identity).
      Verify with tests for the spec's "The hour's new pull requests are observed when an hourly limit is set"
      scenarios: a unit test in `src/` with the run's `now` set to 10:20 UTC checking the fake platform is asked for
      `since` 10:00Z & that its count reaches `RepoState`; no `listNewPrs` call when `max_new_per_hour` is `0` or for
      `doup rebase` ("Hourly limit off", "A rebase doesn't count"); & a failing `listNewPrs` failing the repo as an
      observe error with no action executed.
- [ ] 4.2 Add `SkipDeferred` to `SkipKind` in `reason.go`, with the limit it reached, its value & the count, rendered as
      the design's sentences naming `pull_requests.max_open` or `pull_requests.max_new_per_hour`. Verify with a unit
      test of each rendering, & re-export `SkipDeferred`, `DeferLimit`, `DeferMaxOpen` & `DeferMaxNewPerHour` from
      `projects/doup_core/lib.go` beside the other kinds.
- [ ] 4.3 In `reconcile.go`, after deciding the updates & the closes, count the room as the design says, order the
      would-be creates `next` before `latest` then by dependency, keep the first `room` as creates & defer the rest
      (their branches kept as used), before `linkPairs`. Verify with unit tests in `reconcile_test.go` for every
      scenario of the spec's "New pull requests are kept within the limits", "Updates go in a fixed order", "A deferred
      update waits for a later run" (including "Deferred after partial creates", "Over the limit reason", "Hourly
      reason" & "Both full") & "A new update gets a pull request" requirements, & that the existing tests still pass
      with the default limits.
- [ ] 4.4 Verify the pipeline end to end in `projects/doup_core/tests` with the fakes: a repo with `max_open: 1` & three
      updates creates one pull request & reports two skips with the deferred reason, & the run is successful (the spec's
      "Deferred updates" scenario); & a dry run reports the same plan.
- [ ] 4.5 Describe the limits & deferred updates in `projects/doup_core/README.md`'s "How a repo is updated" (its
      Observe step) & "Reconciliation" (its action table) sections, & the rebase section's "Observe is unchanged" (a
      rebase now skips the hour's listing), & verify `pixi run -- task lint` & `pixi run -- task test:unit` pass.

## 5. Integration

- [ ] 5.1 Run `pixi run -- task tidy`, `pixi run -- task lint`, `pixi run -- task test:unit`, `pixi run -- task
      test:integration` & `pixi run -- task build`, & verify each passes with no tidy diff.

## Workflow follow-up

- Sync the delta specs, archive the change & open the pull request (openspec-factory).
