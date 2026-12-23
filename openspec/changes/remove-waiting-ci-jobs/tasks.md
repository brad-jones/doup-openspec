# Tasks

## 1. The queue reads a pull request's own runs

- [x] 1.1 In `scripts/merge-queue.ts`, replace `PullRequest.prGate` with `checks: { state, runIds }` & add a
      `prChecksWorkflow = "pr-checks.yaml"` constant & a pure `checksState(runs)` over REST workflow runs (`status`,
      `conclusion`, `updated_at`, `id`): `MISSING` with no runs; `PENDING` with the ids of every run not `completed`;
      otherwise the uppercased conclusion of the run with the latest `updated_at`. Drop `prGateConclusion`. Verify with
      unit tests in `scripts/merge-queue.test.ts`: no runs; one running; one passed; one failed; #75's two runs (`id`
      51273492563 succeeded & 51273492977 cancelled, both on head `390bb650`), both while the first was still running
      (`PENDING`, cancel target 51273492563) & once it had finished (`SUCCESS`); & a failed run re-run to success (one
      run whose `updated_at` moved).
- [x] 1.2 Change `waitingFor`'s order to fork, conflict, then today's order (auto-merge, allowed enabler, draft,
      approval, threads, checks, unsettled), & its checks reason to the design's table (`waiting for checks` for
      `MISSING`/`PENDING`; `waiting: checks failed`, `cancelled`, `timed out`, `failed to start`, `need approval`; any
      other state lowercased with underscores as spaces). Verify with the table test of waiting reasons, updated for the
      new wording & every row of the design's table, plus the spec's "Checks still running", "Checks failed",
      "Conflicted & not queued" & "Not queued" (a non-draft PR without auto-merge that doesn't conflict) scenarios.
- [x] 1.3 In `gather`, list the runs with the run's own token (`ctx.actionsToken`): `GET
      .../actions/workflows/pr-checks.yaml/runs?event=pull_request&per_page=100`, then, for each open PR whose head has
      no run on that page, the same endpoint with `head_sha=<head>`. Group them by head & map them through `checksState`
      in `readPullRequests`, dropping the `pr-gate` check run read from `prsQuery`. Verify with `pixi run -- task
      queue:plan DRY_RUN=true` against this repo: every open PR's planned status names its checks & none names
      `pr-gate`; & the runs are read through `ctx.actionsToken` (which CI gives `actions: write`), never `ctx.app`.

## 2. A tick cancels the runs of a pull request that now conflicts

- [x] 2.1 In `decide`, for every open PR other than the release PR whose `checks.state` is `PENDING` & whose `mergeable`
      is `CONFLICTING`, push a `cancel-run` action for each of its `runIds` (reason `#<n> conflicts with <default
      branch>`), after that PR's `status` action, in both `plan` & `report` modes. Verify with unit tests: a conflicting
      PR with a running run is cancelled, & its `status` action comes first; one with two runs pending has both
      cancelled; one whose runs have ended, one that is `UNKNOWN`, one that is `MERGEABLE` & the release PR aren't; &
      for the PR being tested in the lane, the lane's `runId` is never among the cancels.
- [x] 2.2 In `readPullRequests`, settle `mergeable` for every PR that is queued **or** whose checks are `PENDING`, all
      at once (`Promise.all`) with the existing 5 second interval & 30 second limit, instead of one PR after another.
      Update the `plan` job's timeout comment in `.github/workflows/merge-queue.yaml`. Verify with `pixi run -- task
      queue:plan DRY_RUN=true` with several open PRs running checks: the settles run together (the log's timestamps), &
      any `cancel-run` it would do is printed.
- [x] 2.3 Check that the existing step summary (`summarise`) lists each planned `cancel-run` with its PR & reason, &
      adjust it only if it doesn't. Verify with a dry run that prints a planned cancel (eg: a unit test of `summarise`
      with a `cancel-run` action).

## 3. Remove `pr-gate` & `conflict-watch`

- [x] 3.1 Delete `.github/workflows/pr-gate.yaml`. In `.github/workflows/merge-queue-events.yaml`, set
      `workflow_run.workflows` to `["Pull Request Checks"]` & rewrite its header comment (`approve` is the run's last
      job, so the run completing is the "may now be ready" signal; `merge-queue.ts` reads the same workflow's runs by
      its file name). Update the "To read each PR's `pr-gate` check run" comments in `merge-queue.yaml`. Verify with
      `pixi run -- task lint` (actionlint & arbitre) & `grep -rn "pr-gate\|Pull Request Gate" .github scripts taskfiles`
      finding nothing.
- [x] 3.2 Remove the `conflict-watch` job from `.github/workflows/pr-checks.yaml`, & rewrite its header & the comments
      in `review` that mention the watch (the gate is now the run's own conflict check, & the queue stops a run when
      `master` moves). Note in the header that `merge-queue.ts` reads this workflow's runs by its file name &
      `merge-queue-events.yaml` wakes on its name. Verify with `pixi run -- task lint` & `grep -n conflict-watch
      .github/workflows/pr-checks.yaml` finding nothing.
- [x] 3.3 Remove the `watch` poller, `othersFinished`, the `watch` subcommand & their tests from
      `scripts/pr-mergeable.ts` & `scripts/pr-mergeable.test.ts`, & `conflict-watch` from `taskfiles/review.yaml`,
      keeping `settle`, `readMergeable` & `conflict-gate`. Verify with `pixi run -- bun test scripts/` & `pixi run --
      task --list` showing `review:conflict-gate` but not `review:conflict-watch`.

## 4. Docs, ADRs & the `watch-pr` skill

- [x] 4.1 Update `docs/merge-queue.md`: the flow line & "ready" definition say the PR's checks passed rather than
      `pr-gate`; ticks are woken when "Pull Request Checks" finishes; a tick cancels the running checks of a PR that now
      conflicts (& that this can wait for a queue test to end); the status table's `waiting for checks` / `waiting:
      checks …` rows & that conflicts show whether or not a PR is queued; the ruleset section & JSON require only
      `queue`; the App's **Checks: read** line no longer mentions `pr-gate`; & a short note on the 20 job limit &
      ADR-0060 near "Later: depth > 1". Leave "Turn the queue off" as it is. Verify with `pixi run -- task lint:docs` &
      `grep -n pr-gate docs/merge-queue.md` finding nothing.
- [x] 4.2 Update ADR-0057's Confirmation to say the ruleset requires only `queue` (as PR #98 did for ADR-0032), with a
      line in its More Information pointing to ADR-0060. Verify with `pixi run -- dprint check docs/decisions/*.md`.
- [x] 4.3 Update `.apm/skills/watch-pr/SKILL.md`: drop `conflict-watch` & `pr-gate.yaml`. In "If a check fails", a
      cancelled run means waiting for a settled `gh pr view --json mergeable` (as for no checks), then reading it & the
      `queue` status's description: rebase on a conflict, otherwise (or if it never settles) stop & tell the user. Run
      `pixi run -- apm install` to regenerate its copies. Verify the generated `.claude/skills/watch-pr/SKILL.md`
      matches & `pixi run -- task lint:docs` passes.

## 5. Roll out

- [ ] 5.1 On this change's PR: its fast checks & reviews pass, then dispatch the full tier on it (`gh workflow run
      checks.yaml -f pr-number=<n> -f tier=full`). Verify the dispatched run passes.
- [x] 5.2 Check the `Default` ruleset still requires only `queue` from the App: `gh api
      repos/brad-jones/doup-openspec/rulesets/30180801 --jq '.rules[] | select(.type == "required_status_checks") |
      .parameters.required_status_checks'` lists only `{"context":"queue","integration_id":6305893}`.
- [ ] 5.3 Merge the PR with the maintainer's bypass (its own run has no `pr-gate`, so `master`'s old queue never marks
      it ready). Then cancel every "Pull Request Gate" run still going, & every "Pull Request Checks" run still going
      from before the merge, & restart those PRs' checks by rebasing, pushing, or closing & reopening them (never by
      re-running). Leave PRs whose old run already succeeded alone. Verify the push to `master` ran a tick with the new
      code (its summary names checks, not `pr-gate`) & no run of either workflow from before the merge is still going.
- [ ] 5.4 Confirm on real PRs: a queued, approved PR is tested once its "Pull Request Checks" run passes, & the tick is
      woken by that run finishing; & after a PR merges, another open PR whose checks are still running & that now
      conflicts has its `queue` status say `conflicts with master, rebase` & its run cancelled.
- [ ] 5.5 Confirm with a burst (eg: the next `update.yaml` run that rebases many PRs) that more runs than the job limit
      all finish without any job timing out, then accept ADR-0060 with the `adr` skill.

## Workflow follow-up

- Sync the deltas into the main specs & archive the change. When syncing, update `ci/pull-request-checks`'s Purpose,
  which still mentions "its conflict watch".
