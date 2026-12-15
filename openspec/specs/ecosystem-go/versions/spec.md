# ecosystem-go/versions Specification

## Purpose

Defines which module, Go and toolchain releases the Go plugin offers for an update across all occurrences.

## Requirements

### Requirement: One stable Go target

For `go` and independently for `toolchain`, `lookupVersions` SHALL return the latest stable official Go release as
`next` without `latest`, including new minor lines, if it advances any occurrence without lowering another. It SHALL
return null otherwise. Targets SHALL omit the `go` prefix and include the release's patch number when published.

#### Scenario: Annual or patch boundaries do not constrain the update

- **GIVEN** minimums `1.26.2` and `1.27.5` with published `1.27.6`, `1.28.0` & `1.29rc1`
- **WHEN** looking up `go`
- **THEN** the only target is `1.28.0`

#### Scenario: Already current

- **WHEN** every explicit toolchain preference names the newest stable release
- **THEN** toolchain lookup returns null

### Requirement: Admissible module releases

Module targets SHALL be valid for their path, not retracted by the publisher, not excluded or redirected away by an
applicable manifest and not lower than any occurrence. The plugin SHALL ignore prereleases unless an occurrence already
uses a non-pseudo prerelease. Comparisons SHALL use Go module ordering, including `+incompatible` handling.

#### Scenario: Skip unusable tags

- **GIVEN** `v1.0.0` in use, `v1.1.0` available, `v1.2.0` excluded by one member, `v1.3.0` retracted & `v1.4.0-rc.1`
- **WHEN** looking up the module with no later major available
- **THEN** only `v1.1.0` is offered

### Requirement: Go compatibility is an eligibility condition

Both `next` & `latest` SHALL exclude releases declaring a higher Go minimum than any affected consumer supports,
including applicable workspace limits. A newer installed or preferred toolchain SHALL NOT relax that test. The plugin
SHALL consider older compatible releases rather than silently raising a minimum.

#### Scenario: Wait for the coordinated Go update

- **GIVEN** a consumer at `go 1.27.5` preferring `toolchain go1.28.0`, and a dependency at `v1.0.0`
- **WHEN** `v1.1.0` supports `1.27.5` but `v1.2.0` and `v2.0.0` require `1.28.0`
- **THEN** only `v1.1.0` is offered until the minimum is raised

### Requirement: Same-path and path-changing alternatives

`next` SHALL be the highest eligible release on the current module path. `latest`, when different, SHALL be the highest
eligible release on a later major path of the same module. If only a migration advances the dependency, `next` SHALL
equal the current version. If neither advances any occurrence the result SHALL be null. A dependency with a versioned
replacement target occurrence SHALL be limited to its existing path.

#### Scenario: Two choices

- **WHEN** `example.org/lib/v2` at `v2.1.0` can move to `v2.3.0` or migrate to `example.org/lib/v3` at `v3.1.0`
- **THEN** the result is `next: v2.3.0` and `latest: v3.1.0`

#### Scenario: Only a migration

- **WHEN** every occurrence is at the newest `v2.3.0` and `v3.1.0` is eligible
- **THEN** the result is `next: v2.3.0` and `latest: v3.1.0`, with only the latter representing a change

#### Scenario: Bring a lagging occurrence up to date

- **WHEN** occurrences declare `v1.0.0` and `v1.2.0` and the latter is the newest eligible release
- **THEN** the result is `next: v1.2.0` without `latest`

### Requirement: Untagged modules

For a module with no tagged releases the plugin SHALL consider a newer canonical pseudo-version reported as latest by
the module source. It SHALL NOT construct a pseudo-version, poll arbitrary branches or replace a pseudo-version with an
older tag.

#### Scenario: New untagged snapshot

- **WHEN** the current version is `v0.0.0-20260101000000-aaaaaaaaaaaa`, the tag list is empty and the source reports
  `v0.0.0-20260201000000-bbbbbbbbbbbb` as latest with a compatible minimum
- **THEN** the newer pseudo-version is `next`

### Requirement: Lookup errors are not absence of updates

Lookup SHALL distinguish an absent current module (`NotFound`), failed requests (`Http`) & malformed release data
(`InvalidResponse`) from a successful up-to-date result. A missing speculative major path SHALL end that search without
invalidating known releases. Lookup SHALL NOT run tools or write to the checkout.

#### Scenario: Service unavailable

- **WHEN** the source returns a service error while checking a candidate's Go minimum
- **THEN** lookup fails with `Http` rather than returning null or a partial result
