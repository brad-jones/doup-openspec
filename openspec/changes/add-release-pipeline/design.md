# Design

## Context

See [proposal.md](proposal.md) for why, & the [`release/artifacts`](specs/release/artifacts/spec.md) &
[`release/process`](specs/release/process/spec.md) specs for what a release must do. This change records & relies on:

- [ADR-0032](../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md): platform support
  tiers, & why Docker is only tested on Linux.
- [ADR-0033](../../../docs/decisions/0033-release-every-artifact-under-one-version-published-by-merging-a-release-pr.md):
  one version, set at build time, published by merging a release PR.

The current state that shapes the approach:

- **Versions are linked in.** Every build task takes `VERSION` (default `0.0.0-dev`) & passes it to `-ldflags -X`,
  except `build:doup_ecosystem_go`. `doup --version` prints `doup version <v>`. No manifest holds a version.
- **The build already cross-compiles.** `task build` writes `projects/<p>/bin/<p>-<os>-<arch>[.exe]`: 6 platforms for
  `doup` & `doup_bindgen`, & `linux-amd64` & `linux-arm64` for the proxy & both plugins.
- **The image Dockerfiles take a bin dir.** `projects/{doup_proxy,doup_platform_github,doup_ecosystem_go}/Dockerfile`
  are `FROM scratch` & `COPY <p>-linux-${TARGETARCH}`, with `bin/` as the context. So a multi-platform buildx build with
  both binaries in the context needs no emulation.
- **The module pipelines are POSIX shell.** `tidy`, `lint`, `test:unit` & `test:integration` pipe `go work edit -json`
  through `jaq`, `xargs` & `sh -c`. `xargs` carries on past a failing module & exits non-zero at the end. None of it has
  run on Windows.
- **Docker tests are fatal under `CI`.** The test helpers in `doup_sandbox`, `doup_host`, `doup_platform_github` &
  `doup_ecosystem_go` call `t.Fatal`, not `t.Skip`, when `CI` is set & there is no daemon or image. `test:integration`
  builds the images whenever `docker info` succeeds, & it also succeeds on a Windows-container daemon.
- **There is no `scripts/` dir.** `package.json` has `@crustjs/*` but not `zod`.
- **pixi** has `linux-64`, `win-64` & `osx-arm64`. Every dependency also exists for `linux-aarch64`.

## Goals / Non-Goals

**Goals:**

- A full push-to-master run that is quick on standard runners: one build, & a test matrix running in parallel.
- Scripts that run & can be tested locally (`bun scripts/<x>.ts --help`), with the workflow YAML kept to wiring.
- The tested bytes are the published bytes, for both archives & image binaries.

**Non-Goals:**

- Running CI on pull requests, & a merge gate.
- Signing or notarising binaries (eg: macOS Gatekeeper, Windows Authenticode). Provenance attestations only.
- An install script, Homebrew, Scoop or any other package manager.

## Decisions

### D1. Workflow shape

`.github/workflows/ci-cd.yaml` runs `on: push` to `master` & `workflow_dispatch`, with `CI: true`.

```
context --(release != true)--> checks --> build --> test (matrix) --> release-prepare
context --(release == true)--> release
```

| Job               | Runner          | Runs when                                               |
| ----------------- | --------------- | ------------------------------------------------------- |
| `context`         | `ubuntu-latest` | always                                                  |
| `checks`          | `ubuntu-latest` | `release != 'true'`                                     |
| `build`           | `ubuntu-latest` | after `checks`                                          |
| `test`            | matrix, see D4  | after `build`, `fail-fast: false`                       |
| `release-prepare` | `ubuntu-latest` | after every `test` leg, on master, if `current != next` |
| `release`         | `ubuntu-latest` | `release == 'true'`, nothing else runs                  |

`release-prepare` & `release` each have their own non-cancelling concurrency group, as in the Rust version. `checks`
running before `build` keeps a lint failure from spending runner minutes on six test legs. Running `checks` & `build` in
parallel was considered & rejected for that reason.

Every job that needs tooling uses `prefix-dev/setup-pixi` with `activate-environment: true` & a pinned `pixi-version`
(the version the lock file was written with, `v0.87.0` today). Its built-in cache of the pixi env is on, except in
`release` (see D9).

