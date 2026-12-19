---
name: watch-pr
description: >-
  Push the current work to a pull request & shepherd it until CI is green and the Copilot reviewer is happy. Use when
  the user types "/watch-pr", or asks to open a PR and watch it, babysit a PR, or get a PR through CI and Copilot
  review. Do not use it for reviewing someone else's PR or for merging.
---

# Watch PR

Take the current work from local commits to a green, reviewed pull request, using only the `gh` and `git` CLIs.

Deterministic checks (CI) always run **before** the Copilot review, because Copilot reviews cost money. Never request a
review while CI is red or still running.

## Stop conditions

Stop the loop and report to the user, as soon as any of these is true:

- The PR is closed or merged (`gh pr view --json state -q .state` is not `OPEN`).
- The reviewer says something to the effect of "Needs a closer look...", "Human review is needed...".
- You are going in circles, ie: the reviewer asks for something you already fixed, or CI fails again on the same thing
  you already tried to fix.
- You have used the max of **10 turns**. A turn is one pass through steps 3 to 6 (a CI fix attempt counts as a turn
  too). Keep count & tell the user how many are left when you stop.
- CI is green and the reviewer has no outstanding concerns. This is success, not a failure.

Never merge the PR, that is the user's decision.

## 1. Push to a branch

- Use the current branch. You may already be on a feature branch (eg: a worktree), do **not** create another one.
- Only if you are on the default branch (`gh repo view --json defaultBranchRef -q .defaultBranchRef.name`), create a
  branch first.
- Commit any uncommitted work with the `git-commit` skill, so all commit messages are Conventional Commits.
- Push: `git push -u origin HEAD`.

### When signing or pushing fails

Commits are signed via 1Password, which times out when the user is not at the keyboard. If `git commit` fails on
signing, retry it unsigned with `git -c commit.gpgsign=false commit ...`. Unsigned is fine, don't stop to wait.

The SSH remote goes through 1Password too, so if `git push` fails the same way, push over HTTPS with the user's token.
Hand the token to git through `gh`'s credential helper in the environment, never in the URL or arguments, as those show
up in process listings:

```bash
GH_TOKEN="$(gh auth token -u brad-jones)" git -c credential.helper= -c 'credential.helper=!gh auth git-credential' \
  push https://github.com/<owner>/<repo>.git HEAD:<branch>
```

Use this for every push in the loop when SSH is unavailable. Never echo the token or put it in a commit, a file, the git
config or the remote.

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

### If a check fails

1. Find the failed run: `gh pr checks --json name,state,link` then `gh run view <run-id> --log-failed`.
2. Reproduce & fix it locally with the repo's own tooling (see the Taskfile), not by guessing.
3. Commit the fix with the `git-commit` skill, push, and go back to the start of step 3.

Fix the cause. Never disable, skip or loosen a check to get green.

## 4. Request the Copilot review

Only once CI is green:

```bash
gh pr edit --add-reviewer "@copilot"
```

Note the time of the request, it is how you tell a new review from an old one.

## 5. Wait for the review

Reviews usually take a few minutes. Rather than polling, block on events (needs a recent `gh`, so check that `gh event
listen --help` works, otherwise poll the command below every ~30 seconds):

```bash
gh event listen --resource <pr-url> --timeout 10m \
  --event com.github.pull_request.review.submitted.v1,com.github.pull_request.state.changed.v1
```

It exits after the first event, and exits with status 8 on timeout. Events carry no details and are not replayed, so
after it returns (and right after it attaches, in case the review landed first) read the current state: is the PR still
open, and is there a Copilot review newer than your request?

```bash
gh api --paginate "repos/<owner>/<repo>/pulls/<n>/reviews" \
  --jq '.[] | select(.user.login | test("copilot"; "i")) | {id, state, submitted_at, commit_id, body}' | tail -n 1
```

`--paginate` is required, the endpoint returns 30 reviews per page, oldest first, and `--jq` runs per page, so take the
last line of the combined output rather than using `last` inside the filter.

If there is no new review after ~10 minutes, tell the user and stop. Also re-check the stop conditions while waiting (PR
closed or merged).

Read the review body and its inline comments:

```bash
gh api --paginate "repos/<owner>/<repo>/pulls/<n>/reviews/<review-id>/comments"
```

- If the review body or comments match a "needs a human" stop condition, stop & report.
- If the review has no concerns, you are done.
- Compare every concern with what you have already fixed in earlier turns, if it is the same concern again you are going
  in circles, stop & report.
- Judge each concern on its merits. A concern that is wrong or not worth it is answered with a reply that explains why
  (and no commit), rather than a change made just to appease the reviewer.

## 6. Address the feedback

Each discrete concern is its own commit. Never bundle several concerns in one "fix review comments" commit.

For each concern, in turn:

1. Make the smallest change that resolves it, & verify it with the repo's own checks.
2. Commit just that change with the `git-commit` skill (stage only the files for this concern).
3. Push.
4. Reply to that comment, linking the commit that resolves it:

   ```bash
   gh api -X POST "repos/<owner>/<repo>/pulls/<n>/comments/<comment-id>/replies" \
     -f body="Fixed in https://github.com/<owner>/<repo>/commit/<sha>"
   ```

   Use the full commit URL (a bare short SHA is not always linked). Add a sentence if the fix isn't obvious. Replies to
   review comments need the numeric `id` of the inline comment, not the review's id.

Review-level concerns that have no inline comment are answered with `gh pr comment <n> --body "..."`.

Once every concern has a commit & a reply, go back to step 3. When CI is green again, re-request the review with `gh pr
edit --add-reviewer "@copilot"` (Copilot only reviews again when asked) and repeat from step 5.

## Reporting

When you stop, for any reason, tell the user briefly: why you stopped, the PR URL, the CI state, how many turns were
used, and anything left that needs a human.
