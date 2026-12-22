# Design

## Context

See proposal.md for why. Today `.github/workflows/pr-checks.yaml` runs `needs-to-run`, then `checks` & the `test` matrix
in parallel, then `review` (Copilot, Codex & Claude) once both pass, then `approve` (`scripts/auto-approve.ts`), which
runs when `review` succeeded or failed but not when it was skipped. `pr-gate.yaml` (sloth) waits for every check run on
the head commit & is the one required check.

GitHub never starts a `pull_request` run for a PR that already conflicts with its base. So the only conflicts this
change can catch are ones that appear during a run, when another PR merges into `master`. GitHub's `mergeable` field is
computed lazily: it reads `UNKNOWN` until GitHub has worked it out, & asking for it is what prompts GitHub to work it
out.

`ci-cd.yaml` already has a way to fail a run fast: its `checks` job ends with an `if: failure()` step that runs `gh run
cancel` on its own run.

## Goals / Non-Goals

**Goals:**

- No AI review is requested for a PR that conflicts with its base by the time its checks & tests finish.
- The watch adds no time to a mergeable PR's run, & never acts on `UNKNOWN`.
- A conflicted run ends with one clear failure (the watch) & says to rebase, so agents know what to do.
- The "is this PR mergeable?" logic can be reused by the merge queue change (`add-merge-queue`).

**Non-Goals:**

- Detecting conflicts that appear after a run has finished. That is the merge queue's job.
- Re-running a PR's checks when `master` moves. `pull_request` runs only on PR events, & that stays so.
- Rebasing PRs automatically.

## Decisions

### A separate job, in parallel with `checks` & `test`

`conflict-watch` needs only `needs-to-run`, so it starts with `checks` & `test` & has the whole of their run (usually 2
to 12 minutes) for GitHub to settle `mergeable`. `review` gains `needs: [needs-to-run, checks, test, conflict-watch]`.

- _Alternative: a step at the start of `review`_ (as #86 first suggested). It would add its polling to every run's
  critical path, & with only seconds to settle it would have to act on `UNKNOWN` as "not conflicting".
- _Alternative: a step inside `checks`._ It would hold up the lint & unit test results, & a PR with a lint failure would
  never be told it also conflicts.

### Fail the watch, then cancel the run

On `CONFLICTING` the watch's script writes a `::error::` annotation & a step summary ("conflicts with `master`, rebase
onto it") & exits non-zero. An `if: failure()` step then runs `gh run cancel` on the run, as `ci-cd.yaml`'s `checks`
does. The watch job ends **failed** with the reason, & everything else ends **cancelled**. A run that was only cancelled
would give an agent no reason. Cancelling saves runner time & stops `review` from starting.

If cancelling itself fails, `review` still doesn't run: its `needs` requires the watch to succeed. Because `review` is
then skipped, not failed, `approve`'s existing condition (`review` succeeded or failed) keeps it from running too. So a
conflicted PR is never approved, whether or not the cancel worked. `pr-gate` sees the failed & cancelled check runs &
fails, as it should for a PR that can't merge.

### Poll until settled, with a generous limit

The script asks GitHub for the PR's `mergeable` every 10 seconds:

- `MERGEABLE` passes straight away.
- `CONFLICTING` fails as above.
- `UNKNOWN` keeps polling, up to a 15 minute limit (longer than the slowest `test` leg). After that the watch fails as
  **undetermined**, with its own message, rather than guessing either way.

`mergeable` only reports textual conflicts. `mergeStateStatus` is not used, as it also reports `BLOCKED` for missing
approvals & pending checks, which are normal during a run. Both the interval & the limit are flags with these defaults.

### A script in `scripts/`, run through a task

`scripts/pr-mergeable.ts` (Bun, Crust, `--help` & `schema()`) exports:

- a function that reads a PR's `mergeable` once;
- a function that polls until it settles or the limit runs out, with the clock & the GitHub call injected so it can be
  unit tested without a network;
- the CLI, which runs the poller & maps its outcome to the annotation, the step summary & the exit code.

It is run as `task review:conflict-watch PR_NUMBER=<n>`, in `taskfiles/review.yaml` beside `auto-approve`. It talks to
GitHub through `octokit`'s GraphQL client, as `scripts/auto-approve.ts` does, so it needs no new dependency. The merge
queue change will import the single-read function to show conflicts on its noticeboard.

### Job permissions

`conflict-watch` gets `contents: read`, `pull-requests: read` & `actions: write` (to cancel its own run). It runs no PR
code: the checkout exists only to run the script & the task from the PR's tree, as every other job in the workflow does.

### `watch-pr` rebases instead of fixing

The skill's step 3 learns two signals:

- the `conflict-watch` check failed with the conflict reason;
- no checks appear after a push & `gh pr view --json mergeable` reports `CONFLICTING`.

Both lead to a rebase onto `origin/<default branch>`, verification with the repo's own checks, & a `git push
--force-with-lease`. Linear history is required by the ruleset, so it rebases & never merges the base in. A rebase is a
turn, & a second rebase because the base moved again isn't "going in circles".

No ADR: this is a local change to one workflow & one skill, & doesn't decide anything beyond it.

## Risks / Trade-offs

- [The base moves again after the watch has passed, & the PR is reviewed though it now conflicts] → Accepted. The window
  is the review job's few minutes, & the merge queue (`add-merge-queue`) catches it before merge.
- [The checks & tests of a conflicted PR are cancelled, so the author doesn't learn whether the change is broken in
  isolation] → Accepted. The author must rebase anyway, & the rebased push re-runs everything against the code it will
  merge with.
- [A rebase by `watch-pr` re-runs every paid review] → It already would. Every push re-runs them. The rebase is needed
  to merge at all.
- [GitHub's `mergeable` stays `UNKNOWN` during an incident] → The watch fails as undetermined after 15 minutes. A re-run
  or the next push tries again.

## Migration Plan

Rolling back means reverting the workflow, script, task & skill edits. Nothing else depends on them until the merge
queue change lands.
