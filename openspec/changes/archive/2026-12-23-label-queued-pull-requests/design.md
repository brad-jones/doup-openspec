# Design

## Context

See proposal.md for why, & `specs/ci/merge-queue/spec.md` for what. This change builds on the merge queue of
[ADR-0057](../../../docs/decisions/0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md),
& keeps to it: being queued is auto-merge enabled by an allowed login, never a label. The `will-merge` label is derived
from GitHub's state & never read back as an input. How a tick reads a PR's checks comes from
[ADR-0060](../../../docs/decisions/0060-never-hold-a-ci-runner-to-wait-for-our-own-jobs-and-wait-in-the-merge-queues-ticks-instead.md).

What exists today:

- `scripts/merge-queue.ts`'s `gather` reads a snapshot of GitHub (open PRs into `master` with their review decision,
  unresolved threads, mergeable & "Pull Request Checks" runs, `master`, the noticeboard's state, the config), & `decide`
  is a pure function from it to a list of actions (`noticeboard`, `status`, `disable-auto-merge`, `cancel-run`, `test`,
  `dispatch`), which `apply` carries out in order. `isQueued`, `isRelease`, `waitingFor` & `checksState` already say who
  is queued, which PR is the release PR, what a queued PR waits for, & how its checks stand.
- `.github/workflows/merge-queue.yaml` runs a tick (`plan`, `test`, `report`) in one concurrency group, so while a PR is
  tested (about 12 minutes) the next tick waits. A tick's App token has `issues: write` & `pull-requests: write`.
- `.github/workflows/merge-queue-events.yaml` reacts within seconds to PR events (`synchronize`, `auto_merge_enabled`,
  `auto_merge_disabled`, `opened`, `reopened`, `closed`, `ready_for_review`, `converted_to_draft`, `edited`) & to "Pull
  Request Checks" completing, which is also when its `approve` job has approved. `unqueue` handles `synchronize`, &
  `wake` dispatches a tick for everything else. The App's token is safe there because no job checks out or runs PR code.
- The repository's only queue label is `merge-queue`, on the noticeboard issue.
- The change `remove-waiting-ci-jobs` (ADR-0060), which made ticks read each PR's checks & cancel the runs of a PR that
  conflicts, is implemented & merged but still active, waiting on its roll out checks. Its delta modifies "Only
  mergeable pull requests are tested", "The queue never stalls" & "Every open pull request shows where it stands". This
  change only adds requirements, so the two deltas don't touch the same requirement & can be archived in either order.

## Goals / Non-Goals

**Goals:**

- One rule for who carries the label, a pure function unit tested alongside `decide`, & one code path that applies it.
- The label follows every event that wakes the queue within about a minute, without waiting behind a running test.
- The queue converges on the right labels whatever events are missed, & a label failure never affects the queue.

**Non-Goals:**

- Labelling where a PR stands in the queue (being tested, passed, its place), or why it needs attention. The `queue`
  status & the noticeboard show that already, & more labels would mean more churn on every tick.
- New triggers for events nothing reacts to today, eg: a review being submitted or a thread resolved. That needs a new
  trigger in the Actions policy, & the scheduled tick catches it within about 15 minutes.

## Decisions

### Who carries the label

`wantsLabel(pr, repo, config)` is true when the PR is queued (`isQueued`), isn't the release PR (`isRelease`), comes
from this repository, isn't a draft, is approved, has no unresolved threads, doesn't conflict (`mergeable` isn't
`CONFLICTING`), & its checks aren't finished without passing (`checks.state` is `SUCCESS` or `PENDING`). It looks only
at the PR's own fields, so a PR in the lane qualifies the same way as one waiting: a passed PR that gets a new review
thread loses its label, as it needs someone & will otherwise time out.

In a tick, a PR whose auto-merge `decide` is turning off in the same tick (a failure or a release timeout) is treated as
not queued, so its label goes in the same tick.

The rule is the maintainer's: a labelled PR "is going to be merged without any further intervention, assuming all its
tests pass", so anything a person must do takes the label off. Checks that are running & an `UNKNOWN` mergeable need
nobody, so they keep it. Checks that are `MISSING` take it off: "Pull Request Checks" only runs on `opened`,
`synchronize`, `reopened` & `ready_for_review`, so a PR retargeted onto `master` (eg: a stacked PR whose base merged)
never gets a run until someone pushes or re-runs, & a PR the `approve` job approved has a run on its head already.

