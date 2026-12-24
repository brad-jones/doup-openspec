# The merge queue

Pull requests merge into `master` through a merge queue that tests each one on the latest `master` before it merges,
without anyone pushing to its branch
([ADR-0057](decisions/0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md)).
GitHub's own merge queue isn't available to repositories owned by a personal account, so ours is a few workflows & a
script: [`.github/workflows/merge-queue.yaml`](../.github/workflows/merge-queue.yaml) (the queue),
[`.github/workflows/merge-queue-events.yaml`](../.github/workflows/merge-queue-events.yaml) (wakes it on PR events) &
[`scripts/merge-queue.ts`](../scripts/merge-queue.ts), run through the `queue:*` tasks. This is for maintainers.

A push to a PR runs only the fast checks (lint, unit & integration tests). The end to end tests, on every platform, run
in the queue
([ADR-0058](decisions/0058-run-fast-checks-on-every-pull-request-push-and-the-end-to-end-matrix-only-in-the-merge-queue.md)).

## How it works

```
enable auto-merge --> queued --> ready (approved, checks green, no conflict) --> tested on master --> queue: success
queue: success --> GitHub's auto-merge merges it --> push to master --> the next PR is tested
```

1. **Enabling auto-merge queues a PR.** Only auto-merge enabled by a login in `allowed-enablers` counts. Being queued
   isn't a label: the [`will-merge` label](#the-will-merge-label) only marks the queued PRs that will merge with nobody
   acting.
2. **The queue tests one ready PR at a time, lowest number first.** A queued PR is ready once it isn't a draft, comes
   from this repository (PRs from forks are refused), is approved, has no unresolved review threads, has passed its
   checks (its "Pull Request Checks" runs on its head have finished, & the one that finished last passed) & doesn't
   conflict with `master`. A PR already being tested, or passed, keeps its place whatever arrives.
3. **The test** is [`.github/workflows/checks.yaml`](../.github/workflows/checks.yaml)'s full tier, on the PR's commits
   rebased onto the `master` of the moment, in the runner. Nothing is pushed. It is `master`'s copy of `checks.yaml`, so
   a PR can't change what the queue checks. A docs-only PR is only linted, so it passes in about a minute, but still in
   turn.
4. **A pass posts `queue: success`** on the PR's head, from the `brad-jones[bot]` App. The ruleset requires `queue` from
   that App, so GitHub's auto-merge then merges the PR. The queue never merges anything itself.
5. **The merge moves `master`**, which wakes the queue for the next PR.

Each run of `merge-queue.yaml` is a **tick**: `plan` looks at GitHub as it is now & works out what to do, `test` runs
the checks on the PR it picked, & `report` passes or fails it. Ticks never overlap, at most one waits, & a tick decides
from what it finds, not from the event that started it. Ticks run on a push to `master`, every 15 minutes, & whenever
`merge-queue-events.yaml` dispatches one: on a PR being opened, closed, reopened, edited, marked ready or draft, on
auto-merge being enabled or disabled, & when a "Pull Request Checks" run finishes (its last job, `approve`, is when a PR
may have become ready). Nothing wakes the queue when a person approves a PR or resolves a review thread, so those are
picked up by the next scheduled tick, within about 15 minutes (GitHub may run scheduled workflows late).

Every tick also stops the checks of a PR that can no longer merge: when a PR's "Pull Request Checks" run is still going
& GitHub has settled that the PR now conflicts with `master` (eg: another PR just merged), the tick posts `conflicts
with master, rebase` & cancels the run, so its tests & AI reviews stop. It never acts on GitHub's `UNKNOWN`. Ticks never
overlap, so when `master` moves during a queue test (eg: the release PR merges) this waits for the test to end; until
then the run's own `review` gate & `approve` check still keep a conflicting PR from being reviewed or approved. Nothing
in a PR's run waits for other jobs or checks to finish, the ticks do that waiting
([ADR-0060](decisions/0060-never-hold-a-ci-runner-to-wait-for-our-own-jobs-and-wait-in-the-merge-queues-ticks-instead.md)).

