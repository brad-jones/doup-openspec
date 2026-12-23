# Proposal

## Why

A pull request that only changes documentation, like the OpenSpec plans & ADRs in #92, runs the same pull request checks
as a code change: the full lint (including Go linting), the unit & integration tests & the end to end matrix on four
platforms. None of that can fail because of a change to prose, so it only costs runner time & delays the AI reviews,
which are what such a pull request actually needs.

## What Changes

- Each pull request run works out whether the pull request is **docs-only**: every file it changes is documentation.
  Documentation is Markdown (including the agent skills & instructions), an OpenSpec change's `.openspec.yaml`, the
  license & the agent harness's generated lock file. Markdown that tests read (the OpenRPC spec's `SPEC.md` &
  `README.md`, & anything under a `testdata/` directory) counts as code.
- A docs-only pull request is linted for its commit messages & formatting only, & runs no unit, integration or end to
  end tests.
- A docs-only pull request is still reviewed by the AI reviewers & approved as usual.
- Any other pull request runs exactly as it does today.
- `task lint` is split so the docs lint (`task lint:docs`) can run on its own.

## Capabilities

### New Capabilities

- `ci/pull-request-checks`: what every pull request run checks & in what order. Also introduced by
  `skip-ai-review-on-merge-conflicts`, whichever is archived first creates it. This change adds how a docs-only pull
  request is checked.

### Modified Capabilities

None.

## Impact

- `.github/workflows/pr-checks.yaml`: `needs-to-run` also outputs the pull request's scope (`docs` or `code`); `checks`
  runs the docs lint only, & `test` is skipped, for a docs-only pull request; `review` runs when `test` was skipped.
- A new script in `scripts/` (Bun/TypeScript, Crust, with tests) & a `test:scope` task, to classify a pull request's
  changed files.
- The root `Taskfile.yaml`: a new `lint:docs` task (commit messages & formatting), which `lint` runs first.
- `add-rebased-checks-workflow` & `add-merge-queue` carry the rule into `checks.yaml` when they land, so the merge queue
  only lints docs-only pull requests too.
- Depends on nothing, & can land before the other changes in #92.
