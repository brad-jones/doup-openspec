# ecosystem-javascript/updates Specification

## Purpose

Defines how the JavaScript plugin applies an update to a worktree: editing manifests, then refreshing lock files with
the project's own package manager.

## Requirements

### Requirement: Manifests are edited in place

`applyUpdates` SHALL rewrite every occurrence of the dependency, in `package.json`, `pnpm-workspace.yaml` &
`.yarnrc.yml` files, to the target, as the versions rules say, changing nothing else: the file's formatting, key order,
indentation, comments & line endings SHALL be kept. It SHALL recheck the target & the declarations before editing & fail
without editing when the target isn't a valid version, a declaration has changed or the dependency is no longer there.

#### Scenario: Formatting kept

- **GIVEN** a `package.json` indented with tabs & a `pnpm-workspace.yaml` with comments
- **WHEN** `left-pad` is updated
- **THEN** only the range of `left-pad` differs in each file

#### Scenario: Stale declaration

- **GIVEN** the dependency has been removed from the manifest since discovery
- **WHEN** it is updated
- **THEN** the call fails with `InvalidWorkspace` & no file is changed

### Requirement: Alias declarations

A declaration `"foo": "npm:bar@^1.0.0"` SHALL be updated as `"foo": "npm:bar@^2.0.0"`, keeping the alias & the prefix.

#### Scenario: Alias kept

- **WHEN** `bar` is updated to `2.0.0`
- **THEN** `"foo": "npm:bar@^1.0.0"` becomes `"foo": "npm:bar@^2.0.0"`

### Requirement: Lock files are refreshed by the real package manager

For each lock file of the dependency's occurrences, the plugin SHALL run the project's package manager with `host.run`,
in its project's directory, to bring the lock file in line with the edited manifests. It SHALL NOT re-implement a
package manager's resolver or write a lock file itself.

#### Scenario: npm project

- **GIVEN** an npm project at `apps/web` & `left-pad` updated to `1.4.0`
- **WHEN** the update is applied
- **THEN** `apps/web/package-lock.json` is refreshed by npm run in `apps/web`

### Requirement: Nothing is installed & no scripts run

The package managers SHALL be run so that they install no packages into the workspace & run no lifecycle scripts: Bun,
npm, pnpm & Yarn Berry in their lock-file-only modes, & Yarn Classic, which has none, with scripts disabled, removing
the `node_modules` that it created.

#### Scenario: No node_modules

- **GIVEN** an npm project & a Yarn Classic project, neither with a `node_modules`
- **WHEN** each is updated
- **THEN** neither workspace has a `node_modules` afterwards, & the lock files are refreshed

### Requirement: Package manager version

The plugin SHALL run the package manager at the version the project's `packageManager` pins, when it names the project's
tool.

Bun's version also comes from a `.bun-version` file beside the project's root. When the project doesn't pin its tool,
the plugin SHALL run the version its image provides: Bun at the plugin's default version, npm as bundled with the Node
image, pnpm & Yarn Berry as Corepack's defaults. A `packageManager` that names a different tool than the lock file's
SHALL be ignored.

#### Scenario: Pinned pnpm

- **GIVEN** a pnpm project whose `packageManager` is `pnpm@9.15.0`
- **WHEN** it is updated
- **THEN** the lock file is refreshed by pnpm 9.15.0

#### Scenario: Bun version file

- **GIVEN** a Bun project with a `.bun-version` of `1.2.3` & no `packageManager`
- **WHEN** it is updated
- **THEN** the lock file is refreshed by Bun 1.2.3

#### Scenario: Unpinned npm

- **GIVEN** an npm project with no `packageManager`
- **WHEN** it is updated
- **THEN** npm as bundled in the Node image refreshes the lock file

#### Scenario: Pin for another tool

- **GIVEN** an npm lock file & a `packageManager` of `pnpm@9.15.0`
- **WHEN** it is updated
- **THEN** npm refreshes the lock file & pnpm is not run

### Requirement: Locked versions that a range already allows

When an occurrence has a lock file & its range already allows the target, its manifest text SHALL be left as it is & the
dependency moved in the lock file to the target with the package manager's targeted update, by the name the package
manager knows it by (the alias for an `npm:` alias). Manifests the package manager rewrote while doing so SHALL be
restored, so only the lock file differs.

#### Scenario: Only the lock file changes

- **GIVEN** `^1.2.3` locked at `1.2.5` & `1.4.0` as the target
- **WHEN** the update is applied
- **THEN** `package.json` still says `^1.2.3` & only the lock file changes, to lock `1.4.0`

#### Scenario: Range outside the target

- **GIVEN** `^1.2.3` locked at `1.2.5` & `2.0.0` as the target
- **WHEN** the update is applied
- **THEN** `package.json` says `^2.0.0` & the lock file locks `2.0.0`

### Requirement: Locks reach the target

After moving a locked dependency, the plugin SHALL check the lock file & fail the update with `InvalidWorkspace` when it
still locks the dependency below the target. A lock file MAY lock a version above the target when the project's ranges
allow it.

#### Scenario: Lock file stays behind

- **WHEN** the targeted update leaves `x` locked at `1.2.5` for the target `1.4.0`
- **THEN** the update fails with `InvalidWorkspace` naming the lock file

### Requirement: Binary Bun lock files

A Bun project locked by `bun.lockb` SHALL be migrated to a text `bun.lock` by the update, & the `bun.lockb` removed.

#### Scenario: Migration

- **GIVEN** a project with only `bun.lockb`
- **WHEN** it is updated
- **THEN** it has a `bun.lock` & no `bun.lockb`

### Requirement: Registry access for tools

The package manager SHALL be run with the project's registry files in place (they are in the workspace), the env vars
they refer to (see config) & its caches in the plugin's cache dir, which outlives a run. The host's network proxy
applies to the tools as it does to the plugin.

#### Scenario: Cache

- **WHEN** two dependencies of one project are updated in one run
- **THEN** both tool runs have their cache env vars pointing into the same `/container-cache` dir

### Requirement: Failures

A tool that fails SHALL fail the update with `Container`, naming the command & the tail of its error output. A tool that
reports the edited manifests or workspace as invalid (eg: an unresolvable range) SHALL fail the update with
`InvalidWorkspace`, naming the tool's message. The caller discards a failed worktree. The plugin SHALL NOT commit.

#### Scenario: Tool failure

- **WHEN** `npm install --package-lock-only` exits with code 1
- **THEN** the update fails with `Container` naming that command

#### Scenario: Unresolvable range

- **WHEN** npm reports `ETARGET` (no matching version) for an edited range
- **THEN** the update fails with `InvalidWorkspace` naming npm's message
