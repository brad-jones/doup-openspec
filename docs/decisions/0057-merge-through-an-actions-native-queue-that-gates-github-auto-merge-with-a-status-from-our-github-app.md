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

# Merge through an Actions-native queue that gates GitHub auto-merge with a status from our GitHub App

## Context and Problem Statement

People, Copilot & other agents open pull requests in parallel, & several can pass CI against the same `master`. Once one
merges, the others haven't been tested against what they now merge into. The `Default` ruleset's "require branches to be
up to date" rule catches that, but satisfying it means updating every open pull request after every merge, which is a
push: the ruleset dismisses the approval & requires the last push to be approved by someone else, & every push re-runs
three paid AI reviews. GitHub's own merge queue isn't available to repositories owned by a personal account
([#88](https://github.com/brad-jones/doup-openspec/issues/88)). How should pull requests be tested against the latest
`master` before they merge?

## Decision Drivers

- No third-party service.
- Nothing may push to an author's branch, so approvals & reviews survive.
- A human decides what merges. Agents may write, fix & get approved, but not queue.
- One set of gates, shared with pull request runs
  ([ADR-0056](0056-check-pull-requests-rebased-onto-a-base-inside-the-runner-through-one-reusable-workflow.md)).
- The queue must not be fooled: nothing but the queue may satisfy it.
- Agent churn will grow, so the design must be able to test several pull requests at once later.

## Considered Options

- A GitHub Actions queue that tests each pull request rebased onto `master` in the runner & reports a required `queue`
  status, posted by our GitHub App, that GitHub's auto-merge waits for
- Keep "require branches to be up to date" & update branches (by hand, or with a bot)
- A third-party merge queue (eg: Mergify)
- A GitHub Actions queue that merges pull requests itself through the API
- GitHub's own merge queue

## Decision Outcome

Chosen option: "A GitHub Actions queue that reports a required `queue` status that auto-merge waits for", because it
tests every pull request on the latest `master` without pushing to it, leaves the merge to GitHub's own auto-merge, & is
a few workflows & a script we own.

Its shape:

- **Enabling auto-merge is joining the queue.** The queue only honours auto-merge enabled by a configured list of
  logins, recorded by GitHub on the pull request, rather than a label anyone with triage access could add. A push turns
  auto-merge off again, so the next approval, which an AI reviewer may give, can't merge code no human queued.
- **"Require branches to be up to date" is off.** The queue's pass on the latest `master` replaces it.
- **Only the App can pass a pull request.** The `queue` status is posted with the `brad-jones[bot]` App's token, & the
  ruleset requires it from that App, so a workflow running pull request code with the default token can't fake it.
  Events caused by the App's token also start workflows, which the default token's don't.
- **A queue of lanes, one lane deep for now.** A lane is a base commit & an ordered list of pull requests on top of it,
  with the tree each is expected to leave on `master`. A depth of one tests one pull request at a time. More depth means
  batching, with bisection over the lane's prefixes to find a culprit, without changing the model.
- **Its state lives in a pinned noticeboard issue**, as JSON in a hidden comment under a table people can read. The
  queue rebuilds what it can't trust from the pull requests themselves.

We rejected "keep up to date branches", because every update is a push that dismisses approvals & re-runs every AI
review, for every open pull request, on every merge.

We rejected "a third-party merge queue", because we don't want to depend on an outside service for merging.

We rejected "the queue merges pull requests itself", because then the queue's token decides what merges. With auto-merge
the decision stays with the maintainer who enabled it, & every other ruleset rule (approval, resolved threads) still
applies.

We rejected "GitHub's own merge queue", because it isn't available to repositories owned by a personal account.

### Consequences

- Good, because what merges was tested on the `master` it merges into, with no push to its branch.
- Good, because the human decision is one click, "Enable auto-merge", & can be granted to the App later for dependency
  updates by adding it to the configured list.
- Good, because the queue's state & every pull request's place in it are visible, on the noticeboard & as a status.
- Neutral, because a status is attached to a commit, not to a (head, base) pair, so the queue has to clear passes itself
  when `master` moves.
- Bad, because one pull request at a time limits throughput to about one merge per full test run (about 12 minutes).
- Bad, because the ruleset can no longer stop a stale pull request from merging on its own: that relies on the queue
  running & on `queue` being required.
- Bad, because the queue's workflows & script are ours to maintain.

### Confirmation

The `Default` ruleset requires only `queue` (the `brad-jones[bot]` App) with strict status checks off. The queue itself
requires each pull request's own checks to have passed. `docs/merge-queue.md` documents those settings.
`scripts/merge-queue.test.ts` covers the queue's decisions: ordering, eligibility, invalidation, clearing passes when
`master` moves & release timeouts.

## More Information

Proposed by the OpenSpec change `add-merge-queue`, modelled on
[this write-up](https://alatas.dev/blog/ai-agents-made-my-personal-github-repo-need-a-merge-queue.html) & on
[Mergify's notes on queues for AI agents](https://mergify.com/blog/merge-queues-and-ai-coding-agents). To be accepted
once two pull requests have merged through the queue one after the other, each tested on the `master` of its time. The
end to end tests run only in the queue, see
[ADR-0058](0058-run-fast-checks-on-every-pull-request-push-and-the-end-to-end-matrix-only-in-the-merge-queue.md).

Accepted on 2026-12-23, when `add-merge-queue` was implemented. At the maintainer's request it was accepted with the
change rather than after its rollout, so the checks that need the queue running on `master` (two PRs merging one after
the other, each tested on the `master` of its time) come after acceptance, & anything they find is fixed as a bug.

On 2026-12-23 the `pr-gate` check was dropped from the ruleset & from the queue, which reads each pull request's own
checks instead, see
[ADR-0060](0060-never-hold-a-ci-runner-to-wait-for-our-own-jobs-and-wait-in-the-merge-queues-ticks-instead.md).

On 2026-12-23 doup's own pushes to its own pull requests stopped turning auto-merge off, & the queue started having doup
rebuild its queued pull requests that conflict, see
[ADR-0062](0062-let-doup-rebuild-its-own-queued-pull-requests-and-keep-them-queued-through-its-own-pushes.md).
