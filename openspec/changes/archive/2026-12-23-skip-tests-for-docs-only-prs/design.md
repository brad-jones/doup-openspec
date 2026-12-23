# Design

## Context

See proposal.md for why. In `.github/workflows/pr-checks.yaml`:

- `needs-to-run` decides whether the run checks anything (not for `release/next`, & since #93 not for drafts). It has no
  checkout.
- `checks` runs `task lint` (convco over the PR's commits, dprint, arbitre, shellcheck, the Go tidy check &
  golangci-lint) & then `task test:unit test:integration`.
- `test` runs `task test:e2e` on four platforms.
- `review` needs `[needs-to-run, checks, test]`, & `approve` needs `review`.

`pr-gate.yaml` (sloth) passes when every check run on the head commit passed or was skipped. `task test:unit` also runs
`task openrpc:test`, which validates the JSON documents embedded in `projects/doup_openrpc/SPEC.md` & `README.md`, & one
Markdown file is a test fixture (`projects/doup_selfupdate/src/testdata/README.md`).

## Goals / Non-Goals

**Goals:**

- A docs-only PR's run lints its commit messages & formatting & runs no tests, then reviews as usual.
- One tested definition of "docs-only", reusable by `checks.yaml` & the merge queue when they land.

**Non-Goals:**

- `ci-cd.yaml`'s run on a push to `master`. It still builds & tests everything, as a docs commit still changes the next
  release (its changelog & version).
- Skipping the AI reviews for docs-only PRs. Prose is what they're good at.
- Finer scopes (eg: "only Go changed, skip the TypeScript tests"). Task's own `sources` checksums already skip unchanged
  work locally; CI runs are cold.

## Decisions

### Classify the PR's changed files with a script

`scripts/pr-scope.ts` (Bun, Crust, `help()` & `schema()`) exports:

- `isDocs(path)`: true for `**/*.md`, `openspec/changes/*/.openspec.yaml`, `LICENSE` & `apm.lock.yaml`, except paths
  under any `testdata/` directory & the docs tests read (`projects/doup_openrpc/SPEC.md` &
  `projects/doup_openrpc/README.md`). The rules are constants at the top of the file, with a comment saying to add any
  Markdown a test reads.
- `scope(paths)`: `docs` when there is at least one path & every one is docs, else `code`.

Its CLI takes `--pr`, lists the PR's files through `octokit` (`pulls.listFiles`, paginated), counts both the old & the
new path of a rename, & writes `scope=docs|code` to `$GITHUB_OUTPUT` & a step summary naming the first non-docs file. A
PR with more files than the API lists (3,000) is `code`. It runs as `task test:scope PR_NUMBER=<n>` in
`taskfiles/test.yaml`, as it decides which tests run.

- _Alternative: `gh pr diff --name-only | grep` inline in the workflow._ Multi-line bash in YAML is what the repo's
  conventions steer away from, & the exceptions deserve tests.
- _Alternative: GitHub's `paths-ignore` on the workflow._ It skips the whole workflow, & so the reviews & `pr-gate`,
  which would then never report.

### Where the scope is decided & used

`needs-to-run` gains a checkout, pixi & a `scope` output from `task test:scope`, with `pull-requests: read`. It still
decides `run` as before.

- `checks` runs `task lint:docs` instead of `task lint` when `scope == 'docs'`, & skips its Go cache steps & the unit &
  integration test step.
- `test` adds `&& needs.needs-to-run.outputs.scope == 'code'` to its `if`.
- `review` keeps `needs: [needs-to-run, checks, test]` but, as a skipped `test` would otherwise skip it, its `if`
  becomes `!cancelled() && run == 'true' && checks succeeded && test succeeded or was skipped`. `approve` is unchanged.

### `task lint:docs`

A new root task, `lint:docs`, runs `convco check {{.COMMIT_RANGE}}` & `dprint check`. `lint` runs it first, then the
rest (arbitre, shellcheck, the Go tidy check & golangci-lint), so nothing is listed twice & local `task lint` is
unchanged.

### No ADR

This is how one workflow treats one kind of PR. It is described in `specs/ci/pull-request-checks/spec.md` & carried into
`checks.yaml` by `add-rebased-checks-workflow`. It chooses no technology & isn't a lasting architectural decision.

## Risks / Trade-offs

- [A test starts reading a Markdown file that isn't in the list, & a docs-only PR breaks it] → The list sits at the top
  of `scripts/pr-scope.ts` with a comment, & `projects/doup_openrpc/scripts/check.ts` gets a comment pointing at it. A
  miss is still caught by `ci-cd.yaml`'s full run on `master` after merge, & by the merge queue (which runs the full
  tier unless the PR is docs-only by the same rule).
- [`needs-to-run` now sets up pixi, adding about 30 seconds to every run] → Small next to the minutes a docs-only PR
  saves, & pixi's environment is cached.
- [A workflow or config file change is never docs-only] → Intended. YAML other than `apm.lock.yaml` can change behavior,
  so it is linted & tested in full.

## Migration Plan

Rolling back means reverting the workflow, the script, the task & the `Taskfile.yaml` edits.
