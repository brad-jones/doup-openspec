# Tasks

## 1. The queue decides which doup pull requests to rebuild

- [x] 1.1 In `scripts/merge-queue.ts`, add `author` (a REST login) to `PullRequest`, read as `author { __typename login
      }` in `prsQuery` & mapped through `restLogin`; `rebases: { pr, head, base, at }[]` (default `[]`) to
      `stateSchema`; `updateBusy: boolean` to `Snapshot`; & a `rebase` action (`prs`, `reason`) with its
      `describeAction` line. Add a pure `isDoupPr(pr, repo, appLogin)` (from this repo, `headRef` starting `doup/`,
      author the App, & false when `appLogin` is empty). The snapshot needs the App's login, so add `appLogin` to
      `Snapshot`, set by `gather` from `ctx.appLogin`. Verify with `pixi run -- bun test scripts/` (existing tests
      updated for the new fields) & `pixi run -- task lint`.
- [x] 1.2 In `decide`, work out the PRs due a rebuild (queued, not the release PR, `isDoupPr`, `CONFLICTING`, & not
      among the PRs this decision turns auto-merge off for), which of them were already asked for (`state.rebases` has
      the PR with its head & `master`'s sha), push one `rebase` action listing those due & not asked when `updateBusy`
      is false (after the statuses & cancels, before the labels), & save `rebases` pruned to open PRs at their current
      head on the current `master`, plus the new asks. Do it in both `plan` & `report` modes. Verify with unit tests for
      the spec's "A queued doup pull request that conflicts is rebuilt", "A rebuild never runs alongside a dependency
      update" & "A rebuild is asked for once per head & master" scenarios: rebuilt after the PR ahead merged; two at
      once in one action; not a doup branch; a doup branch opened by `brad-jones`; not queued; a fork's `doup/` branch;
      the release PR; a doup PR `report` fails because its rebase conflicted (failed & unqueued, not rebuilt); an empty
      `appLogin`; busy -> no action & nothing recorded; an ask younger than `rebaseStartMinutes` for one PR blocks a new
      `rebase` action for another; asked & idle -> no action; master moved after a failed ask -> asked again; stale
      entries pruned.
- [x] 1.3 In step 4 of `decide`, keep the design's order (release PR, `decided`, lane, rebuilding, `waitingFor`) & give
      a PR due a rebuild that isn't asked for yet, or whose ask is recorded while `updateBusy` is true or was made less
      than `rebaseStartMinutes` (2) ago, the status `pending: conflicts with <branch>, doup is rebuilding it`, linking
      to the noticeboard; a recorded ask while idle keeps `conflicts with <branch>, rebase`. The noticeboard's queue
      table shows the same. Leave `wantsLabel` as it is (a conflict has no label). Verify with unit tests for the spec's
      "Every open pull request shows where it stands" scenarios ("Conflicted & queued", "Rebuild started", "Rebuild
      waiting for a dependency update"), "The rebuild fails", & the label scenarios "doup pull request conflicts with
      master" & "Rebuilt by doup" (a rebuilt, queued, approved PR with passing checks is labelled).
- [x] 1.4 In `gather`, read `update.yaml`'s newest runs (`listWorkflowRuns`, `per_page: 20`) with the run's own token &
      set `updateBusy` when any is `queued`, `in_progress`, `waiting`, `requested` or `pending`, or when the read fails
      (logged). In `apply`, carry out `rebase` as `gh workflow run update.yaml --repo <repo> --ref <default branch> -f
      pull-requests=<JSON>` with the run's own token, logging a failure rather than failing the tick. Verify with a unit
      test of `apply` in dry run (it logs & calls nothing) & of `describeAction`, & with `pixi run -- task queue:plan
      DRY_RUN=true` against this repo: it finishes, & prints any `rebase` it would dispatch.

## 2. doup's own pushes keep its pull requests queued

- [x] 2.1 Give `decideUnqueue` the pusher & the PR's `headRef`, `headRepository` & `author`, & the repo & App login.
      When the pusher is the App & `isDoupPr` holds, it doesn't turn auto-merge off, but still cancels a running queue
      test of the PR & dispatches a tick. In `unqueue`, read `headRefName`, `headRepository { nameWithOwner }` & `author
      { __typename login }`, & take a `--pusher` flag (required). Verify with unit tests for the spec's "Pushing to a
      queued pull request unqueues it" scenarios: doup rebuilds its PR while tested (cancel & dispatch, no disable);
      someone else pushes to a doup PR; the App pushes to a doup branch someone else opened; the App pushes to a
      non-doup PR it opened; & the existing tests.
- [x] 2.2 In `taskfiles/queue.yaml`, make `unqueue` require `PUSHER` & pass `--pusher "{{.PUSHER}}"`, & say so in its
      summary. In `.github/workflows/merge-queue-events.yaml`'s `unqueue` job, pass `PUSHER: ${{
      github.event.sender.login }}` through `env`, & update the header comment & the comment on the App token step
      ("Turning auto-merge off is what keeps a human in the loop…"): a push unqueues a PR unless it is doup's own, whose
      new head the `approve` job may approve & auto-merge may merge with no person seeing it (ADR-0062). Verify with
      `pixi run -- task lint` (actionlint & arbitre) & `pixi run -- task --summary queue:unqueue`.

## 3. `update.yaml` rebuilds the pull requests it is given

- [x] 3.1 Add the `pull-requests` `workflow_dispatch` input (string, default empty, described as a JSON array of PR
      numbers to rebuild with `doup rebase`), a `run-name` that says `Rebase #<n> …` when it is set, an `if` on the
      `update` job so it only runs without it, & the `rebase` job of the design (matrix over
      `fromJSON(inputs.pull-requests || '[0]')`, `fail-fast: false`, `max-parallel: 3`, `timeout-minutes: 60` as
      `update` has, a step that checks the number is a positive integer, the same App token step as `update`, & the same
      pinned action with `args: rebase <url>` & `version: 0.2.0`, with the comment to drop it at the next bump). Update
      the header & the concurrency comment (the queue only dispatches when no run is going or waiting). Verify with
      `pixi run -- task lint` (actionlint & arbitre).

