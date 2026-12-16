# Tasks

## 1. Decisions

- [x] 1.1 Use the `adr` skill to record
      [ADR-0032](../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md) &
      [ADR-0033](../../../docs/decisions/0033-release-every-artifact-under-one-version-published-by-merging-a-release-pr.md)
      as `proposed`, & add them to `docs/decisions/README.md`. Verify `pixi run -- dprint check docs/decisions/*.md`
      passes. (Done while planning.)

## 2. Tooling

- [x] 2.1 Add `zod`, `semver` & `@types/semver` to `package.json` with `pixi run -- bun add`. Verify `pixi run -- bun
      install --frozen-lockfile` succeeds.
- [x] 2.2 Add `linux-aarch64` to `[workspace].platforms` in `pixi.toml` & regenerate `pixi.lock` with `pixi run -- pixi
      lock` (design D4). Verify `pixi.lock` has `linux-aarch64` entries for every dependency.
- [x] 2.3 Add `jactionlint` (from the `brads-forge` channel) & `shellcheck` to pixi (design D1). Verify `pixi run --
      jactionlint --version` & `pixi run -- shellcheck --version` work. `task lint` only calls jactionlint from 8.1,
      because until a workflow exists it exits with status 3, as it finds no project.
- [x] 2.4 Port the Rust version's `.convco`: the patch bump for every type, the `Added`/`Fixed`/`Changed` sections, the
      Keep a Changelog header & the hidden `release` type, without `treatMajorZeroAsStable` (design D2). Verify `pixi
      run -- convco check` passes on the whole history, a `release: v1.2.3` commit passes `convco check` & bumps
      nothing, & a `feat!` on `0.1.0` bumps to `0.2.0`.

## 3. Module pipelines as a script

- [x] 3.1 Write `scripts/go-workspace.ts` (executable, `#!/usr/bin/env bun`, Crust with `help()` & `schema()`) per
      design D6. It exports `modules(kind?)` & one function per action (`tidy`, `tidy-check`, `lint`, `test`), carries
      on past a failing module & throws at the end naming every failed module, & passes `-race` only on Linux. Verify
      `pixi run -- bun scripts/go-workspace.ts --help` lists the actions.
- [x] 3.2 Add `scripts/go-workspace.test.ts`, with a unit test of the `modules()` filtering (`unit` drops `/tests`
      paths, `integration` keeps only them) & of `-race` only being passed on Linux. Run `bun test scripts/` from
      `test:unit`. Verify `pixi run -- bun test scripts/` passes.
- [x] 3.3 Point `tidy`, `lint` (tidy check & golangci-lint), `test:unit` & `test:integration` at the script, with `deps:
      [init:bun]`, removing the `sh` / `xargs` / `jaq` pipelines. Verify `pixi run -- task lint`, `pixi run -- task
      tidy` (no diff) & `pixi run -- task test:unit` pass. Verify a deliberately failing module still lets the other
      modules run, then fails the task.

## 4. Docker opt-out for tests

- [x] 4.1 Add a `dockerDisabled()` helper to each of the `doup_sandbox`, `doup_host`, `doup_platform_github` &
      `doup_ecosystem_go` `tests` modules. When `DOUP_TEST_DOCKER=false`, its Docker gates `t.Skip` with a message
      naming the variable, before the `CI` fatal check (design D5). Verify that with Docker running,
      `DOUP_TEST_DOCKER=false CI=true pixi run -- go test ./projects/doup_sandbox/tests/...` (& the other three) skips
      the Docker tests & passes. Verify that `CI=true` with no daemon still fails them.
- [x] 4.2 Change the image build conditions in `test:integration` to `[ "$DOUP_TEST_DOCKER" != "false" ] && docker
      info >/dev/null 2>&1`. Verify `DOUP_TEST_DOCKER=false pixi run -- task test:integration --dry` shows no image
      builds.
- [x] 4.3 Document `DOUP_TEST_DOCKER=false` & the tiers (link ADR-0032) wherever integration tests are documented: the
      READMEs of those four modules, & the `test:integration` task's `summary`. Verify with `pixi run -- dprint check`.

## 5. Versions in every binary

- [x] 5.1 Give `doup_ecosystem_go`'s `main` a used `buildVersion` var (default `0.0.0-dev`). Make
      `build:doup_ecosystem_go` take `VERSION` & pass `-X main.buildVersion={{.VERSION}}` (design D3). Verify
      `VERSION=1.2.3 pixi run -- task build:doup_ecosystem_go` gives binaries in which `strings` finds `1.2.3`, & that
      unit tests pass.
- [x] 5.2 Verify `VERSION=1.2.3 pixi run -- task build` gives a `doup` that prints `doup version 1.2.3`, & proxy &
      plugin binaries that all contain `1.2.3`.

## 6. Packaging

- [x] 6.1 Write `scripts/package.ts` & a `package` task (design D3, the `release/artifacts` spec). It turns the built
      `doup` & `doup_bindgen` binaries into `dist/<binary>-<os>-<arch>.tar.gz` (or `.zip`), each holding only the
      renamed binary, `LICENSE` & a `README.md`. That is the repo's root `README.md` for `doup`, as it is today, &
      `projects/doup_bindgen/README.md` for `doup_bindgen`. Add `dist/` to `.gitignore`. Verify that after `pixi run --
      task build package`, `dist/` has 12 archives, & that `tar -tf` / `unzip -l` show exactly three entries each, with
      executable binaries in the tarballs. Also verify a `doup` archive's `README.md` is the root one.
