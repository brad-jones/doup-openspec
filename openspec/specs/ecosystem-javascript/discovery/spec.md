# ecosystem-javascript/discovery Specification

## Purpose

Defines how the JavaScript plugin finds a workspace's projects, package managers & dependencies, offline.

## Requirements

### Requirement: Manifests

`discoverDeps` SHALL read every `package.json` in the workspace, offline, except those in `node_modules` or `.git`
directories, in directories that a `.gitignore` ignores, & behind symlinks. A manifest that isn't valid JSON SHALL fail
discovery with `InvalidWorkspace` naming the file.

#### Scenario: Ignored manifests

- **GIVEN** `apps/web/package.json`, `node_modules/left-pad/package.json` & `dist/package.json` with `dist/` in
  `.gitignore`
- **WHEN** dependencies are discovered
- **THEN** only `apps/web/package.json` is read

#### Scenario: Broken manifest

- **WHEN** `apps/web/package.json` holds `{`
- **THEN** discovery fails with `InvalidWorkspace` naming `apps/web/package.json`

### Requirement: Package manager detection

A project is a directory with a lock file, or a `package.json` that is not a member of another project's workspaces. Its
package manager SHALL be the one that wrote its lock file: `bun.lock` or `bun.lockb` for Bun, `package-lock.json` or
`npm-shrinkwrap.json` for npm, `pnpm-lock.yaml` for pnpm, & `yarn.lock` for Yarn, Classic or Berry as its content says
(Berry's has a `__metadata` entry). A project without a lock file has no package manager & no lock file.

#### Scenario: Lock file decides

- **GIVEN** a directory with `package.json` & `pnpm-lock.yaml`
- **WHEN** dependencies are discovered
- **THEN** its occurrences have `lockPath` `pnpm-lock.yaml`

#### Scenario: No lock file

- **GIVEN** a `package.json` with no lock file in or above it
- **WHEN** dependencies are discovered
- **THEN** its occurrences have a null `lockPath` & `lockedVersion`

### Requirement: Conflicting lock files

When a directory holds lock files of more than one package manager, the one that the manifest's `packageManager` names
SHALL win; without that, discovery SHALL fail with `InvalidWorkspace` naming the lock files.

#### Scenario: Named by packageManager

- **GIVEN** a directory with `package-lock.json`, `yarn.lock` & a `packageManager` of `yarn@1.22.22`
- **WHEN** dependencies are discovered
- **THEN** the project is a Yarn project & `package-lock.json` is ignored

#### Scenario: Ambiguous

- **GIVEN** a directory with `package-lock.json` & `yarn.lock` & no `packageManager`
- **WHEN** dependencies are discovered
- **THEN** discovery fails with `InvalidWorkspace` naming both files

### Requirement: Workspaces

A manifest SHALL belong to the nearest project above it, as long as it is that project's root or matches the project's
workspace patterns, & its occurrences SHALL report that project's lock file. A directory the patterns don't match SHALL
be its own project, so a nested package that the root's workspaces leave out isn't read through the root's lock file.

#### Scenario: Member of a workspace

- **GIVEN** a root `package.json` with `workspaces: ["packages/*"]`, `pnpm-lock.yaml` beside it &
  `packages/a/package.json`
- **WHEN** dependencies are discovered
- **THEN** `packages/a/package.json`'s occurrences have `lockPath` `pnpm-lock.yaml`

#### Scenario: Not a member

- **GIVEN** the same & `tools/b/package.json`, which the patterns don't match, with no lock file of its own
- **WHEN** dependencies are discovered
- **THEN** its occurrences have a null `lockPath`

### Requirement: Workspace patterns

A project's workspace patterns SHALL be the `workspaces` of its root `package.json` (an array, or an object with
`packages`) & the `packages` of its `pnpm-workspace.yaml`, in which a `!` pattern excludes.

#### Scenario: Excluded member

- **GIVEN** `workspaces: ["packages/*", "!packages/legacy"]`
- **WHEN** dependencies are discovered
- **THEN** `packages/legacy/package.json` is its own project

### Requirement: Dependency sections

