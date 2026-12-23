# Tasks

## 1. Rebasing checkout

- [x] 1.1 Add `.github/actions/checkout-rebased/action.yml`: inputs `head` & `base`; it runs `actions/checkout` (pinned
      as elsewhere) with `ref: head`, `fetch-depth: 0` & `persist-credentials: false`, then a single `git rebase` onto
      `base` with a fixed CI committer identity, aborting & failing with a `::error::` naming the base on conflict.
      Verify with `pixi run -- task lint` (arbitre & shellcheck), & by running the same `git` command locally on a
      throwaway branch that conflicts with `master` & on one that doesn't.

## 2. Reusable checks workflow

- [x] 2.1 Create `.github/workflows/checks.yaml` with `workflow_call` (`head-sha`, `base-sha`, `tier`, secret
      `DOUP_TEST_SSH_KEY`) & `workflow_dispatch` (`pr-number`, `tier`), `permissions: {}`, the shared `defaults` &
      `env`, & a `run-name` naming the PR & tier for dispatches. Verify with `pixi run -- task lint`.
- [x] 2.2 Add the `resolve` job: for a dispatch, read the PR (open, head repository is this one, else fail with "pull
      requests from forks aren't accepted") & take its head SHA; take `base-sha` if given, else `git ls-remote` the
      default branch's tip. Output `head` & `base`. Verify with `pixi run -- task lint`, & later in 3.3.
- [x] 2.3 Give `scripts/pr-scope.ts` a git mode (`--base` & `--head`, both paths of a rename from `git diff
      --name-status`), & have `resolve` output `scope` from it (checkout with `fetch-depth: 0`, pixi). Verify with new
      cases in `scripts/pr-scope.test.ts` for the git mode, & `bun scripts/pr-scope.ts --base <sha> --head <sha>`
      locally on a docs-only & a code range.
- [x] 2.4 Move the `checks` job from `pr-checks.yaml`, keeping its id & steps, using `checkout-rebased` & linting with
      `COMMIT_RANGE=<base>..HEAD`, & running only `task lint:docs` (no Go cache or test steps) when `scope == 'docs'`.
      Verify with `pixi run -- task lint`.
- [x] 2.5 Move the `test` matrix from `pr-checks.yaml`, keeping its id, rows & steps, using `checkout-rebased`, running
      only when `tier == 'full'` & `scope == 'code'`. Verify with `pixi run -- task lint`.
- [x] 2.6 Write the workflow's header comment: what it is for, the two triggers, the tiers, & that its job ids match
      `ci-cd.yaml`'s for the shared caches (& link ADR-0056). Verify by reading it against `design.md`.

## 3. Pull request checks call it

- [x] 3.1 In `.github/workflows/pr-checks.yaml`, replace `checks` & `test` with a `ci` job that calls `checks.yaml` with
      the PR's head SHA & `tier: full`, passes `DOUP_TEST_SSH_KEY` explicitly, & grants `contents: read` &
      `pull-requests: read`. Make `review` need `[needs-to-run, ci]`, never `conflict-watch`, which outlasts it, & drop
      the skipped-`test` allowance from its `if`. Take the scope out of `needs-to-run` (`checks.yaml` works it out).
      Update the header comment. Verify with `pixi run -- task lint`.
- [x] 3.2 Verify on a real PR that `ci / checks` & all four `ci / Test <target>` legs run & pass, that `pr-gate` waits
      for them, that `review` & `approve` still run after, & that the Go caches are restored (cache hit in the logs).
      Verify too that a docs-only PR runs `ci / checks` with only the docs lint, skips every `Test` leg, & is still
      reviewed.
- [x] 3.3 Verify the on-demand run from the Actions tab (`gh workflow run checks.yaml -f pr-number=<n>`): it runs the
      full tier for an open PR rebased onto the current `master`, & leaves that PR's checks alone. Verify the conflict
      path by dispatching it for a PR that conflicts with `master`, which fails in the `checks` job's rebase step with
      the rebase error.
- [x] 3.4 Update the confirmation text of
      [ADR-0032](../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md) to name
      `checks.yaml` as where the PR matrix now lives, keeping its decision unchanged. Verify with `pixi run -- dprint
      check`.

## 4. Decision record

- [x] 4.1 Once 3.2 & 3.3 pass, accept
      [ADR-0056](../../../docs/decisions/0056-check-pull-requests-rebased-onto-a-base-inside-the-runner-through-one-reusable-workflow.md)
      with the `adr` skill (status, date & why in More Information), & update its row in `docs/decisions/README.md`.
      Verify with `pixi run -- dprint check`.
