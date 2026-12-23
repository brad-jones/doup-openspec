---
status: accepted
date: 2026-12-23
decision-makers: Brad Jones
tags:
  - ci
  - automation
---

# Check pull requests rebased onto a base inside the runner, through one reusable workflow

## Context and Problem Statement

A pull request's checks & tests live in `.github/workflows/pr-checks.yaml`, tied to the `pull_request` event. They test
GitHub's merge commit (`refs/pull/<n>/merge`), take their commit range from the event, & sit beside the paid `review` &
`approve` jobs. The merge queue ([#88](https://github.com/brad-jones/doup-openspec/issues/88)) has to run the same gates
against the pull request on top of the **latest** `master`, which isn't the base the event saw, without pushing to the
pull request's branch & without a second copy of the gates. How should a pull request's code be put together & checked,
so both can share it?

## Decision Drivers

- One definition of what "checked" means, for pull request pushes, the merge queue & on-demand runs.
- Nothing may be pushed to an author's branch: the ruleset dismisses approvals on push & requires the last push to be
  approved by someone else.
- The code that runs must be the code that would merge, against a base the caller chooses.
- Pull request code must run with a read-only token & no stored credentials.

## Considered Options

- One reusable workflow, given a head & a base commit, that rebases the head onto the base inside each runner
- One reusable workflow that tests GitHub's merge commit, as `pr-checks.yaml` does today
- Push the rebased commits to a hidden ref (eg: `refs/queue/pr-<n>`) & test that
- Keep the jobs in `pr-checks.yaml` & copy them into the queue's workflow

## Decision Outcome

Chosen option: "One reusable workflow, given a head & a base commit, that rebases the head onto the base inside each
runner", because it lets any caller choose the base, pushes nothing, & keeps one set of gates.

We rejected "tests GitHub's merge commit", because GitHub only builds it against the base it last saw for the pull
request, so the queue couldn't choose the latest `master`.

We rejected "push to a hidden ref", because the job that pushes would need write access while handling pull request
content, & the refs need cleaning up. Rebasing the same two commits gives the same tree in every runner, so building the
commit once isn't needed.

We rejected "copy the jobs", because two copies of the gates drift, which is the thing the queue is meant to prevent.

### Consequences

- Good, because pull request runs, the merge queue & on-demand runs check exactly the same things.
- Good, because what is tested is the pull request's commits on top of the chosen base, the same tree a rebase or squash
  merge produces when it merges cleanly.
- Good, because the author's branch, its approvals & its review threads are never touched.
- Neutral, because every job that runs pull request code repeats the rebase, which costs seconds.
- Bad, because the rebased commits have new SHAs, so a result is identified by (head, base), or by the tested tree,
  rather than by a commit SHA.
- Bad, because the check run names on pull requests gain the calling job's prefix (eg: `ci / checks`).

### Confirmation

`.github/workflows/checks.yaml` is the only workflow that defines the lint, unit, integration & end to end jobs for pull
requests. `pr-checks.yaml` & the merge queue call it, & neither checks out pull request code itself. Its jobs that run
pull request code have `contents: read` & check out with `persist-credentials: false`.

## More Information

Proposed by the OpenSpec change `add-rebased-checks-workflow`. The merge queue that relies on it is `add-merge-queue`.

Accepted on 2026-12-23, when `add-rebased-checks-workflow` landed `.github/workflows/checks.yaml` &
`.github/actions/checkout-rebased`, & `pr-checks.yaml` started checking every pull request through them, on every runner
of the matrix. Anything its first real runs turn up is fixed as a bug, not by revisiting this decision.
