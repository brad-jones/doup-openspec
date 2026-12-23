# Design

## Context

See proposal.md for why. What exists today:

- The queue's ticks (`merge-queue.yaml`, `scripts/merge-queue.ts`) gather a snapshot of GitHub & `decide` works out
  every action from it alone, so decisions are unit tested without a network. Each tick already settles `mergeable` for
  every queued pull request, & a conflicting one gets `conflicts with master, rebase` ahead of any other reason
  (`waitingFor`). Its only memory is the noticeboard's hidden state (`State`: the lane & the recent outcomes).
- `plan` & `report` run with the default token's `actions: write`, which they use to cancel runs & dispatch ticks (`gh
  workflow run`). A `workflow_dispatch` made with the default token does start a run.
- `merge-queue-events.yaml`'s `unqueue` job runs on every push to a pull request (`synchronize`) & calls
  `queue:unqueue`, whose `decideUnqueue` turns auto-merge off, cancels the PR's queue test & dispatches a tick. It knows
  only the PR's number.
- `update.yaml` runs doup's action (`uses: brad-jones/doup-openspec@<sha> # v0.1.7`) daily with the App's token, in the
  `update` concurrency group. doup pushes its branches & opens its pull requests as `brad-jones[bot]`, from `doup/...`
  branches of this repository.
- `doup rebase <PR_URL>` (PR #108, merged but not released yet) rebuilds one doup pull request on the latest default
  branch exactly as `doup update` would, never creates one, & doesn't push one that is already up to date. The action
  runs it with `args: rebase <url>`, & addresses the pull request by its URL
  ([ADR-0061](../../../docs/decisions/0061-address-a-doup-pull-request-by-its-url-matched-to-a-bot-repo-and-to-the-platforms-own-url.md),
  added by #108). Its design's Risks leave three things to this change: the push turning auto-merge off, sharing
  `update.yaml`'s concurrency group, & (accepted there) a stale pair link left until the next `doup update`.
- `remove-waiting-ci-jobs` is implemented (#106) & archived, & its
  [ADR-0060](../../../docs/decisions/0060-never-hold-a-ci-runner-to-wait-for-our-own-jobs-and-wait-in-the-merge-queues-ticks-instead.md)
  is accepted: checks are read from "Pull Request Checks" runs, & a tick cancels the run of a PR that now conflicts.
  This change's deltas start from the main specs as that change left them. Its rule (no job holds a runner to wait for
  our own jobs) holds here: the tick never waits for a rebuild, it reads the outcome at a later tick.
- The `approve` job of "Pull Request Checks" approves a PR once the AI reviewers are happy, so for a bot's PR the
  approval is automatic. `unqueue` turning auto-merge off on a push is what keeps a human in the loop today.

This change records
[ADR-0062](../../../docs/decisions/0062-let-doup-rebuild-its-own-queued-pull-requests-and-keep-them-queued-through-its-own-pushes.md),
which narrows
[ADR-0057](../../../docs/decisions/0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md)'s
"a push turns auto-merge off" rule for doup's own pushes.

## Goals / Non-Goals

**Goals:**

- A queued doup pull request that conflicts is rebuilt & tested again with nobody acting, within a few minutes of the
  tick that sees the conflict.
- Everything the queue decides stays in `decide`, pure & unit tested, from a snapshot.
- No new secrets, tokens or App permissions, & no job that waits for another.

**Non-Goals:**

- Rebuilding unqueued doup pull requests (the scheduled update does), or other authors' pull requests.
- A doup pull request that fails its queue test because `checks.yaml`'s rebase conflicted while GitHub said it could
  merge. It fails & leaves the queue as any pull request does. doup's pull requests are one commit, so GitHub's merge
  check & the rebase agree in practice.
- Queueing doup's pull requests automatically (adding `brad-jones[bot]` to `allowed-enablers` & having `update.yaml`
  enable auto-merge on what it opens). That is the planned next step, & a later change: this one is built so that it
  needs no further exemption, see ADR-0062.
- Keeping the `will-merge` label on a doup pull request while it is rebuilt. A conflict still clears the label, & the
  rebuilt pull request regains it once approved & checked, without being queued again (see the delta spec).

## Decisions

### The tick dispatches the rebuild into `update.yaml`

`decide` gets a new action, `{ type: "rebase", prs: number[], reason }`, which `apply` carries out as `gh workflow run
update.yaml --ref <default branch> -f pull-requests=<JSON array>` with the run's own token, as `dispatch` does for
`merge-queue.yaml`.

`update.yaml` gets a `workflow_dispatch` input, `pull-requests` (a JSON array of PR numbers, default empty), &:

- its `update` job runs only when the input is empty: `if: ${{ !inputs.pull-requests }}`, which is true both on the
  schedule (where `inputs` has no such key, so it is null) & on a dispatch without it (`''`);
- a new `rebase` job runs only when it isn't, with a matrix over `fromJSON(inputs.pull-requests || '[0]')` (`[0]` keeps
  the expression valid when the job is skipped), `fail-fast: false` & `max-parallel: 3`. Each leg checks its number is a
  positive integer, mints the same App token as `update`, & runs the action with `args: rebase ${{ github.server_url
  }}/${{ github.repository }}/pull/<n>`, passed through `env` & a step output rather than interpolated into a script;
