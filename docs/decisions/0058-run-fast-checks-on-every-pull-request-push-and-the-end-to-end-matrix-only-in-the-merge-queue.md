---
status: accepted
date: 2026-12-23
decision-makers: Brad Jones
tags:
  - ci
  - testing
---

# Run fast checks on every pull request push & the end to end matrix only in the merge queue

## Context and Problem Statement

Every pull request push runs lint, unit & integration tests (2 to 5 minutes) & the end to end matrix on four platforms
(3 to 12 minutes, Linux amd64 the slowest), & the paid AI reviews only start once all of it has passed. With the merge
queue of
[ADR-0057](0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md),
every pull request is tested again on the latest `master` before it merges. Running the slow matrix on every push as
well delays feedback to authors, most of them agents, who push often. Where should the end to end tests run?

## Decision Drivers

- Authors, & agents especially, need fast feedback on their own change.
- Nothing may merge without its end to end tests passing on what it merges into.
- Runner concurrency is limited (the public repo's free runners, few macOS ones), & the queue needs some.

## Considered Options

- Fast tier (lint, unit & integration) on every push, full tier (plus the end to end matrix) only in the queue
- Full tier on every push & in the queue
- Fast tier on every push, & the full tier after merge only (on `master`)

## Decision Outcome

Chosen option: "Fast tier on every push, full tier only in the queue", because feedback on a push drops to minutes & AI
reviews start sooner, while no pull request merges untested.

We rejected "full tier on every push & in the queue", because it runs the slowest tests twice for everything that
merges, & keeps authors waiting on them for every push.

We rejected "full tier after merge only", because a failure would already be on `master`.

### Consequences

- Good, because a push gets its CI result in about 2 to 5 minutes, & AI reviews start that much sooner.
- Good, because the end to end matrix runs once per merge, on the code that merges.
- Bad, because a failure only the end to end tests catch is found after the AI reviews, so its fix is reviewed again.
  Unit & integration tests stay in the fast tier to keep that rare.
- Bad, because an end to end failure on Windows or macOS is found later than it used to be. A maintainer can still run
  the full tier on demand before queueing a risky pull request.

### Confirmation

`.github/workflows/pr-checks.yaml` calls `checks.yaml` with `tier: fast`, & `.github/workflows/merge-queue.yaml` calls
it with `tier: full`. [ADR-0032](0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)'s confirmation names
the queue as where pull requests run its matrix.

## More Information

Proposed by the OpenSpec change `add-merge-queue`. To be accepted with
[ADR-0057](0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md).
Revisit if end to end failures found in the queue become common.

Accepted on 2026-12-23, when `add-merge-queue` was implemented. At the maintainer's request it was accepted with the
change rather than after its rollout, so the checks that need the queue running on `master` (two PRs merging one after
the other, each tested on the `master` of its time) come after acceptance, & anything they find is fixed as a bug.
