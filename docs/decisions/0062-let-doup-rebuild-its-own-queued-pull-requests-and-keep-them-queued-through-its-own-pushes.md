---
status: accepted
date: 2026-12-23
decision-makers: Brad Jones
tags:
  - ci
  - automation
  - github
  - security
---

# Let doup rebuild its own queued pull requests, & keep them queued through its own pushes

## Context and Problem Statement

doup's dependency pull requests often change the same files (`go.mod`, `go.sum`, lock files), so once one merges through
the merge queue
([ADR-0057](0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md))
the queued ones behind it conflict. Only a push can fix a conflict, & ADR-0057 turns auto-merge off on every push, so
that an approval an AI reviewer gives can't merge code no human queued. So a conflicting doup pull request waits up to a
day for the scheduled `doup update` to rebuild it, & then leaves the queue, & a maintainer has to queue it again. `doup
rebase <PR_URL>` can rebuild one doup pull request on demand. Who should rebuild a queued doup pull request that
conflicts, & should that push take it out of the queue?

## Decision Drivers

- A human decides what merges (ADR-0057). Agents may write, fix & get approved, but not queue.
- A doup pull request's content is doup's, generated from the repository's own manifests & lock files, never written by
  hand or by an agent.
- The merge queue does all its waiting in its ticks
  ([ADR-0060](0060-never-hold-a-ci-runner-to-wait-for-our-own-jobs-and-wait-in-the-merge-queues-ticks-instead.md)).
- No new secrets, tokens or App permissions.

## Considered Options

- The queue has doup rebuild a queued doup pull request that conflicts, & a push by doup (the App) to its own pull
  request leaves auto-merge on
- The queue has doup rebuild it, & then turns auto-merge back on as the App
- The queue has doup rebuild it, & only that rebuild's push leaves auto-merge on
- Leave conflicts to the scheduled update & the maintainer, as now

## Decision Outcome

Chosen option: "doup rebuilds it, & doup's pushes to its own pull requests leave auto-merge on", because the maintainer
queued a dependency update, & doup's rebuild is that same update made again on the latest `master`, by the same tool,
with nothing in it a person or agent wrote.

Its shape:

- **The queue asks, doup rebuilds.** When a tick finds a queued pull request from a `doup/` branch of this repository,
  opened by the `brad-jones[bot]` App, that conflicts with `master`, it dispatches a run of doup's GitHub Action with
  `args: rebase <PR_URL>`. The run shares the dependency updates' concurrency group, so the two never race on doup's
  branches. Other authors' pull requests are theirs to rebase.
- **doup's own pushes are exempt from unqueueing.** A push by the App to a pull request from a `doup/` branch of this
  repository that the App opened leaves its auto-merge on, whether it comes from a rebuild the queue asked for or from
  the scheduled `doup update`. Every other push, including a person's push to a doup pull request, still turns it off.
- **Everything else still applies to the new head.** Its own checks must pass, it must be approved again (stale
  approvals are dismissed & the last push must be approved), & it must pass the queue's test on the latest `master`.
  That approval is the `approve` job's, given once the AI reviewers are happy, so a rebuilt doup pull request can merge
  with no person seeing its new head. We accept that: queueing a doup pull request accepts doup's rebuilds of it. A
  maintainer who wants to see a rebuild first turns its auto-merge off.

We rejected "turn auto-merge back on as the App", because it races the push's own unqueueing: the App could only turn
auto-merge back on once the `unqueue` job the push starts has turned it off, & every rebuild would go through that round
trip. It would also need the App in `allowed-enablers`. That is planned anyway (see below), but it doesn't remove the
race, so even then exempting doup's pushes is the simpler way to keep a rebuilt pull request queued.

We rejected "only the queue's rebuild is exempt", because the scheduled update's rebuilds come from the same App & doup,
& make the same kind of change. Telling them apart means matching each push against the queue's saved state, & the
scheduled update would still take every queued doup pull request that is behind `master` out of the queue each day.

We rejected "leave it as now", because every merge of a dependency update can then cost each other queued dependency
update a day & a maintainer's click.

### Consequences

- Good, because a queue of dependency updates drains on its own once queued: each conflict is rebuilt within minutes, &
  stays queued.
- Good, because it is what the App queueing its own pull requests needs later: the App queues a pull request once, when
  it opens it, & doup's rebuilds keep it queued, with nothing to turn auto-merge back on.
- Good, because doup's existing rules (leases, foreign branches, pair links) apply to the rebuild, as it is the update
  pipeline.
- Bad, because a rebuild may bring a newer version of the same dependency on the same track than the one queued, as the
  scheduled update already would, & it can merge with only the AI reviewers & the checks having seen it.
- Bad, because each rebuild re-runs the pull request's checks & its paid AI reviews.
- Bad, because anyone who can mint the App's token can push to a doup branch as the App & keep it queued. They can
  already post a passing `queue` status (see docs/merge-queue.md), & their push still needs checks, an approval & a
  queue test.

### Confirmation

`scripts/merge-queue.test.ts` covers when a doup pull request is rebuilt (queued, from a `doup/` branch, opened by the
App, conflicting) & when it isn't, & that only the App's push to its own doup pull request leaves auto-merge on.
`.github/workflows/update.yaml`'s `rebase` job is in the `update` concurrency group.

## More Information

Accepted on 2026-12-23 as part of the OpenSpec change `rebase-conflicted-doup-prs`, which implements it. The planned
next step is for the App to queue its own dependency update pull requests, by adding `brad-jones[bot]` to
`allowed-enablers` & having `update.yaml` enable auto-merge on the pull requests it opens, so they merge with nobody
acting. This decision is designed for that: a later change needs no new exemption, & every doup pull request is then
queued & so rebuilt on a conflict. Adding the App gives nobody new power, as anyone who can mint its token can already
post a passing `queue` status. It narrows ADR-0057's "a push turns auto-merge off" rule for doup's own pushes, & relies
on `doup rebase` & on addressing a doup pull request by its URL
([ADR-0061](0061-address-a-doup-pull-request-by-its-url-matched-to-a-bot-repo-and-to-the-platforms-own-url.md), added
with `doup rebase` by the OpenSpec change `add-rebase-command`).
