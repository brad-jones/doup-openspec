# Tasks

## 1. Queue logic (pure, no network)

- [ ] 1.1 Add `.github/merge-queue.yaml` (`allowed-enablers: [brad-jones]`, `depth: 1`, `release-timeout-minutes: 10`,
      with comments) & a zod schema for it in `scripts/merge-queue.ts` that rejects a `depth` other than 1 with "not
      supported yet, see docs/merge-queue.md". Verify with a unit test for a valid file, a missing key & `depth: 2`.
- [ ] 1.2 Define the `Snapshot` (PRs with number, head, base ref, draft, head repository, `autoMergeRequest.enabledBy`,
      review decision, unresolved thread count, `pr-gate` conclusion, mergeable & current `queue` status; `master`'s SHA
      & tree; noticeboard state; config; & for a report the run id, test result & tree), the lane state (`{ version,
      lane, history }`) & the action types, & export a pure `decide(snapshot)`. Verify with `pixi run -- bun test
      scripts/merge-queue.test.ts` covering each scenario in `specs/ci/merge-queue/spec.md`: enabler allowed or not;
      each "waiting" reason; fork refused; lowest number first & the lane keeping its place; a pass only on unchanged
      head, `master` & auto-merge; a stale pass cleared when `master` moves; failure & timeout turning auto-merge off; a
      cancelled or vanished run dropping its lane; the release PR passed only when built from `master`; & a next tick
      dispatched whenever ready work remains.
- [ ] 1.3 Export pure noticeboard functions: render the body (lane, queue in order with reasons, last 20 outcomes, the
      hidden state comment) & parse the state back, returning an empty state for missing or invalid JSON. Verify with
      unit tests for round-tripping, a hand-edited body & a body without the comment.
