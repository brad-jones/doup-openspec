# Tasks

## 1. communique setup

- [ ] 1.1 Add `communique` (from the `brads-forge` channel) to `pixi.toml`'s dependencies with `pixi add`, & verify
      `pixi run -- communique --version` prints `1.11.0` or later & `pixi.lock` is updated
- [ ] 1.2 Add `communique.toml` at the repo root, with the `context`, the `system_extra` (style, the allowed sections of
      the notes & the entry, breaking changes & how contributors are credited) & `[defaults]` (`provider`, `base_url`,
      `model`, `max_tokens`, `repo`, `emoji`, `match_style`) the design describes, & verify `task lint` passes its
      formatting check on it

## 2. Drafting the notes

- [ ] 2.1 Write `scripts/release-notes.ts` (Crust, exported `draftReleaseNotes`): run `communique generate HEAD` in
      draft mode with the coverage report in a temp dir, `OPENCODE_API_KEY` mapped to `OPENAI_API_KEY` & the GitHub
      token resolved as the design says (`COMMUNIQUE_GITHUB_TOKEN`, `GITHUB_TOKEN`, `gh auth token`), an optional model
      & a 20 minute timeout; parse the draft with zod; check `previous_ref` is `v<last>`; rewrite the compare link's
      `...HEAD` to `...v<version>`. Verify `bun scripts/release-notes.ts --help` runs
- [ ] 2.2 Add `scripts/release-notes.test.ts` for the pure parts (draft parsing, a draft missing its body, a
      `previous_ref` other than the last release, the compare link rewrite, the token's order of precedence, a missing
      key failing before communique runs), & verify `bun test ./scripts/` passes
- [ ] 2.3 Add the `release:notes` task to `taskfiles/release.yaml` (with an optional `MODEL` var), & verify `task
      --list` shows it & `task release:notes` without `OPENCODE_API_KEY` fails saying the key is missing, with `git
      status` clean

## 3. The release PR

- [ ] 3.1 In `scripts/release-prepare.ts`, add the changelog entry builder (heading with compare link & UTC date, every
      heading of the body set to `###`) & `insertChangelogEntry` (before the first version heading, replacing an entry
      of the same version), with tests in `scripts/release-prepare.test.ts` for an existing changelog, a rerun & no
      earlier release; verify they pass
- [ ] 3.2 Add the review section (collapsed coverage report, cut at a line to keep the whole body under 60,000
      characters with a note, or the fallback warning) & strip it in `stripReleaseMetadata`, with tests for the drafted
      & fallback bodies, a long report being cut, & that stripping leaves only the notes; verify they pass
- [ ] 3.3 Change `prepareRelease` to draft the notes through an injectable drafting function, fall back to convco on any
      error (logging a `::warning::`, including notes too long for the body), insert the entry into master's
      `CHANGELOG.md` instead of regenerating it, & append the report or warning to `$GITHUB_STEP_SUMMARY`. Update the
      Crust description in `release-prepare.ts` & the `release:prepare` task's `desc`, which say it regenerates
      `CHANGELOG.md`. Verify with unit tests of the drafted & fallback paths (a drafting function that throws), with
      convco & the GitHub API stubbed or the pure builders tested
- [ ] 3.4 In `.github/workflows/ci-cd.yaml`'s `release-prepare` job: give the job `pull-requests: read`, pass
      `OPENCODE_API_KEY` & `COMMUNIQUE_GITHUB_TOKEN: ${{ github.token }}` to `📝 Prepare Release`, raise
      `timeout-minutes` to 30, & repeat the freshness check after `📝 Prepare Release`, gating `🔀 Create or Update
      Release PR` on both checks. Verify `task lint` (workflow linters & formatting) passes

## 4. Docs & checks

- [ ] 4.1 Update `docs/releasing.md`: how the notes are drafted (communique, OpenCode, `communique.toml` & the model),
      the coverage report, the fallback, reviewing the `CHANGELOG.md` entry in the PR's diff & how to change it, editing
      just before merging, & `task release:notes`; verify the documented task name & vars match `taskfiles/release.yaml`
- [ ] 4.2 Run `task lint` & `task test:unit` (which runs `bun test ./scripts/`), & verify both pass
- [ ] 4.3 When `OPENCODE_API_KEY` is available locally, run `task release:notes` & check the draft against the spec's
      editorial scenarios (internal changes left out, one change described once, breaking changes called out, no
      `release` commit, only the allowed sections). When it isn't, say so in the PR, as the first release PR after the
      merge is then the first real draft & the maintainer checks it against the same scenarios
