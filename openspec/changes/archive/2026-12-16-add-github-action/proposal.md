# Proposal

## Why

doup works end to end, the release pipeline has published `v0.1.1`'s archives & images, & `doup lock` has locked this
repo's plugins. What's missing is an easy way to run doup in GitHub Actions. Today a workflow would have to download the
right archive, extract it, & set the `DOUP_BOT_*` env vars that point doup at its repo, authenticate git & offer the
token to plugins as a secret. `task run:update` does exactly that by hand.

This change ports the Rust version's
[GitHub Action](https://github.com/brad-jones/doup/tree/master/projects/doup_action) & how it was released. It's the
step before doup can keep this repo up to date on a schedule, as the Rust version's
[`update.yaml`](https://github.com/brad-jones/doup/blob/master/.github/workflows/update.yaml) does.

## What Changes

- **A GitHub Action in `projects/doup_action`.** It's a `node24` action written in TypeScript, bundled with Bun into one
  `dist/index.js`, & used as `uses: brad-jones/doup-openspec@v<version>`.
  - It downloads the `doup` release archive for the runner, `doup-linux-amd64.tar.gz` or `doup-linux-arm64.tar.gz`,
    verifies its build provenance attestation, caches it in the runner's tool cache & runs it.
  - By default it runs the doup of its own release, so `@v0.2.0`, or a commit SHA pinned to `v0.2.0`, runs doup `0.2.0`.
    A `version` input overrides that.
  - Inputs: `token` (default `${{ github.token }}`), `args` (default `update`) & `version`. The Rust version's
    `gitBackend` input isn't ported, as doup only drives the git CLI
    ([ADR-0019](../../../docs/decisions/0019-drive-git-through-the-git-cli.md)).
  - It points doup at the repo the workflow runs in, unless a bot config file or `DOUP_BOT_REPOS*` env vars say
    otherwise. It sets up HTTPS git auth with the token, & offers the token to plugins as the `github_token` secret, for
    github.com & GitHub Enterprise Server. Env vars the user already set always win, & the token is masked in the log.
  - It fails the step when doup exits with a non-zero status.
  - It only supports Linux runners. GitHub's macOS runners have no Docker, & its Windows runners can't run Linux
    containers.
- **The action is released with doup, as the Rust version did.** The bundle is built by the `build` job with the next
  version baked in, like the binaries get theirs through `-ldflags`. `action.yml` holds no version, & its source lives
  in `projects/doup_action`. Local builds write the bundle to a git ignored directory, so they never change a tracked
  file. The root `action.yml` & where it runs the bundle from are git ignored too, & only the release PR copies &
  force-adds them there, so the tag of every release is a usable action. Before publishing, the release job checks that
  the merged commit holds both, that the root `action.yml` matches its source, & that the bundle was built with the
  version being released. Once a release PR is merged, master's root holds that release's action until the next release.
- **Two new ADRs.** One records how the action is built & which doup it runs. The other supersedes
  [ADR-0033](../../../docs/decisions/0033-release-every-artifact-under-one-version-published-by-merging-a-release-pr.md),
  as the release PR now commits the action as well as `CHANGELOG.md`.
- **Out of scope**:
  - An `update.yaml` workflow that runs the action on a schedule, & the GitHub App token it needs.
  - Pull request workflows (`pr-checks.yaml` & `pr-gate.yaml`).
  - Supporting the action from a branch, eg: `@master`. Only release tags (& the commits they point to) are supported.
  - macOS & Windows runners.
  - An end-to-end test of the action in CI. A version that isn't released yet can't be downloaded, so the action is unit
    tested, & first runs for real in the later `update.yaml` change.

## Capabilities

### New Capabilities

- `github-action/install`: which doup the action runs & how it gets it. Covers the default version from the action's own
  release, the `version` input, the archive downloaded for the runner, verifying its provenance, the tool cache & the
  supported runners.
- `github-action/run`: how the action runs doup. Covers the inputs, the env vars it sets up for the workflow's repo, git
  auth & the `github_token` secret, how user set env vars & a bot config file take precedence, masking the token, & the
  step's outcome.

### Modified Capabilities

- `release/artifacts`: every release also ships the GitHub Action at its tag, running that release's doup.
- `release/process`: the release PR also commits the action (its `action.yml` & bundle), & a release checks the merged
  commit holds it, built with the version being released, before publishing anything.

## Impact

- **New files**: `projects/doup_action/` (`action.yml`, `package.json`, `tsconfig.json`, `src/*.ts` & their tests, a
  `scripts/build.ts` Crust script & a `README.md`), & two ADRs in `docs/decisions/`. The root `action.yml` is only
  written by release PRs.
- **Changed files**: `scripts/release-prepare.ts` & `scripts/release.ts` (& their tests), `.github/workflows/ci-cd.yaml`
  (build & upload the action, download it into the release PR, verify it on release), `Taskfile.yaml`
  (`build:doup_action`, & the action in `lint` & `test:unit`), the root `package.json` workspaces, `docs/releasing.md`,
  the root `README.md` & `docs/decisions/README.md`.
- **Dependencies**: `@actions/core` & `@actions/tool-cache` for the action, bundled into `dist/index.js`, &
  `@types/node`.
- **Not Go**: `projects/doup_action` isn't a Go module & isn't in `go.work`, so the Go tasks skip it.