## 4. Docs & ADRs

- [x] 4.1 Update `docs/merge-queue.md`: a "doup's pull requests" section (what is rebuilt, when, the shared group, one
      ask per head & `master`, doup 0.2.0); the "A push to a queued PR" bullet with the doup exception; the status
      table's `conflicts with master, doup is rebuilding it` row; & the App section (the `rebase` job mints the same
      token as `update`, & `merge-queue.yaml` dispatches `update.yaml`); & in Break glass, how to stop a rebuild for one
      PR (turn its auto-merge off) & all of them (disable the Update Dependencies workflow). In `docs/releasing.md`'s
      step that bumps the action's pin, say to bump both of `update.yaml`'s `uses:` & drop the `rebase` job's `version`
      input. Verify with `pixi run -- task lint:docs`.
- [x] 4.2 ADR-0062 (accepted), its row in `docs/decisions/README.md` & the pointer in ADR-0057's More Information were
      written with the plan. Check, with the `adr` skill if anything needs changing, that ADR-0062's shape &
      Confirmation match what was built (the tests it names exist, & `update.yaml`'s `rebase` job is in the `update`
      group). Verify with `pixi run -- dprint check`.

## 5. Checks

- [x] 5.1 Run `pixi run -- task lint` & `pixi run -- bun test scripts/`, & confirm both pass.

## Workflow follow-up

- Merge #108 before this change.
- As soon as v0.2.0 (with #108) is released, bump `update.yaml`'s two `uses:` to it & drop the `rebase` job's `version`
  input, so the two jobs run the same doup.
- Confirm on a real burst: a queued doup PR that conflicts after another PR merges is rebuilt, stays queued, & merges
  through the queue.
