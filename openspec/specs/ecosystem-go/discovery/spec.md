# ecosystem-go/discovery Specification

## Purpose

Defines which Go declarations in a checkout represent updatable dependencies and how they are grouped across files.

## Requirements

### Requirement: Read-only discovery

`discoverDeps` SHALL find regular `go.mod` & `go.work` files recursively, including nested modules and modules outside
workspace `use` lists. It SHALL skip `.git`, `vendor` & symlinks, never write files, contact a service or invoke a tool,
and return dependencies & occurrences in deterministic order.

#### Scenario: Independent projects

- **GIVEN** a workspace using `a`, a standalone `b/go.mod`, `a/tests/go.mod` & `vendor/lib/go.mod`
- **WHEN** discovering offline
- **THEN** the workspace and all three project manifests contribute, but the vendored manifest does not

#### Scenario: No Go project

- **WHEN** the checkout has no Go manifests
- **THEN** discovery returns `[]`

### Requirement: Workspace boundaries

Workspace membership SHALL follow `use` relative to each workspace file, not directory ancestry alone. A malformed
manifest, missing member, or local `use` or replacement resolving outside the checkout SHALL fail discovery with
`InvalidWorkspace` naming the offending manifest. Unreadable files SHALL give `Io`.

#### Scenario: Invalid member

- **WHEN** `app/go.work` uses `../../other` outside the checkout
- **THEN** discovery fails naming `app/go.work` without reading the external module

#### Scenario: Broken manifest

- **WHEN** `tools/go.mod` contains an unterminated requirement block
- **THEN** discovery fails with `InvalidWorkspace` naming `tools/go.mod`, not partial results

### Requirement: Dependency identity and occurrences

The plugin SHALL group by full module path and source, retaining major suffixes. Registry SHALL be null for the default
source and the normalised base URL otherwise. Each declaration SHALL retain its workspace-relative manifest path &
declared version. For an occurrence in a `go.mod` whose sibling `go.sum` has a `h1:` checksum for that module version
(of its content, or failing that of its `go.mod`), `lockPath` SHALL be that `go.sum` & `lockedVersion` the version. With
no `go.sum` or no such entry, both SHALL be null. `go` & `toolchain` occurrences SHALL have no lock. The canonical
version SHALL be the lowest declared version in Go's ordering, not a version inferred from checksums.

#### Scenario: Different minimums

- **WHEN** `a/go.mod` and `b/go.mod` require `example.org/lib/v2` at `v2.10.0` and `v2.9.0` respectively, with checksums
  also present for `v2.8.0`
- **THEN** one dependency has two occurrences, current version `v2.9.0` & no lock fields with non-null values

#### Scenario: Checksum recorded for the declared version

- **WHEN** `a/go.mod` requires `example.org/lib` at `v1.2.0` & `a/go.sum` has an `h1:` line for `example.org/lib v1.2.0`
- **THEN** that occurrence has `lockPath` `a/go.sum` & `lockedVersion` `v1.2.0`

### Requirement: Direct dependencies and tools

The plugin SHALL report external modules required directly anywhere or providing an explicit `tool`, including their
other indirect occurrences. It SHALL NOT offer independent updates for indirect-only modules without tools. A tool
belongs to the longest matching required module path at a path boundary.

#### Scenario: Mixed requirements

- **WHEN** `a` directly requires a module, `b` requires it indirectly and both indirectly require a second module
  without a tool
- **THEN** the first dependency has both occurrences and the second is absent

#### Scenario: Indirect tool requirement

- **WHEN** `tool example.org/tools/cmd/check` is backed by an indirect requirement on `example.org/tools`
- **THEN** that module's versioned requirement is reported once, not a separate unversioned package

### Requirement: Local and replaced modules

Local workspace members, local replacement targets & requirements covered by an applicable replacement SHALL NOT be
remote update targets in that context. A versioned right side of a `replace` in either manifest SHALL be an occurrence
of the replacement module. Version-specific replacements SHALL mask only matching versions; workspace overrides take
precedence for their members.

#### Scenario: Local placeholder

- **WHEN** a requirement at `v0.0.0-00010101000000-000000000000` is replaced by `../lib`
- **THEN** neither the placeholder nor the directory is offered for update

#### Scenario: Pinned fork

- **WHEN** a workspace replaces `example.org/lib v1.0.0` with `example.org/fork v1.2.3` and a member requires
  `example.org/lib v1.0.0`
- **THEN** the fork occurs in `go.work` at `v1.2.3` and the masked requirement is absent

### Requirement: Go and toolchain identities

All existing `go` directives in both file types SHALL form one dependency named `go`. Explicit `toolchain go<version>`
preferences SHALL form another named `toolchain`. Both SHALL have a null registry and a plain canonical version without
`go`. Occurrences SHALL preserve the declared spelling. Missing directives & `toolchain default` are not versioned
occurrences.

#### Scenario: Mixed minimums and preferences

- **WHEN** a workspace declares `go 1.27.5`, a member declares `go 1.26.2` & `toolchain go1.27.3`, and another has only
  `go 1.27.5`
- **THEN** `go` has three occurrences and current version `1.26.2`, and `toolchain` has one occurrence declaring
  `go1.27.3` with canonical version `1.27.3`
