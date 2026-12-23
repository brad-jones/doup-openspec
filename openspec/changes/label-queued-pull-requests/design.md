# Design

## Context

See proposal.md for why, & `specs/ci/merge-queue/spec.md` for what. This change builds on the merge queue of
[ADR-0057](../../../docs/decisions/0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md),
& keeps to it: being queued is auto-merge enabled by an allowed login, never a label. The `queued` label is derived from
that & never read back as an input.

What exists today:

- `scripts/merge-queue.ts`'s `decide` is a pure function from a snapshot of GitHub (open PRs into `master`, `master`,
  the noticeboard's state, the config) to a list of actions (`noticeboard`, `status`, `disable-auto-merge`,
  `cancel-run`, `test`, `dispatch`), which `apply` carries out in order. `isQueued`, `isRelease` & `waitingFor` already
  say who is queued, which PR is the release PR, & that forks are refused.
- `.github/workflows/merge-queue.yaml` runs a tick (`plan`, `test`, `report`) in one concurrency group, so while a PR is
  tested (about 12 minutes) the next tick waits. A tick's App token has `issues: write` & `pull-requests: write`.
- `.github/workflows/merge-queue-events.yaml` reacts to `pull_request_target` events within seconds: `unqueue` on
  `synchronize` (with the App's token), & `wake` for every other event, which only dispatches a tick. The App's token is
  safe there because both jobs check out only the default branch & use only the PR's number.
- The repository's only queue label is `merge-queue`, on the noticeboard issue.

## Goals / Non-Goals

**Goals:**

- One rule for who carries the label, a pure function unit tested alongside `decide`.
- The label follows auto-merge being enabled or disabled, & a PR merging or closing, within about a minute, without
  waiting behind a running test. Anything else (the allowed logins, a PR's base, hand edits) waits for the next tick.
- The queue converges on the right labels whatever events are missed, & a label failure never affects the queue.

**Non-Goals:**

- Labelling where a PR stands in the queue (being tested, passed, its place). The `queue` status & the noticeboard show
  that already, & more labels would mean more churn on every tick.
- Reacting to the label's own `labeled` & `unlabeled` events. A hand edit is corrected by the next tick.

## Decisions

### Who carries the label

A PR carries `queued` when it is open, into `master`, queued (`isQueued`: auto-merge enabled by a login in
`allowed-enablers`), not the release PR (`isRelease`) & from this repository. That is exactly the set of PRs the queue
will test once they are ready, so readiness doesn't matter: a queued draft or unapproved PR is labelled.

In a tick, a PR whose auto-merge `decide` is turning off in the same tick (a failure or a release timeout) is treated as
no longer queued, so its label goes with the same tick rather than one tick later.

The release PR is left out because the queue never tests it & the noticeboard doesn't list it, even with auto-merge on.
PRs from forks are left out because the queue refuses them, & labelling them would say they are queued when their status
says they aren't accepted.

- Alternative: label every PR with auto-merge on, whoever enabled it. Rejected, as a PR whose auto-merge an agent
  enabled isn't in the queue, & the label would say it is.

### One pure rule, used by two writers

`wantsLabel(pr, repo, config)` is the rule: queued, not the release PR & from this repository. It works on the
`PullRequest` the tick already has, which has no state or base, because the tick only sees open PRs into `master`.
`decideLabel` is the rule for one PR read on its own: it checks the PR is open & into the default branch, then calls
`wantsLabel`, & returns a `label` action, an `unlabel` action or nothing, given whether the PR carries the label now.
Both writers use these:

1. **The tick reconciles every PR.** `gather` also lists every issue & PR that carries the label, open or closed (one
   paged `GET /repos/{owner}/{repo}/issues?labels=queued&state=all` call, keeping only PRs). `decide` emits a `label`
   action for each PR that should carry it & doesn't, & an `unlabel` action for each labelled PR that shouldn't,
   including PRs that are no longer open (merged or closed) or no longer target `master`. That list stays small, as the
   queue keeps clearing it.
2. **A `label` job in `merge-queue-events.yaml`** runs on `auto_merge_enabled`, `auto_merge_disabled` & `closed`, with
   `task queue:label PR_NUMBER=...`. It reads that one PR (state, base, head repository & branch, auto-merge, labels) &
   adds or removes the label through `decideLabel` & `apply`, the same `apply` as a tick's, so it creates the label the
   same way & catches its errors the same way. That covers joining & leaving within about a minute, even while a tick
   waits behind a test: a push turns auto-merge off with the App's token (in `unqueue`), & a failure or timeout turns it
   off in a tick, both of which raise `auto_merge_disabled`, which the App's events do start workflows for. A merge
   raises `closed`.

- Alternative: only the tick. Rejected, as a newly queued PR would wait for the running test to end (about 12 minutes)
  before it showed, which defeats "at a glance".
- Alternative: only the events job. Rejected, as a missed event, a hand edit or a PR retargeted away from `master` would
  never be corrected. The tick is the backstop, as it already is for statuses.
- Alternative: read the label from each open PR in the existing GraphQL query & search closed ones separately. Rejected,
  as one REST list of labelled issues gives both open & closed PRs in one place.

### The events job runs in its own concurrency group per PR

The `label` job's concurrency group is `merge-queue-label-<pr>`, with `cancel-in-progress: true`, so
`auto_merge_enabled` quickly followed by `auto_merge_disabled` can't finish in the wrong order: the newest run reads the
PR as it is then. The workflow level group stays keyed by PR & action, as it is today. Like `unqueue`, the job checks
out only the default branch & passes the job only the PR's number. No trigger is added, so the "Merge queue events"
Actions policy is unchanged.

### The label is cosmetic, so it never gets in the way

- `label` & `unlabel` actions are emitted after every other action, so the noticeboard, the statuses & the test go
  first.
- `apply` catches & logs a failed label call (eg: a 404 removing a label someone already removed), rather than failing
  the tick. The next tick tries again.
- `describeAction` prints them, & `--dry-run` only prints them, like every other action.

### Name, colour & creation

The label is `queued`, colour `0e8a16` (green), described "Queued in the merge queue. Set & cleared by the queue, see
docs/merge-queue.md". A constant in `scripts/merge-queue.ts` beside `noticeboardLabel`, not a config key, as nothing
needs it changed. The queue creates the label the first time it adds it, ignoring "already exists", like the noticeboard
label. The `merge-queue` label isn't reused because it means "the noticeboard issue", & `readNoticeboard` looks for
issues with it.

### Permissions

The `label` job mints the App's token with `issues: write` & `pull-requests: write` (labels on a PR are the issues API).
The App's installation has both already. `contents` isn't needed, as no auto-merge is changed. The job's own
`GITHUB_TOKEN` gets no permissions beyond `contents: read` for the checkout.

### No ADR

The rule for who is labelled is behaviour, in the spec. How it is kept (a reconciling tick plus a fast events job) only
matters to this change, & follows the pattern ADR-0057 already set for statuses. Nothing here contradicts ADR-0057: the
queue is still joined only through auto-merge.

## Risks / Trade-offs

- [Events race the tick: a tick working from an older snapshot may re-add a label the events job just removed] → Every
  event that changes queued-ness also dispatches a tick, which runs after the one in flight & corrects it. The label is
  cosmetic, so a short-lived wrong label harms nothing.
- [A label added or removed by hand stays wrong until the next tick, up to about 15 minutes, or longer behind a test] →
  Accepted. Hand edits aren't the way to use the queue, & the spec only promises correction the next time the queue
  runs.
- [The App's token is minted in one more job on `pull_request_target`, which runs for PRs from forks] → The job checks
  out only the default branch, runs nothing from the PR & uses only its number, as `unqueue` does.
- [The tick makes one more API call (the labelled issues list) & up to one call per label change] → The list is one or
  two pages, & label changes only happen when queued-ness changes.

## Migration Plan

Merge it. The first tick creates the label & labels every queued PR. To roll back, revert the change & delete the
`queued` label.
