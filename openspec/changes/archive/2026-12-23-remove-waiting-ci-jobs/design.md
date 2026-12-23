# Design

## Context

See proposal.md for why. Today:

- **`pr-gate.yaml`** runs one job per pull request event. It runs `lendable/sloth`, which polls every check run on the
  head every 10 seconds for up to 60 minutes, & passes once they have all passed (ignoring `merge-queue-wake`,
  `merge-queue-unqueue` & `copilot-pull-request-reviewer`). The `Default` ruleset (30180801) already requires only the
  App's `queue` status (integration `6305893`): `pr-gate` was removed from it by hand on 2026-12-23. Merges are still
  gated on `pr-gate` because `master`'s queue only tests a PR whose `pr-gate` check run passed.
- **`pr-checks.yaml`** runs `needs-to-run`, then `ci` (`checks.yaml`'s fast tier) & `conflict-watch` side by side, then
  `review` (whose first step is the `conflict-gate`: it waits up to 5 minutes for a settled `mergeable` & cancels the
  run on a conflict), then `approve` (`auto-approve.ts`, which reads `mergeable` again before approving).
  `conflict-watch` (`scripts/pr-mergeable.ts watch`) polls `mergeable` & the run's own jobs every 30 seconds until every
  other job has finished, for up to 150 minutes, & cancels the run on a conflict. No job needs it. `approve` also waits,
  for up to 15 minutes (`max-wait`), for Copilot's & Codex's reviews, & gives up on a reviewer that never starts.
- **One push can start two "Pull Request Checks" runs on the same head.** GitHub sometimes sends `synchronize` twice for
  one force push. The concurrency group then cancels one of them, but not always the older: on 2026-12-23, #75's head
  `390bb650` had run `51273492563` succeed & the higher numbered `51273492977` cancelled 3 seconds after it was created,
  & #81 (`f88bdb7d`) the same.
- **`merge-queue.yaml`** runs a tick on every push to `master`, every 15 minutes & on dispatch, in one concurrency group
  that is held for the whole tick, test included (never overlapping, at most one waiting). `plan` gathers a snapshot
  (every open PR with its `pr-gate` conclusion from the head's check rollup, read with the App token, & its `mergeable`,
  approval, threads & `queue` status) & the pure `decide(snapshot)` returns actions, one of which is already
  `cancel-run` (used by `unqueue`, run with the default token). Every action is already written to the step summary
  (`summarise`). `UNKNOWN` mergeables of queued PRs are settled for up to 30 seconds each, one PR after another.
- The App's token is minted with checks, contents, issues, pull requests & statuses permissions, & no actions
  permission. The default token in `plan` & `report` has `actions: write`.
- **`merge-queue-events.yaml`** dispatches a tick on PR events & on `workflow_run` of "Pull Request Gate" completing,
  because `approve` approves with the default token, which starts no workflow, & `pr-gate` only finishes after it. Its
  Actions policy allows its two triggers, `pull_request_target` & `workflow_run`, not particular source workflows.
- A `pull_request` run reads its workflow files from the PR's merge commit with `master`. Once this change is on
  `master`, a new run (after a push, a rebase, or closing & reopening the PR) has no `pr-gate` & no `conflict-watch`,
  even for a PR branched earlier. A re-run reuses its original merge commit, & so its old workflow files.
- The repository's runs share a limit of 20 jobs at once.

## Goals / Non-Goals

**Goals:**

- No job holds a runner only to wait for this repository's own jobs or checks
  ([ADR-0060](../../../docs/decisions/0060-never-hold-a-ci-runner-to-wait-for-our-own-jobs-and-wait-in-the-merge-queues-ticks-instead.md)).
- The merge queue gates exactly what it did before: approved, threads resolved, the PR's own checks passed on its head,
  no conflict, & the full checks on the latest `master`.
- A PR whose run is still going stops being checked & reviewed soon after `master` moves under it & it conflicts.
- The API calls made by the default token drop, as nothing polls for the length of a run.
- The App's installation permissions don't change.

**Non-Goals:**

- Moving `approve`'s wait for the AI reviewers out of a job. It is a bounded wait for outside reviewers, which ADR-0060
  allows.
- Raising the job limit, or limiting how many PR runs start at once (eg: a concurrency group across PRs).
- Changing how `review`'s gate or `approve`'s last check work. They stay as they are.
- Rerunning or rebasing PRs that conflict. The author (or `watch-pr`) rebases.
- Making the queue's ticks run while a queue test is running (see Risks).
- A fallback for the queue being turned off. Its break-glass section in `docs/merge-queue.md` is left as it is.

## Decisions

```mermaid
flowchart LR
    P["push to a PR"] --> R["Pull Request Checks: needs-to-run → ci → review (gate) → approve"]
    R -- "completed (workflow_run)" --> W["merge-queue-wake → dispatch a tick"]
    M["push to master"] --> T["tick: plan"]
    W --> T
    S["every 15 min"] --> T
    T -- "PR's runs passed, approved, mergeable, queued" --> Q["test → report → queue: success"]
    T -- "PR has a run still going & PR CONFLICTING" --> C["queue: conflicts with master, rebase, then cancel the run"]
```

### The queue reads the PR's own runs, with the default token

`gather` lists the "Pull Request Checks" runs once per tick, with the run's own token: `GET
/repos/{owner}/{repo}/actions/workflows/pr-checks.yaml/runs?event=pull_request&per_page=100` (newest first). Each open
PR gets the runs whose `head_sha` is its head. A PR with none on that page (its runs are older than the 100 newest) gets
one more call, the same endpoint with `head_sha=<its head>`, so a quiet PR is never mistaken for one without checks.

A pure `checksState(runs)` turns a head's runs into the PR's `checks: { state, runIds }`:

- `MISSING` when there are none (eg: the run hasn't been created yet).
- `PENDING` when any run is not `completed` (queued, waiting, requested, pending or in progress). `runIds` lists every
  such run: they are what a conflict cancels.
- Otherwise the conclusion of the run that finished last (the latest `updated_at`), eg: `SUCCESS`.

This handles both ways a head gets several runs. When one push starts two runs & one is cancelled at once, the other is
still going (`PENDING`) & then finishes last, so its result counts, whichever has the higher id (#75 & #81). A re-run
reuses its run, whose `updated_at` moves to when the re-run finished, so the re-run's result counts.

`waitingFor` describes the state:

| `checks.state`                                    | Description                                                 |
| ------------------------------------------------- | ----------------------------------------------------------- |
| `SUCCESS`                                         | (passed, the PR may be ready)                               |
| `MISSING`, `PENDING`                              | `waiting for checks`                                        |
| `FAILURE`                                         | `waiting: checks failed`                                    |
| `CANCELLED`                                       | `waiting: checks cancelled`                                 |
| `TIMED_OUT`                                       | `waiting: checks timed out`                                 |
| `STARTUP_FAILURE`                                 | `waiting: checks failed to start`                           |
| `ACTION_REQUIRED`                                 | `waiting: checks need approval`                             |
| `NEUTRAL`, `SKIPPED`, `STALE` or anything unknown | `waiting: checks <state, lowercase, underscores as spaces>` |

Only `SUCCESS` passes. A run's conclusion is what sloth reduced to anyway: every check run a PR waits for is a job of
"Pull Request Checks" (`ci / *`, `review`, `approve`), & sloth ignored the rest. A failed `ci` fails the run, & so does
a failed `review` (eg: a reviewer out of credits), as both failed `pr-gate`. A draft's run skips everything, but drafts
never get as far as the checks in `waitingFor`. The release PR's run skips every job after `needs-to-run`, but the
release PR never reaches `waitingFor`: its status comes from whether it was built from the current `master`.

- _Alternative: the run with the highest id._ Rejected: wrong for #75 & #81 above, where the cancelled run had the
  higher id. Those PRs would show `waiting: checks cancelled` forever, & while the real run was going it would never
  read as `PENDING`, so a conflict would never cancel it.
- _Alternative: `Commit.checkSuites` in the tick's existing GraphQL query, with the App token._ No extra request, but a
  check suite's `workflowRun` needs the App to have Actions: read, which it doesn't, & a local dry run (which falls back
  to the user's own token) couldn't show the problem before merge. It also returns the oldest suites first, & heads
  already carry up to a dozen suites from other apps & from Merge Queue Events.
- _Alternative: keep `pr-gate` but end it quickly._ It must still wait for the checks to finish to mean anything, so it
  holds a runner by definition.
- _Alternative: the queue computes sloth's rule itself (every check run on the head, minus a list)._ Works, but keeps an
  ignore list to maintain. The workflow's conclusion is GitHub's own reduction of exactly the jobs we care about.

### `queue` is the only required check

This is already so (see Context). The App only posts `success` after `decide` saw approval, no open threads, the PR's
checks passed & no conflict, & after the full tier passed on the latest `master`, which is a superset of the fast tier
`pr-checks` ran. The `pull_request` rule (approval, last push approved, threads resolved) is unchanged & still enforced
by GitHub. This change only stops the queue depending on `pr-gate`.

### The queue wakes when "Pull Request Checks" completes

`merge-queue-events.yaml`'s `workflow_run.workflows` becomes `["Pull Request Checks"]`. `approve` is that run's last
job, so the run completing is the moment a PR may have become approved, exactly the signal "Pull Request Gate" gave, one
sloth poll sooner. The Actions policy allows `workflow_run` for this workflow whatever its source, so it needs no
change. Runs cancelled by a push (the concurrency group) or by the queue also wake a tick, which finds nothing new &
does nothing. Ticks collapse, so a burst costs one or two.

### A tick cancels the runs of a PR that now conflicts

`decide` gains a step, in every mode. For each open PR other than the release PR whose `checks.state` is `PENDING` &
whose `mergeable` is `CONFLICTING`, it pushes a `cancel-run` action for each of its `runIds`, with the reason `#<n>
conflicts with master`. These come after the PR's `status` action, so the conflict status is posted before its checks
show as cancelled. The existing `cancel-run` executor (the run's own token, `actions: write`, which `plan` & `report`
already have) does it, & the existing step summary lists it. Only "Pull Request Checks" runs are ever cancelled this
way: a PR being tested in the lane keeps its queue test, which its own rebase conflict fails.

- **Why the tick.** A conflict can only appear in a running PR's run when `master` moves (a push to the PR starts a new
  run, & GitHub starts no run for a PR that already conflicts). Every push to `master` starts a tick, & the scheduled
  tick catches anything missed. So nothing has to watch for the length of a run.
- **Never on `UNKNOWN`.** Right after `master` moves, GitHub reports `UNKNOWN` until it has recomputed. `gather` now
  settles `mergeable` (5 second polls, 30 second limit, as today) for every PR that is queued **or** whose checks are
  `PENDING`, & does it for all such PRs at once (`Promise.all`) rather than one after another, so a dozen running PRs
  cost 30 seconds, not 6 minutes. A PR still `UNKNOWN` after that is left alone, & asked again by the next tick if its
  run is still going.
- **The reason a cancelled run gives.** A run cancelled from outside carries no message. The PR's `queue` status does.
  `waitingFor`'s order becomes: fork, **conflict**, then everything else in today's order (auto-merge, allowed enabler,
  draft, approval, threads, checks, unsettled). So a conflicting PR says `conflicts with master, rebase` whether or not
  it is queued, & a draft keeps its place after the auto-merge checks.
- **What stays.** `review`'s gate still waits for a settled `MERGEABLE` before asking any reviewer, & `approve` still
  re-reads `mergeable` before approving. They cover the time between `master` moving & the tick acting, & a tick that
  didn't run.
- _Alternative: keep `conflict-watch` but make it short-lived (eg: only during the reviews)._ Still holds a runner while
  it waits, only for less time, & the reviews are already guarded at their start.
- _Alternative: a separate workflow on `push: master` that only cancels conflicting runs._ It wouldn't wait behind a
  queue test (see Risks), but it duplicates the tick's snapshot of every open PR, which the tick already has, for a
  window that only opens when `master` moves during a queue test.
- _Alternative: a "pull request checks" concurrency group across all PRs, so only N run at once._ It limits the burst
  but not the cause: with any N, waiters would still take up 2 of every N slots.

### `pr-mergeable.ts` keeps what the queue & `review` use

`settle` & `readMergeable` are used by `review`'s gate, `auto-approve.ts` & the queue, & stay. The `watch` poller, its
`othersFinished` helper, its CLI subcommand & its tests go, with `task review:conflict-watch`.

### `watch-pr`

The skill's "If a check fails" step stops naming `conflict-watch`. When a run's checks were cancelled (not failed), the
skill waits for GitHub to settle `gh pr view --json mergeable` (as it already does when no checks appear), then reads it
& the `queue` status's description: `CONFLICTING` or `conflicts with master` means rebase, as for the gate's failure.
Otherwise, or if GitHub never settles, it stops & tells the user. The draft note stops naming `pr-gate.yaml`.

## Risks / Trade-offs

- [A tick waits behind a running queue test, as the queue's concurrency group is held for the whole test] → A conflict
  caused by `master` moving during a test is acted on only once that test ends. The Claude & Codex reviews already
  running for that PR carry on until then, & so does its fast tier, which costs runner time & AI review credits. The
  window is rare: `master` moves when the lane's own PR merges, after its test, so it only opens when the release PR or
  a bypass merge lands during a test. `review`'s gate still stops a review job from starting, & `approve`'s check still
  stops the approval. The spec's "Base moves while the queue is testing" scenario states this bound.
- [A PR's checks are cancelled between `master` moving & GitHub settling `mergeable`] → Only a settled `CONFLICTING`
  cancels. `UNKNOWN` never does.
- [`approve` holds a slot while it waits for Copilot & Codex] → It is bounded (15 minutes, & a reviewer that never
  starts is given up on), & what it waits for isn't one of this repository's jobs, so ADR-0060 allows it. In a burst,
  many `approve` jobs can each hold a slot for up to that long, which slows the burst but can't stall it.
- [The 100 newest runs don't include a PR's head] → That PR gets its own `head_sha` call. A tick with many quiet PRs
  makes one extra call each, which is still far fewer requests than the polling it replaces.
- [Without `pr-gate`, nothing on the PR rolls up "all checks green" for people] → GitHub's own checks summary does, &
  the `queue` status says `waiting: checks …` when they aren't.
- [Matching the workflow by its file (`pr-checks.yaml`) & by its name ("Pull Request Checks", in `workflow_run`)] → The
  file is one constant in `merge-queue.ts`. The header comments of `pr-checks.yaml` & `merge-queue-events.yaml` say both
  depend on them.
- [The merge of this change itself] → Its PR deletes `pr-gate.yaml`, so its own run has no `pr-gate`, & `master`'s queue
  (still reading `pr-gate`) never marks it ready. It is merged by a maintainer bypassing the ruleset, after its checks &
  reviews pass & a dispatch of `checks.yaml`'s full tier on it passes (see Migration Plan).

## Migration Plan

1. On the PR: its fast checks & reviews pass, & a maintainer dispatches `checks.yaml` on it in the full tier (`gh
   workflow run checks.yaml -f pr-number=<n> -f tier=full`), which passes.
2. Check the `Default` ruleset still requires only `queue`. Nothing to change: `master`'s queue still requires `pr-gate`
   for the PRs it tests until the merge, so nothing merges untested in between.
3. Merge the PR, bypassing the ruleset. The push to `master` runs a tick with the new code.
4. Clean up runs from before the merge:
   - Cancel every "Pull Request Gate" run still going (whole runs: GitHub can't cancel a single job).
   - Cancel a "Pull Request Checks" run only while it is still going, as its `conflict-watch` holds a slot.
   - Restart those PRs' checks by rebasing or pushing, or by closing & reopening the PR, which gives a new merge commit
     with the new workflow files. Never by re-running, which reuses the old merge commit & so brings `conflict-watch`
     back.
   - A PR whose run from before the merge already succeeded needs nothing: the new queue reads that run.

Rollback: revert the merge commit (by bypass, as the reverted queue expects `pr-gate`). The ruleset needs no change, as
it never required `pr-gate` again; PRs then need a new push to run `pr-gate` before the reverted queue tests them.
