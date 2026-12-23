# Design

## Context

See proposal.md for why. Today `.github/workflows/pr-checks.yaml` runs `needs-to-run`, then `checks` & the `test` matrix
in parallel, then `review` (Copilot, Codex & Claude) once both pass, then `approve` (`scripts/auto-approve.ts`), which
runs when `review` succeeded or failed but not when it was skipped. `auto-approve.ts` already re-reads the PR just
before approving, & ends `superseded` if its head has moved. `pr-gate.yaml` (sloth) polls every check run on the head
commit every 10 seconds, & is the one required check. Drafts run none of it.

GitHub never starts a `pull_request` run for a PR that already conflicts with its base. So the only conflicts this
change can catch are ones that appear during a run, when another PR merges into `master`, & that can happen at any
moment of the run, not just at its start. GitHub's `mergeable` field is computed lazily: it reads `UNKNOWN` until GitHub
has worked it out, & asking for it is what prompts GitHub to work it out. A `MERGEABLE` answer is only true until
`master` next moves.

`ci-cd.yaml` already has a way to fail a run fast: its `checks` job ends with an `if: failure()` step that runs `gh run
cancel` on its own run.

## Goals / Non-Goals

**Goals:**

- No AI review is requested for a PR that conflicts with its base when the reviews would start.
- A conflict that appears at any point in the run, including during the reviews, stops what's left of the run, & the PR
  is never approved while it conflicts.
- Nothing waits on the watch, so it adds no time to a mergeable PR's run. Nothing acts on `UNKNOWN`.
- A conflicted run fails with one clear reason that says to rebase, so agents know what to do.
- The "is this PR mergeable?" read can be reused by the merge queue change (`add-merge-queue`).

**Non-Goals:**

- Detecting conflicts that appear after a run has finished. That is the merge queue's job.
- Re-running a PR's checks when `master` moves. `pull_request` runs only on PR events, & that stays so.
- Withdrawing a Copilot or Codex review that was already requested. Neither can be recalled.
- Rebasing PRs automatically.

## Decisions

```mermaid
flowchart LR
    S["push"] --> C["checks"]
    S --> T["test matrix"]
    S --> W["conflict-watch: polls until every other job has finished"]
    C --> G["review, step 1: gate. Poll until settled. MERGEABLE continues"]
    T --> G
    G --> R["Copilot, Codex, Claude"] --> A["approve: re-checks mergeable right before approving"]
    W -. "CONFLICTING at any point" .-> X["fail + gh run cancel"]
    G -. CONFLICTING .-> X
    G -. "still UNKNOWN after 5 min" .-> U["fail: undetermined"]
```

### A watch for the whole run, that nothing waits on

`conflict-watch` needs only `needs-to-run`, so it starts with `checks` & `test`. It keeps polling `mergeable` until
either GitHub says `CONFLICTING` (it fails & cancels the run, below) or every other job of the run has finished (it
passes). It learns the latter from the run's own jobs (`GET /repos/{owner}/{repo}/actions/runs/{run_id}/jobs`), ignoring
itself. `MERGEABLE` & `UNKNOWN` both mean "keep watching".

No job `needs` the watch. A job that needed it would wait for it, while it waited for that job to finish, & neither
would. So the watch can only stop a run, never let one through. Letting the reviews through is the gate's job.

- _Alternative: return on the first `MERGEABLE`_ (the first draft of this design). `master` can move at any moment
  after, & everything from the tests to the approval would go unguarded, as the Codex review of #92 pointed out.
- _Alternative: only a check at the start of `review`._ It guards the reviews' start but not the tests before it (which
  the watch can cut short) or the reviews & approval after it.
- _Alternative: a step inside `checks`._ It would hold up the lint & unit test results, & a PR with a lint failure would
  never be told it also conflicts.

### A gate at the start of `review`

The first step of `review`, before it requests any reviewer, polls `mergeable` until it settles:

- `MERGEABLE` lets the reviews start.
- `CONFLICTING` fails the step with the rebase message, & an `if: failure()` step cancels the run.
- `UNKNOWN` keeps polling, up to a 5 minute limit, then fails as **undetermined** with its own message. The watch has
  been asking GitHub since the run started, so GitHub's answer is almost always settled by then. The run is cancelled
  then too, as with a conflict, so `approve` (which still runs after a failed `review`) never acts on it.

The gate closes the gap between two of the watch's polls, so a review never starts on a stale answer.

### A last check in `approve`

