# Tasks

## 1. Scope script

- [ ] 1.1 Write `scripts/pr-scope.ts` (shebang, executable, Crust with `help()` & `schema()`), exporting `isDocs(path)`
      & `scope(paths)` with the docs rules & their exceptions as commented constants at the top, & a CLI (`--pr`) that
      lists the PR's files (both paths of a rename, `code` beyond the API's 3,000 files) & writes `scope` to
      `$GITHUB_OUTPUT` & a step summary. Verify with `bun scripts/pr-scope.ts --help`.
- [ ] 1.2 Add `scripts/pr-scope.test.ts` covering: OpenSpec & ADR Markdown is docs; agent skills & `apm.lock.yaml` are
      docs; `LICENSE` is docs; a Go, YAML or workflow file is code; `projects/doup_openrpc/SPEC.md` & `README.md` are
      code; Markdown under `testdata/` is code; a mix is code; no files is code. Verify with `pixi run -- bun test
      scripts/pr-scope.test.ts`.
- [ ] 1.3 Add a `scope` task to `taskfiles/test.yaml` (requires `PR_NUMBER`, depends on `:init:bun`, `desc` & `summary`
      like its neighbours), & a comment in `projects/doup_openrpc/scripts/check.ts` pointing at the exception list in
      `scripts/pr-scope.ts`. Verify against #92: `pixi run -- task test:scope PR_NUMBER=92` reports `docs`.

## 2. Docs lint task

- [ ] 2.1 Add a `lint:docs` task to the root `Taskfile.yaml` (convco over `COMMIT_RANGE` & `dprint check`), & make
      `lint` run it first in place of those two commands. Verify `pixi run -- task lint:docs` & `pixi run -- task lint`
      both pass, & that `task --list` describes both.

## 3. Pull request workflow

- [ ] 3.1 In `.github/workflows/pr-checks.yaml`, give `needs-to-run` a checkout, pixi, `pull-requests: read` & a `scope`
      output from `task test:scope` (still skipping it all for `release/next`). Verify with `pixi run -- task lint`.
- [ ] 3.2 Make `checks` run `task lint:docs` & skip its Go cache & test steps when `scope == 'docs'`; skip `test` when
      `scope == 'docs'`; & change `review`'s `if` to run when `checks` succeeded & `test` succeeded or was skipped.
      Update the header comment. Verify with `pixi run -- task lint`.
- [ ] 3.3 Verify on real PRs: a docs-only PR (eg: #92 once marked ready, or a throwaway README edit) runs `checks` with
      only the docs lint, skips every `Test` leg, & is still reviewed, approved & passed by `pr-gate`; a PR touching a
      Go file runs everything as before; a PR touching only `projects/doup_openrpc/SPEC.md` runs everything.

## Workflow follow-up

- If `skip-ai-review-on-merge-conflicts` is archived first, archiving this change adds its requirements to the existing
  `ci/pull-request-checks` spec.
