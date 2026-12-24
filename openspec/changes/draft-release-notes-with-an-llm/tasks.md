# Tasks

## 1. communique setup

- [x] 1.1 Add `communique` (from the `brads-forge` channel) to `pixi.toml`'s dependencies with `pixi add`, & verify
      `pixi run -- communique --version` prints `1.11.0` or later & `pixi.lock` is updated
- [x] 1.2 Add `communique.toml` at the repo root, with the `context`, the `system_extra` (style, the allowed sections of
      the notes & the entry, breaking changes & how contributors are credited) & `[defaults]` (`provider`, `base_url`,
      `model`, `max_tokens`, `repo`, `emoji`, `match_style`) the design describes, & verify `task lint` passes its
      formatting check on it

## 2. Drafting the notes

- [x] 2.1 Write `scripts/release-notes.ts` (Crust, exported `draftReleaseNotes`): run `communique generate HEAD` in
      draft mode with the coverage report in a temp dir, `OPENCODE_API_KEY` mapped to `OPENAI_API_KEY` & the GitHub
      token resolved as the design says (`COMMUNIQUE_GITHUB_TOKEN`, `GITHUB_TOKEN`, `gh auth token`), an optional model
      & a 20 minute timeout, passing `v<last>` as the baseline when there is one; parse the draft with zod (including
      `repo`, the `--repo` default after `GITHUB_REPOSITORY`); check `previous_ref` is `v<last>`. Verify `bun
      scripts/release-notes.ts --help` runs
- [x] 2.2 In `scripts/release-notes.ts`, add the pure `finishDraft` the design describes (the `Full Changelog` & compare
      link handling, the entry's heading check, & failing on an empty body or entry, or a `doup-release` comment), &
      make the CLI print its output. Add `scripts/release-notes.test.ts` for draft parsing, a draft missing its body or
      entry, a `previous_ref` other than the last release, the token's order of precedence, a missing key failing before
      communique runs, the links for `...HEAD`, `...master` & a missing link, a stray `Breaking Changes` entry heading,
      a `doup-release` marker in the notes, & a no-user-facing-changes draft passing; verify `bun test ./scripts/`
      passes
- [x] 2.3 Add the `release:notes` task to `taskfiles/release.yaml` (with an optional `MODEL` var), & verify `task
      --list` shows it & `task release:notes` without `OPENCODE_API_KEY` fails saying the key is missing, with `git
      status` clean

## 3. The release PR

- [ ] 3.1 Add the changelog entry builder (`changelogEntry` in `scripts/release-notes.ts`, so the local task prints the
      same heading: compare link & UTC date, every heading of the body set to `###`) & in `scripts/release-prepare.ts`
      `insertChangelogEntry` (before the first version heading, replacing an entry of the same version), with tests in
      `scripts/release-prepare.test.ts` for an existing changelog, a rerun, no earlier release; verify they pass
- [ ] 3.2 Add the review section (collapsed coverage report, cut at a line to keep the whole body under 60,000
      characters with a note pointing at the job summary, or the fallback warning), & strip the section in
      `stripReleaseMetadata`. Make `parseMarker` take the last marker. Test the drafted & fallback bodies, a long report
      being cut, a long fallback error being cut to 2,000 characters, `parseMarker` with two markers, & that stripping
      leaves only the notes; verify they pass
- [ ] 3.3 Add the pure `buildRelease(...)` the design describes (draft or error in; `CHANGELOG.md`, PR body & summary
      out; using `finishDraft` & falling back on any error it or drafting throws, or notes too long for the body), &
      make `prepareRelease` thin IO around it: run convco, call `draftReleaseNotes` catching its error, log a
      `::warning::` on fallback, insert the entry into master's `CHANGELOG.md` instead of regenerating it, & append the
      summary to `$GITHUB_STEP_SUMMARY`. Update the Crust description in `release-prepare.ts` & the `release:prepare`
      task's `desc`, which say it regenerates `CHANGELOG.md`. Verify with unit tests of `buildRelease`'s drafted &
      fallback paths
- [ ] 3.4 In `.github/workflows/ci-cd.yaml`'s `release-prepare` job: give the job `pull-requests: read` & `issues:
      read`, pass `OPENCODE_API_KEY` & `COMMUNIQUE_GITHUB_TOKEN: ${{ github.token }}` to `📝 Prepare Release`, raise
      `timeout-minutes` to 30, & repeat the freshness check after `📝 Prepare Release`, gating `🔀 Create or Update
      Release PR` on both checks. Verify `task lint` (workflow linters & formatting) passes

## 4. Docs & checks

- [ ] 4.1 Update `docs/releasing.md`: how the notes are drafted (communique, OpenCode, `communique.toml` & the model),
      the coverage report & its markers, which must be left like the artifacts section's, the fallback, reviewing the
      `CHANGELOG.md` entry in the PR's diff & how to change it, editing just before merging, & `task release:notes`
      (drafting from pushed commits, as links are checked); verify the documented task name & vars match
      `taskfiles/release.yaml`
- [ ] 4.2 Run `task lint` & `task test:unit` (which runs `bun test ./scripts/`), & verify both pass
- [ ] 4.3 When `OPENCODE_API_KEY` is available locally, run `task release:notes` & check the draft against the spec's
      editorial scenarios (internal changes left out, one change described once, breaking changes called out, no
      `release` commit, only the allowed sections). When it isn't, say so in the PR, as the first release PR after the
      merge is then the first real draft & the maintainer checks it against the same scenarios