The plugin SHALL report the registry dependencies declared in the `dependencies`, `devDependencies`,
`optionalDependencies` & `peerDependencies` of a `package.json`, & in its npm `overrides` (nested ones included),
`pnpm.overrides` & `resolutions`.

#### Scenario: Override

- **GIVEN** a `package.json` with `"overrides": { "foo": { ".": "1.2.3", "bar": "^2.0.0" } }`
- **WHEN** dependencies are discovered
- **THEN** `foo` is reported at `1.2.3` & `bar` at `^2.0.0`

### Requirement: Catalogs

The plugin SHALL report the `catalog` & `catalogs` definitions of a `package.json` (Bun), at its top level or inside
`workspaces`, a `pnpm-workspace.yaml` & a `.yarnrc.yml`, & the `overrides` of a `pnpm-workspace.yaml`, not the
`catalog:` references to them. The manifest path of an occurrence declared in `pnpm-workspace.yaml` or `.yarnrc.yml`
SHALL be that file's path.

#### Scenario: Bun catalog in workspaces

- **GIVEN** a `package.json` with `workspaces: { packages: ["packages/*"], catalog: { react: "^18.2.0" } }`
- **WHEN** dependencies are discovered
- **THEN** `react` has an occurrence at `^18.2.0` in that `package.json`

#### Scenario: Catalog definition

- **GIVEN** a `pnpm-workspace.yaml` with `catalog: { react: ^18.2.0 }` & a `package.json` with `"react": "catalog:"`
- **WHEN** dependencies are discovered
- **THEN** `react` has one occurrence, in `pnpm-workspace.yaml` as `^18.2.0`, & none for the `catalog:` reference

### Requirement: Registry dependencies only

Only dependencies on a version range from a registry SHALL be reported, including `npm:<name>@<range>` aliases, which
are reported under the real name. `workspace:`, `catalog:`, `file:`, `link:`, `portal:`, `patch:`, `git`, GitHub, URL &
tarball dependencies, dist-tags such as `latest`, ranges that can't be parsed & the project's own workspace packages
SHALL be left alone.

#### Scenario: Unparsable range & workspace namesake

- **WHEN** a manifest declares `"a": "not a range"` & `"b": "^1.0.0"`, `b` also being the name of a workspace package
- **THEN** neither `a` nor `b` is reported

#### Scenario: Skipped specifiers

- **WHEN** a manifest declares `"a": "workspace:*"`, `"b": "github:acme/b"`, `"c": "latest"`, `"d": "npm:real@^1.0.0"` &
  `"e": "^2.0.0"`
- **THEN** only `real` (at `^1.0.0`) & `e` are reported

### Requirement: One dependency across manifests

A dependency that occurs in many manifests SHALL be reported once, identified by its name & registry together, with an
occurrence per declaration. Its `registry` SHALL be null for the default registry `https://registry.npmjs.org`, & the
registry's normalized URL otherwise. Its `currentVersion` SHALL be the lowest locked version of its occurrences, else
the lowest version its declared ranges allow.

#### Scenario: Monorepo

- **GIVEN** `a/package.json` declaring `ms` at `^2.0.0` & `b/package.json` at `^2.1.0`, both locked by one
  `package-lock.json` at `2.1.1`
- **WHEN** dependencies are discovered
- **THEN** one dependency `ms`, with registry null, two occurrences & `currentVersion` `2.1.1`

### Requirement: Locked versions

For a project with a lock file the plugin SHALL report each occurrence's `lockedVersion`, read from that lock file for
the occurrence's workspace member (the member's own copy first, else the hoisted one): `bun.lock`, `package-lock.json` &
`npm-shrinkwrap.json`, `pnpm-lock.yaml` & both formats of `yarn.lock`. A binary `bun.lockb` can't be read, so its
occurrences have a null `lockedVersion`. A dependency the lock file doesn't hold, or holds at an invalid version, has a
null `lockedVersion`.

#### Scenario: Nested copy

- **GIVEN** a `package-lock.json` locking `ms` at `2.1.3` in `node_modules` & at `2.0.0` in `packages/a/node_modules`
- **WHEN** `packages/a`'s dependency `ms` is discovered
- **THEN** its occurrence is locked at `2.0.0`
