# Proposal

## Why

doup now works end to end. `task run:update` updates this repo's own Go dependencies with the real platform & ecosystem
plugins & the proxy. But nothing is published. Short plugin names like `github` & `go` resolve to images under
`ghcr.io/brad-jones/doup-openspec` that don't exist yet. The proxy image a `doup` runs is tagged with its version, &
there is no versioned `doup` to download. Nothing runs CI either: lint, unit & integration tests only run when someone
remembers to run them, & only on Linux.

This change ports the release workflow of the Rust version's
[`ci-cd.yaml`](https://github.com/brad-jones/doup/blob/master/.github/workflows/ci-cd.yaml). It works like
release-please: every push to master proposes the next release as a pull request, & merging that pull request publishes
exactly what was built for it. Go cross-compiles every binary with `CGO_ENABLED=0`, so one Linux runner builds for every
platform. The per-OS matrix is only needed to test, on each OS natively.

## What Changes

- **A `ci-cd.yaml` GitHub Actions workflow**, run on every push to master. It runs on standard GitHub runners only.
  - `context` works out the current & next version, & whether the push is the merge of the release PR.
  - `checks` runs `task lint` & `task test:unit`.
  - `build` cross-compiles everything on one `ubuntu-latest` runner, with the next version, & packages the release
    archives.
  - `test` is a matrix over all six platforms, each on its own native runner. Each smoke tests that platform's archives
    & runs `task test:integration` where the platform supports it.
  - `release-prepare` opens or refreshes the release PR.
  - `release` runs instead of the others when the release PR is merged, & publishes that PR's artifacts.
- **Release artifacts.**
  - `doup` & `doup_bindgen` archives for `linux`, `darwin` & `windows`, each on `amd64` & `arm64`. Each archive is a
    `.tar.gz` (or a `.zip` on Windows) holding the binary, `LICENSE` & a `README.md`. `doup` ships the repo's root
    `README.md`. `projects/doup_cli/README.md` stays aimed at people working on doup itself.
  - Multi-arch (`linux/amd64` & `linux/arm64`) images of the proxy, the `github` platform plugin & the `go` ecosystem
    plugin. All are tagged with the release version. The plugins are also tagged `latest`.
  - Build provenance attestations for every archive & image.
  - The first release is `v0.1.0`.
- **Platform support tiers, as a new ADR.** Linux is tier 1. Windows & macOS are tier 2, which means best effort.
  Integration tests that need Docker only run on Linux, as GitHub's Windows & macOS runners can't run Linux containers.
- **One version for every artifact, released through a PR, as a new ADR.** The version comes from the conventional
  commits since the last release & is set at build time. No file in the repo holds it.
- **Tests run on every platform.**
  - An opt-out env var, `DOUP_TEST_DOCKER=false`, makes the Docker dependent integration tests skip & stops `task
    test:integration` building images. Today, under `CI`, those tests fail when there's no Docker.
  - `linux-aarch64` joins the pixi platforms, so the full integration suite also runs on Linux arm64.
  - `-race` is only used on Linux.
- **Bun scripts replace the shell pipelines.** The `sh` / `xargs` / `jaq` pipelines that run `tidy`, `lint`, `test:unit`
  & `test:integration` over every `go.work` module become one Crust script in a new `scripts/` dir. That makes those
  tasks work on Windows. New scripts also work out the release context, prepare the release PR, package archives &
  publish a release.
- **`build:doup_ecosystem_go` takes `VERSION`**, like every other build task.
- **Out of scope**:
  - Porting the Rust version's `update.yaml` (doup updating itself on a schedule).
  - Pull request workflows (`pr-checks.yaml` & `pr-gate.yaml`).
  - Faster paid runners (avrea). Standard runners come first, to measure them.
  - An install script, `doup self-update` & a GitHub Action.
  - Making `doup_sandbox` reject a Docker daemon that runs Windows containers.
  - Writing the root `README.md` for users. It ships in the `doup` archives as it is.

## Capabilities

### New Capabilities

- `release/artifacts`: what each release publishes & how it's named. Covers the supported platforms, the archives &
  their contents, the image names & tags, provenance, & that every binary reports the release's version.
- `release/process`: how a release happens. Covers the version derived from conventional commits, the release PR & how
  it's kept current, the changelog & release notes, & that merging the release PR publishes exactly the artifacts built
  for it, with nothing rebuilt.

### Modified Capabilities

None. `cli/update` already requires that `doup` gives the plugin host its own version & runs the proxy image tagged with
it. This change only gives those versions real values.

## Impact

- **New files**: `.github/workflows/ci-cd.yaml`, `scripts/*.ts`, `docs/releasing.md`, `CHANGELOG.md` (written by the
  first release PR) & two ADRs in `docs/decisions/`.
- **Taskfile**: `tidy`, `lint`, `test:unit` & `test:integration` call a script. There are new `package` & `release:*`
  tasks, & `build:doup_ecosystem_go` takes `VERSION`.
- **Tests**: the Docker dependent helpers in the `tests` modules of `doup_sandbox`, `doup_host`, `doup_platform_github`
  & `doup_ecosystem_go` honour `DOUP_TEST_DOCKER=false`. The tests that have never run on Windows or macOS may need
  fixes there.
- **Dependencies**: `package.json` gains `zod` & a semver library for the scripts. `pixi.toml` gains the `linux-aarch64`
  platform, so `pixi.lock` changes. It also gains `jactionlint` (from `brads-forge`) & `shellcheck`, which `task lint`
  runs on the workflows.
- **GitHub**: the workflow needs `packages: write`, `id-token: write`, `attestations: write` & `contents: write` to
  release. The ghcr.io packages must be made public once, after the first release, so doup can pull them anonymously.
