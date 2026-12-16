# Design

## Context

See [proposal.md](proposal.md) for why. Two ADRs carry this change's lasting decisions, & the design doesn't restate
them:

- [ADR-0034](../../../docs/decisions/0034-ship-a-node24-github-action-that-runs-the-doup-release-it-was-built-with.md):
  a `node24` TypeScript action bundled with Bun, that runs the doup version baked into it, verifies the archive's
  provenance & only supports Linux runners.
- [ADR-0035](../../../docs/decisions/0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)
  (superseding ADR-0033): the release PR also commits the action's bundle, & the release checks it.

Where things stand today:

- The Rust version's action (`projects/doup_action` in `brad-jones/doup`) is `env.ts`, `install.ts`, `platform.ts`,
  `main.ts`, a `scripts/build.ts` & `action.test.ts`. It's the code being ported.
- [`task run:update`](../../../Taskfile.yaml) already sets the `DOUP_BOT_*` vars the action will set: a repo origin,
  HTTPS auth as `x-access-token` & the `github_token` secret for `api.github.com`, `github.com` &
  `*.githubusercontent.com`. `${env:GITHUB_TOKEN}` references in those values are resolved by config loading.
- The root `package.json` is a Bun workspace with no members (`"workspaces": []`). `task test:unit` runs `bun test
  ./scripts/`. dprint formats TypeScript. `.gitignore` ignores `dist/` & `projects/*/bin/`.
- [`release-prepare.ts`](../../../scripts/release-prepare.ts) writes `CHANGELOG.md` & the PR body.
  `peter-evans/create-pull-request` commits it with `add-paths: CHANGELOG.md`.
  [`release.ts`](../../../scripts/release.ts) `verify` checks the PR marker, the tag & every artifact's version before
  anything is published.

## Goals / Non-Goals

**Goals:**

- Port the Rust version's action, keeping its structure & tests, adapted to the new archives, config & release flow.
- Keep every action behavior covered by `bun test`, run by `task test:unit`.
- Make the release job refuse to publish when the merged commit's action isn't the one built for the version.

**Non-Goals:**

- Running the action in CI. There's no end-to-end job (see proposal.md, Out of scope).
- Setting the platform plugin's `github_repository` for the user. This repo's `doup.yaml` sets it, & a repo config
  should say which repo its PRs go to.
- Supporting `@master`. After a release master's root holds that release's `action.yml` & bundle, so it happens to work,
  but it isn't documented.

## Decisions

### Layout

```text
action.yml                      # git ignored, only force-added (copied from the source) by the release PR
projects/doup_action/
  action.yml                    # the source: runs: node24, main: projects/doup_action/dist/index.js
  package.json                  # private workspace member, @actions/core & @actions/tool-cache
  tsconfig.json
  README.md                     # inputs, examples, Linux only, GHES & GH_TOKEN
  scripts/build.ts              # Crust script, bundles src/index.ts
  src/
    index.ts                    # the bundle's entrypoint, calls main()
    main.ts                     # glue: inputs -> install -> env -> spawn -> exit status
    version.ts                  # resolveVersion
    platform.ts                 # runner -> linux-amd64 | linux-arm64
    install.ts                  # download, verify, extract, tool cache
    env.ts                      # buildDoupEnv, hasBotConfigFile, splitArgs
    *.test.ts
  bin/index.js                  # local & CI build output (git ignored)
  dist/index.js                 # git ignored, only force-added by the release PR
```

The action's source `action.yml` lives with the rest of the project, in `projects/doup_action/`. `uses: owner/repo@ref`
needs it at the repo's root, so, as in the Rust version, the release PR copies it there along with the bundle. Its
`main` is relative to the root copy GitHub reads (`projects/doup_action/dist/index.js`), so `uses:
./projects/doup_action` isn't supported. `projects/doup_action` joins the root `workspaces`, so `bun install` at the
root installs its dependencies. It isn't a Go module, so it stays out of `go.work`.

