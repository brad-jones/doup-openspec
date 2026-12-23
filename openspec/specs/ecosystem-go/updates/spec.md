# ecosystem-go/updates Specification

## Purpose

Defines the files changed by each Go plugin update and the checks that must pass before the host can commit it.

## Requirements

### Requirement: Revalidate the worktree

Before editing, `applyUpdates` SHALL check the dependency, all its declarations & the target against the mounted
worktree. Invalid or escaping paths, mismatched identities, downgrades & ineligible targets SHALL fail with
`InvalidInput`. Changed or missing declarations SHALL fail with `InvalidWorkspace` naming the manifest. No prior
discovery process or cache SHALL be required.

#### Scenario: Stale occurrence

- **WHEN** one of two occurrences has changed since discovery
- **THEN** neither is edited and the error identifies the stale manifest

#### Scenario: Untrusted path

- **WHEN** an occurrence points outside the checkout through a symlink
- **THEN** the plugin rejects the request without editing or running tools

### Requirement: Coordinated minimums and separate preferences

A `go` update SHALL set every existing minimum to the target in one operation and remove any explicit versioned
toolchain preference at or below the target, which would only repeat the new minimum. A `toolchain` update SHALL change
only existing versioned preferences, never minimums. Neither SHALL add missing directives, change `toolchain default` or
lower a preference.

#### Scenario: Upgrade doup's Go version

- **GIVEN** a fixture with 19 module files & one workspace, each declaring `go 1.27.5` and no preference
- **WHEN** updating `go` to `1.28.0`
- **THEN** all 20 files declare `go 1.28.0`, none gains a preference and Go pins in other file types are untouched

#### Scenario: Drop a preference the new minimum implies

- **WHEN** updating `go` to `1.28.0` where one module declares `go 1.26.0` & `toolchain go1.27.3` and another `go
  1.27.5` & `toolchain go1.29.0`
- **THEN** the first declares `go 1.28.0` with no `toolchain` line and the second keeps `toolchain go1.29.0`

#### Scenario: Keep a preferred compiler distinct

- **WHEN** updating `toolchain go1.27.4` to `1.27.5` in a module with `go 1.26.0`
- **THEN** the preference becomes `toolchain go1.27.5` and the minimum remains `1.26.0`

### Requirement: Targeted module changes

A same-path update SHALL move every managed occurrence to the target. For a versioned replacement it SHALL change only
the right-side version of the mapping, never the matched requirement or left side. Module updates SHALL preserve Go
minimums, toolchain preferences, local replacements & unrelated declarations except for changes needed by the resulting
dependency graph.

#### Scenario: Fork pinned in a workspace

- **WHEN** updating the fork in `replace example.org/lib v1.0.0 => example.org/fork v1.2.3` to `v1.3.0`
- **THEN** only `v1.2.3` changes in the directive, the member still requires `example.org/lib v1.0.0` and no import
  changes to the fork's path

### Requirement: Maintain affected graphs

The plugin SHALL maintain affected modules & their transitive local dependants, including standalone requirements &
checksums where independently resolvable. It SHALL validate affected workspaces and refresh necessary workspace
checksums without aligning unrelated versions, introducing remote requirements for local members or adding the target to
unrelated manifests. It SHALL NOT fabricate missing local dependencies.

#### Scenario: Local replacements propagate

- **GIVEN** `app` depends on local `lib`, `app/tests` depends on local `app` & `other` is unrelated
- **WHEN** updating a dependency of `lib`
- **THEN** `lib`, `app` & `app/tests` are independently tidy where resolvable, the workspace resolves, and `other` keeps
  its original files even if another member uses a newer version of an unrelated module

#### Scenario: Workspace-only resolution

- **WHEN** a member relies on another member available only through the workspace
- **THEN** the resulting workspace must resolve and the plugin does not substitute a published copy or add a local
  replacement to make a standalone check pass

### Requirement: A workspace's selection is checked once

When verifying a module update, the plugin SHALL check which version of the target an affected workspace selects once
for that workspace, as every member shares the workspace's selection. It SHALL still check, on its own, the selection of
each affected module that requires the target & resolves without the workspace, & load each member's packages inside the
workspace.

#### Scenario: Workspace of three members

- **GIVEN** a workspace whose 3 members each require `example.org/lib` directly, & no workspace-only links
- **WHEN** updating `example.org/lib` to `v1.3.0`
- **THEN** the workspace's selected version of `example.org/lib` is checked once, each of the 3 modules' own selection
  is checked once on its own, & each member's packages are loaded once on its own & once inside the workspace

#### Scenario: Workspace selects another version

- **GIVEN** a workspace in which a member that doesn't itself declare `example.org/lib` depends on a module that
  requires `example.org/lib v1.4.0`, & another member requires `example.org/lib v1.2.0` directly
- **WHEN** updating `example.org/lib` to `v1.3.0`
- **THEN** it fails with `InvalidWorkspace`, naming the workspace's `go.work`

### Requirement: Existing vendoring

Updates SHALL refresh existing vendor trees identified by `vendor/modules.txt` at the affected module or workspace
scope. They SHALL NOT introduce vendoring where absent or treat vendored files as independent migration targets.

#### Scenario: Vendored workspace

- **WHEN** a member dependency changes and the workspace maintains a shared vendor tree
- **THEN** the shared tree reflects the new dependency and no per-member vendor tree is added

### Requirement: Verified completion

The plugin SHALL return null only after verifying the requested changes, graph consistency & allowed scope. A tool
failure SHALL report `Container` with operation, location & available exit diagnostics. An inconsistent result SHALL
fail with `InvalidWorkspace`. The plugin SHALL NOT run project generators, commit changes or report partial success.

#### Scenario: A transitive change raises Go

- **WHEN** resolution of an otherwise eligible module unexpectedly raises a Go minimum
- **THEN** the update fails naming the affected file instead of returning success

#### Scenario: Failed maintenance

- **WHEN** maintenance of the second module exits non-zero
- **THEN** the call fails with `Container` identifying that module and exit status, even if the first module succeeded