- `run-name` says `Rebase [41,42]` (the input as given, as an expression can't map over the array) for a rebuild, &
  stays `Update Dependencies` otherwise.

Alternatives considered:

- _A job in `merge-queue.yaml`'s tick._ The tick's run would last as long as the rebuild, & ticks never overlap, so the
  queue would stall behind it. Waiting in the `update` group would make that worse. Rejected.
- _A separate `rebase.yaml` workflow in the `update` group._ Works the same, but duplicates the action's pin, the token
  step & the group, which must then be kept in step by hand. One workflow keeps one group by construction. Rejected.
- _Reacting to a PR event._ A conflict appears when `master` moves, which is no event on the PR. Ticks already settle
  `mergeable` for every queued PR. Rejected.

### One run rebuilds every conflicting doup PR, & only when the `update` group is idle

GitHub keeps at most one waiting run per concurrency group & cancels the older waiting one when another queues. So a run
per PR would cancel all but the last of a burst, & a rebuild dispatched while the scheduled update waits would cancel
that day's update. Instead:

- `gather` reads the newest page of `update.yaml`'s runs (with the run's own token) & sets `Snapshot.updateBusy` when
  any is `queued`, `in_progress`, `waiting`, `requested` or `pending`. A failed read counts as busy, so the queue errs
  towards not dispatching.
- `decide` dispatches one `rebase` action, listing every PR due a rebuild (lowest number first), only when the group is
  idle: `updateBusy` is false & no ask in `state.rebases` is younger than `rebaseStartMinutes` (see below), as a run
  just dispatched may not be listed yet. Otherwise it dispatches nothing & the next tick looks again.

The legs of one run are separate branches, so they can run side by side. `max-parallel: 3` leaves most of the 20 job
slots to the checks the rebuilt pull requests start.

Alternatives considered:

- _A run per PR, & rely on the schedule to catch up._ Loses rebuilds in every burst, & can cancel the daily update.
  Rejected.
- _Its own concurrency group per PR._ Rebuilds & the update would race on the same branches. Leases stop an overwrite
  but fail the loser, which is noise, & #108's design left sharing `update.yaml`'s group to this change for that reason.
  Rejected.

### At most one ask per PR, head & `master`, remembered on the noticeboard

`State` gains a required `rebases: { pr, head, base, at }[]`, `at` being when the tick asked. It has no default: a saved
state from before this change is invalid, so the first tick after it lands starts from an empty queue, which is always
safe (a PR being tested is tested again). In `decide`:

- A PR is a **doup PR** (`isDoupPr`) when it comes from this repository, its `headRef` starts with `doup/` & its author
  is the App (`Snapshot.appLogin`, `brad-jones[bot]`). An empty `appLogin` (the CLI's "trust any") makes no PR a doup
  PR, as a deleted author's login also reads as empty.
- A doup PR is **due a rebuild** when it is queued (`isQueued`), isn't the release PR, its `mergeable` is `CONFLICTING`,
  & this decision doesn't turn its auto-merge off (eg: `report` failing it because its rebase conflicted in the test).
- It was **already asked for** when `state.rebases` has its number with its current head & `master`'s sha.
- Due & not asked & not busy -> it is in this tick's `rebase` action, & recorded.
- The saved list keeps only entries whose PR is open with that head, on the current `master`, so it stays as short as
  the queue, & any ask younger than `rebaseStartMinutes` whatever moved. Otherwise a tick right after `master` moves
  would drop a fresh ask, & the tick after it could dispatch again before the first run is listed, cancelling it while
  it waits. A PR whose fresh ask was made on an older `master` counts as asked until that ask is stale.

So a rebuild that pushes moves the head (a new pair), one that fails or does nothing isn't repeated every 15 minutes, &
one cancelled before it started (a race) is retried when `master` next moves. `PullRequest` gains `author` (a REST
login, read as `author { __typename login }` in `prsQuery`).

Alternatives considered:

- _Ask on every tick while it conflicts._ A rebuild that keeps failing would run every 15 minutes, forever. Rejected.
- _Read the rebuild runs' outcomes to retry a cancelled one._ A run's list entry doesn't say which PRs it was given, &
  parsing its title is fragile. A missed retry only waits for the next move of `master`. Rejected.

### The status of a PR being rebuilt

In step 4 of `decide`, a PR's status comes from the first of: the release PR's rule, a status `decided` while resolving
the lane (eg: a failure), the lane's own (testing or passed), then **rebuilding**, then its `waitingFor` reason. A PR
due a rebuild that either isn't asked for yet, or whose ask is recorded while `updateBusy` is true or was made less than
`rebaseStartMinutes` (2, an exported constant like `historyLength`, not a config key) ago, is rebuilding, & gets
`pending: conflicts with master, doup is rebuilding it`. The minutes cover the seconds between `gh workflow run`
returning & the new run showing in `update.yaml`'s list, so a tick woken in that gap doesn't say the rebuild is over. A
PR whose older ask is recorded while the group is idle has had its rebuild & still conflicts, so it gets the usual
`conflicts with master, rebase`, & a person can see the rebuild didn't help. The noticeboard's queue table shows the
same description.

### doup's own pushes leave auto-merge on

`decideUnqueue` gets the pusher & the PR's head ref, head repository & author. When the pusher is the App & the PR is
the App's, from a `doup/` branch of this repository, it doesn't turn auto-merge off. It still cancels a running queue
test of the PR (its old head) & dispatches a tick. `merge-queue-events.yaml` passes `github.event.sender.login` as
`PUSHER` to `queue:unqueue`, which passes `--pusher`, & `unqueue` reads the rest from the PR. Every other push behaves
as now.

The new head still needs its "Pull Request Checks" to pass & an approval, as the ruleset dismisses stale approvals &
wants the last push approved, & then a queue test on the latest `master`. That approval is the `approve` job's, given
once the AI reviewers are happy, so a rebuilt doup PR can merge with no person seeing its new head. This is accepted:
the maintainer queued the dependency update, & the new head is doup's rebuild of it, with nothing a person or agent
wrote. See ADR-0062. `merge-queue-events.yaml`'s comment on why `unqueue` turns auto-merge off says so.

`unqueue` runs one at a time per PR, & a newer push's run cancels an older one still going (`cancel-in-progress`). So an
exempt doup push could cancel the `unqueue` of a person's push to the same PR just before it. That can't let a person's
commit through: doup never pushes over a commit it didn't make (a rebase leaves a branch someone else pushed to alone, &
leases fail a stale push), so a doup push after a person's push doesn't happen. If doup's rules are ever loosened, this
exemption must be revisited.

Alternatives considered:

- _Re-enable auto-merge after the push, as the App._ It races the `unqueue` job the push starts: the App could only turn
  auto-merge back on after that job has turned it off, on every rebuild. It also needs the App in `allowed-enablers`,
  which is planned anyway, but doesn't remove the race. Rejected.
