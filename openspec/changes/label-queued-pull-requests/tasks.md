# Tasks

## 1. The rule & the tick's reconciliation

- [x] 1.1 Add `willMergeLabel` (`will-merge`, its colour & description) & `wantsLabel(pr, repo, config)` to
      `scripts/merge-queue.ts`: queued, not the release PR, from this repository, not a draft, approved, no unresolved
      threads, not conflicting, & checks `SUCCESS` or `PENDING`. Unit test it in `scripts/merge-queue.test.ts` for a
      ready PR, checks running, an `UNKNOWN` mergeable, & each reason it is false: no auto-merge, auto-merge by a login
      that isn't allowed, the release PR, a fork, a draft, not approved, an unresolved thread, a conflict, & checks
      missing, failed, cancelled, timed out, failed to start (`STARTUP_FAILURE`) & waiting for approval to run
      (`ACTION_REQUIRED`). Verify with `pixi run -- bun test scripts/merge-queue.test.ts`
- [x] 1.2 Add `labelled: number[] | null` (the PRs carrying the label, open or closed, or `null` when it couldn't be
      read) to `Snapshot`, & `label` & `unlabel` actions to `Action`. In `decide`, after every other action, emit
      `label` for each open PR that `wantsLabel` & isn't labelled, & `unlabel` for each labelled PR that isn't wanted,
      treating a PR whose auto-merge the same decision turns off as not queued. Default `labelled` to `[]` in the tests'
      `snap` helper, & give the existing test "isn't rewritten when nothing changed" the labels its PR already has.
      Verify with unit tests for: a newly qualifying PR, a labelled PR that stops qualifying (eg: a new thread on a
      passed lane PR), an unqueued PR, a PR failing in the queue in `report`, a release timeout, a merged lane PR, a
      closed PR & a PR retargeted away from `master` (each labelled but absent from `prs`), a label added by hand to a
      PR without auto-merge, a label removed by hand from a qualifying PR, & that label actions come after every other
      action, & that a `null` `labelled` gives no label actions & otherwise the same actions, & that the whole of `pixi
      run -- bun test scripts/merge-queue.test.ts` passes
- [x] 1.3 Make `describeAction` describe the new actions, & verify with a unit test of their descriptions

## 2. Talking to GitHub

- [x] 2.1 In `gather`, read `labelled` with one paged list of the repository's issues with the label, `state: all`,
      keeping only pull requests, catching & logging a failure as `null`. In `apply`, carry out `label` (creating the
      label with its colour & description before the first one, ignoring "already exists") & `unlabel`, catching &
      logging any error so a label failure never fails a tick. Unit test `apply` with a stub client typed as
      `Parameters<typeof apply>[0]` (an `app` with stub label calls, `dryRun: false`) whose create, add & remove label
      calls reject, & verify the error is logged & the actions after it still run. Verify too with `pixi run -- task
      queue:plan DRY_RUN=true` against the repository, which prints the label actions it would take & changes nothing
- [x] 2.2 Add a `labels` subcommand: gather a `plan` snapshot, run `decide`, & apply only its `label` & `unlabel`
      actions through `apply`. Unit test the filtering as a pure function (eg: `labelActions(decision)`) on a decision
      that also holds a test, statuses, a noticeboard & a disable. Add the `queue:labels` task (`DRY_RUN`) to
      `taskfiles/queue.yaml`. Verify with the unit tests & `pixi run -- task queue:labels DRY_RUN=true`, which prints
      only label actions

## 3. The events workflow

- [x] 3.1 Add a `labels` job to `.github/workflows/merge-queue-events.yaml`, with the same `if:` as `wake`, in its own
      `merge-queue-labels` concurrency group with `cancel-in-progress: false`. It checks out only the default branch,
      sets `timeout-minutes: 10`, mints the App's token with `contents: read`, `issues: write`, `pull-requests: write` &
      `statuses: read` (no `checks`), gives its own token `actions: read` & `contents: read`, & runs `task
      queue:labels`, as `unqueue` runs its task. Update the header comment. Add no trigger. Verify with `pixi run --
      task lint` (which lints the workflows) & by reading the `if:` against `wake`'s

## 4. Docs

- [x] 4.1 Document the `will-merge` label in `docs/merge-queue.md`: what it means (on its way to merging with nobody
      acting), who carries it & who doesn't, that it is cosmetic & output only, when it follows within about a minute &
      when only at the next tick, & that the `labels` job mints the App's token too (in "The `brad-jones[bot]` App",
      whose Issues & Pull requests reasons also name the label). Correct "There is no label" in "How it works" to say
      that being queued isn't a label, & that the `will-merge` label only marks queued PRs that will merge with nobody
      acting. In "Break glass", "Turn the queue off" also deletes the `will-merge` label, so no stale label says a PR
      will merge. Verify with `pixi run -- dprint check docs/merge-queue.md`

## 5. Checks

- [x] 5.1 Run `pixi run -- task lint` & `pixi run -- task test:unit` (which runs `bun test ./scripts/`) & verify both
      pass

## Workflow follow-up

- After merge, enable auto-merge on an approved PR & check it gets the `will-merge` label within about a minute, & loses
  it once it merges.