**Linting the workflow.** [jactionlint](https://jactionlint.jdx.dev) & `shellcheck` join pixi, & `task lint` runs
`jactionlint` with no operands. That checks every workflow in the repo under the **default profile**. Nothing runs on
pull requests yet, so linting locally is the only check a workflow gets before it runs on master. `shellcheck` is in
pixi so the `run:` scripts get the same checks locally & in CI, rather than jactionlint just noting that it's missing.
The default profile goes beyond actionlint's checks, which `--profile correctness` would match. So the workflow is
written to pass its policy & security rules from the start:

- Every action is pinned to a commit SHA, with a `# vX.Y.Z` comment (`unpinned-uses`). Use `jactionlint update` to write
  & refresh the pins, rather than resolving SHAs by hand.
- Every job sets `timeout-minutes` (`missing-timeout`) & its own least-privilege `permissions:`. The workflow's
  top-level permissions are `{}` (`missing-permissions`, `excessive-permissions`).
- Checkouts use `persist-credentials: false`, except where a job pushes with git itself.
  `peter-evans/create-pull-request` authenticates on its own.
- No cache is restored in `release` (`cache-poisoning`), see D9.

When a finding is accepted rather than fixed, it gets an ignore comment with a reason. There's no baseline file, as
there's nothing older to adopt.

### D2. `context`: versions & release detection

`scripts/release-context.ts` (task `release:context`, given `SHA`) is a port of the Rust version's. It needs a checkout
with `fetch-depth: 0`, so convco sees the tags. It writes these `$GITHUB_OUTPUT` values:

- `current` & `next`: from `convco version` & `convco version --bump`. With no tags, these are `0.0.0` & `0.1.0`.
  `.convco`, ported from the Rust version, sets how each type bumps & which changelog section it goes in. It also
  declares the `release` type, hidden & bumping nothing, without which `convco check` in `task lint` would reject the
  release PR's `release: v<version>` commit, failing every later lint of master. It drops the Rust version's
  `treatMajorZeroAsStable: true`, which makes a breaking change on `0.x` go to `1.0.0`, see `docs/releasing.md`.
- `release`, `pr-number`, `run-id` & `version`. The script looks up the pull requests of `SHA` with `gh api
  repos/<repo>/commits/<sha>/pulls`. If one was merged from `release/next` into `master`, `release` is `true`, &
  `run-id` & `version` are parsed from its marker. A merged release PR without a marker fails the job.

### D3. `build`: one runner, every artifact

1. Run `task build` with `VERSION: ${{ needs.context.outputs.next }}`. That generates code & cross-compiles everything.
2. Run `task package`, which calls `scripts/package.ts`. For each of `doup` & `doup_bindgen` on each of the 6 platforms,
   it stages the binary renamed to `doup[.exe]` / `doup_bindgen[.exe]`, `LICENSE`, & a README as `README.md`, all flat.
   `doup` gets the repo's root `README.md`, the user-facing one. `projects/doup_cli/README.md` is for people working on
   doup, so it doesn't ship. `doup_bindgen` gets `projects/doup_bindgen/README.md`, as plugin authors are its users. The
   archives are written to `dist/<binary>-<os>-<arch>.tar.gz` (or `.zip` for Windows) with the runner's `tar` & `zip`.
   Executable bits are set before archiving.
3. Attest the archives with `actions/attest` (`subject-path: dist/*`), so their provenance names this run & commit, the
   ones that built them, as the `release/artifacts` spec requires. Every push's archives are attested, as any may become
   a release. The job gets `id-token: write` & `attestations: write` for it.
4. Upload two artifacts, each kept for **30 days**:
   - `archives`: `dist/*`, the 12 archives.
   - `images`: `projects/{doup_proxy,doup_platform_github,doup_ecosystem_go}/bin/*-linux-{amd64,arm64}`, keeping their
     paths, so the release job can use each project's `bin/` as its buildx context.

Packaging happens here rather than in `release`, so the test matrix extracts & runs the very archives that will be
published. 30 days, rather than the Rust version's 7, gives a release PR time to sit before merging. Expiry is a known
failure, see Risks.

`build:doup_ecosystem_go` gains `VERSION` & `-ldflags "-X main.buildVersion={{.VERSION}}"`, like
`build:doup_platform_github`. Its `main` has no version var yet, so it gets `buildVersion` (default `0.0.0-dev`). It's
named so as not to shadow the `go/version` package the plugin imports. The var is used in the User-Agent of the plugin's
HTTP requests, like the platform plugin's. Otherwise the linker could drop it, & the version check in D8 couldn't find
it.

Every versioned build task (`doup_cli`, `doup_proxy` & both plugins) lists `.task/version` in its `sources` & depends on
an internal `version:stamp` task, which writes `VERSION` there. Task fingerprints sources, not vars, so without it
`VERSION=x task build` after a dev build is "up to date" & keeps the old binaries. CI's fresh runners hid that, but
local `task build package` didn't.

### D4. `test`: native smoke tests & integration tests

| Runner             | Target          | pixi | Integration              |
| ------------------ | --------------- | ---- | ------------------------ |
| `ubuntu-24.04`     | `linux-amd64`   | yes  | full                     |
| `ubuntu-24.04-arm` | `linux-arm64`   | yes  | full                     |
| `windows-2025`     | `windows-amd64` | yes  | `DOUP_TEST_DOCKER=false` |
| `macos-15`         | `darwin-arm64`  | yes  | `DOUP_TEST_DOCKER=false` |
| `windows-11-arm`   | `windows-arm64` | no   | none                     |
| `macos-15-intel`   | `darwin-amd64`  | no   | none                     |

Each leg's steps:

1. Download the `archives` artifact.
2. **Smoke test**, in `bash`, which every GitHub runner has (Git Bash on Windows). Extract this target's two archives
   with `tar -xf`, as Windows' bsdtar also reads `.zip`. Check each holds exactly its three files. Then check `doup
   --version` prints `doup version <next>`, & `doup --help` & `doup_bindgen --help` exit 0. This needs no pixi, so every
   leg can run it.
3. Only on pixi legs: check out the repo, set up pixi, & run `task test:integration`, passing `DOUP_TEST_SSH_URL` &
   `DOUP_TEST_SSH_KEY` from repo vars & secrets (their tests skip when unset).

The Linux legs build the test images from source again inside `test:integration`, rather than reusing the `images`
artifact. This keeps `test:integration` identical locally & in CI. It costs a few seconds of Go builds. Reusing the
artifact would mean teaching the Taskfile's `sources`/`generates` about downloaded binaries.

So the Linux legs also **smoke test the images as they'd be published**, with `task release:smoke-images`
(`scripts/release.ts smoke-images`). It downloads the `images` artifact, builds each image for the leg's architecture
from the uploaded binaries with its Dockerfile, & runs it with stdin closed, which every image's binary exits `0` on.
`v0.1.0` showed why: `actions/download-artifact` drops the execute bit, so its images couldn't start, though every test
passed. The Dockerfiles now `COPY --chmod=0755`, so an image doesn't depend on its context's file modes.

On Windows legs, `TMP` & `TEMP` point at `runner.temp`, on the checkout's drive (`D:`). The default temp dir is on `C:`,
& no relative path crosses drives, which the `bindings/generator` spec's header needs. Generating bindings across
Windows drives stays unsupported, as tier 2.

`linux-aarch64` is added to `[workspace].platforms` in `pixi.toml`, & `pixi.lock` is regenerated. `osx-64` & `win-arm64`
are not added, see ADR-0032.

### D5. `DOUP_TEST_DOCKER=false`

- **Tests**: each `tests` module's Docker gate first checks `os.Getenv("DOUP_TEST_DOCKER") == "false"` & calls `t.Skip`
  with a message naming the variable. Otherwise it behaves as today: fatal under `CI`, skip locally. The gates are
  `open` in `doup_sandbox/tests`, the daemon & image checks in `doup_host/tests`, the image test in
  `doup_sandbox/tests/proxy_e2e_test.go`, & the `skip` selection in `doup_platform_github/tests` &
  `doup_ecosystem_go/tests`. The `tests` modules share no helper module, & a new one for a two-line check isn't worth
  it, so each module gets its own small `dockerDisabled()` helper.
- **Taskfile**: the image builds in `test:integration` change from `if: docker info >/dev/null 2>&1` to `if: '[
  "$DOUP_TEST_DOCKER" != "false" ] && docker info >/dev/null 2>&1'`.

