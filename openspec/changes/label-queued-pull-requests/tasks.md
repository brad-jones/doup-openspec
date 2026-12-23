# Tasks

## 1. The rule & the tick's reconciliation

- [ ] 1.1 Add `queuedLabel` (`queued`, its colour & description) & `wantsLabel(pr, repo, config)` to
      `scripts/merge-queue.ts`: queued (`isQueued`), not the release PR & from this repository. Unit test it in
      `scripts/merge-queue.test.ts` for a queued PR that is ready, one waiting (draft, unapproved), one with auto-merge
      by a login that isn't allowed, one without auto-merge, the release PR & a fork, & verify with `pixi run -- bun
      test scripts/merge-queue.test.ts`
- [ ] 1.2 Add `labelled: number[]` (the PRs carrying the label, open or closed) to `Snapshot`, & `label` & `unlabel`
      actions to `Action`. In `decide`, after every other action, emit `label` for each open PR into `master` that
      `wantsLabel` & isn't labelled, & `unlabel` for each labelled PR that isn't wanted, treating a PR whose auto-merge
      the same decision turns off as unqueued. Default `labelled` to `[]` in the tests' `snap` helper, & give the
      existing test "isn't rewritten when nothing changed" the labels its PR already has. Verify with unit tests for: a
      newly queued PR, a waiting queued PR, an unqueued PR, a PR failing in the queue in `report`, a release timeout, a
      merged lane PR, a closed PR & a PR retargeted away from `master` (each labelled but absent from `prs`), a label
      added by hand to a PR without auto-merge, a label removed by hand from a queued PR, & that label actions come
      after every other action, & that the whole of `pixi run -- bun test scripts/merge-queue.test.ts` passes
- [ ] 1.3 Make `describeAction` describe the new actions, & verify with a unit test of their descriptions

## 2. Talking to GitHub

- [ ] 2.1 In `gather`, read `labelled` with one paged list of the repository's issues with the label, `state: all`,
      keeping only pull requests. In `apply`, carry out `label` (creating the label first if it's missing, ignoring
      "already exists") & `unlabel`, catching & logging any error so a label failure never fails a tick. Verify with
      `pixi run -- bun scripts/merge-queue.ts plan --dry-run` against the repository, which prints the label actions it
      would take & changes nothing
- [ ] 2.2 Add a `label` subcommand (`--pr`): read that one PR (state, base, head repository & branch, auto-merge,
      labels) & the config, & add or remove the label with a pure `decideLabel` function (open & into the default
      branch, then `wantsLabel`), carrying the action out through `apply` so the label is created before it is added &
      errors are logged. Unit test `decideLabel` for an open queued PR, an open unqueued PR, an open queued PR into
      another branch, a merged PR & a closed PR, each with & without the label. Add the `queue:label` task (`PR_NUMBER`,
      `DRY_RUN`) to `taskfiles/queue.yaml`. Verify with the unit tests & `pixi run -- task queue:label PR_NUMBER=<an
      open PR> DRY_RUN=true`

## 3. The events workflow

- [ ] 3.1 Add a `label` job to `.github/workflows/merge-queue-events.yaml`, on `pull_request_target`'s
      `auto_merge_enabled`, `auto_merge_disabled` & `closed`, in its own `merge-queue-label-<pr>` concurrency group with
      `cancel-in-progress: true`. It checks out only the default branch, mints the App's token with `issues: write` &
      `pull-requests: write`, & runs `task queue:label PR_NUMBER=...`, as `unqueue` does. Update the header comment. Add
      no trigger. Verify with `pixi run -- task lint` (which lints the workflows) & by reading the `if:` conditions
      against the three event types

## 4. Docs

- [ ] 4.1 Document the `queued` label in `docs/merge-queue.md`: who carries it, that it is cosmetic & output only, when
      it is added & removed, & that the `label` job mints the App's token too (in "The `brad-jones[bot]` App"). Correct
      "There is no label" in "How it works" to say that being queued isn't a label, though a label shows it. Verify with
      `pixi run -- dprint check docs/merge-queue.md`

## 5. Checks

- [ ] 5.1 Run `pixi run -- task lint` & `pixi run -- task test:unit` (which runs `bun test ./scripts/`) & verify both
      pass

## Workflow follow-up

- After merge, enable auto-merge on a PR & check it gets the `queued` label within about a minute, & loses it once it
  merges.
