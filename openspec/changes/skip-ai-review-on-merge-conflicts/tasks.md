# Tasks

## 1. Conflict watch script

- [ ] 1.1 Write `scripts/pr-mergeable.ts` (shebang, executable, Crust with `help()` & `schema()`), exporting a single
      read of a PR's `mergeable` & a poller that returns `mergeable`, `conflicting` or `undetermined`, with the clock &
      the GitHub call injected. Its CLI takes `--pr`, `--interval` (default 10s) & `--timeout` (default 15m), writes a
      `::error::` annotation & a step summary for the conflict & undetermined cases, & exits non-zero for them. Verify
      with `bun scripts/pr-mergeable.ts --help`.
- [ ] 1.2 Add `scripts/pr-mergeable.test.ts` covering: passes on the first `MERGEABLE`; keeps polling through `UNKNOWN`
      then passes; fails on `CONFLICTING`, including after some `UNKNOWN`s; fails as undetermined when the limit runs
      out while still `UNKNOWN`. Verify with `pixi run -- bun test scripts/pr-mergeable.test.ts`.
- [ ] 1.3 Add a `conflict-watch` task to `taskfiles/review.yaml` (requires `PR_NUMBER`, depends on `:init:bun`, passes
      `INTERVAL`/`TIMEOUT` through, with `desc` & `summary` like its neighbours). Verify with `pixi run -- task
      --summary review:conflict-watch`, & with a dry run against an open, mergeable PR: `pixi run -- task
      review:conflict-watch PR_NUMBER=<n>` exits 0.

## 2. Pull request workflow

- [ ] 2.1 Add a `conflict-watch` job to `.github/workflows/pr-checks.yaml`, gated on `needs-to-run` like `checks`, with
      `contents: read`, `pull-requests: read` & `actions: write`. It runs `task review:conflict-watch`, then an `if:
      failure()` step that runs `gh run cancel` on the run, following `ci-cd.yaml`'s `checks` job. Comment why it runs
      in parallel & why it cancels. Verify with `pixi run -- task lint` (which lints the workflows).
- [ ] 2.2 Make `review` need `conflict-watch` as well as `checks` & `test`, & update the file's header comment to
      describe the watch. Verify by reading the job graph in `pr-checks.yaml`: `approve` still only runs after `review`
      succeeded or failed, so a failed watch can't lead to an approval.
- [ ] 2.3 Verify end to end on a throwaway pair of PRs that edit the same line: open both, merge one while the other's
      run is in its tests, & confirm the other's `conflict-watch` fails with the rebase message, its run is cancelled, &
      no Copilot, Codex or Claude review appears. Then rebase & push it, & confirm the new run reviews as normal.

## 3. watch-pr skill

- [ ] 3.1 Update `.apm/skills/watch-pr/SKILL.md`. Step 3 handles a failed `conflict-watch` by rebasing (fetch, rebase
      onto `origin/<default branch>`, resolve, verify with the repo's checks, `git push --force-with-lease`). Its "no
      checks reported" path checks `gh pr view --json mergeable` & rebases on `CONFLICTING`. Unresolvable conflicts
      abort the rebase & become a stop condition. A rebase counts as a turn but repeated rebases aren't "going in
      circles". Never merge the base into the branch. Verify by re-reading the skill against
      `specs/agent-skills/watch-pr/spec.md`, scenario by scenario.
- [ ] 3.2 Regenerate the skill's copies with `pixi run -- apm install` & verify `git --no-pager diff --stat` shows the
      `.agents/` & `.claude/` copies & `apm.lock.yaml` changed to match, & nothing else.
