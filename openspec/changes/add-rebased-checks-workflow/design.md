# Design

## Context

See proposal.md for why. `.github/workflows/pr-checks.yaml` has `needs-to-run`, `checks` (lint with `COMMIT_RANGE=<event
base>..<event head>`, then unit & integration tests), a 4-row `test` matrix (`task test:e2e`, with `DOUP_TEST_SSH_*`
secrets & `GITHUB_TOKEN`), `review` & `approve`. Both test jobs check out GitHub's merge commit with
`persist-credentials: false` & `contents: read`. Their Go cache keys use `${{ github.job }}` so they share caches with
`ci-cd.yaml`'s jobs of the same ids. `pr-gate.yaml` waits for every check run on the head commit, whatever its name.

This change records
[ADR-0056](../../../docs/decisions/0056-check-pull-requests-rebased-onto-a-base-inside-the-runner-through-one-reusable-workflow.md):
PR checks run through one reusable workflow, on the head rebased onto a base inside each runner.

## Goals / Non-Goals

**Goals:**

- One reusable workflow, `checks.yaml`, that the PR run, the merge queue & a maintainer can all call with (head, base,
  tier).
- A PR push is checked for exactly what it is today: lint, unit, integration & the 4-row end to end matrix.
- The merge queue change only has to call it with its own base & `tier: full`, & switch PR pushes to `tier: fast`.

**Non-Goals:**

- Changing `ci-cd.yaml`. Its `test` job smoke tests built archives & has two extra rows, & stays as it is.
- Moving the `review`, `approve` or `conflict-watch` jobs. They are PR-only & stay in `pr-checks.yaml`.
- Dropping end to end tests from PR pushes. That is `add-merge-queue`'s decision.

## Decisions

### `checks.yaml`: one workflow, two triggers

```text
on:
  workflow_call:      inputs: head-sha (required), base-sha (optional), tier (fast|full, default full)
                      secrets: DOUP_TEST_SSH_KEY (optional)
  workflow_dispatch:  inputs: pr-number (required), tier (default full)
```

Jobs:

- `resolve` works out `head` & `base`. Given a `pr-number` (dispatch), it reads the PR: it must be open & its head
  repository must be this one (else it fails with "pull requests from forks aren't accepted"), & `head` is its head SHA.
  `base` is the `base-sha` input if given, else the current tip of the default branch (`git ls-remote`). So a PR push is
  checked against `master` as it is when the run starts, as GitHub's merge commit was. It never checks out the head. A
  dispatch must run from the default branch, as from the PR's branch its check runs would land on the PR.
- `resolve` also works out the PR's **scope**, with `skip-tests-for-docs-only-prs`'s rule: `docs` when every file
  changed between `base` & `head` is documentation, else `code`. `scripts/pr-scope.ts` gains a git mode (`--base` &
  `--head`, listing paths with `git diff --name-status`), so the scope comes from the same commits the checks test, for
  a PR push, a dispatch or the merge queue alike. This needs a checkout of the commits (`fetch-depth: 0`) & pixi. The
  script runs from the workflow's own commit (GitHub's merge commit on a PR push, as for any `pull_request` workflow, &
  the default branch on a dispatch), read-only & with no secrets.
- `checks` & `test` keep their ids, so the Go cache keys stay shared with `ci-cd.yaml`. They need `resolve`. A `docs`
  scope overrides the tier: `checks` runs only `task lint:docs`, & `test` is skipped. Otherwise `test` only runs when
  `tier == 'full'`.

`run-name` names the PR & tier for dispatches (eg: `Checks #41 (full)`), so on-demand runs are easy to find.

- _Alternative: separate workflows for the call & the dispatch._ It would duplicate the jobs or need a third file, for a
  difference that one `resolve` job covers.

### Rebase in a composite action

`.github/actions/checkout-rebased/action.yml` wraps `actions/checkout` with `ref: <head>`, `fetch-depth: 0` &
`persist-credentials: false`, then runs one `git rebase <base>` with a fixed CI committer identity. When the rebase
conflicts, it aborts the rebase & fails with `::error::` naming the base. `checks` & every `test` leg use it instead of
a plain checkout, before locating the Go caches, so `hashFiles('**/go.sum')` sees the rebased tree.

`checks` lints with `COMMIT_RANGE=<base>..HEAD`, so convco sees only the PR's own commits as rebased.

- _Alternative: a Bun script for the rebase._ Bun only exists after pixi is set up, & the rebase is one `git` command. A
  composite action keeps the five jobs identical without a script.
- _Alternative: shallow fetches with `--shallow-since`._ The repo is small, so `fetch-depth: 0` costs seconds & can't
  miss the merge base.

### Permissions & secrets

`checks.yaml` asks for nothing at the top (`permissions: {}`). `resolve` gets `contents: read` & `pull-requests: read`.
`checks` & `test` get `contents: read` (& nothing else), as today. Callers pass `DOUP_TEST_SSH_KEY` explicitly rather
than `secrets: inherit`, so no other secret reaches PR code. `GITHUB_TOKEN` for the self-update network tests is the
job's own read-only token, as today. A reusable workflow can't get more permissions than its caller job grants, so the
calling job in `pr-checks.yaml` grants `contents: read` & `pull-requests: read`.

### `pr-checks.yaml` calls it

`checks` & `test` are replaced by one job:

```text
ci:
  needs: [needs-to-run]
  if: needs.needs-to-run.outputs.run == 'true'
  uses: ./.github/workflows/checks.yaml
  with: { head-sha: <PR head sha>, tier: full }
  secrets: { DOUP_TEST_SSH_KEY: ... }
```

`review` needs `[needs-to-run, ci]`, & never `conflict-watch` (from `skip-ai-review-on-merge-conflicts`), which lasts
until every other job has finished. `needs-to-run` goes back to deciding only whether to run: the scope it worked out
for `skip-tests-for-docs-only-prs` is now `resolve`'s job, & `review` no longer needs to allow for a skipped `test`, as
`ci` succeeds either way. Check runs on the PR become `ci / checks` & `ci / Test <target>`. `pr-gate` waits for them
like any other, & its `ignored` list names none of them, so it needs no change.

### PRs from forks on the `pull_request` path

The repo doesn't accept outside contributions, & GitHub already withholds secrets from `pull_request` runs of fork PRs.
So `resolve` refuses forks only for dispatches, where the run would otherwise get secrets. The merge queue refuses them
before it ever calls the workflow.

## Risks / Trade-offs

- [A rebase that GitHub's merge commit would have merged cleanly fails, eg: a PR whose own commits conflict with each
  other on replay] → The failure says to rebase. A rebase or squash merge would hit the same problem when merging, so
  the check is honest.
- [Check run names change, so links to old check names break] → Nothing pins them. `pr-gate` is the only required check
  & keeps its name.
- [`fetch-depth: 0` in 5 jobs is slower than today's shallow test checkouts] → Seconds on this repo. Revisit if the
  history grows large.
- [The on-demand run spends runner time] → It is maintainer-triggered only (`workflow_dispatch` needs write access).

## Migration Plan

Roll back by reverting `checks.yaml`, the composite action & the `pr-checks.yaml` edit. Nothing else calls the workflow
until `add-merge-queue` lands.