- [x] 6.2 Add unit tests for the archive naming & staging (eg: `windows` gives `.zip` & `.exe`, `darwin` gives
      `.tar.gz`) in `scripts/package.test.ts`. Verify `pixi run -- bun test scripts/` passes.

## 7. Release scripts

- [x] 7.1 Write `scripts/release-prepare.ts` (design D7). It exports `formatMarker`, `parseMarker`,
      `stripReleaseMetadata`, `releaseNotes` & `formatArtifacts`, writes `CHANGELOG.md`, & writes the PR body to
      `--body-file`. Add the `release:prepare` task. Add `scripts/release-prepare.test.ts`, covering a marker round
      trip, stripping the artifacts section & marker, & dropping the changelog's headings. Verify `pixi run -- bun test
      scripts/` passes. Verify that the notes, from `convco changelog --no-wrap`, & the artifacts table render plausibly
      for `0.1.0`. The real run's body is checked in 9.2, as no run has artifacts until the workflow exists.
- [x] 7.2 Write `scripts/release-context.ts` & the `release:context` task (design D2). Verify that locally, with no
      `GITHUB_OUTPUT`, `bun scripts/release-context.ts --repo brad-jones/doup-openspec HEAD` prints `current=0.0.0`,
      `next=0.1.0` & `release=false`.
- [x] 7.3 Write `scripts/release.ts` with `verify`, `images` & `github` actions, & the `release:verify`,
      `release:images` & `release:github` tasks (design D8). Add unit tests for the image tag lists (plugins get
      `latest`, the proxy doesn't) & for the version checks. Verify `pixi run -- bun test scripts/` passes & `--help`
      works. Verify that `verify` fails on archives built with a different `VERSION`.
- [x] 7.4 Add `scripts/release.ts smoke-images` & the `release:smoke-images` task (design D4). It builds each image for
      the host's architecture from the downloaded binaries & runs it with stdin closed, requiring exit `0`, & runs
      before `images` pushes anything. Make the Dockerfiles `COPY --chmod=0755`. Verify it fails on the `v0.1.0`
      Dockerfiles with `0644` binaries (exit `126`, permission denied), & passes on the new ones.
- [x] 7.5 Attest the archives in the `build` job rather than in `release` (design D3), so their provenance names the run
      & commit that built them. Verify `gh attestation verify` of a released archive names the build run.

## 8. The workflow

- [x] 8.1 Write `.github/workflows/ci-cd.yaml` with `context`, `checks`, `build`, `test`, `release-prepare` & `release`
      per design D1 to D9. Use the D4 runner matrix with `fail-fast: false`, a pixi `v0.87.0` pin, Go caches (none in
      `release`), 30 day artifacts, & the permissions & concurrency groups of D1 & D8. Follow the jactionlint default
      profile rules of D1: SHA-pinned actions with version comments (written with `jactionlint update`), a
      `timeout-minutes` & `permissions:` on every job, top-level `permissions: {}`, & `persist-credentials: false`. Add
      `jactionlint` to `task lint`. Verify `pixi run -- task lint` passes with no findings, & any ignore comment gives
      its reason.
- [x] 8.2 Write `docs/releasing.md`, for maintainers: how the release PR works, how to cut a release by merging it, what
      gets published, & the manual steps (making the ghcr packages public, refreshing an expired PR). Link ADR-0033.
      Link it from the root `README.md`'s contributor section, without otherwise changing that README. Verify with `pixi
      run -- dprint check`.

## 9. First run & first release

- [x] 9.1 Push to master & get every `ci-cd` job green. Fix whatever the first integration run on `windows-amd64` &
      `darwin-arm64` turns up, or skip a tier 2 only test with a reason, per ADR-0032. Verify the run is green, every
      smoke leg ran on its native runner, & the Linux legs ran the Docker tests (not skipped).
- [x] 9.2 Check that the run opened a `release: v0.1.0` pull request, which changes only `CHANGELOG.md` & whose body has
      the notes, the artifacts table & the marker. Push a later commit, & verify the same PR was updated rather than a
      new one opened.
- [x] 9.3 Merge the release PR. Verify that the `v0.1.0` tag & GitHub release exist with the 12 archives & the notes
      without the table or marker, & that the three images exist with the expected tags & both platforms (`docker buildx
      imagetools inspect`).
- [x] 9.4 Check the published images can be pulled anonymously (they were public from the first push, linked to the repo
      by their source label, so nothing needed making public). Verify `gh attestation verify` passes for an archive & an
      image. Verify a released `doup` runs `doup update --local --dry-run` against this repo with `use: github` / `use:
      go`, pulling `proxy:<version>` itself & running the anonymously pulled `latest` plugin images. Until `doup lock`
      exists, that needs `--allow-unlocked`. v0.1.0 failed this (its images can't start, see 7.4), so it's marked broken
      & v0.1.1 passed.
- [x] 9.5 Use the `adr` skill to mark ADR-0032 & ADR-0033 `accepted`, & update the index. Verify with `pixi run --
      dprint check docs/decisions/*.md`.

## Workflow follow-up

- Archive the change once the first release is out, checking that lasting decisions are in ADRs & the ADR index is
  current.
