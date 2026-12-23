# Design

## Context

See proposal.md for why. This change relies on:

- [ADR-0056](../../../docs/decisions/0056-check-pull-requests-rebased-onto-a-base-inside-the-runner-through-one-reusable-workflow.md)
  & `add-rebased-checks-workflow`: `.github/workflows/checks.yaml` checks a (head, base) pair rebased in the runner, in
  a `fast` or `full` tier.
- `skip-ai-review-on-merge-conflicts`: `scripts/pr-mergeable.ts` reads a PR's `mergeable`.

It records:

- [ADR-0057](../../../docs/decisions/0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md):
  an Actions-native queue, joined by enabling auto-merge, gating it with a required `queue` status from our App, strict
  status checks off, lanes one deep, & state on a noticeboard issue.
- [ADR-0058](../../../docs/decisions/0058-run-fast-checks-on-every-pull-request-push-and-the-end-to-end-matrix-only-in-the-merge-queue.md):
  the fast tier on every push, the full tier only in the queue.

What exists today:

- The `Default` ruleset on `master` requires `pr-gate` (GitHub Actions, integration `15368`) with **strict** status
  checks. It also requires 1 approval, dismisses stale approvals on push, requires the last push to be approved & all
  threads resolved, allows squash & rebase merges, & lets `brad-jones` bypass it.