- Alternative: keep the label while checks are `MISSING`, as a run that hasn't been listed yet. Rejected, as an approved
  PR without a run is almost always the retargeted case, which needs someone.

- Alternative: keep the label on a PR that isn't approved while its checks are still running, as the `approve` job at
  the end of "Pull Request Checks" may approve it with nobody acting. Rejected: the maintainer chose "waiting for
  approval" as losing the label when told that `approve` often approves automatically. It is also not certain: when an
  AI reviewer isn't happy, `approve` doesn't approve, & a person has to act. So a fresh PR queued while its checks run
  shows the label once `approve` has approved, within about a minute of the run ending.
- Alternative: label every queued PR, ready or not. Rejected by the maintainer: a conflicting PR needs attention, & a
  label on it would say it doesn't.
- Alternative: derive it from `waitingFor`'s status (labelled when ready or in the lane). Rejected, as `waitingFor` also
  holds back PRs whose checks are running, which need nobody, & the lane's PR would keep its label after a new thread.
- Alternative: include the release PR when it has auto-merge. Rejected, as the queue never tests it & the noticeboard
  doesn't list it. PRs from forks are refused by the queue, so they aren't labelled either.

### One code path, used by two writers

`decide` emits the label actions, & both writers run it:

1. **The tick reconciles every PR.** `gather` also lists every issue & PR that carries the label, open or closed (one
   paged `GET /repos/{owner}/{repo}/issues?labels=will-merge&state=all` call, PRs & issues alike), as the snapshot's
   `labelled`. After every other action, `decide` emits a `label` action for each open PR into `master` that
   `wantsLabel` & isn't labelled, & an `unlabel` action for each labelled PR that isn't wanted, including PRs that are
   no longer open (merged or closed) or no longer target `master`, & any ordinary issue someone put it on. That list
   stays small, as the queue keeps clearing it.
