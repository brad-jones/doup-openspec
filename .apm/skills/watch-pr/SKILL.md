---
name: watch-pr
description: >-
  Push the current work to a pull request & shepherd it until CI is green and the AI reviewers (Copilot, Claude & Codex)
  are happy. Use when the user types "/watch-pr", or asks to open a PR and watch it, babysit a PR, or get a PR through
  CI and AI review. Do not use it for reviewing someone else's PR or for merging.
---

# Watch PR

Take the current work from local commits to a green, reviewed pull request, using only the `gh` and `git` CLIs.

## How reviews happen

Three AI reviewers look at every PR: **Copilot**, **Claude** & **Codex**. You never request them, wait for them or poll
for them. CI does all of that. After every push, once the deterministic checks & tests have passed (AI reviews cost
money, so they only run on green code), `.github/workflows/pr-checks.yaml` runs two more jobs:

- `review` asks all three to review the head commit. Claude reviews inside that job.
- `approve` runs `task review:auto-approve` (`scripts/auto-approve.ts`), which is deterministic. It waits for every
  reviewer that is going to return (it gives up on one that never starts), then:
  - if any review thread is unresolved, it ends without approving, & those threads are your work;
  - otherwise, if every reviewer that returned is happy, it approves the PR as `github-actions[bot]`.

So the `approve` check only finishes once the reviews are in, & **waiting for CI is waiting for the reviews**.

A push runs the fast checks only (lint, unit & integration tests). The end to end tests run in the **merge queue** (see
`docs/merge-queue.md`), once a maintainer queues the PR by enabling auto-merge. Every PR has a `queue` check (a commit
status) that says where it stands in the queue. It stays pending (eg: `waiting: auto-merge not enabled`) until the PR is
queued & has passed, so **never wait on the `queue` check**: CI is finished when every other check is.

A PR that conflicts with its base can't merge as it is, so its reviews would be wasted. So `review` first checks that
the PR can merge before it asks anyone, & `approve` checks once more before approving. On a conflict there the run fails
saying to rebase & the rest of it is cancelled. And when the base moves during a run & the PR now conflicts, the merge
queue cancels the run from outside (a cancelled run carries no message) & sets the PR's `queue` check to `conflicts with
master, rebase`. See [If the PR conflicts with its base](#if-the-pr-conflicts-with-its-base).

| Reviewer | Posts as                             | Resolves its own threads                                                           |
| -------- | ------------------------------------ | ---------------------------------------------------------------------------------- |
| Claude   | `claude[bot]`                        | yes, in the `review` job                                                           |
| Copilot  | `copilot-pull-request-reviewer[bot]` | yes                                                                                |
| Codex    | `chatgpt-codex-connector[bot]`       | no, the `review` job resolves the ones whose issues are fixed before it asks again |

Never request a review yourself (`gh pr edit --add-reviewer`, an `@codex review` comment, re-running the `review` job).
The next push does that. Extra requests cost money & muddle which review belongs to which commit. Never resolve a review
thread or approve the PR yourself either, the reviewers & the `approve` job do.

## Stop conditions

Stop the loop and report to the user, as soon as any of these is true:

- The PR is closed or merged (`gh pr view --json state -q .state` is not `OPEN`).
- The PR is a draft, as CI doesn't run on drafts (see step 2).
- A reviewer says something to the effect of "Needs a closer look...", "Human review is needed...".
- The reviewers contradict each other on a point that matters, & you can't settle it on the merits (see step 5).
- You are going in circles, ie: a reviewer asks for something you already fixed (or already answered), or CI fails again
  on the same thing you already tried to fix. A conflict again after a rebase, because the base moved again, is not
  going in circles: rebase again.
- GitHub couldn't settle whether the PR can merge (the `review` job's gate or the `approve` job ended undetermined).
- A rebase has conflicts you can't resolve with confidence (see
  [If the PR conflicts with its base](#if-the-pr-conflicts-with-its-base)).
- CI is green, but the PR is not approved & nothing is left for you to fix (see step 4), eg: no reviewer returned.
- You have used the max of **10 turns**. A turn is one pass through steps 3 to 6 (a CI fix attempt & a rebase each count
  as a turn too). Keep count & tell the user how many are left when you stop.
- CI is green & the PR is approved by `github-actions[bot]` on the head commit. This is success, not a failure, whether
  or not the PR is queued. Only if the user asked you to see the PR through the queue, carry on with
  [7. See it through the queue](#7-see-it-through-the-queue) instead.

Never merge the PR & never enable auto-merge on it (`gh pr merge --auto` or otherwise), those are the user's decisions.
Enabling auto-merge is what queues a PR, & only a maintainer may do it.

## 1. Push to a branch

- Use the current branch. You may already be on a feature branch (eg: a worktree), do **not** create another one.
- Only if you are on the default branch (`gh repo view --json defaultBranchRef -q .defaultBranchRef.name`), create a
  branch first.
- Commit any uncommitted work with the `git-commit` skill, so all commit messages are Conventional Commits.
- Push: `git push -u origin HEAD`.

## 2. Create the PR

Skip this if `gh pr view` already finds a PR for the branch.

```bash
gh pr create --base "$(gh repo view --json defaultBranchRef -q .defaultBranchRef.name)" --title "<title>" --body "<body>"
```

- The base is always the repo's default branch, never a hardcoded `main`.
- The title is a Conventional Commit style summary & the body says what changed & why. Add `--draft` only if the user
  asked.

**CI doesn't run on draft PRs.** `pr-checks.yaml` skips them, & run once the PR is marked ready for review. So if the PR
is a draft (`gh pr view --json isDraft -q .isDraft`), don't wait for checks: stop & tell the user CI starts when it's
marked ready (`gh pr ready`). Never mark it ready yourself unless the user asked.

## 3. Wait for CI

Don't use `gh pr checks --watch`: it would wait for the `queue` check too, which stays pending until a maintainer queues
the PR. Instead poll the checks every 30 seconds, leaving out `queue`, until none is pending or one has failed:

```bash
gh pr checks --json name,state,bucket \
  --jq '[.[] | select(.name != "queue")] | {total: length, pending: [.[] | select(.bucket == "pending")] | length, failed: [.[] | select(.bucket == "fail" or .bucket == "cancel") | .name]}'
