# Tasks

## 1. Mergeable script

- [x] 1.1 Write `scripts/pr-mergeable.ts` (shebang, executable, Crust with `help()` & `schema()`), exporting a single
      read of a PR's `mergeable`, a `settle` poller (returns `mergeable`, `conflicting` or `undetermined` after a limit)
      & a `watch` poller (returns `conflicting`, or `finished` once a "run finished" check says so), with the clock, the
      sleep & the GitHub calls injected, & API errors retried with back-off. Its CLI has `watch` (`--pr`, `--run-id`,
      `--interval` default 30s) & `gate` (`--pr`, `--interval`, `--timeout` default 5m) subcommands that write a
      `::error::` annotation & a step summary for a conflict or an undetermined answer, & exit non-zero for them. Verify
      with `bun scripts/pr-mergeable.ts --help`.
- [x] 1.2 Add `scripts/pr-mergeable.test.ts`. For `settle`: passes on the first `MERGEABLE`; keeps polling through
      `UNKNOWN` then passes; fails on `CONFLICTING`; fails as undetermined when the limit runs out. For `watch`: keeps
      going after `MERGEABLE`; fails on a `CONFLICTING` that appears late; finishes once every other job is done, while
      still `MERGEABLE` or `UNKNOWN`; ignores its own job; survives an API error or rate limit. Verify with `pixi run --
      bun test scripts/pr-mergeable.test.ts`.
- [x] 1.3 Add `conflict-watch` & `conflict-gate` tasks to `taskfiles/review.yaml` (require `PR_NUMBER`, & `RUN_ID` for
      the watch; depend on `:init:bun`; pass `INTERVAL`/`TIMEOUT` through; with `desc` & `summary` like their
      neighbours). Verify with `pixi run -- task --summary review:conflict-watch` & against an open, mergeable PR: `pixi
      run -- task review:conflict-gate PR_NUMBER=<n>` exits 0.

## 2. Approval refuses a conflict

- [x] 2.1 In `scripts/auto-approve.ts`, beside the `superseded` check just before approving, settle the PR's `mergeable`
      with `pr-mergeable.ts`'s `settle` (short limit), & end with result `conflicting` (no approval) when it conflicts.
      Document the new result in its task's `summary`. Verify with a test in `scripts/auto-approve.test.ts` that a
      conflicting PR isn't approved, & that a mergeable one still is.

## 3. Pull request workflow

- [x] 3.1 Add a `conflict-watch` job to `.github/workflows/pr-checks.yaml`, gated on `needs-to-run` like `checks`, with
      `contents: read`, `pull-requests: read`, `actions: write` & `timeout-minutes: 120`. It runs `task
      review:conflict-watch` with the run's id, then an `if: failure()` step that runs `gh run cancel` on the run,
      following `ci-cd.yaml`'s `checks` job. Comment why it lasts the whole run & why no job may `need` it. Verify with
      `pixi run -- task lint` (which lints the workflows).
- [x] 3.2 In `review`, add `actions: write`, & before any reviewer is requested a step running `task
      review:conflict-gate`, followed by an `if: failure()` step that cancels the run. `review` keeps `needs:
      [needs-to-run, checks, test]`. Update the file's header comment to describe the watch, the gate & the approval
      check. Verify with `pixi run -- task lint`.
- [x] 3.3 Verify end to end on throwaway PRs that edit the same line: - merge one while the other's run is in its tests:
      the other's `conflict-watch` fails with the rebase message, its run is cancelled, & no Copilot, Codex or Claude
      review appears; - merge one while the other's run is in its reviews: its run is cancelled & it isn't approved; -
      rebase & push it: the new run reviews as normal, & `conflict-watch` passes once `approve` has finished.

## 4. watch-pr skill

- [x] 4.1 Update `.apm/skills/watch-pr/SKILL.md`: - Step 3 treats a failed `conflict-watch`, a `review` gate failure
      with the conflict reason, or an `approve` that ends `conflicting` as a conflict, & rebases (fetch, rebase onto
      `origin/<default branch>`, resolve, verify with the repo's checks, `git push --force-with-lease`). - Its "no
      checks reported" path checks `gh pr view --json mergeable` & rebases on `CONFLICTING`. - Step 4's list of
      `approve` results gains `conflicting`. - Unresolvable conflicts abort the rebase & become a stop condition. A
      rebase counts as a turn, but repeated rebases aren't "going in circles". Never merge the base into the branch.

      Verify by re-reading the skill against `specs/agent-skills/watch-pr/spec.md`, scenario by scenario.
- [x] 4.2 Regenerate the skill's copies with `pixi run -- apm install` & verify `git --no-pager diff --stat` shows the
      `.agents/` & `.claude/` copies & `apm.lock.yaml` changed to match, & nothing else.
