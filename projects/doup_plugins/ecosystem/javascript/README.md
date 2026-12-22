# doup_ecosystem_javascript

The official JavaScript ecosystem plugin serves the [ecosystem interface](../../../doup_plugin/ecosystem.openrpc.yaml)
over stdin/stdout, for **Bun, npm, pnpm & Yarn** (Classic & Berry) from a single `use`
([ADR-0053](../../../../docs/decisions/0053-one-javascript-ecosystem-plugin-with-an-adapter-per-package-manager.md)). It
takes no flags, exits successfully on EOF & reports a serving failure on stderr with exit code 1. It is written in Go,
not TypeScript, as nothing in it needs an npm package
([ADR-0054](../../../../docs/decisions/0054-write-official-plugins-in-go-unless-another-language-is-materially-easier.md)):
the package managers themselves resolve & write the lock files.

```yaml
ecosystems:
  - use: javascript
    with:
      npm_token: ${secret:npm_token}
```

All settings are optional. The short name `javascript` is the image
`ghcr.io/brad-jones/doup-openspec/ecosystem-javascript`. There is no `bun`, `npm`, `pnpm` or `yarn` alias.

## Settings

| Setting       | Environment  | Meaning                                                                                             |
| ------------- | ------------ | --------------------------------------------------------------------------------------------------- |
| `node_image`  | `NODE_IMAGE` | Overrides the image npm, pnpm & Yarn are run in (default `docker.io/library/node:24`).              |
| `bun_image`   | `BUN_IMAGE`  | Overrides the image Bun is run in (default `docker.io/oven/bun`, at the pinned or default version). |
| anything else |              | Referenced by a project's registry files, eg: `npm_token` for `${NPM_TOKEN}` in an `.npmrc`.        |

A malformed image fails every call with `InvalidConfig`, naming the env vars, not their values. Other settings are
ignored. A registry token should be a [secret](../../../doup_config/README.md), so the plugin only ever holds a
placeholder that doup's proxy swaps for the token in requests to the hosts the secret is for.

## Discovery

Discovery is offline. It reads every `package.json`, except in `node_modules`, `.git` & directories a `.gitignore`
ignores, & never follows symlinks.