An opt-out was chosen over auto-detecting a non-Linux daemon (ADR-0032): an explicit flag can't hide a broken Linux
daemon.

### D6. `scripts/go-workspace.ts` replaces the shell pipelines

This is one Crust script with an `action` argument (`tidy`, `tidy-check`, `lint` or `test`) & a `--kind
unit|integration` flag for `test`. It exports `modules(kind?)`, which reads `go work edit -json` & returns the
`Use[].DiskPath`s, filtered on the `/tests` suffix. It also exports one function per action. Each runs its command in
every module in turn, with the same commands & flags as today:

- `tidy`: `GOWORK=off go mod tidy`.
- `tidy-check`: `GOWORK=off go mod tidy -diff`.
- `lint`: `golangci-lint run <dir>/...`.
- `test --kind unit`: `gotestsum -f testname -- [-race] <dir>/...`.
- `test --kind integration`: the same with `-count=1`.

Like `xargs` today, each action carries on past a failing module & throws at the end, naming every module that failed.
`-race` is only passed when `process.platform === "linux"` (ADR-0032).

The `tidy`, `lint`, `test:unit` & `test:integration` tasks call it with `deps: [init:bun]`. `convco check` & `dprint
check` stay in `lint` as they are. `jaq` stays in pixi for interactive use.

