# Tasks

## 1. Finding the repo & the pull request (`doup_core`)

- [x] 1.1 Add `StageFind` (`"find"`, "failed to find the pull request") between `StagePlugins` & `StageDiscover`, & the
      `NotAPullRequestURLError`, `NoRepoForPullRequestError`, `PullRequestNotFoundError` & `PullRequestUndecidedError`
      errors (each naming the URL with its password redacted), with unit tests for their messages & `errors.As`; verify
      with `pixi run -- task test:unit`
- [x] 1.2 Add the URL parse (`http`/`https` only), `samePullRequestURL` & the repo picker (`pickRepoForPullRequest`: bot
      repos by `doupgit.ParseRemoteLocation`, whole-segment case-sensitive path prefix, longest wins, ties to the first)
      in `src/rebase.go`, with unit tests in `src/rebase_test.go` covering every scenario of "The URL picks a repo of
      the bot config" & "URLs are compared without their decoration"; verify with `pixi run -- task test:unit`

## 2. Narrowing the pipeline (`doup_core`)

- [x] 2.1 Add `target` to `repoJob` & the find stage to `repo.run` only for a targeted job (listing open doup pull
      requests under `concurrency.plugin_calls`), so untargeted jobs emit no `StageEntered` for it; verify the existing
      `doup_core` unit & integration tests still pass unchanged
- [x] 2.2 Narrow lookup to the dependencies with an update on the target's branch, & reconcile to the actions on the
      target's branch; add unit tests that no action on another branch survives the filter & that the target's kept
      update has its pair link (`OtherPR`)
- [x] 2.3 Fail with `PullRequestNotFoundError` when the target's number isn't in observe's open pull requests, & never
      keep an `ActionCreatePr`; add unit tests for the no-longer-open failure & the dropped create
- [x] 2.4 Turn an `UpdatePairChanged` caused only by a filtered-out pair create (no recorded pair) back into
      `SkipUpToDate`, keep one whose recorded pair is stale, & fail with `PullRequestUndecidedError` when no action is
      left on the target & no dependency error explains it; add unit tests for the unopened pair (skipped), the stale
      pair (rebuilt), the undecided failure & the "dependency error already explains it" branch (no extra error)
- [x] 2.5 Add `Rebase(ctx, prURL, opts)` in `src/rebase.go` & re-export it, its errors & `StageFind` from `lib.go`, with
      a doc comment matching `UpdateLocal`'s style
- [x] 2.6 Add `tests/rebase_test.go` integration tests with the fake plugins for the `core/rebase` scenarios: found, not
      a doup pull request, already merged, one lookup, dependency removed, behind, up to date, someone else pushed,
      superseded, newer version, other work pending, pair kept linked, pair's other pull request no longer needed,
      closed while rebasing, lookup failed, plugin skipped, dry run & cleaned up, plus "pair's other update not yet
      opened". Serve each rebased remote over HTTP with the existing `remote.serveHTTP(user, pass)` (giving the bot repo
      that auth), as `file://` origins never match a URL, & have the fake platform build its pull request URLs from that
      origin's host & path (eg: from the platform's `with`), so the URLs it lists match the ones the tests rebase.
      Served remotes share `127.0.0.1/origin`, so a test with two repos relies on the first-in-config tie rule. Verify
      with `pixi run -- task test:integration`
- [x] 2.7 Document `Rebase` in `projects/doup_core/README.md`

## 3. The `doup rebase` command (`doup_cli`)

- [x] 3.1 Extract `update`'s shared run tail (progress, report, exit status) into a helper, add a `runRebase` field to
      `app` (default `doupcore.Rebase`) beside `runUpdate` & `runLocal`, & add `cmd/rebase.go` (`rebase PR_URL`, exactly
      one argument with its own usage error, `--dry-run`, its own no-repos message without `--local`), registered in
      `root.go`; verify `doup update`'s unit tests still pass
- [x] 3.2 Add `cmd/rebase_test.go` unit tests for the `cli/rebase` scenarios that need no plugin: no argument, two
      arguments, no bot config, URL of no repo, & that a run's report & exit status follow its repo (with the stubbed
      `runRebase` seam), that `--dry-run` reaches `Options.DryRun`, that `-q` writes no progress but still writes the
      report, & that a cancelled run still writes the report & exits non-zero; verify with `pixi run -- task test:unit`
- [x] 3.3 Document `doup rebase` (usage, flags, exit statuses, how the repo & pull request are found) in
      `projects/doup_cli/README.md`, & update its command count

## 4. The GitHub Action

- [x] 4.1 Add a test to `projects/doup_action/src/main.test.ts` (or `env.test.ts`) that `args: rebase <url>` runs doup
      with `rebase` & the URL & gives it the workflow's repo, & document running `doup rebase` in
      `projects/doup_action/README.md`; verify with the action's tests (`pixi run -- task test:unit`)

## 5. Integration checks

- [x] 5.1 Run `pixi run -- task lint` & `pixi run -- task test` (unit & integration) & fix what they find, &
      `CGO_ENABLED=0 go build ./...` in `doup_core` & `doup_cli`
- [x] 5.2 Run a built `doup rebase --dry-run` with `DOUP_BOT_REPOS__0__ORIGIN=https://github.com/acme/app.git` & the URL
      `https://github.com/acme/api/pull/1`, & check it fails saying no repo of the bot config has that pull request,
      with a non-zero exit status & no report