- **Projects.** A directory with a lock file is a project, & so is a `package.json` that no other project's workspaces
  match. Workspace members (`workspaces`, or `pnpm-workspace.yaml`'s `packages`, `!` excluding) belong to the nearest
  project above them, & are locked by its lock file.
- **Package manager** is the one that wrote the lock file: `bun.lock`/`bun.lockb`, `package-lock.json`/
  `npm-shrinkwrap.json`, `pnpm-lock.yaml`, or `yarn.lock` (Berry's has a `__metadata` entry). A directory with lock
  files of several tools needs `packageManager` to say which, otherwise discovery fails with `InvalidWorkspace`. A
  project with no lock file has no tool: its manifests are edited & nothing is run.
- **Declarations**: `dependencies`, `devDependencies`, `optionalDependencies`, `peerDependencies`, npm `overrides`,
  `pnpm.overrides`, `resolutions`, & the `catalog`s of `package.json` (Bun), `pnpm-workspace.yaml` (with its
  `overrides`) & `.yarnrc.yml`. Catalog definitions are updated, not the `catalog:` references to them.
- **Skipped**: `workspace:`, `catalog:`, `file:`, `link:`, `portal:`, `patch:`, git, GitHub & URL dependencies,
  dist-tags such as `latest`, ranges that can't be parsed & the project's own workspace packages. `npm:` aliases are
  reported under the real package.
- **Locked versions** are read from each lock file, for the workspace member's own copy before the hoisted one. A binary
  `bun.lockb` can't be read, so its dependencies have no locked version.

A dependency is identified by its name & registry: `registry` is null for `https://registry.npmjs.org`, else the
registry's URL.

## Registries

Registries & credentials are read from the files beside each project's root `package.json`, like the tools do: the
`.npmrc` (`registry`, `@scope:registry`, `//host/path/:_authToken`, `:_auth`, `:username` & `:_password`), `bunfig.toml`
(`install.registry` & `install.scopes`) & `.yarnrc.yml` (`npmRegistryServer`, `npmScopes`, `npmAuthToken` &
`npmAuthIdent`), the last two winning over the first. User-level files are ignored. A `${NAME}` (`$NAME` in
`bunfig.toml`) reads the plugin's env var `NAME`, & those env vars, & no others, are passed on to the tools run for the
project. Credentials are sent only to requests under the host & path they are configured for.

## Versions & release notes

`next` is the newest version every declared range allows, `latest` the newest overall (left out when equal). Deprecated
versions are never offered, nor anything newer than the `latest` dist-tag (so a `next` channel is never offered), nor
pre-releases unless one is in use. A dependency that is already ahead, or has only deprecated updates, has no update.

Ranges keep their style: `^1.2` becomes `^1.9`, `~1.2.3` `~1.2.7`, `1.x` `2.x`, an exact version the new exact version,
& `*` never changes. Any other range is kept if it allows the new version, else replaced by `^<new>`. `peerDependencies`
are widened (`^1.2.0` becomes `^1.2.0 || ^2.0.0`) rather than bumped. A range that already allows the new version is
left alone when the project has a lock file, which moves the dependency instead; `next` is therefore a lock file update.

`fetchReleaseNotes` lists the eligible versions after the current one through the target, without bodies. The plugin
reads no forge itself: its image declares the official [GitHub notes plugin](../../notes/github/) as the label
`dev.doup.notes.github`, pinned by digest, & `resolveSources` points it at the repository of the target version's
packument (`repository`, `directory`) with the tag prefixes `["@scope/pkg", "pkg", ""]`. A package without a GitHub
repository has no release notes.

## Applying an update

The plugin edits the manifests in place, keeping their formatting, comments & line endings (JSON by path, YAML by
splicing the scalar), then refreshes each lock file with the project's real package manager through `host.run`, in the
project's directory, with scripts disabled & its caches in `/container-cache`:

| Tool         | Refresh                                             | Moves a locked, in-range dependency     |
| ------------ | --------------------------------------------------- | --------------------------------------- |
| Bun          | `bun install --lockfile-only --ignore-scripts`      | `bun update <name> --lockfile-only`     |
| npm          | `npm install --package-lock-only --ignore-scripts`  | `npm update <name> --package-lock-only` |
| pnpm         | `pnpm install --lockfile-only --no-frozen-lockfile` | `pnpm update <name> --lockfile-only`    |
| Yarn Berry   | `yarn install --mode=update-lockfile`               | `yarn up <name> --mode=update-lockfile` |
| Yarn Classic | `yarn install --ignore-scripts --ignore-engines`    | `yarn upgrade <name> --ignore-scripts`  |

Yarn Classic has no lock-file-only mode, so it installs; the `node_modules` it creates are removed afterwards. A
`bun.lockb` is migrated to a text `bun.lock`. The tools may rewrite the manifests they run on, so they are restored
after each run & only lock files change. The tool's version is the one `packageManager` pins (or `.bun-version` for
Bun): Bun through the image tag, npm through `npx`, pnpm & Yarn through Corepack. Unpinned, they run what the image
provides (Corepack's default, & `yarn@stable` for a Berry lock file), so **pin `packageManager`** for reproducible lock
files. Corepack ships with Node up to 24, so a custom `node_image` needs it for pnpm & Yarn.

A dependency the tool leaves locked below the target fails the update (above it is fine, when a project's ranges are
wider than the others'). Invalid input or stale declarations fail before editing. A failed tool reports `Container`,
naming the command & its output tail; one that rejects the edited manifests (eg: no matching version) reports
`InvalidWorkspace`. Discard the failed worktree. The plugin never commits.

Network: the plugin & its tools need only the registries (`registry.npmjs.org` or the private ones) & the tool images
(Docker Hub), plus `api.github.com` & `raw.githubusercontent.com` for the notes plugin.

## Development

The executable ships only inside Linux containers. `pixi run -- task plugins:compile:plugin PLUGIN=ecosystem/javascript`
cross-compiles static Linux amd64 & arm64 binaries into `bin/`. `pixi run -- task plugins:build:image
PLUGIN=ecosystem/javascript` builds the local `ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.0.0-dev` image
for the host architecture, after the local `notes-github` image it pins by image ID. A release pins the digest
`notes-github` was pushed as instead.

Unit tests are in [`cmd/`](cmd/) (`pixi run -- task test:unit`). The e2e tests in [`tests/e2e/`](tests/e2e/) (`pixi
run -- task test:e2e`, never cached) build & run the plugin's binary over JSON-RPC, & run the real Bun, npm, pnpm & Yarn
(Classic & Berry) in containers against the public npm registry, so they need Docker & the network. They skip locally
without Docker & require it in CI, & `DOUP_TEST_DOCKER=false` always skips them
([ADR-0032](../../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)). The image test
needs the image built first.
