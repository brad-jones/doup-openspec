# Tasks

## 1. communique setup

- [ ] 1.1 Add `communique` (from the `brads-forge` channel) to `pixi.toml`'s dependencies with `pixi add`, & verify
      `pixi run -- communique --version` prints `1.11.0` or later & `pixi.lock` is updated
- [ ] 1.2 Add `communique.toml` at the repo root, with the `context`, `system_extra` & `[defaults]` (`provider`,
      `base_url`, `model`, `repo`, `emoji`, `match_style`) the design describes, & verify `task lint` passes its
      formatting check on it

## 2. Drafting the notes

- [ ] 2.1 Write `scripts/release-notes.ts` (Crust, exported `draftReleaseNotes`): run `communique generate HEAD` in
      draft mode with the coverage report in a temp dir, `OPENCODE_API_KEY` mapped to `OPENAI_API_KEY`, an optional
      model & a 20 minute timeout; parse the draft with zod; rewrite the compare link's `...HEAD` to `...v<version>`.
      Verify `bun scripts/release-notes.ts --help` runs
- [ ] 2.2 Add `scripts/release-notes.test.ts` for the pure parts (draft parsing, a draft missing its body, the compare
      link rewrite, a missing key failing before communique runs), & verify `bun test ./scripts/` passes
- [ ] 2.3 Add the `release:notes` task to `taskfiles/release.yaml` (with an optional `MODEL` var), & verify `task
      --list` shows it & `task release:notes` without `OPENCODE_API_KEY` fails saying the key is missing, with `git
      status` clean

## 3. The release PR

- [ ] 3.1 In `scripts/release-prepare.ts`, add the changelog entry builder (heading with compare link & UTC date, every
      heading of the body set to `###`) & `insertChangelogEntry` (before the first version heading, replacing an entry
      of the same version), with tests in `scripts/release-prepare.test.ts` for an existing changelog, a rerun & no
      earlier release; verify they pass
- [ ] 3.2 Add the review section (collapsed coverage report, size cap, or the fallback warning) & strip it in
      `stripReleaseMetadata`, with tests for both the drafted & fallback bodies & that stripping leaves only the notes;
      verify they pass
- [ ] 3.3 Change `prepareRelease` to draft the notes, fall back to convco on any error (logging a `::warning::`), insert
      the entry into master's `CHANGELOG.md` instead of regenerating it, & append the report or warning to
      `$GITHUB_STEP_SUMMARY`; verify with a test of the fallback path & by running `task release:prepare` locally
      without `OPENCODE_API_KEY` (against a real run id) that it falls back, & then restoring the checkout
- [ ] 3.4 In `.github/workflows/ci-cd.yaml`, pass `OPENCODE_API_KEY` to the `📝 Prepare Release` step & raise
      `release-prepare`'s `timeout-minutes` to 30; verify `task lint` (actionlint/zizmor & formatting) passes

## 4. Docs & checks

- [ ] 4.1 Update `docs/releasing.md`: how the notes are drafted (communique, OpenCode, `communique.toml`), the coverage
      report, the fallback, editing just before merging, & `task release:notes`; verify the documented task name & vars
      match `taskfiles/release.yaml`
- [ ] 4.2 Run `task lint` & `task test:unit` (which runs `bun test ./scripts/`), & verify both pass
- [ ] 4.3 If `OPENCODE_API_KEY` is available locally, run `task release:notes` & check the draft omits internal changes
      & groups by impact; otherwise record in the PR that the first real draft is the next release PR
