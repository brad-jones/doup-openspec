# Proposal

## Why

doup can run an ecosystem plugin but has none that can update a real project. Starting with Go lets doup maintain its
own dependencies & the Go version shared by its modules and workspace, and exercises the host's tool support end to end.

## What Changes

- Add the official `use: go` plugin implementing `discoverDeps`, `lookupVersions`, `fetchReleaseNotes` & `applyUpdates`
  on standalone modules and multi-module repos.
- Group requirements by full module path across manifests, including indirect occurrences of direct dependencies &
  tools. Leave local replacements alone. Update a versioned replacement on its own path, not the module it replaces.
- Offer the newest eligible same-path version & a separate path-changing major when available. Rewrite matching imports
  for a major migration. Support untagged modules through newer published pseudo-versions.
- Offer one update to the latest stable Go across existing `go` lines in `go.mod` & `go.work`, including new minor
  lines. Track explicit toolchain preferences separately. Never raise Go minimums as a side effect of a module update.
- Maintain affected modules, their local dependants, checksums & existing vendor trees. Check the workspace without
  synchronising unrelated versions.
- Provide one release note per version, with an explicit message and version link when no notes were published.
- Exercise the plugin on a controlled copy of doup's workspace and through the real host.

Out of scope: changing the host or wire format, scheduling updates or opening PRs, publishing images, changing source to
accommodate new APIs, running generators, direct VCS resolution, and updating Go pins outside `go.mod` & `go.work`.

## Capabilities

### New Capabilities

- `ecosystem-go/config`: settings, defaults, validation & credential handling.
- `ecosystem-go/discovery`: manifest scope, occurrence identity, workspace membership, tools & replacements.
- `ecosystem-go/versions`: release selection, Go compatibility, exclusions, retractions & pseudo-versions.
- `ecosystem-go/updates`: coordinated Go updates, targeted module maintenance & verification.
- `ecosystem-go/major-upgrades`: path-changing targets, import ownership & migration boundaries.
- `ecosystem-go/release-notes`: per-version notes for modules, Go & toolchains, including absent publications.

### Modified Capabilities

## Impact

- Add executable-only `projects/doup_ecosystem_go`, its `tests` module, README & image
  `ghcr.io/brad-jones/doup-openspec/ecosystem-go`. Register both modules in `go.work` & wire builds and image tests into
  `Taskfile.yaml`, following `doup_platform_github`.
- Use `doup_plugin`, `golang.org/x/mod`, `go-github` & fallback CA roots. Read the Go module proxy, official Go releases
  & release sources; run the Go toolchain through the existing host. No new host permissions.
- Record proposed ADRs for native discovery and lookup with tool-backed application, and for Go import migrations.