```

**A PR with no checks is not a green PR.** Right after a push, `gh pr checks` can report `no checks reported` (or exit
before anything has been scheduled) because the runners have not picked the run up yet. So:

1. After every push, poll `gh pr checks` until at least one check exists. Retry every few seconds for up to ~2 minutes.
2. If still none after that, ask GitHub whether the PR conflicts with its base: `gh pr view --json mergeable -q
   .mergeable` (it can say `UNKNOWN` at first, so ask again after a few seconds until it says `MERGEABLE` or
   `CONFLICTING`). GitHub never starts a run for a PR that already conflicts, so on `CONFLICTING` rebase it (see
   [If the PR conflicts with its base](#if-the-pr-conflicts-with-its-base)). Otherwise look at `gh run list --branch
   <branch>` & the workflow triggers. If the repo genuinely has no checks for this PR, tell the user & stop instead of
   treating it as green.
3. Only then poll with the command above until `pending` is `0` or `failed` isn't empty. `bucket` is `pass`, `fail`,
   `pending`, `skipping` or `cancel`.
4. CI is finished & green when every check but `queue` is `pass` (or `skipping`). Something in `failed` means a check
   failed (see below). If `total` drops to `0` the run hasn't been scheduled again yet (eg: after a push), so go back
   to 1.

`gh pr checks` exits `8` while any check, `queue` included, is pending, so don't read its exit code as the outcome.

The `review` & `approve` jobs are checks too, so this wait also covers the reviews: when CI is green Claude has
reviewed, Copilot & Codex have either returned or been given up on, & the PR is approved if everyone who returned was
happy.

### If a check fails

1. Find the failed run: `gh pr checks --json name,state,link` then `gh run view <run-id> --log-failed`.
2. If the `review` job failed at its "Check the PR can merge" step saying the PR conflicts with its base, the code isn't
   broken: the base moved. The rest of the run is cancelled, so the cancelled checks aren't failures either. Rebase (see
   [If the PR conflicts with its base](#if-the-pr-conflicts-with-its-base)). If that step instead failed as undetermined
   (GitHub couldn't say whether it can merge), the rest of the run is cancelled too & nothing is wrong with the code
   either: stop & tell the user, as a re-run of the job or the next push tries again.
3. If the run's checks were **cancelled** with nothing failed, the merge queue may have stopped it because the base
   moved. Ask GitHub whether the PR conflicts: `gh pr view --json mergeable -q .mergeable` (it can say `UNKNOWN` at
   first, so ask again after a few seconds until it says `MERGEABLE` or `CONFLICTING`, for a minute or two), & read the
   `queue` check's description (`gh pr checks --json name,description -q '.[] | select(.name == "queue")'`). If either
   says it conflicts (`CONFLICTING`, or `conflicts with master`), rebase. Otherwise, or if GitHub never settles, don't
   rebase: stop & tell the user the run was cancelled.
4. If only the `review` or `approve` job failed, it is not a problem with the code (eg: a reviewer ran out of credits,
   or the script hit an API error). Don't try to fix it, it is not yours to fix. Carry on to step 4 once the other
   checks are done, & tell the user about it when you report.
5. Otherwise reproduce & fix it locally with the repo's own tooling (see the Taskfile), not by guessing.
6. Commit the fix with the `git-commit` skill, push, and go back to the start of step 3.

Fix the cause. Never disable, skip or loosen a check to get green.

### If the PR conflicts with its base

A conflict is never a code failure to fix: rebase the branch onto the latest base branch. The repo requires a linear
history, so **never merge the base into the branch**.

1. `git fetch origin` & `git rebase origin/<default branch>` (the default branch from step 1).
2. Resolve each conflict, keeping what both sides meant. If you can't resolve one with confidence (eg: both sides
   changed the same logic in different ways), `git rebase --abort`, push nothing, & stop: tell the user which files
   conflict.
3. Verify the rebased branch with the repo's own checks (see the Taskfile), as the code it now sits on is new.
4. `git push --force-with-lease`, so a push you haven't seen is never overwritten, & go back to the start of step 3.

The rebase counts as a turn. If the new run conflicts again because the base moved again, rebase again.

## 4. Read the outcome

Once CI is done, work out where the PR stands. Only the current head commit counts (`gh pr view --json headRefOid -q
.headRefOid`).

1. **Approved?** The PR has an `APPROVED` review by `github-actions[bot]` whose `commit_id` is the head commit. This is
   success, stop (or, only if the user asked for it, go on to [step 7](#7-see-it-through-the-queue)).

   ```bash
   gh api --paginate "repos/<owner>/<repo>/pulls/<n>/reviews" \
     --jq '.[] | select(.user.login == "github-actions[bot]" and .state == "APPROVED") | {commit_id, submitted_at}'
   ```

2. **Unresolved review threads?** If not approved, these are what is left for you to fix (the `approve` job stops at
   them). List them, with the first comment of each:

   ```bash
   gh api graphql --paginate -F owner='<owner>' -F name='<repo>' -F number=<n> -f query='
     query($owner: String!, $name: String!, $number: Int!, $endCursor: String) {
       repository(owner: $owner, name: $name) {
         pullRequest(number: $number) {
           reviewThreads(first: 100, after: $endCursor) {
             pageInfo { hasNextPage endCursor }
             nodes { id isResolved isOutdated path line comments(first: 20) { nodes { databaseId url body author { login } } } }
           }
         }
       }
     }' --jq '.data.repository.pullRequest.reviewThreads.nodes[] | select(.isResolved | not)'
   ```

3. **Neither?** Then the `approve` job's result says why. Its log ends with a line `<result>: <reason>` (`gh run view
   <run-id> --log`, or the job's summary):
   - `no-reviews`: no reviewer returned. Stop & tell the user.
   - `concerns:<who>`: a reviewer has concerns but left no thread. Read its summary (Claude's is the newest PR comment
     starting `<!-- claude-caveman-review -->`, Copilot's the body of its latest review, Codex's its latest comment) &
     treat what it says as the concerns. If you can't tell what to change, stop & tell the user.
   - `superseded`: a newer push replaced this commit. Go back to step 3.
   - `conflicting`: the PR conflicts with its base, so it wasn't approved. Rebase (see
     [If the PR conflicts with its base](#if-the-pr-conflicts-with-its-base)).
   - `undetermined`: GitHub couldn't say whether the PR can merge, so it wasn't approved. Stop & tell the user, as a
     re-run of the `approve` job tries again.

## 5. Weigh the feedback together

Read every open thread in full (step 4 listed them with all their comments). Each thread's author is the first comment's
`author.login`.

Then merge everything into one list of **distinct concerns**, grouping the threads from different reviewers that are
about the same problem, & note who raised each one. Weigh them holistically:

- **Raised by all three:** a strong signal. Fix it, unless you are sure it is wrong, in which case explain why in detail
  on each comment.
- **Raised by two:** a good signal. Fix it unless it is clearly wrong or not worth it.
- **Raised by one:** judge it on its merits. Reviewers see different things, so a lone finding can still be right.
- **Contradictory:** reviewers ask for opposite things on the same point (eg: one says add it, another says remove it).
  Settle it on the merits if one side is clearly right & reply to the other explaining why. If you can't, or the
  reviewers broadly disagree with each other about the PR, stop & ask for a human review.

Different reviewers finding different things is normal & not a disagreement. A reviewer that has no concerns is not
disagreeing with one that has.

Then, before changing anything:

- If any comment matches a "needs a human" stop condition, stop & report.
- Compare every concern with what you have already fixed or answered in earlier turns. If it is the same concern again
  you are going in circles, stop & report.
- A concern that is wrong or not worth it is answered with a reply that explains why (& no commit), rather than a change
  made just to appease a reviewer.

## 6. Address the feedback

Each distinct concern is its own commit. Never bundle several concerns in one "fix review comments" commit.

1. For each concern, in turn, make the smallest change that resolves it, verify it with the repo's own checks, & commit
   just that change with the `git-commit` skill (stage only the files for this concern).
2. Push once, after all the commits are made. Every push re-runs CI & all three reviews, so don't push per concern.
3. Reply to **every** comment about each concern, from every reviewer that raised it, linking the commit that resolves
   it:

   ```bash
   gh api -X POST "repos/<owner>/<repo>/pulls/<n>/comments/<comment-id>/replies" \
     -f body="Fixed in https://github.com/<owner>/<repo>/commit/<sha>"
   ```

   Use the full commit URL (a bare short SHA is not always linked). Add a sentence if the fix isn't obvious. Replies to
   review comments need the numeric `databaseId` of the thread's comment (the REST `id`). Reply to declined concerns
   too, with your reasons: Claude reads the replies on its next run & treats a concern with a sound reason as resolved.
   Don't resolve any thread yourself, the reviewers do that on their next run.

Concerns raised only in a reviewer's summary, with no thread, are answered with `gh pr comment <n> --body "..."`.

Once every concern has a commit or a reasoned reply, go back to step 3. The push re-runs CI, & then the `review` &
`approve` jobs run again, so repeat from step 4 when CI is green.

## 7. See it through the queue

Only when the user asked you to see the PR through the merge queue. Otherwise stop at success as above.

1. If auto-merge isn't enabled (`gh pr view --json autoMergeRequest -q .autoMergeRequest` is empty), the PR isn't
   queued. Never enable it yourself: stop & tell the user it is ready for them to enable auto-merge.
2. Otherwise poll every minute until the PR merges or the queue fails it:

   ```bash
   gh pr view --json state -q .state
   gh pr checks --json name,state,link --jq '.[] | select(.name == "queue")'
   ```

   - `state` is `MERGED`: the queue passed it & it merged. Stop & report it as merged.
   - `queue` is pending: it waits its turn or is being tested (its description says which), keep polling.
   - `queue` failed: read the run it links to (`link`, the status's `target_url`) with `gh run view <run-id>
     --log-failed`. If it says the PR conflicts with master, rebase (see
     [If the PR conflicts with its base](#if-the-pr-conflicts-with-its-base)). If it says it passed but didn't merge,
     the queue's run is fine & GitHub blocked the merge, eg: a new review thread: handle that as in step 4. Otherwise
     fix the cause like any failed check, with its own commit. Push, wait for CI as in step 3, & then stop: the push
     (and the failure) turned auto-merge off, so the PR is out of the queue until a maintainer enables auto-merge again.
     Say so when you report.
   - the PR is closed, or auto-merge was turned off without a failure: stop & report it.

This counts as a turn like any other fix, & the turn limit still applies.

## Reporting

When you stop, for any reason, tell the user briefly: why you stopped, the PR URL, the CI state & whether the PR is
approved, how many turns were used, the `approve` job's result (& which reviewers didn't return) in the last round, the
concerns you fixed & declined (& which reviewers raised them), and anything left that needs a human.

On success, say the PR is ready to be queued: a maintainer enables auto-merge to queue it, & its end to end tests run in
the queue, on the latest master, before it merges. If you saw it through the queue, say whether it merged, or failed &
is waiting for auto-merge to be enabled again.
