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

Three AI reviewers look at every PR: **Copilot**, **Claude** & **Codex**. You never request them yourself. The `review`
job in `.github/workflows/pr-checks.yaml` triggers all three, after every push, once the deterministic checks & tests
have passed (AI reviews cost money, so they only run on green code).

| Reviewer | Triggered by                  | Posts as                             | Where its verdict lives                                                                                                 |
| -------- | ----------------------------- | ------------------------------------ | ----------------------------------------------------------------------------------------------------------------------- |
| Claude   | runs inside the `review` job  | `claude[bot]`                        | a PR comment starting `<!-- claude-caveman-review -->`, plus inline comments                                            |
| Copilot  | `gh pr edit --add-reviewer`   | `copilot-pull-request-reviewer[bot]` | a PR review (with `commit_id`), plus inline comments                                                                    |
| Codex    | an `@codex review` PR comment | `chatgpt-codex-connector[bot]`       | a PR comment holding `<!-- codex-review-state:v1 {...} -->`, plus a PR review with inline comments if it found anything |

Never request a review yourself (`gh pr edit --add-reviewer`, an `@codex review` comment, re-running the `review` job).
The next push does that. Extra requests cost money & muddle which review belongs to which commit.

## Stop conditions

Stop the loop and report to the user, as soon as any of these is true:

- The PR is closed or merged (`gh pr view --json state -q .state` is not `OPEN`).
- A reviewer says something to the effect of "Needs a closer look...", "Human review is needed...".
- The reviewers contradict each other on a point that matters, & you can't settle it on the merits (see step 5).
- You are going in circles, ie: a reviewer asks for something you already fixed (or already answered), or CI fails again
  on the same thing you already tried to fix.
- No reviewer returned a review within the wait (see step 4).
- You have used the max of **10 turns**. A turn is one pass through steps 3 to 6 (a CI fix attempt counts as a turn
  too). Keep count & tell the user how many are left when you stop.
- CI is green and none of the reviewers that returned has an outstanding concern. This is success, not a failure.

Never merge the PR, that is the user's decision.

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

## 3. Wait for CI

```bash
gh pr checks --watch --fail-fast -i 2
```

**A PR with no checks is not a green PR.** Right after a push, `gh pr checks` can report `no checks reported` (or exit
before anything has been scheduled) because the runners have not picked the run up yet. So:

1. After every push, poll `gh pr checks` until at least one check exists. Retry every few seconds for up to ~2 minutes.
2. If still none after that, look at `gh run list --branch <branch>` & the workflow triggers. If the repo genuinely has
   no checks for this PR, tell the user & stop instead of treating it as green.
3. Only then run `gh pr checks --watch --fail-fast -i 2` and wait for it to finish.
4. When it returns, re-run `gh pr checks` and confirm every check is `pass` (or `skipping`), with none `pending`. A
   `--fail-fast` return means at least one check failed, an early return with pending checks means go back to step 1.

Exit codes of `gh pr checks`: `0` all passed, `1` something failed, `8` checks still pending.

The `review` job is one of the checks, & Claude reviews inside it, so when CI is green Claude has finished & Copilot &
Codex have been asked.

### If a check fails

1. Find the failed run: `gh pr checks --json name,state,link` then `gh run view <run-id> --log-failed`.
2. If only the `review` job failed, it is not a problem with the code (eg: a reviewer ran out of credits). Note from its
   log which reviewers were triggered & carry on to step 4 with those. Don't try to fix it, it is not yours to fix.
3. Otherwise reproduce & fix it locally with the repo's own tooling (see the Taskfile), not by guessing.
4. Commit the fix with the `git-commit` skill, push, and go back to the start of step 3.

Fix the cause. Never disable, skip or loosen a check to get green.

## 4. Wait for all three reviews

Always wait for **all three** reviewers before acting on any of them, so you can weigh their feedback together. But
reviews don't always come back (eg: a reviewer is out of credits), so wait at most **15 minutes**, counted from when the
`review` check completed (`gh pr checks --json name,completedAt`). After that, act on whichever reviews returned.

Only a review of the current head commit counts (`gh pr view --json headRefOid -q .headRefOid`). Older ones are for code
that has since changed.

### Shortcut: tell early whether Copilot is coming

Copilot's review runs as its own GitHub Actions run (workflow `Copilot`, run name `Running Copilot Code Review`, event
`dynamic`). It is not a check on the PR, but it can be found by branch & head commit, so there is no need to sit out the
whole 15 minutes to learn that Copilot is not coming:

```bash
gh run list --event dynamic --branch "$(git branch --show-current)" --limit 10 \
  --json databaseId,headSha,status,conclusion,createdAt,url \
  --jq '[.[] | select(.headSha == "<head commit>")] | first'
```