`scripts/auto-approve.ts` already re-reads the PR just before approving, to end `superseded` if the head moved. It also
reads `mergeable` there (with the same settle logic & a short limit), & ends with a new result, `conflicting`, without
approving, if the PR conflicts (or `undetermined` if GitHub can't settle it within the limit). This holds even if a
cancel failed or the watch's last poll was just before the conflict. Like its other results, these leave the `approve`
job green: the run still fails visibly, as `conflict-watch` is still running until `approve` finishes & fails on its
next poll.

### Fail, then cancel the run

On `CONFLICTING` the watch (or the gate) writes a `::error::` annotation & a step summary ("conflicts with `master`,
rebase onto it") & exits non-zero. An `if: failure()` step then runs `gh run cancel` on the run, as `ci-cd.yaml`'s
`checks` does. The failing job ends **failed** with the reason, & the rest of the run ends **cancelled**: the tests, a
Claude review in progress, & `approve`. A run that was only cancelled would give an agent no reason. `pr-gate` sees the
failed & cancelled check runs & fails, as it should for a PR that can't merge.

### Polling & its cost

- **Interval: 30 seconds.** Every workflow's default token in a repo shares one allowance of 1,000 GitHub API requests
  an hour, & `pr-gate` already polls every 10 seconds. The watch makes 2 requests a poll (`mergeable` & the run's jobs),
  so about 240 an hour per run. A slower interval only delays the end of the watch (& so `pr-gate`) by up to 30 seconds.
- **API errors & rate limits** are retried with back-off & never fail the watch or the gate. A watch that can't reach
  GitHub keeps trying until its timeout.
- **Timeouts:** the watch job's `timeout-minutes` is 120, longer than the run's longest chain (`test` 45, `review` 30,
  `approve` 30). The gate's limit is 5 minutes. Both are flags with these defaults.
- `mergeable` only reports textual conflicts. `mergeStateStatus` is not used, as it also reports `BLOCKED` for missing
  approvals & pending checks, which are normal during a run.

### A script in `scripts/`, run through tasks

`scripts/pr-mergeable.ts` (Bun, Crust, `--help` & `schema()`) exports:

- a function that reads a PR's `mergeable` once (also used by `auto-approve.ts`, & later by the merge queue);
- a `settle` function that polls until `MERGEABLE` or `CONFLICTING`, or a limit runs out;
- a `watch` function that polls until `CONFLICTING` or a "run finished" check says so;

each with the clock, the sleep & the GitHub calls injected so they can be unit tested without a network. Its CLI has
`watch` & `gate` subcommands that map the outcome to the annotation, the step summary & the exit code. They are run as
`task review:conflict-watch` & `task review:conflict-gate` (both `PR_NUMBER=<n>`), in `taskfiles/review.yaml` beside
`auto-approve`. It talks to GitHub through `octokit`, as `scripts/auto-approve.ts` does, so it needs no new dependency.

### Job permissions

`conflict-watch` gets `contents: read`, `pull-requests: read` & `actions: write` (to read the run's jobs & cancel the
run). `review` gains `actions: write` for its cancel step. Neither runs PR code in the new steps: the checkout exists
only to run the script & the tasks from the PR's tree, as every other job in the workflow does.

### `watch-pr` rebases instead of fixing

The skill's step 3 learns three signals:

- the `conflict-watch` check, or the `review` job's gate, failed with the conflict reason;
- the `approve` job ended `conflicting`;
- no checks appear after a push & `gh pr view --json mergeable` reports `CONFLICTING`.

Each leads to a rebase onto `origin/<default branch>`, verification with the repo's own checks, & a `git push
--force-with-lease`. Linear history is required by the ruleset, so it rebases & never merges the base in. A rebase is a
turn, & a second rebase because the base moved again isn't "going in circles".

No ADR: this is a local change to one workflow, one script & one skill, & doesn't decide anything beyond them.

## Risks / Trade-offs

- [The watch holds a runner for the whole run, about 15 to 25 minutes] → It is the cheapest Linux runner & the repo's
  runners are free. It does take one of the concurrent job slots.
- [The watch & `pr-gate` together near the default token's hourly API allowance when many PRs run at once] → 30 second
  polling, retries with back-off, & failures that never fail a run. If it becomes a problem, the watch can use the App's
  token, which has its own allowance.
- [A conflict found during the reviews still spends what Copilot & Codex were already asked to do] → Accepted. Claude's
  review is cancelled, & the PR isn't approved.
- [A conflict that appears after the run has finished isn't caught] → The merge queue (`add-merge-queue`) tests every PR
  against the latest `master` before it merges.
- [The checks & tests of a conflicted PR are cancelled, so the author doesn't learn whether the change is broken in
  isolation] → Accepted. The author must rebase anyway, & the rebased push re-runs everything against the code it will
  merge with.
- [A rebase by `watch-pr` re-runs every paid review] → It already would. Every push re-runs them. The rebase is needed
  to merge at all.
- [GitHub's `mergeable` stays `UNKNOWN` during an incident] → The gate fails as undetermined after 5 minutes, without
  requesting reviews. A re-run or the next push tries again.

## Migration Plan

Rolling back means reverting the workflow, script, task, `auto-approve.ts` & skill edits. Nothing else depends on them
until the merge queue change lands.