### D7. `release-prepare`: the release PR

This is ported from the Rust version, minus the action, WIT & version bumping.

1. Check out with `fetch-depth: 0`. Skip every later step unless `git ls-remote origin refs/heads/master` is still
   `GITHUB_SHA`.
2. Run `task release:prepare`, which calls `scripts/release-prepare.ts`. It writes `CHANGELOG.md` with `convco changelog
   --no-wrap -u <next>`, & writes the PR body to `BODY_FILE`. The body has these parts:
   - the notes for this version, from `convco changelog --no-wrap -m 1 -u <next>`, without the title & version heading.
     `--no-wrap` keeps each list item on one line, as GitHub renders hard wraps in PR bodies & release notes as line
     breaks. The Rust version unwrapped them by hand instead. `CHANGELOG.md` is already excluded from dprint;
   - an artifacts section between `<!-- doup-release-artifacts:start -->` & `<!-- doup-release-artifacts:end -->`. Its
     table lists each archive & image tag that will be published, linked to the run's `archives` or `images` artifact,
     which it lists with `gh api .../actions/runs/<id>/artifacts`;
   - the marker `<!-- doup-release run-id=<id> version=<next> -->`.
3. `peter-evans/create-pull-request` commits to `release/next`, with the title & commit message `release: v<next>` &
   `delete-branch: true`.