The queue's runs are runs on `master`, so their checks, including a PR failing its `Test` legs in the queue, show on
`master`'s latest commit. A red ✗ there from the Merge Queue workflow means a queued PR failed, not that `master` is
broken.

### When a result stops counting

- **A push to a queued PR turns its auto-merge off**, so it leaves the queue until a maintainer enables auto-merge
  again, & a test of it still running is cancelled. That keeps a human in the loop: otherwise the next approval, which
  an AI reviewer may give, would let auto-merge merge code nobody queued. **doup's own push to its own PR** is the
  exception: its test is still cancelled, but it stays queued, see [doup's pull requests](#doups-pull-requests).
- **A test whose inputs changed reports nothing.** If the PR's head, `master` or the PR's auto-merge changed while it
  was tested, the result is dropped, & the PR is tested again if it is still queued.
- **A pass only counts on the `master` it was tested on.** If `master` moves before the passed PR merges, its status
  goes back to pending & it is tested again.
- **A failure turns auto-merge off**, posts `failure` with a link to the run, & the queue moves on. "Try again" is then
  an explicit act: enable auto-merge again (eg: after a flake), or push a fix & enable it again.
- **A passed PR that doesn't merge within `release-timeout-minutes`** (eg: a new review thread blocks it) is failed,
  saying why GitHub is blocking it, & has its auto-merge turned off. The timeout is checked by each tick, so it fires at
  the first tick after it runs out, usually the next scheduled one.

## Queueing a PR & leaving the queue

- **Queue it:** "Enable auto-merge" on the PR (or `gh pr merge <n> --auto --squash`, or `--rebase`), as a login in
  `allowed-enablers`. You can enable it before the PR is approved or green: it waits in the queue until it is ready.
- **Leave the queue:** "Disable auto-merge" (or `gh pr merge <n> --disable-auto`). A push (but doup's to its own PR), a
  failure in the queue & a release timeout also turn it off.
- Agents (eg: the `watch-pr` skill) never enable auto-merge. When they report a PR green & approved, it is ready for you
  to queue.

## What each `queue` status means

Every open PR into `master` has a `queue` status (a commit status on its head) that says where it stands. Its link goes
to the run that decided it, or to the noticeboard.

| State     | Description                                          | Meaning                                                                   |
| --------- | ---------------------------------------------------- | ------------------------------------------------------------------------- |
| `pending` | `waiting: auto-merge not enabled`                    | Not queued. Enable auto-merge to queue it.                                |
| `pending` | `waiting: auto-merge enabled by @x, not allowed`     | Auto-merge was enabled by a login that isn't in `allowed-enablers`.       |
| `pending` | `waiting: draft`                                     | Queued, but a draft. Mark it ready for review.                            |
| `pending` | `waiting for approval`                               | Queued, but not approved yet.                                             |
| `pending` | `waiting: N unresolved threads`                      | Queued, but review threads are open.                                      |
| `pending` | `waiting for checks`                                 | Queued, but its PR checks haven't started or are still running.           |
| `pending` | `waiting: checks failed` (`cancelled`, `timed out`…) | Queued, but its PR checks didn't pass. Fix & push, or re-run them.        |
| `pending` | `waiting: GitHub is checking for conflicts`          | GitHub hasn't settled whether it can merge yet. The next tick asks again. |
| `pending` | `conflicts with master, rebase`                      | Conflicts with `master`, queued or not. Rebase it onto `master` & push.   |
| `pending` | `conflicts with master, doup is rebuilding it`       | A queued doup PR that conflicts. doup rebuilds it, & it stays queued.     |
| `pending` | `next in the queue` / `2nd in the queue, behind #41` | Ready, & waiting its turn.                                                |
| `pending` | `testing against master@abc1234`                     | Being tested, on that commit of `master`. The link is the run.            |
| `success` | `passed on master@abc1234`                           | Passed. Auto-merge merges it while `master` is still at that commit.      |
| `failure` | `failed on master@abc1234`                           | Its checks failed in the queue. Auto-merge is off. The link is the run.   |
| `failure` | `conflicts with master, rebase`                      | It failed in the queue because it conflicts with `master`.                |
| `failure` | `passed but didn't merge: blocked`                   | It passed, but GitHub didn't merge it in time (eg: a review thread).      |
| `failure` | `pull requests from forks aren't accepted`           | The queue never tests PRs from forks.                                     |
| `success` | `built from master@abc1234`                          | The release PR, built from the current `master`.                          |
| `pending` | `waiting for release-prepare to rebuild`             | The release PR, after `master` moved. `release-prepare` rebuilds it.      |

A `failure` stays until the PR is queued again or pushed to. Only the App's `queue` status counts: the ruleset requires
it from the App's integration, so a `queue` status posted with any other token can't let a PR merge.

The App's credentials (`GH_APP_CLIENT_ID` & `GH_APP_PRIVATE_KEY`) are repository secrets, though, so a workflow run from
any branch of this repository can mint the App's token, & with it post a `queue` status that counts. Anyone who can push
a branch here is trusted not to. To close that, move the two secrets into an environment whose deployment branches are
only `master`, & add `environment:` to every job that mints the token.

### The release PR

The release PR (`release/next`, opened by `ci-cd.yaml`'s `release-prepare` job) is never tested by the queue, as it was
built & tested on `master` already. Its `queue` status is `success` whenever it was built from the current `master` (its
merge base with `master` is `master`'s tip). It is merged by hand, or by auto-merge. Like any PR's, its auto-merge is
turned off whenever it is pushed to, which `release-prepare` does on every push to `master`, & an edit of its notes does
to [update `CHANGELOG.md`](releasing.md#release-notes), so enable auto-merge on it once it is built from the `master`
you want to release, with the notes you want.

### doup's pull requests

A doup PR is one from a `doup/` branch of this repository, opened by the `brad-jones[bot]` App, ie: a dependency update
opened by [`update.yaml`](../.github/workflows/update.yaml). Many of them change the same files, so once one merges, the
queued ones behind it often conflict. The queue has doup rebuild those itself
([ADR-0062](decisions/0062-let-doup-rebuild-its-own-queued-pull-requests-and-keep-them-queued-through-its-own-pushes.md)):

- **What is rebuilt.** A queued doup PR that conflicts with `master`. Other PRs that conflict are left to their authors,
  & so are doup PRs that aren't queued (the daily `doup update` rebuilds those).
- **How.** The tick dispatches `update.yaml` with `pull-requests` set (eg: `[41,42]`), whose `rebase` job runs doup's
  action with `args: rebase <PR_URL>`, one leg per PR. `doup rebase` brings just that PR up to date on the latest
  `master`, exactly as `doup update` would, & touches nothing else. Its status meanwhile says `conflicts with master,
  doup is rebuilding it`.
- **One run at a time.** The rebuild shares `update.yaml`'s `update` concurrency group, so it never races the daily
  update on doup's branches. GitHub keeps only one waiting run per group & cancels an older waiting one, so a tick only
  dispatches a rebuild when no `update.yaml` run is going or waiting, & none was asked for in the last 2 minutes. One
  run rebuilds every PR due at once.
- **Once per head & `master`.** Each ask is recorded in the noticeboard's state. A rebuild that fails, or changes
  nothing, isn't asked for again until the PR or `master` moves, & the PR's status goes back to `conflicts with master,
  rebase`, so a person can step in.
- **doup's own pushes keep it queued.** A push by the App to its own doup PR leaves auto-merge on, whether it is a
  rebuild the queue asked for or the daily update's. A push by anyone else, including a maintainer's push to a doup PR,
  takes it out of the queue as usual. The new head still needs its checks to pass, the `approve` job's approval (given
  once the AI reviewers are happy) & a queue test on the latest `master`. So **a rebuilt doup PR can merge with no
  person seeing its new head**, & a rebuild may bring a newer version of the same dependency than the one you queued. To
  see a doup PR before it merges, don't queue it until you have, or turn its auto-merge off.
- **doup 0.2.0.** `doup rebase` is new in doup 0.2.0. Until `update.yaml`'s `uses:` is bumped to a release that has it,
  the `rebase` job runs doup 0.2.0 through the action's `version` input. Before 0.2.0 is published a rebuild fails at
  the download, & the PR asks for a rebase as before.

## The `will-merge` label

At a glance, in the PR list, `gh pr list` or GitHub's mobile app, a PR with the green `will-merge` label is going to
merge without anyone doing anything more, as long as its tests pass. A PR without it either isn't queued or needs
someone.

- **Labelled:** a queued PR that isn't a draft, comes from this repository, is approved, has no unresolved review
  threads, doesn't conflict with `master`, & whose checks have passed or are still running. That covers a PR being
  tested, passed, waiting its turn, waiting for its checks, or waiting for GitHub to settle whether it conflicts.
- **Not labelled:** every other PR. A queued PR that is a draft, isn't approved, has an unresolved thread, conflicts
  with `master`, has no "Pull Request Checks" run on its head (eg: it was retargeted onto `master`), or whose checks
  finished without passing (failed, cancelled, timed out, failed to start or waiting for approval to run) needs someone,
  so it loses the label until it qualifies again. The release PR & PRs from forks are never labelled, as the queue never
  tests them. A PR that leaves the queue (auto-merge off, a push, a failure, a release timeout, a merge or a close)
  loses it. A doup PR being rebuilt conflicts, so it loses it too, & gets it back once its new head qualifies, without
  being queued again.
- **Cosmetic & output only.** Adding the label by hand doesn't queue a PR & removing it doesn't unqueue one: the queue
  puts it back where it belongs, & takes it off where it doesn't, the next time it runs.
- **When it changes.** Every tick reconciles every PR's label, merged & closed PRs included. On top of that,
  `merge-queue-events.yaml`'s `labels` job brings the labels up to date within about a minute of every PR event that
  wakes the queue (auto-merge enabled or disabled, a PR opened, closed, reopened, edited, marked ready or draft, & "Pull
  Request Checks" finishing, which is also when its `approve` job has approved), even while a tick waits behind a test.
  Changes no event announces (a person approving a PR, a thread resolved, a new conflict after `master` moves) show at
  the next tick.
- **Never in the way.** The label is created by the queue the first time it is needed. A failure to read or write it is
  logged & changes nothing else: statuses & tests go on, & the next run tries again.

## The noticeboard

A pinned issue titled "🚦 Merge queue", labelled `merge-queue` & opened by the App, shows the queue: the PR being tested
(& on which `master`), the queued PRs in order with what each waits for, & the last 20 outcomes (merged, failed,
invalidated, timed out, cancelled, closed), with links to their runs. Each tick rewrites it when anything changes.

It also holds the queue's state, as JSON in a hidden `<!-- merge-queue-state … -->` comment at the end. That is all the
queue remembers between ticks: everything else comes from the PRs. Only an open issue with the label that the App opened
counts, so nobody else's issue can pass for it. It is locked, so only collaborators can comment.

If the state is lost or edited into something the queue can't read, the next tick starts from an empty queue. That is
always safe: a PR whose pass the queue can no longer vouch for goes back to pending & is tested again. If the issue is
missing (eg: closed), the next tick opens a new one.

## Configuration

[`.github/merge-queue.yaml`](../.github/merge-queue.yaml), read from `master` by every tick:

```yaml
# Logins whose "Enable auto-merge" queues a PR. Add brad-jones[bot] to queue dependency PRs.
allowed-enablers: [brad-jones]
# PRs tested together. Only 1 is supported for now, see "Later: depth > 1" below.
depth: 1
# How long a passed PR has to merge before it is failed & unqueued.
release-timeout-minutes: 10
```

A `depth` other than 1 fails every tick with "not supported yet".

**To queue dependency update PRs automatically**, add `brad-jones[bot]` to `allowed-enablers` & have
[`update.yaml`](../.github/workflows/update.yaml) enable auto-merge on the PRs it opens, with the App's token. Logins
are REST logins, so the App is `brad-jones[bot]`, not `brad-jones`.

## Ruleset, Actions policy & App settings

These are set by hand, in the repository's settings.

### The `Default` ruleset on `master`

- **Require status checks to pass**: only `queue` from the `brad-jones[bot]` App (its integration id, see below). The
  queue itself requires each PR's checks to have passed, so they aren't listed.
- **Require branches to be up to date before merging**: off. The queue's pass on the latest `master` replaces it.
- Everything else is unchanged: 1 approval, stale approvals dismissed on push, the last push approved, every review
  thread resolved, squash & rebase merges only, & `brad-jones` may bypass it.

As the ruleset's JSON (`gh api repos/brad-jones/doup-openspec/rulesets/30180801`), the status check rule is:

```json
{
  "type": "required_status_checks",
  "parameters": {
    "do_not_enforce_on_create": false,
    "strict_required_status_checks_policy": false,
    "required_status_checks": [
      { "context": "queue", "integration_id": "<the App's integration id>" }
    ]
  }
}
```

The App's integration id is its **App ID**, on the App's settings page (Settings → Developer settings → GitHub Apps →
brad-jones). Or, once a tick has posted a `queue` status, pick `queue` & then the App as its source in the ruleset's UI.
Don't use a status's `creator`: that is the App's bot user, whose id isn't the App's, & a wrong `integration_id` blocks
every merge.

### The `brad-jones[bot]` App

On top of what `update.yaml` & `release-prepare` already use, the App's installation needs these repository permissions:

- **Commit statuses**: read & write, to post `queue`.
- **Issues**: read & write, for the noticeboard & the `will-merge` label.
- **Pull requests**: read & write, to read PRs, turn their auto-merge off & label them.
- **Contents**: read & write (already granted), as turning auto-merge off is a merge permission.

Its token is only minted in `merge-queue.yaml`'s `plan` & `report` jobs & `merge-queue-events.yaml`'s `unqueue` &
`labels` jobs, none of which check out or run PR code, & in `update.yaml`'s jobs, which run doup with the same contents,
pull requests & attestations permissions as before. The ticks dispatch `update.yaml`'s rebuilds with the run's own token
(`actions: write`), not the App's. The `labels` job's token writes only through `issues: write` (labels on PRs are
issues), so it can't post statuses, change auto-merge or review a PR, & the job writes nothing but labels. The `test`
job never sees it.

### The Actions policy for `merge-queue-events.yaml`

GitHub blocks the `pull_request_target` event in public repositories by default
([securely using `pull_request_target`](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target#default-policy-for-pull_request_target)).
A workflow with a blocked trigger fails at startup for every event, with the annotation "GitHub restricts
`pull_request_target` on public repositories by default", so without a policy `merge-queue-events.yaml` never runs: a
push to a queued PR doesn't turn its auto-merge off, & PR events don't wake the queue.

The repository has an Actions policy (Settings → Actions → Policies), "Merge queue events", that allows it for this one
workflow only:

- **Enforcement**: active.
- **Targets**: only `.github/workflows/merge-queue-events.yaml`, so no other workflow can use `pull_request_target`.
- **Event rule**: allows `pull_request_target` & `workflow_run`, the workflow's two triggers. The rule is an allowlist,
  so an event left out of it is blocked for that workflow.

To create it again (`gh api repos/brad-jones/doup-openspec/actions/policies` lists it):

```bash
gh api -X POST repos/brad-jones/doup-openspec/actions/policies --input - <<'JSON'
{
  "name": "Merge queue events",
  "enforcement": "active",
  "conditions": {
    "workflow_path": { "include": [".github/workflows/merge-queue-events.yaml"], "exclude": [] }
  },
  "rules": [
    { "type": "restrict_action_events", "parameters": { "allowed_events": ["pull_request_target", "workflow_run"] } }
  ]
}
JSON
```

A new trigger added to `merge-queue-events.yaml` must be added to the policy's allowed events too.

## Break glass

- **Merge by hand.** `brad-jones` can bypass the ruleset & merge any PR, eg: when the queue is broken. The next tick
  sees the new `master`, so a pass on the old one no longer counts, & tests the next PR on the new one.
- **Wake the queue.** Dispatch a tick: `gh workflow run merge-queue.yaml --ref master` (or "Run workflow" on the Merge
  Queue workflow in the Actions tab). Run it locally without changing anything with `task queue:plan DRY_RUN=true`.
- **Unstick a lane.** A lane whose run has ended without reporting is dropped by the next tick. If the state itself is
  wrong, edit the noticeboard & delete the hidden `merge-queue-state` comment: the next tick starts empty & tests again
  whatever is ready.
- **Retest a PR** that failed on a flake: enable auto-merge on it again.
- **Rebuild a doup PR by hand**: `gh workflow run update.yaml --ref master -f pull-requests='[42]'`.
- **Stop doup rebuilding a PR**: turn its auto-merge off. To stop every rebuild (& the daily update), disable the Update
  Dependencies workflow: the ticks' dispatches then fail, which they only log.
- **Turn the queue off.** Remove `queue` from the ruleset's required checks & turn "Require branches to be up to date"
  back on, then disable the Merge Queue & Merge Queue Events workflows (& delete the "Merge queue events" Actions
  policy). Switch `pr-checks.yaml`'s `ci` job back to `tier: full` so PRs run the end to end tests again. Delete the
  `will-merge` label (`gh label delete will-merge`), so no stale label says a PR will merge.

## Later: depth > 1

Every workflow in the repository shares one limit of about 20 jobs at once. So no job may hold a runner to wait for the
repository's other jobs or checks (ADR-0060): on 2026-12-23 two such jobs per PR (a gate that waited for every check & a
conflict watch, since removed) filled all 20 slots during a burst of dependency updates, & starved the jobs they were
waiting for. Keep it in mind when adding lanes, as each lane's test takes about 5 of those slots.

Testing one PR at a time limits the queue to about one merge per full test run (about 12 minutes). The queue is built on
lanes so that it can test several PRs at once later. `depth` & a lane's list of PRs are the only shapes that change:
statuses, the noticeboard & invalidation already work on a lane, not on a PR. Not built yet:

1. **Batch.** A lane takes up to `depth` ready PRs in order, & `checks.yaml` (given a list of heads) rebases each onto
   the previous. It tests the tip once, & records the tree each PR is expected to leave on `master`.
2. **Release in order.** On green, the queue passes the first PR only. On each `push` tick, if `master`'s tree is the
   next PR's expected tree, it passes the next one. Otherwise it drops the rest of the lane to be tested again.
   Auto-merge would merge every passed PR at once, in any order, so passing them one at a time is what keeps the order.
3. **Bisect on red.** Re-run the tip once to rule out a flake, then binary search the lane's prefixes for the first one
   that fails (log₂N runs). Everything before it is proven green & is released. The culprit fails. The rest go back to
   the queue.
4. **Speculative lanes.** Test the prefixes as parallel lanes (as GitHub's queue does), trading runners for time. One
   lane is about 5 jobs (`checks` & 4 end to end legs), so the free runner limits (about 20 jobs at once, few of them
   macOS) allow 2 or 3 lanes.