- The repo allows auto-merge.
- The `brad-jones[bot]` App is used through `actions/create-github-app-token` with the `GH_APP_CLIENT_ID` &
  `GH_APP_PRIVATE_KEY` secrets (`update.yaml`, `ci-cd.yaml`'s `release-prepare`).
- `pr-checks.yaml`'s `approve` job approves with the default token, which starts no workflows. `pr-gate` (sloth) only
  finishes after `approve`, & sloth only waits for check runs, not commit statuses.

## Goals / Non-Goals

**Goals:**

- Meet `specs/ci/merge-queue/spec.md` with one lane of depth 1, built on a lane model that can grow.
- Every decision the queue makes is a pure function of a snapshot (PRs, `master`, saved state, config), unit tested
  without a network. Workflows only fetch, call & write.
- Missed or duplicated events can't break the queue: each run works out what to do from GitHub's current state.

**Non-Goals:**

- Depth > 1 (batching, bisection, parallel speculative lanes). Designed for below, not built.
- Queueing dependency PRs automatically. That's adding `brad-jones[bot]` to the config later.
- Changing how the release PR is built or published.
- Skipping `ci-cd.yaml`'s post-merge tests for trees the queue already tested. A possible later change.

## Decisions

### Two workflows: the queue & its event listener

```mermaid
flowchart LR
    subgraph Events["merge-queue-events.yaml"]
        PRT["pull_request_target: auto_merge_enabled/disabled, opened, reopened, closed, ready_for_review, converted_to_draft, edited"]
        SYN["pull_request_target: synchronize"]
        WR["workflow_run: Pull Request Gate completed"]
    end
    subgraph Queue["merge-queue.yaml (concurrency: merge-queue)"]
        WD["workflow_dispatch"]
        PUSH["push: master"]
        CRON["schedule: every 15 min"]
        TICK["tick: plan, test, report"]
    end
    PRT --> D["dispatch a tick"]
    WR --> D
    SYN --> UQ["unqueue: auto-merge off, cancel its test, then dispatch a tick"]
    UQ --> D
    D --> WD
    WD --> TICK
    PUSH --> TICK
    CRON --> TICK
```

- **`merge-queue.yaml`** runs a tick on `workflow_dispatch`, `push` to `master` & a 15 minute `schedule`. It uses
  `concurrency: { group: merge-queue, cancel-in-progress: false }`: one tick runs at a time & at most one waits, so a
  burst of events collapses into one tick. It never runs on a PR event, so its long test never shows among a PR's checks
  or holds up `pr-gate`.
- **`merge-queue-events.yaml`** reacts to PR events in seconds & never checks out PR code. `pull_request_target` &
  `workflow_run` run the default branch's version of the workflow, so a PR can't change what they do. On `synchronize`
  it unqueues (below). On every other event it dispatches a tick with `gh workflow run`. The default token may start
  `workflow_dispatch` runs.
- Approvals by `approve` use the default token & start no workflow, but `pr-gate` finishes after `approve`, so the
  `workflow_run` on "Pull Request Gate" is the "PR may now be ready" signal. `pull_request_review` is not used, as it
  would run the PR's own copy of the workflow.

### A tick: plan, test, report

```mermaid
flowchart TD
    P["plan: snapshot PRs, master, noticeboard state & config"] --> DEC["decide(snapshot)"]
    DEC --> ACT["apply: statuses, auto-merge off, noticeboard"]
    ACT --> Q{"start a lane?"}
    Q -- no --> E(["end (dispatch another tick if work remains)"])
    Q -- yes --> T["test: uses checks.yaml, tier full, head + base, read-only"]
    T --> R["report: re-snapshot, decide(outcome), apply, dispatch next tick"]
```

- **`plan`** checks out `master`, runs `task queue:plan` & outputs whether to test & what (PR, head, base). It records
  the lane as `testing` on the noticeboard with this run's id before the test starts, & posts `pending` "testing against
  master@<short sha>".
- **`test`** is `uses: ./.github/workflows/checks.yaml` with `tier: full`, the head & the base, & `DOUP_TEST_SSH_KEY`.
  The caller job grants `contents: read` & `pull-requests: read` only. It runs the `master` copy of `checks.yaml`, so a
  PR can't change what the queue checks. `checks.yaml` gains a `tree` output: `HEAD^{tree}` after the rebase. A
  docs-only PR (by `skip-tests-for-docs-only-prs`'s rule, which `checks.yaml` applies itself) is only linted, so it
  passes the queue in about a minute, but still in turn & on the latest `master`.
- **`report`** runs `if: ${{ !cancelled() && needs.plan.outputs.test == 'true' }}`, takes a fresh snapshot, & decides
  with the test's result & tree. A cancelled tick reports nothing; the next tick finds a `testing` lane whose run isn't
  in progress & drops it.

Only `plan` & `report` mint an App token, scoped to `statuses: write`, `pull-requests: write` & `issues: write`. The
test jobs never see it. Both also get the run's default token with `actions: write` (dispatch & cancel) & `contents:
read`.

### Who may be tested, & in what order

A PR is **queued** when it is open, targets the default branch & has auto-merge enabled by a login in `allowed-enablers`
(`autoMergeRequest.enabledBy`). A queued PR is **ready** when it also:

- isn't a draft;
- has its head in this repository;
- has `reviewDecision == APPROVED` & no unresolved review threads;
- has a successful `pr-gate` check run on its head;
- is `MERGEABLE` (from `scripts/pr-mergeable.ts`).

Each unmet condition has its own waiting message, which becomes the PR's `queue` status. Ready PRs are ordered by
number, lowest first, as #88 proposes. A PR already in the lane keeps its place whatever arrives. Ordering by when
auto-merge was enabled was considered, but kept out to stay with the issue's rule. It is a one-line change in `decide`
if wanted later.

### The lane model, one deep

```mermaid
stateDiagram-v2
    [*] --> Empty
    Empty --> Testing: plan picks the first ready PR (base = master)
    Testing --> Passed: report, checks passed, nothing changed
    Testing --> Empty: report, checks failed (fail PR, auto-merge off)
    Testing --> Empty: report, input changed (retest later)
    Testing --> Empty: run cancelled or gone (retest later)
    Passed --> Empty: PR merged (record tree vs expected)
    Passed --> Empty: master moved, PR not merged (clear pass, retest)
    Passed --> Empty: release timeout (fail PR, auto-merge off)
```

A lane is `{ base, baseTree, prs: [{ number, head, expectedTree }], phase, runId, startedAt, passedAt }`. With depth 1
`prs` has one entry, & `expectedTree` is the tree `checks.yaml` reported. When the PR merges, the queue compares
`master`'s tree with `expectedTree` & notes a mismatch on the noticeboard. A rebase or squash merge that merges cleanly
gives the same tree, so a mismatch means something unexpected merged & is worth a look. The depth-1 queue doesn't need
the tree to be safe: a pass only counts while `master` is still the lane's `base`.

### Statuses

Context `queue`, posted with the App's token on each open PR's head into `master`. The description is at most 140
characters & the `target_url` points at the run that decided it, or at the noticeboard.

| State     | Description (examples)                                                                        |
| --------- | --------------------------------------------------------------------------------------------- |
| `pending` | `testing against master@abc1234`                                                              |
| `pending` | `2nd in the queue, behind #41`                                                                |
| `pending` | `waiting: auto-merge not enabled` / `... enabled by @x, not allowed` / `... for approval`     |
| `pending` | `waiting: pr-gate` / `... unresolved threads` / `... draft` / `conflicts with master, rebase` |
| `success` | `passed on master@abc1234`                                                                    |
| `failure` | `failed on master@abc1234` / `conflicts with master, rebase` / `passed but didn't merge: …`   |
| `failure` | `pull requests from forks aren't accepted`                                                    |

A status is only posted when it differs from the current one, to keep API calls down. The ruleset requires `queue` from
the App's integration, so a status with the same context from any other token doesn't count.

### Invalidation

- **At report:** the queue reports a pass only if the PR's head, `master` & `autoMergeRequest` (still enabled by an
  allowed login) are what `plan` saw. Otherwise it drops the lane with no status change beyond `pending`, & a later tick
  retests the PR if it is still ready.
- **A pass that hasn't merged** stays `success` only while `master` equals the lane's `base`. The first tick after
  `master` moves (a `push` tick) sets it back to `pending` & empties the lane.
- **Release timeout:** a lane `passed` for longer than `release-timeout-minutes` (default 10) without merging fails the
  PR with GitHub's `mergeStateStatus` in the message, & turns its auto-merge off.

### Unqueue on push

On `pull_request_target: synchronize`, `merge-queue-events.yaml`:

1. reads the PR's `autoMergeRequest`, & if it is set, turns auto-merge off with the App's token
   (`disablePullRequestAutoMerge`);
2. if the noticeboard's lane is `testing` this PR, cancels that run (`gh run cancel <runId>`);
3. dispatches a tick, which posts `pending` "waiting: auto-merge not enabled".

Turning auto-merge off on push is what keeps a human in the loop. Without it, `approve` would approve the new commit
once the AI reviewers were happy, & auto-merge would merge it.

### Failure turns auto-merge off

A failed test (including a rebase conflict), or a release timeout, posts `failure` with a link & turns auto-merge off.
That stops the queue picking the same head straight back up, & makes "try again" an explicit act: re-enable auto-merge
(eg: after a flake) or push a fix.

### The release pull request

`release/next` isn't tested & never enters a lane. Every tick sets its `queue` status to `success` when its merge base
with `master` is `master`'s tip (it was built from the current `master`), else `pending` "waiting for release-prepare to
rebuild". It is still merged by hand (bypass) or by auto-merge, as today.

### The noticeboard issue

An issue labelled `merge-queue`, titled "🚦 Merge queue", pinned & locked to collaborators. The tick finds it by label,
creates & pins it if missing, & rewrites its body every time something changes:

- a table: the lane (PR, base, phase, run link), then queued PRs in order with their waiting reason, then the last 20
  outcomes (merged, failed, invalidated, timed out) with run links;
- a hidden `<!-- merge-queue-state … -->` comment holding `{ version, lane, history }` as JSON.

Only ticks write the issue, & ticks never overlap. The JSON is validated with zod. If it is missing or invalid, the tick
starts from an empty lane & history. The PR whose pass it can no longer vouch for gets `pending` & is retested, which is
always safe.

### Configuration

`.github/merge-queue.yaml`, read from `master` by every tick & by the event listener:

```yaml
# Logins whose "Enable auto-merge" queues a PR. Add brad-jones[bot] to queue dependency PRs.
allowed-enablers: [brad-jones]
# PRs tested together. Only 1 is supported for now, see docs/merge-queue.md.
depth: 1
# How long a passed PR has to merge before it is failed & unqueued.
release-timeout-minutes: 10
```

A `depth` other than 1 fails the tick with "not supported yet".

### Code layout

- `scripts/merge-queue.ts` (Bun, Crust, with `help()` & `schema()`), with subcommands `plan`, `report` & `unqueue`. Like
  `scripts/auto-approve.ts`, it gathers a `Snapshot` (PRs with the fields above, `master`'s SHA & tree, noticeboard
  state, config, & for `report` the test result & tree). An exported pure `decide(snapshot)` returns the new state & a
  list of actions (post status, disable auto-merge, start lane, update noticeboard, dispatch tick). The CLI applies them
  through `octokit`. The noticeboard rendering & state parsing are pure & exported too.
- `scripts/merge-queue.test.ts` tests `decide` & the noticeboard functions scenario by scenario, mirroring
  `specs/ci/merge-queue/spec.md`.
- `taskfiles/queue.yaml`, included as `queue` in the root `Taskfile.yaml`, with `queue:plan`, `queue:report` &
  `queue:unqueue`, plus `DRY_RUN=true` to print the actions without applying them.

### Two tiers

`pr-checks.yaml`'s `ci` job passes `tier: fast`, so a push runs lint, unit & integration only. The queue passes `tier:
full`. ADR-0032's confirmation text is updated to say the queue runs the platform matrix for every PR before it merges.

### Ruleset & App

Applied by hand & documented in `docs/merge-queue.md`, in the rollout order below:

- `required_status_checks`: `pr-gate` (integration `15368`) & `queue` (the `brad-jones[bot]` App's integration id),
  `strict_required_status_checks_policy: false`.
- Everything else stays the same.
- The App needs `statuses: write`, `pull_requests: write`, `issues: write` & `contents: read` on the repo. Whether
  `disablePullRequestAutoMerge` also needs `contents: write` is to be checked in tasks.

### `watch-pr`

- Step 3 waits with `gh pr checks --json name,state,bucket` in a loop that ignores `queue`, instead of `--watch` (which
  would wait for `queue` forever).
- Success is unchanged (green & approved on head). The report says the PR is ready to queue & that its end to end tests
  run in the queue. The skill never enables auto-merge.
- If the user asked to see it through the queue & it is queued, the skill watches `queue` & the PR's state until it
  merges or `queue` fails. On failure it reads the run in the status's `target_url` (`gh run view --log-failed`), fixes,
  pushes, waits for CI (the push unqueues the PR), & stops, saying auto-merge must be enabled again.

### Later: depth > 1, batching & bisection

Documented in `docs/merge-queue.md`, not built:

1. **Batch.** A lane takes up to `depth` ready PRs in order, & `checks.yaml` (given a list of heads) rebases each onto
   the previous. It tests the tip once & records each PR's expected tree.
2. **Release in order.** On green, the queue passes the first PR only. On each `push` tick, if `master`'s tree equals
   the next expected tree, it passes the next. Otherwise it drops the rest of the lane for a retest. Auto-merge would
   merge every passed PR at once, in any order, so passing them one at a time is what keeps the order.
3. **Bisect on red.** Re-run the tip once to rule out a flake, then binary search the lane's prefixes for the first
   failing one (log₂N runs). Everything before it is proven green & is released. The culprit fails. The rest go back to
   the queue.
4. **Speculative lanes.** Test the prefixes as parallel lanes (as GitHub's queue does), trading runners for time. One
   lane is about 5 jobs (`checks` + 4 end to end legs), so free runner limits (about 20 jobs, few of them macOS) allow 2
   or 3.

`depth` & the lane's `prs` list are the only shapes that change. Statuses, the noticeboard & invalidation already carry
a lane, not a PR.

## Risks / Trade-offs

- [`master` moves between `push` & the next tick, so a stale pass could merge in that window] → The window is the
  seconds before the `push` tick clears it. One lane deep, the only passed PR is the lane's, & it merges within seconds
  of passing. Something else merging first (the release PR, a bypass) is rare.
- [A stuck tick holds the concurrency group] → Every job has a `timeout-minutes`. The test is bounded by `checks.yaml`'s
  own timeouts.
- [Events are missed or arrive out of order] → Ticks decide from current state, not from the event. The 15 minute
  schedule catches anything missed.
- [The noticeboard is hand-edited & breaks the state] → The state is validated. On failure the queue starts empty &
  retests, which is slower but safe. The issue is locked.
- [`pull_request_target` runs appear among a PR's checks & `pr-gate` waits for them] → They finish in seconds. If they
  do appear, add them to `pr-gate.yaml`'s `ignored` list (a task checks this).
- [The queue's `checks.yaml` is `master`'s, so a PR that changes `checks.yaml` isn't tested with its own version in the
  queue] → Intended: a PR can't weaken what the queue checks. The PR's own run still uses its copy.
- [One at a time, about 12 minutes per merge, is slow in a burst] → Accepted to start with. Batching is designed for &
  is a config change plus `decide` & `checks.yaml` work.
- [An end to end failure is found after the AI reviews, so the fix is reviewed again] → See ADR-0058.

## Migration Plan

Roll out in steps, so the queue can be watched before anything depends on it:

1. **Shadow.** Land the workflows, script, config, noticeboard & docs with `pr-checks` still on the full tier & the
   ruleset unchanged. The queue tests & posts `queue` statuses, but nothing requires them. Watch a few PRs.
2. **Gate.** Update the ruleset: require `queue` from the App & turn strict status checks off.
3. **Split.** Switch `pr-checks.yaml` to `tier: fast`.

Rollback is the same steps in reverse: `tier: full` again, turn strict back on & drop `queue` from the ruleset, then
remove the workflows. `brad-jones` can bypass the ruleset at any time to merge by hand.