- [ ] 1.4 Export pure status helpers that build each `queue` description (at most 140 characters, eg: "2nd in the queue,
      behind #41") & skip a status identical to the current one. Verify with unit tests, including the length cap.

## 2. Queue CLI & tasks

- [ ] 2.1 Add the GitHub side to `scripts/merge-queue.ts`: gather the snapshot through `octokit` (GraphQL for PRs,
      `autoMergeRequest`, review threads & check runs; REST for statuses & the noticeboard), reusing the mergeable read
      from `scripts/pr-mergeable.ts`, & apply actions (post status, disable auto-merge, create, pin & update the
      noticeboard, `gh workflow run`, `gh run cancel`). Add `--dry-run` to print actions instead. Verify with `bun
      scripts/merge-queue.ts --help` & `bun scripts/merge-queue.ts plan --dry-run` against this repo.
- [ ] 2.2 Add the `plan`, `report` & `unqueue` subcommands. `plan` writes `test`, `pr`, `head` & `base` to
      `$GITHUB_OUTPUT`. `report` takes `--result` & `--tree`. `unqueue` takes `--pr`. Each writes a step summary of what
      it did. Verify each with `--dry-run` locally.
- [ ] 2.3 Add `taskfiles/queue.yaml` (`plan`, `report`, `unqueue`, each with `desc`, `summary`, `deps: [":init:bun"]` &
      `DRY_RUN`), & include it as `queue` in the root `Taskfile.yaml`. Verify with `pixi run -- task --list` & `pixi
      run -- task queue:plan DRY_RUN=true`.

## 3. Checks report the tested tree

- [ ] 3.1 Add a `tree` output to `.github/workflows/checks.yaml` (the `checks` job's `HEAD^{tree}` after the rebase,
      exposed as a `workflow_call` output). Verify with `pixi run -- task lint`, & in 4.4 the queue's run shows the
      tree.

## 4. Workflows

- [ ] 4.1 Create `.github/workflows/merge-queue.yaml`: triggers `workflow_dispatch`, `push` to `master` & a 15 minute
      `schedule`; `concurrency: { group: merge-queue, cancel-in-progress: false }`; `permissions: {}`; jobs `plan` (App
      token with `statuses`, `pull-requests` & `issues` write; default token `actions: write`, `contents: read`; runs
      `task queue:plan`), `test` (`uses: ./.github/workflows/checks.yaml`, `tier: full`, head & base from `plan`, only
      `contents: read` & `pull-requests: read`, `DOUP_TEST_SSH_KEY` passed explicitly) & `report` (`if: !cancelled() &&
      needs.plan.outputs.test == 'true'`, runs `task queue:report`). Give every job a `timeout-minutes`, & a header
      comment linking ADR-0057. Verify with `pixi run -- task lint`.
- [ ] 4.2 Create `.github/workflows/merge-queue-events.yaml`: `pull_request_target` (`synchronize` runs `task
      queue:unqueue`; `auto_merge_enabled`, `auto_merge_disabled`, `opened`, `reopened`, `closed`, `ready_for_review`,
      `converted_to_draft` & `edited` dispatch a tick) & `workflow_run` on "Pull Request Gate" `completed` (dispatch a
      tick). It checks out only the default branch, never PR code. Comment why. Verify with `pixi run -- task lint`
      (arbitre flags unsafe `pull_request_target` use).
- [ ] 4.3 Give the `brad-jones[bot]` App the repo permissions it now needs (`statuses: write`, `pull_requests: write`,
      `issues: write`, & `contents: write` if `disablePullRequestAutoMerge` needs it), & find its integration id from a
      status it posts (`gh api repos/<repo>/commits/<sha>/statuses`). Verify the App can turn a test PR's auto-merge off
      with `task queue:unqueue PR_NUMBER=<n>`.
- [ ] 4.4 Update `.apm/skills/watch-pr/SKILL.md`. Step 3 waits with `gh pr checks --json name,state,bucket` in a loop
      that ignores `queue`. Add "never enable auto-merge" beside "never merge". The success report says the PR is ready
      to queue & that its end to end tests run in the queue. Add the optional "see it through the queue" phase (watch
      `queue` & the PR state; on failure read the status's `target_url` run with `gh run view --log-failed`, fix, push,
      wait for CI, stop saying auto-merge must be enabled again). Run `pixi run -- apm install` & verify the `.agents/`
      & `.claude/` copies changed to match. Verify the skill against `specs/agent-skills/watch-pr/spec.md` scenario by
      scenario.

## 5. Documentation

- [ ] 5.1 Write `docs/merge-queue.md`: how to queue a PR (enable auto-merge) & leave the queue; what each `queue` status
      means; the noticeboard; the config file & how to add `brad-jones[bot]`; the exact ruleset settings & App
      permissions; break-glass (bypass) & how to unstick the queue (dispatch a tick, or edit the noticeboard); & the
      "Later: depth > 1" section from `design.md` (batching, release in order, prefix bisection, speculative lanes,
      runner limits). Link it from `README.md` beside the releasing link. Verify with `pixi run -- dprint check`.

## 6. Shadow rollout

- [ ] 6.1 Merge groups 1 to 5 with the ruleset unchanged & `pr-checks` still on the full tier. Verify the noticeboard
      issue is created & pinned, every open PR into `master` gets a `queue` status, & `pull_request_target` runs don't
      hold up `pr-gate` (add them to `pr-gate.yaml`'s `ignored` list if they do).
- [ ] 6.2 With two throwaway PRs, both approved & green, enable auto-merge on both & verify on the noticeboard & in the
      runs that the lower number is tested first, against the then-current `master`, & the other waits "2nd in the
      queue".
- [ ] 6.3 Verify invalidation: push to a PR while it is being tested (its auto-merge goes off & its test run is
      cancelled), & move `master` mid-test (no pass is reported & it is retested).
- [ ] 6.4 Verify failure: queue a PR whose full tier fails (eg: a deliberately failing end to end test on one platform).
      Its `queue` status fails with a link, its auto-merge goes off, & the next PR is tested without anyone acting.
- [ ] 6.5 Verify a queued docs-only PR is only linted in the queue (no `Test` leg runs) & passes on the then-current
      `master`.

## 7. Gate

- [ ] 7.1 Update the `Default` ruleset: add `queue` from the App's integration id to the required checks, & turn strict
      status checks off. Verify with `gh api repos/<repo>/rulesets/<id>` that the JSON matches `docs/merge-queue.md`.
- [ ] 7.2 Verify #88's acceptance criteria end to end: two queued PRs merge one after the other, each tested on the
      `master` of its time & neither branch updated by anyone; a PR whose status was set to `success` by a token other
      than the App's can't merge; the release PR passes the queue when built from the current `master`.

## 8. Split the tiers

- [ ] 8.1 Switch `pr-checks.yaml`'s `ci` job to `tier: fast` & update its header comment. Update
      [ADR-0032](../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)'s confirmation
      to say the queue runs its matrix for every PR before merge. Verify a PR push runs only `ci / checks`, & that
      queueing it runs all four `Test` legs.

## 9. Decision records

- [ ] 9.1 Once 7.2 & 8.1 pass, accept
      [ADR-0057](../../../docs/decisions/0057-merge-through-an-actions-native-queue-that-gates-github-auto-merge-with-a-status-from-our-github-app.md)
      &
      [ADR-0058](../../../docs/decisions/0058-run-fast-checks-on-every-pull-request-push-and-the-end-to-end-matrix-only-in-the-merge-queue.md)
      with the `adr` skill, & update their rows in `docs/decisions/README.md`. Verify with `pixi run -- dprint check`.

## Workflow follow-up

- Archive `skip-ai-review-on-merge-conflicts` & `add-rebased-checks-workflow` before archiving this change, as its
  `ci/rebased-checks` & `agent-skills/watch-pr` deltas build on theirs.
- Close #88 once 7.2 passes, & #86 with `skip-ai-review-on-merge-conflicts`.