The root `action.yml` & the bundle only ever change together, in release commits. So between releases master's root
holds the last release's action, a matching pair, rather than a newer `action.yml` with an older bundle. Before the
first release master has no root `action.yml` at all.

Alternative: commit `action.yml` at the root as source, as it holds no version. That needs no copy step, but master's
root `action.yml` can then run ahead of its bundle between releases (eg: an input the released bundle doesn't read).

`projects/doup_action/dist/` stays git ignored by the existing `dist/` rule, & `/action.yml` is ignored too, so neither
can be committed by accident. As in the Rust version, `release-prepare.ts` copies `action.yml` to the root & force-adds
it & the downloaded bundle (`git add --force action.yml projects/doup_action/dist/index.js`). `create-pull-request`
loses its `add-paths`, as the Rust version's step had none. When it finds staged changes it runs `git add -A` & then
`git commit`, which commits the whole index, force-added files included. Once the first release is merged both are
tracked, though still ignored, & later force-adds just update them.

Alternative: un-ignore both paths & list them in `add-paths`. That would also work, but it adds `.gitignore` exceptions
& keeps a scope that the Rust version never needed. Nothing in the release-prepare job's checkout is written outside
ignored paths except `CHANGELOG.md` & the action. The PR body goes to `runner.temp`.

### Baking the version

`scripts/build.ts` takes the version from `--version` (from Taskfile's `VERSION`, default `0.0.0-dev`). It passes the
version to `Bun.build` twice:

- as `define: { __DOUP_VERSION__: '"<version>"' }`, which `main.ts` reads;
- as a first-line `banner`: `// doup action <version>`.

The banner is what the release check reads. Searching the bundle for the bare version, as `containsVersion` does for Go
binaries, could match a dependency's version string instead. The first line is unambiguous.

`resolveVersion(input, baked)` strips a leading `v` & returns the `version` input when it's set. Otherwise it returns
`baked`, unless `baked` is `0.0.0-dev`, in which case it throws, saying to set `version`.

### Installing

- `platform.ts` maps `process.platform`/`process.arch` (`linux`/`x64` & `linux`/`arm64`) to `linux-amd64` &
  `linux-arm64`, & throws for anything else. These are the names `archiveName` in
  [`release-artifacts.ts`](../../../scripts/release-artifacts.ts) uses.
- The URL is `https://github.com/brad-jones/doup-openspec/releases/download/v<version>/doup-<os>-<arch>.tar.gz`. The
  repo is one constant, also used for verification, so the planned move to `brad-jones/doup` is a one line change.
- Order: `tc.find("doup", version, arch)` → `tc.downloadTool` → verify → `tc.extractTar` → `tc.cacheDir` →
  `core.addPath`. Verifying before extracting means an archive that fails is never unpacked or cached. A cached doup
  isn't verified again, as the tool cache is per runner & was filled by a verified download.
- A failed download is rethrown naming the version & the URL.

### Verifying provenance

`gh attestation verify <archive> --repo brad-jones/doup-openspec`, run with `GH_HOST=github.com`. `GH_TOKEN` is the
step's own `GH_TOKEN` if set, else the `token` input. `gh` needs a token (it refuses to run without one), & on GitHub
Enterprise Server the `token` input isn't valid on github.com, hence the override. A missing `gh`, or a non-zero exit,
fails the step with an error saying the provenance couldn't be verified.

Alternative: verify in-process with the Sigstore JS libraries. That adds a large dependency to the bundle, for what
`gh`, preinstalled on every GitHub-hosted runner, already does.

### Building doup's environment

`buildDoupEnv(inputs, env, botConfigFile)` is the Rust version's, minus `gitBackend`. It starts from `process.env`, &
every default yields to a var the user already set:

| Var(s)                                       | Set when                                                     | Value                                               |
| -------------------------------------------- | ------------------------------------------------------------ | --------------------------------------------------- |
| `GITHUB_TOKEN`                               | `token` input isn't empty (always replaces)                  | the token                                           |
| `DOUP_BOT_AUTH__HTTPS__USER`                 | not already set                                              | `x-access-token`                                    |
| `DOUP_BOT_AUTH__HTTPS__PASS`                 | not already set                                              | `${env:GITHUB_TOKEN}`                               |
| `DOUP_BOT_SECRETS__GITHUB_TOKEN__VALUE`      | no `DOUP_BOT_SECRETS__GITHUB_TOKEN*` var                     | `${env:GITHUB_TOKEN}`                               |
| `DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__<n>` | same                                                         | github.com's three hosts, or the GHES server's host |
| `DOUP_BOT_REPOS__0__ORIGIN`                  | no `DOUP_BOT_REPOS*` var & no `doupbot.{json,yaml,yml}` file | `${GITHUB_SERVER_URL}/${GITHUB_REPOSITORY}.git`     |

Shared `auth.https` is used, rather than `repos[0].auth`, so a bot config file's HTTPS repos also get the token. A
repo's own `auth` still wins over it (`config/bot-config`, Shared auth). `hasBotConfigFile` looks in the working
directory & each parent, as doup does. `core.setSecret` masks the token before doup is spawned.

`splitArgs` is ported as is. `main.ts` spawns `doup` with the args, `stdio: "inherit"` & the built environment. A
non-zero exit becomes `core.setFailed("doup exited with code <n>")`, & a signal is treated as exit code 128.

### Tasks & CI

- **`build:doup_action`** runs `bun projects/doup_action/scripts/build.ts --version {{.VERSION}} --out
  projects/doup_action/bin/index.js`. Its sources are `projects/doup_action/src/**`, its `package.json` & `bun.lock`,
  plus the version stamp. It's registered in `task build`, so the `build` job bundles it with the next version.
- **`test:unit`** runs `bun test ./scripts/ ./projects/doup_action/`.
- **`build` job** uploads `projects/doup_action/bin/index.js` as the `action` artifact, with the same retention as the
  others.
- **`release-prepare` job** downloads `action` into `projects/doup_action/dist/`, & its `create-pull-request` step drops
  `add-paths`. `prepareRelease` copies `projects/doup_action/action.yml` to the root & force-adds it & the bundle,
  failing with a clear error when the bundle is missing (eg: the artifact wasn't downloaded), as the Rust version's
  `placeAction` did. `formatArtifacts` lists the action in the PR's table as committed to the PR, not published.
- **`release.ts verify`** also checks that the checked out (merged) commit has the root `action.yml`, byte for byte the
  same as `projects/doup_action/action.yml`, & `projects/doup_action/dist/index.js`, & that the bundle's first line is
  `// doup action <version>`. It fails before anything is published if not.

## Risks / Trade-offs

- [The release PR now has a large generated diff] → It's two files, listed in the PR's artifact table. Reviewers review
  the changelog & notes, as before.
- [Without `add-paths`, `create-pull-request` commits any stray file the job writes into the checkout] → The job writes
  only `CHANGELOG.md` & the force-added action (the root `action.yml` & the bundle) there. Everything else goes to
  ignored paths or `runner.temp`. Check the first release PR after merging this change holds only those three files.
- [`gh attestation verify` changes its flags or output] → Only its exit status is used. `gh` is pinned by the runner
  image, & a failure is loud, not silent.
- [The action's default version can't be tested before a release] → `resolveVersion` & the banner are unit tested. The
  release check stops a bundle with the wrong version being tagged.
- [The token input on GHES can't verify against github.com] → Documented in the action's README. The step sets a
  github.com `GH_TOKEN`.
- [doup's env var names drift from what the action sets] → The action's tests pin the var names. Both live in this repo,
  so a config change that renames them breaks them in the same PR.

## Migration Plan

Rolling back means reverting this change's commits. Once a release has committed a bundle, the next release PR after the
revert simply stops updating them. Deleting `projects/doup_action/dist/index.js` & the root `action.yml` then removes
the action from master.