The marker, artifacts section & strip functions live in `release-prepare.ts` & are imported by `release.ts`. The lists
of images & archives (with each image's tags) live in `scripts/release-artifacts.ts`, shared by both. These scripts need
`zod` & `semver` (plus `@types/semver`) added to `package.json`.

### D8. `release`: publish exactly what was built

The job has `contents: write`, `packages: write`, `id-token: write`, `attestations: write`, `actions: read` &
`pull-requests: read`. Its steps:

1. Check out, set up pixi, & download `archives` & `images` from `run-id` with `actions/download-artifact` (`run-id` &
   `github-token`). If they have expired, the job fails here, before anything is published.
2. `task release:verify` (`scripts/release.ts verify`):
   - The PR's marker version equals `version`.
   - `tag v<version>` doesn't exist yet.
   - The `linux-amd64` `doup` archive's `doup --version` prints `doup version <version>`.
   - `strings` on each image binary finds `<version>`.
3. Set up buildx (`docker/setup-buildx-action`), & log in to ghcr.io with `GITHUB_TOKEN`.
4. `task release:images` (`scripts/release.ts images`): first runs the same smoke test as the test legs, see D4, then
   for each of `proxy`, `platform-github` & `ecosystem-go`, runs `docker buildx build --platform linux/amd64,linux/arm64
   --provenance=false --push --metadata-file ...`. It uses the project's Dockerfile & downloaded `bin/` as the context,
   & OCI labels for the source, version, licence & a description. Tags are `<version>`, plus `latest` for the two
   plugins. Each image's digest is written to `$GITHUB_OUTPUT`.
5. `actions/attest` once per image (`subject-name`, `subject-digest`, `push-to-registry: true`). The images are built
   here, so this run is their builder. The archives were attested by the `build` job that built them, see D3.
6. `task release:github` (`scripts/release.ts github`): reads the PR body, strips the artifacts section & marker, & runs
   `gh release create v<version> --target <HEAD sha> --notes-file ... dist/*`.

`--provenance=false` keeps buildx from adding its own attestation manifests to the index. That leaves `actions/attest`
as the one source of provenance, for archives & images alike, & leaves only the two platform images in each index for
the registry client to choose from. If `release:github` fails after the images are pushed, rerunning the job is safe:
pushing the same tags again is idempotent, & `verify` only refuses once the tag exists.

### D9. Go build caching

`checks`, `build` & the pixi `test` legs cache the Go build & module caches with `actions/cache`. The paths come from
`go env GOCACHE GOMODCACHE`, & the key is `go-<job>-<os>-<arch>-<hashFiles('**/go.sum')>`, with a restore prefix without
the hash. Nothing else is cached. The goal is to measure standard runners, not tune them.

`release` restores no cache at all: no Go cache, & `setup-pixi` with `cache: false`. A job that publishes must not
depend on cache contents that another run wrote. `build` does restore the Go cache, & its output is what gets published.
That is accepted because only pushes to master run this workflow, & GitHub doesn't let master read caches written by
other branches. A future `pr-checks` workflow must keep it that way.

## Risks / Trade-offs

- **The integration tests have never run on Windows or macOS** → Expect fixes. The task list has an explicit step to get
  those legs green. A failure that only fixes tier 2 behaviour may be skipped with a reason, per ADR-0032, rather than
  block the change.
- **Runner labels**: `ubuntu-24.04-arm`, `windows-11-arm` & `macos-15-intel` are free for public repos, but labels &
  availability change → Check them on the first run. A missing runner only drops that smoke leg.
- **Docker on `ubuntu-24.04-arm`** is expected but not yet verified → The first run proves it. Without it, the
  `linux-arm64` leg fails rather than silently skipping, which is the behaviour ADR-0032 wants.
- **Artifacts expire after 30 days** → An old release PR's merge fails in `release` before anything is published. Rerun
  `ci-cd` on master (`workflow_dispatch`) to refresh the PR, then merge it.
- **ghcr.io package visibility** → The packages were public from the first push, as the
  `org.opencontainers.image.source` label links them to this public repo. If a new image ever starts private, make it
  public by hand, once.
- **The release PR is opened with `GITHUB_TOKEN`, so it triggers no workflows** → That's harmless while there are no PR
  workflows. It matters when `pr-checks` arrives.
- **Every push to master runs six test legs**, including macOS minutes → That's acceptable on a public repo, & it's the
  measurement this change is for.
- **Unsigned macOS & Windows binaries** may trip Gatekeeper or SmartScreen when downloaded with a browser → Out of
  scope. Tier 2 users can `xattr -d` or use the archive from a CLI.
- **The root `README.md` ships in every `doup` archive while it's still a placeholder**, & it has contributor content
  (`task run:update`) → That's accepted until a user-facing README is written, which is out of scope here.
- **jactionlint's default profile is stricter than actionlint**, & it's a young tool whose rules may change between
  versions → pixi pins its version, so new rules only arrive with a deliberate upgrade.

## Migration Plan

Nothing to migrate. To roll back, delete `.github/workflows/ci-cd.yaml`, & revert the Taskfile, scripts, test helpers &
`pixi.toml` changes. Published releases & images can be deleted by hand if needed.

## Open Questions

- Whether `DOUP_TEST_SSH_URL` / `DOUP_TEST_SSH_KEY` & `DOUP_TEST_GITHUB_TOKEN` should be configured for this repo, so
  those tests run in CI. They skip when unset, so this can be decided after the pipeline works.
