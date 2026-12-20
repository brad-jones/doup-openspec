## Why

doup has no way to update JavaScript dependencies. The original bun ecosystem plugin
([doup-bun](https://github.com/brad-jones/doup-bun/tree/master/projects/doup-plugins/ecosystems/bun)) only knew Bun, yet
Bun, npm, pnpm & Yarn share almost everything that matters (`package.json`, dependency sections, version ranges,
registry lookups, update rules) & differ mostly in their lock file & the command that refreshes it. One plugin with a
small adapter per package manager covers a repo using any of them from a single `use` (issue #38).

## What Changes

- Add an official **JavaScript ecosystem plugin**, `doup_ecosystem_javascript`, published as the image
  `ghcr.io/brad-jones/doup-openspec/ecosystem-javascript` & referenced by its short name `javascript`.
- It discovers every JavaScript project in the workspace & the dependencies in its `package.json` manifests
  (`dependencies`, `devDependencies`, `optionalDependencies`, `peerDependencies`, npm `overrides`, `pnpm.overrides`,
  `resolutions`, & the `catalog`s of Bun, pnpm & Yarn).
- It detects each project's package manager (bun, npm, pnpm, Yarn classic or Yarn Berry) from its lock file &
  `packageManager`, reads the locked versions from that lock file, & supports monorepo workspaces.
- It looks up new versions in npm registries (honoring `.npmrc`, `bunfig.toml` & `.yarnrc.yml` registries, & their
  credentials), picking `next` & `latest` by npm's rules, & bumps ranges keeping their style.
- It applies an update by editing the manifests in place, keeping their formatting, then refreshing each lock file with
  the project's real package manager, run through `host.run` with scripts disabled.
- It leaves release notes to a **notes plugin**: `fetchReleaseNotes` lists the published versions without bodies &
  `resolveSources` points the host at the package's GitHub repository, for the official GitHub notes plugin the image
  declares by label.
- Release & build: the image is built, tested & published like the other official plugins; its build first builds the
  GitHub notes plugin's image & pins it in the `dev.doup.notes.github` label.
- Record the decisions in two ADRs: one JavaScript plugin with a per-tool adapter that refreshes lock files with the
  real package managers, & official plugins are written in Go unless another language is materially easier.

Out of scope (follow-ups): updating `packageManager`, `engines`, Volta & other tool pins; Yarn Plug'n'Play zero-install
(`.pnp.cjs`, a committed cache); Deno; the `use: bun`-style alias for the Bun-only plugin (there is none, see the
assumptions); notes from registries other than GitHub; & any config of a notes plugin from the repo config.

## Assumptions

Made without a human in the loop (openspec-factory), for review:

- **Go, not TypeScript.** The issue asked whether this depends on #36. It doesn't: nothing needs an npm package, as lock
  files are refreshed by the real package managers in containers, & Go has what is left (npm-style semver ranges, JSON,
  YAML & TOML, glob matching). See
  [ADR-0051](../../../docs/decisions/0051-write-official-plugins-in-go-unless-another-language-is-materially-easier.md).
- **Name `javascript`**, project `doup_ecosystem_javascript`, image `ecosystem-javascript`. No `bun`, `npm`, `pnpm` or
  `yarn` alias: aliases would need a new, special case in plugin references for no gain.
- **Conflicting lock files in one dir** (eg: `package-lock.json` & `pnpm-lock.yaml`) fail discovery with
  `InvalidWorkspace` unless `packageManager` names one of them. Guessing would rewrite the wrong lock file.
- **A lock failure isn't skipped**: conflicting lock files fail discovery for the whole repo rather than skipping the
  project, as an explicit, fixable error beats a repo silently left without updates.
- **A range that already allows the target keeps its text when it is locked**, so `next` (which every range allows) is a
  lock file update & only `latest` rewrites manifests; an unlocked project is bumped.
- **A project without a lock file** is updated in its manifests only, with no tool run, whatever `packageManager` says.
- **Yarn Classic has no lock-file-only mode**, so its lock file is refreshed with `yarn install --ignore-scripts` in the
  container, & the `node_modules` that it creates are removed afterwards when they didn't exist before.
- **The tool's version** comes from `packageManager` when the project pins one, else the image's own: `bun` from
  `.bun-version` or the plugin's default, npm from the Node image, pnpm & Yarn Berry as the plugin's default
  Corepack-known version. Pin `packageManager` for reproducible lock files.
- **`overrides`, `resolutions` & catalogs** are updated like any other declaration, whichever tool reads them: a section
  a package manager ignores is harmless to bump.
- **Bumping inside the same range** (a lock file holding an older version than a range already allows) is handled with
  each tool's targeted update command, as the bun plugin did.
- **Release notes come only from notes plugins**: the bun plugin read GitHub itself, which the GitHub notes plugin now
  owns. A package without a GitHub repository has no release notes.

## Capabilities

### New Capabilities

- `ecosystem-javascript/config`: the plugin's settings & how private registries are configured.
- `ecosystem-javascript/discovery`: finding projects, package managers, workspaces & dependencies.
- `ecosystem-javascript/versions`: choosing `next` & `latest`, & bumping ranges.
- `ecosystem-javascript/release-notes`: the published versions & where their notes are.
- `ecosystem-javascript/updates`: editing manifests & refreshing lock files.

### Modified Capabilities

- `release/artifacts`: the official images include `ecosystem-javascript`, & an image that depends on a notes plugin
  declares it by label, pinned by digest.

## Impact

- New Go module `projects/doup_ecosystem_javascript` (with `tests`), registered in `go.work`, with a README.
- `Taskfile.yaml`: `build:doup_ecosystem_javascript` & `:image` tasks, wired into `build` & `build:doup_plugins`.
- `scripts/release-artifacts.ts`, `scripts/image-build.ts`, `scripts/release.ts`, CI workflow: the new image, built
  after `notes-github`, labelled with its digest, then attested.
- Docs: the README of the module & the root README's plugin list (ADR-0050 & ADR-0051 are recorded with this change).
- No change to the host, the plugin interface or the SDK.