- **No such run**, 2 minutes after the `Request Copilot Review` step of the `review` job finished (`gh run view <review
  run-id> --json jobs`, the step's `completedAt`; the run id is in the `review` check's link): Copilot is not coming.
  Stop waiting for it.
- **`status` is `queued` or `in_progress`**: Copilot is coming. Keep waiting for it, it usually takes 5 to 15 minutes.
  Watch the run instead of polling the PR: `gh run watch <run-id> --exit-status`.
- **`conclusion` is `success`**: the review is posted (or about to be). Read it with the Copilot query below, retrying
  for a few seconds if it has not landed yet.
- **`conclusion` is `failure`, `cancelled` or `timed_out`**: Copilot is not coming. Stop waiting for it.

Only a finished run for the head commit settles it. Runs for older commits don't count, & a Copilot run never makes the
Claude or Codex wait shorter. Carry on waiting for those until they return or the 15 minutes are up, then act on
whatever returned.

Rather than polling, block on events (needs a recent `gh`, so check that `gh event listen --help` works, otherwise poll
the state below every ~30 seconds):

```bash
gh event listen --resource <pr-url> --timeout <time left of the 15m> \
  --event com.github.pull_request.review.submitted.v1,com.github.pull_request.state.changed.v1
```

It exits after the first event, & exits with status 8 on timeout. Events carry no details & are not replayed, & Codex's
summary is a comment, not a review, so after it returns (& right after it attaches, in case a review landed first) read
the current state of each reviewer below. Keep listening until all three have returned or the 15 minutes are up. Also
re-check the stop conditions while waiting (PR closed or merged).

`--paginate` is required on these endpoints, they return 30 items per page, oldest first, & `--jq` runs per page, so
take the last line of the combined output rather than using `last` inside the filter.

**Claude** has returned when there is a summary comment newer than the `review` check's `startedAt`:

```bash
gh api --paginate "repos/<owner>/<repo>/issues/<n>/comments" \
  --jq '.[] | select(.user.login == "claude[bot]" and (.body | startswith("<!-- claude-caveman-review -->"))) | {id, created_at, body}' | tail -n 1
```

**Copilot** has returned when there is a review whose `commit_id` is the head commit:

```bash
gh api --paginate "repos/<owner>/<repo>/pulls/<n>/reviews" \
  --jq '.[] | select(.user.login == "copilot-pull-request-reviewer[bot]") | {id, state, submitted_at, commit_id, body}' | tail -n 1
```

A body like "Copilot was unable to review this pull request..." (eg: out of quota) means Copilot is not coming, stop
waiting for it.

**Codex** has returned when its review state comment has a `code_review` with `status` `completed` & `commit_sha` equal
to the head commit:

```bash
gh api --paginate "repos/<owner>/<repo>/issues/<n>/comments" \
  --jq '.[] | select(.user.login == "chatgpt-codex-connector[bot]") | {id, created_at, updated_at, body}'
```

The state is the JSON in the `<!-- codex-review-state:v1 {...} -->` line of the comment starting `<!--
codex-pull-request-review-summary -->` (Codex edits that one comment in place, so check `updated_at`). With
`has_any_findings: false` Codex is happy (it also reacts 👍), otherwise its findings are in a review by the same bot
with `commit_id` equal to the head commit. A reply like "To use Codex here, create a Codex account..." after the latest
`@codex review` comment means Codex is not coming, stop waiting for it.

If none of the three returned within the 15 minutes, tell the user & stop.

## 5. Weigh the feedback together

Read each returned review in full, the summary & every inline comment:

```bash
gh api --paginate "repos/<owner>/<repo>/pulls/<n>/reviews/<review-id>/comments"
```

Claude's inline comments are posted as reviews of their own, so for Claude list the PR's inline comments instead & match
them to the links in its summary:

```bash
gh api --paginate "repos/<owner>/<repo>/pulls/<n>/comments" \
  --jq '.[] | select(.user.login == "claude[bot]") | {id, path, line, created_at, html_url, body}'
```

Then merge everything into one list of **distinct concerns**, grouping the comments from different reviewers that are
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

- If any review or comment matches a "needs a human" stop condition, stop & report.
- If no returned review has a concern left, you are done.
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
   review comments need the numeric `id` of the inline comment, not the review's id. Reply to declined concerns too,
   with your reasons: Claude reads the replies on its next run & treats a concern with a sound reason as resolved.

Concerns raised only in a review's summary, with no inline comment, are answered with `gh pr comment <n> --body "..."`.

Once every concern has a commit or a reasoned reply, go back to step 3. The push re-runs CI, & then the `review` job
requests all three reviews again, so repeat from step 4 when CI is green.

## Reporting

When you stop, for any reason, tell the user briefly: why you stopped, the PR URL, the CI state, how many turns were
used, which reviewers returned in the last round (& which didn't), the concerns you fixed & declined (& which reviewers
raised them), and anything left that needs a human.
