# Design

## Context

The Go ecosystem plugin (`projects/doup_ecosystem_go`) is the reference for a plugin's layout, build & tests: an
executable-only module (`cmd/` is `package main`), served by the `doup_plugin` SDK, built `CGO_ENABLED=0` into a `FROM
scratch` image, tested by e2e tests that run the built binary. The notes plugin work added `resolveSources`, the
`dev.doup.notes.<name>` image label
([ADR-0047](../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md),
[ADR-0048](../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)) & the official
`notes-github` plugin, whose source form (repository, directory, tag prefixes) is
[ADR-0049](../../../docs/decisions/0049-describe-a-github-notes-source-by-repository-directory-tag-prefixes-and-ref.md).
No ecosystem declares a notes plugin yet, so the build & release have no way to produce such a label.

Prior art read for this change:

- **doup-bun's bun plugin** (TypeScript): the model for discovery, ranges, registries & lock refreshing with the real
  tool. Its own GitHub release notes code is replaced by the notes plugin.
- **Renovate** (`lib/modules/manager/{npm,bun}`, `post-update/*`) & **Dependabot** (`npm_and_yarn`): both read the
  dependency sections plus `overrides`/`resolutions`, update catalog definitions rather than `catalog:` references,
  resolve workspace members against their root lock file, prefer the lock file for detection & use `packageManager` for
  the tool's version, filter deprecated & pre-release versions, & refresh lock files with the real tool in a
  lock-file-only mode where one exists (`npm install --package-lock-only`, `pnpm install --lockfile-only`, `yarn install
  --mode=update-lockfile`, `bun install --lockfile-only`). Yarn Classic has none, & both treat conflicting lock files as
  something to flag rather than resolve silently. Both also note that an install doesn't move a lock entry a range
  already allows, which needs the tool's targeted update.

## Goals / Non-Goals

**Goals:**

- One plugin, one `use: javascript`, for Bun, npm, pnpm, Yarn Classic & Yarn Berry, with the per-tool parts (lock file
  reading, refresh commands, tool image) behind one small interface.
- The logic that isn't per-tool (manifests, workspaces, ranges, registries, versions, notes) is written once.
- Keep every file the plugin edits byte-identical apart from the edited ranges.

**Non-Goals:**

- Re-implementing any package manager's resolver, or writing a lock file.
- Running lifecycle scripts, installing packages, or updating `packageManager`/`engines`.
- Yarn Plug'n'Play zero-installs & Deno.

## Decisions

### D1: Go, not TypeScript

The issue asked to stop & defer to #36 if TypeScript would be materially easier because of npm packages. It isn't, since
the one job that npm packages would do, resolving a dependency tree & writing a lock file, is done by the real package
managers (D4). What is left is plain data handling, all available in Go: npm style ranges (`Masterminds/semver`), JSON
edits that keep formatting (`tidwall/sjson`), YAML (`yaml.v3` nodes, whose line & column let us edit a scalar in place),
TOML (`go-toml`), glob matching (`doublestar`) & `.gitignore` rules. Decision recorded as
[ADR-0054](../../../docs/decisions/0054-write-official-plugins-in-go-unless-another-language-is-materially-easier.md).
Alternative: wait for #36 & write it in TypeScript with generated bindings, rejected because it would only cost a
runtime image & a second toolchain for the same behavior.

### D2: One plugin with a `tool` adapter per package manager

A project is `{dir, tool, lockPath, members}`. `tool` is an interface with `readLock` (locked version of an alias in a
workspace member), `refresh` & `update` (the commands, see D4) & `image`. The five implementations (bun, npm, pnpm,
yarn1, yarn berry) are small files; everything else takes a `project` & is tool agnostic. Decision recorded as
[ADR-0053](../../../docs/decisions/0053-one-javascript-ecosystem-plugin-with-an-adapter-per-package-manager.md).
Alternative: a plugin per package manager, rejected in the issue.

### D3: Project & workspace discovery