2. **A `labels` job in `merge-queue-events.yaml`** runs on every event the `wake` job runs on, with `task queue:labels`.
   The `labels` subcommand gathers the same snapshot (in `plan` mode), runs `decide`, & applies only its `label` &
   `unlabel` actions, through the same `apply`. It writes no status, noticeboard, auto-merge or run. So the labels
   follow auto-merge, drafts, closes & checks finishing (which includes the `approve` job's approval) within about a
   minute, even while a tick waits behind a test. A push turns auto-merge off with the App's token in `unqueue`, & a
   failure or timeout turns it off in a tick, both of which raise `auto_merge_disabled`, which the App's events do start
   workflows for. A merge raises `closed`.

- Alternative: only the tick. Rejected, as a newly queued PR would wait for the running test to end (about 12 minutes)
  before it showed, which defeats "at a glance".
- Alternative: only the events job. Rejected, as approvals by a person, resolved threads, conflicts after `master`
  moves, a missed event, a hand edit or a PR retargeted away from `master` would never be corrected. The tick is the
  backstop, as it already is for statuses.
- Alternative: a `label --pr N` subcommand that reads one PR & decides for it alone. Rejected, as the rule now needs the
  PR's checks, review decision, threads & mergeable, ie: most of `gather`, & a second copy of that reading would drift
  from the tick's. Relabelling every PR on each event costs one snapshot, which is a few API calls.
- Alternative: read the label from each open PR in the existing GraphQL query & search closed ones separately. Rejected,
  as one REST list of labelled issues gives both open & closed PRs in one place.

### The `labels` job runs one at a time, newest last, & briefly

The job's concurrency group is `merge-queue-labels`, with `cancel-in-progress: false`: one run at a time, & at most one
waits, the newest, which replaces any older waiting run. So a burst of events collapses into at most one more run, which
reads GitHub after every one of them. A run that is going is never cancelled, but a waiting run is, when a newer one
replaces it, & it shows as cancelled on the event's PR. That is accepted as cosmetic, as the ruleset requires only
`queue`, & the newer run does all the older would have.

- Alternative: `cancel-in-progress: true`, so the newest event's run starts at once. Rejected, as it also cancels runs
  that are going, so many more runs show as cancelled on other PRs, which arbitre's `concurrency-cancels-prs` rule
  flags, & waiting for one short run costs at most a few seconds.
- Alternative: a group per PR. Rejected, as each run relabels every PR, so an older snapshot could finish after a newer
  one.

The workflow level group stays keyed by PR & action, as it is today. Like `unqueue`, the job checks out only the default
branch & runs nothing from the PR. No trigger is added, so the "Merge queue events" Actions policy is unchanged. Its
`timeout-minutes` is 10, as `unqueue`'s is: `gather` may wait up to 30 seconds for `UNKNOWN` mergeables to settle, & the
rest is a few API calls.

### The label is cosmetic, so it never gets in the way

- `label` & `unlabel` actions are emitted after every other action, so the noticeboard, the statuses, the cancels & the
  test go first.
- `gather` catches & logs a failed read of the labelled PRs, & leaves `labelled` as `null` (unknown). `decide` then
  emits no label actions at all that time, so it neither re-adds nor removes labels blind, & every other action is the
  same as it would be.
- `apply` catches & logs a failed label call (eg: a 404 removing a label someone already removed), rather than failing
  the tick, & carries on with the next action. The next tick tries again. A unit test drives `apply` with a stub client
  whose label calls reject, so that path is tested without a network.
- `describeAction` prints them, & `--dry-run` only prints them, like every other action.

### Name, colour & creation

The label is `will-merge`, colour `0e8a16` (green), described "On its way to merging through the merge queue. Set &
cleared by the queue". A constant in `scripts/merge-queue.ts` beside `noticeboardLabel`, not a config key, as nothing
needs it changed. `apply` creates the label before the first `label` action of a run, ignoring "already exists", as
GitHub's add labels endpoint would otherwise create a missing label in its default colour. The `merge-queue` label isn't
reused because it means "the noticeboard issue", & `readNoticeboard` looks for issues with it.

### Permissions

The `labels` job mints the App's token with what `gather` reads & the labels need: `contents: read`, `issues: write`,
`pull-requests: read` & `statuses: read` (labels on a PR are the issues API, so `issues: write` covers them). These are
the tick's own, less the writes it doesn't need, so the App's installation has them already. `pull-requests` was `write`
until PR review, when the maintainer chose `read`, so the token can't review, approve or edit a PR. No `checks`
permission: a PR's checks are read through the Actions API with the job's own token, & the installation doesn't grant
it. Its own `GITHUB_TOKEN` gets `actions: read` (to list "Pull Request Checks" runs & whether the lane's run is going) &
`contents: read` for the checkout.

### No ADR

The rule for who is labelled is behaviour, in the spec. How it is kept (a reconciling tick plus a fast events job
running the same `decide`) only matters to this change, & follows the pattern ADR-0057 already set for statuses. Nothing
here contradicts ADR-0057, or ADR-0060 (the `labels` job waits for nothing: it reads once & exits).

## Risks / Trade-offs

- [Events race the tick: a tick working from an older snapshot may re-add a label the events job just removed] → Every
  event that wakes the `labels` job also dispatches a tick, which runs after the one in flight & corrects it. The label
  is cosmetic, so a short-lived wrong label harms nothing.
- [The `labels` job decides from a snapshot whose lane the tick hasn't resolved yet, eg: it can drop the label of a
  passed PR that has just timed out, a moment before the tick fails it] → The label only ever runs ahead of the tick in
  the direction the tick is about to go, & the tick reconciles it straight after.
- [Approvals by a person, resolved threads & a new conflict wait for the next tick, up to about 15 minutes, or longer
  behind a test] → Accepted, & said in the spec. Approvals by the `approve` job end a "Pull Request Checks" run, so they
  are prompt.
- [The App's token is minted in one more job on `pull_request_target`, which runs for PRs from forks] → The job checks
  out only the default branch & runs nothing from the PR, as `unqueue` does, & its token can't post statuses.
- [Every event now also gathers a full snapshot, which settles `UNKNOWN` mergeables for up to 30 seconds] → A few API
  calls per event, & the concurrency group collapses bursts. Its timeout covers the wait.
- [The `labels` job's group is global, so a PR event's run may wait for another PR's run to finish] → A run is a few API
  calls, plus up to 30 seconds settling mergeables, so the label still follows within about a minute. A waiting run a
  newer one replaces shows as cancelled on its PR, which is only noise.

## Migration Plan

Merge it. The first tick creates the label & labels every qualifying PR. To roll back, revert the change & delete the
`will-merge` label.