- _Only exempt the pushes of a rebuild the queue asked for._ `unqueue` would have to match the push against the
  noticeboard's state. The scheduled update's rebuilds come from the same App, with the same doup, & are the same kind
  of change, & would still unqueue every queued doup PR that is behind `master` each day. Rejected (ADR-0062).

### Running doup 0.2.0 from the pinned action

`doup rebase` isn't in a release yet. The `rebase` job uses the same pinned action commit as `update` (v0.1.7) & sets
the action's `version` input to `0.2.0`, the first release that can include #108 (see proposal.md - Assumptions). A
comment says to drop `version` when `uses:` is bumped, & `update.yaml`'s header says so too. Until v0.2.0 is published,
a rebuild fails at the download, the PR's status falls back to `rebase`, & nothing else changes.

Alternatives considered:

- _Pin both jobs to v0.2.0's commit._ It doesn't exist yet. Rejected for now: the next bump does it.
- _Leave this change unmerged until v0.2.0._ Possible, but the `version` input makes the order of merging this change &
  the release not matter at runtime.

#108 has merged ahead of this change, so ADR-0061, which this design & ADR-0062 link to, & the `doup rebase` specs this
change relies on are on `master`, & ADR-0062 follows ADR-0061.

## Risks / Trade-offs

- [A rebuild may carry a newer version of the same dependency than the maintainer queued, as `doup rebase` looks it up
  again, & it can merge with no person seeing it, as its approval is the `approve` job's] -> Accepted, as the scheduled
  update would do the same. The PR keeps its branch (dependency & track), & still needs its checks, the AI reviewers'
  approval & a full queue test on the latest `master` before it merges. A maintainer who wants to see it first can turn
  its auto-merge off. See ADR-0062.
- [Each rebuild is a push, so its AI reviews run again] -> The same cost as the scheduled update's rebuild, a day
  sooner, & only for queued PRs.
- [Anyone who can push a branch here can mint the App's token & push to a doup branch as the App, keeping a PR queued]
  -> They can already post a passing `queue` status (docs/merge-queue.md). Their push still needs checks, an approval &
  a queue test. Moving the App's secrets into a `master`-only environment closes both.
- [The `version: 0.2.0` input outlives the next bump & pins doup behind the action] -> The comment beside it & in
  `update.yaml`'s header. If #108 ships in another release, the input is corrected when the action is bumped.
- [Once v0.2.0 is out & until both `uses:` are bumped, `update` runs doup 0.1.7 & `rebase` runs 0.2.0 on the same
  `doup/` branches] -> Accepted for that short window: 0.2.0 only adds `rebase` to 0.1.7's update pipeline, & both
  rebuild a PR the same way, through the same pipeline & leases. Pinning `update` to 0.2.0 now would break the daily
  update until the release exists. The Workflow follow-up makes bumping both pins (& dropping `version`) the first thing
  done once v0.2.0 is published.
- [A dispatch races a scheduled update that starts in the same seconds, & one of them waits] -> At worst a waiting run
  is replaced by the other: a lost rebuild is retried when `master` moves, & a lost update runs the next day. Leases
  stop either overwriting the other's push.
- [The noticeboard is written before the dispatch (it is always the first action), so a failed dispatch is recorded as
  asked, eg: when `update.yaml` is disabled] -> `apply` only logs the failure, like a failed `cancel-run`, so the rest
  of the tick (eg: the labels) still happens. The PR's status falls back to `rebase` once the ask is older than
  `rebaseStartMinutes`, & the rebuild is asked for again when the PR or `master` moves.
- [`doup rebase` leaves a stale pair link on the other PR of a pair until the next `doup update`] -> Accepted by #108's
  design. The scheduled update tidies it.
- [A rebuilt PR still conflicts when another PR merges while it is being rebuilt] -> The next tick sees a new `master`,
  so it is a new pair, & asks again.

## Migration Plan

Rolling back is reverting the change. Landing it resets the noticeboard's state once (see above). The old code's state
schema strips keys it doesn't know, so after a rollback it reads a saved state with `rebases` as its lane & history
alone. A PR left queued by an exempt push stays queued after a rollback, as nothing turns its auto-merge off; a
maintainer can turn it off by hand.