Walk the workspace skipping `node_modules`, `.git`, symlinks & `.gitignore`d directories (each `.gitignore` applies to
its own subtree), collecting `package.json`, `pnpm-workspace.yaml` & `.yarnrc.yml`. A project root is a directory that
holds a lock file, or whose manifest no other project's patterns match. A pass from the shallowest directory down
assigns each manifest to the nearest ancestor project whose patterns match it, else makes it a project. Patterns come
from `workspaces` (array or `{packages}`) & `pnpm-workspace.yaml`, with `!` exclusions, matched with `doublestar`.

Package manager: the lock file; several lock files resolve through `packageManager`, else `InvalidWorkspace` (an
explicit failure rather than a guess, as Dependabot's silent order would rewrite the wrong file). Yarn's two formats are
told apart by the `__metadata` key of `yarn.lock`. A project with no lock file has no tool: its manifests are edited, no
tool is run. Dependabot & Renovate also guess a tool here; we don't, as there is no lock file to refresh.

### D4: Lock files are refreshed by the real tool, through `host.run`

After the manifests are edited, each lock file is refreshed by its project's tool in the project dir:

| Tool         | Refresh                                                                                        | Targeted update                                                                       |
| ------------ | ---------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| bun          | `bun install --lockfile-only --ignore-scripts` (`--save-text-lockfile` to migrate `bun.lockb`) | `bun update <alias> --lockfile-only --ignore-scripts`                                 |
| npm          | `npm install --package-lock-only --ignore-scripts --no-audit --no-fund`                        | `npm update <alias> --package-lock-only --ignore-scripts`                             |
| pnpm         | `pnpm install --lockfile-only --no-frozen-lockfile --ignore-scripts`                           | `pnpm update <alias> --lockfile-only --ignore-scripts` (`--recursive` in a workspace) |
| yarn berry   | `yarn install --mode=update-lockfile` (`YARN_ENABLE_IMMUTABLE_INSTALLS=false`, scripts off)    | `yarn up <alias> --mode=update-lockfile`                                              |
| yarn classic | `yarn install --ignore-scripts --ignore-engines --non-interactive`                             | `yarn upgrade <alias> --ignore-scripts`                                               |

The targeted update runs only when, after the refresh, a locked version is lower than the target & a range allows it
(the bun plugin's approach). Tools that rewrite manifests when updating get their manifests restored from the text the
plugin read before, then the refresh runs again to bring the lock file back in line. Yarn Classic has no lock-file-only
mode, so its refresh installs; the plugin snapshots which `node_modules` existed in the project before & removes the new
ones afterwards.

Images: `bun` in `docker.io/oven/bun:<v>`; the rest in `docker.io/library/node:<lts>` (`node_image` overrides). A pinned
`packageManager` selects the tool version: pnpm & Yarn Berry run through `corepack <tool>` (Corepack honors the field;
`COREPACK_HOME` is in the cache dir, `COREPACK_ENABLE_DOWNLOAD_PROMPT=0`), npm through `npx --yes npm@<v>`, Bun through
the image tag. Without a pin they run what the image provides (Corepack's default for pnpm & Berry).

Alternatives: re-implementing resolution (no: that is what the real tools are for); a custom `yarn-slim` like Renovate's
(no: untestable & adds an image to build).

### D5: Edits keep every byte

JSON manifests are edited by path with `sjson`, which replaces only the value's bytes. YAML files
(`pnpm-workspace.yaml`, `.yarnrc.yml`) are parsed with `yaml.v3` into a node tree only to find the line & column of the
scalar to change, & the edit is a textual splice, so comments & indentation survive. Declarations are located by a path
(section, optional catalog or parent keys, name), recorded at discovery & rechecked by `applyUpdates`, so a stale
declaration fails with `InvalidWorkspace` before anything is written. All edits for a call are computed first & written
only if all succeed.

### D6: Ranges & versions

An occurrence with a lock file whose range already allows the target keeps its text & is moved by the lock step (so
`next` never rewrites a locked manifest); otherwise the range is bumped. A small range module over `Masterminds/semver`
parses a declaration into a style (caret, tilde, x-range, exact, star, complex) used to bump it, widen peers, & test
`allows`. Eligibility & `next`/`latest` follow the versions spec; `next` intersects every range declaring the
dependency. Pre-release handling follows npm's: pre-releases are only eligible when in use. Version comparison for the
`latest` dist-tag cap uses semver precedence. Known gaps of `Masterminds/semver` against npm (pre-release matching in
ranges, `x`/`X`/`*` spellings & whitespace forms) are covered by table tests of each style & pre-release case; ranges it
can't parse are skipped at discovery rather than guessed at.

### D7: Registries

`registry.go` builds a per-project registry set from `.npmrc`, `bunfig.toml` & `.yarnrc.yml` (read-only parsing,
`${VAR}` substituted from the plugin's env), with scope & registry-path precedence like npm. A dependency's `registry`
is `null` for `https://registry.npmjs.org` & the normalized URL otherwise. Packument requests send credentials only when
the request URL's host & path prefix match the registry the credentials were configured for (Dependabot's registry
parser has the same host & path check). The env vars the files refer to are passed to the tools (`RunRequest.Env`),
nothing else. Alternative: have the tools resolve versions (`npm view`): rejected as a container per lookup is far
slower & less testable than one HTTP request.

### D8: Release notes come from a notes plugin

`fetchReleaseNotes` lists eligible versions in `(current, to]` with null bodies & the registry page as URL;
`resolveSources` returns one `github` source from the target version's `repository`/`directory` packument fields
(normalization of the URL is the notes plugin's job, ADR-0049) with the tag prefixes `[<name>, <short name>, ""]`
(deduplicated). The image declares `dev.doup.notes.github`. The plugin has no GitHub code, token or API URL setting.
Alternative: port the bun plugin's GitHub reading, rejected as the notes plugin exists for exactly that.

### D9: Building & releasing an image that depends on another image

The label's value is a digest or a local image ID, only known once the notes image is built. Local:
`build:doup_ecosystem_javascript:image` depends on `build:doup_notes_github:image`, reads its ID with `docker image
inspect --format '{{.Id}}'` & passes `--label dev.doup.notes.github=<id>`. Release: `images` in
`scripts/release-artifacts.ts` gains a `notes` list on the image (`{ github: "notes-github" }`); `release.ts` pushes
images in list order (notes-github first), keeps their digests & `pushImage` takes extra labels, the value being
`github@<digest>`. CI attests the new image like the others. Alternative: bake the label into the Dockerfile, rejected
as the digest isn't known until the notes image has been pushed.

## Risks / Trade-offs

- [Lock file reading is four formats] → each is a small reader tested against fixtures taken from real tool output; a
  dependency a reader can't find reports a null lock, never a wrong one.
- [Yarn Classic install writes `node_modules` & downloads packages] → scripts are off & new `node_modules` are removed;
  documented in the README as the one tool that can't be lock-file-only.
- [Unpinned pnpm/Yarn Berry versions can rewrite a lock file's format] → the README says to pin `packageManager`, & the
  Corepack default is used otherwise.
- [Corepack is removed from Node 25+] → the default `node_image` is an LTS release that has it; a custom image must
  provide it (or the tool) for pnpm & Yarn Berry.
- [Conflicting lock files fail all of a repo's JavaScript discovery] → the error names the files & the fix
  (`packageManager`). A silent wrong guess would be worse.
- [Targeted updates differ per tool & version] → verified by e2e tests against the real tools in containers (skipped
  without Docker, required in CI), & a failing tool is reported with its command & output.
- [Nested `.gitignore` support is partial (`!` rules, negation across files)] → the plugin only skips, it never reads
  ignored files; the failure mode is reading an extra `package.json`, which then fails or updates a harmless file.

## Migration Plan

Nothing migrates: a repo opts in with `use: javascript`. To roll back, revert the change: no host, interface or SDK
behavior changes, so removing the module, tasks & release entries restores the previous state.
