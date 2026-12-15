# ecosystem-go/major-upgrades Specification

## Purpose

Defines how the Go plugin migrates dependencies whose new major releases use different module and package paths.

## Requirements

### Requirement: Verify the new module identity

The plugin SHALL offer a path migration only for a published target identifying itself as the expected successor. It
SHALL recognise standard `/vN` and `gopkg.in` `.vN` suffixes. Ordinary unsuffixed `v0` to `v1` & same-path
`+incompatible` releases SHALL NOT cause path edits. Replacement targets SHALL NOT migrate.

#### Scenario: Dot suffix

- **WHEN** migrating `gopkg.in/yaml.v2` to a verified `v3.0.1`
- **THEN** the module & matching imports use `gopkg.in/yaml.v3`, not `gopkg.in/yaml.v2/v3`

#### Scenario: Different module

- **WHEN** the candidate under `example.org/lib/v3` declares an unrelated module path
- **THEN** it is not offered as a successor of `example.org/lib/v2`

### Requirement: Migrate owned references together

A migration SHALL update direct requirements, matching `tool` package references & imports owned by the old module in
affected modules, including tests and build-constrained source. It SHALL preserve package subpaths, aliases, comments &
non-import strings. It SHALL NOT modify API calls, neighbouring module paths or imports owned by another module or
major.

#### Scenario: Platform plugin and tests

- **GIVEN** both a plugin and its nested tests module require `github.com/google/go-github/v93`
- **WHEN** applying a verified `v94.0.0`
- **THEN** both require `github.com/google/go-github/v94 v94.0.0`, including the new path in imports such as `gh
  "github.com/google/go-github/v94/github"` even in platform-specific tests
- **AND** a string literal mentioning the old path and calls to `gh.NewClient` are unchanged

#### Scenario: Another module owns a longer path

- **WHEN** migrating `example.org/lib` to `example.org/lib/v2`
- **THEN** `example.org/lib/sub` moves if owned by `lib`, but `example.org/library`, an independently required
  `example.org/lib/tools` and existing `example.org/lib/v3` imports stay unchanged

### Requirement: Coexisting majors

The plugin SHALL reconcile a pre-existing destination requirement without duplication or downgrade. It SHALL allow the
old major to remain indirect where still required transitively, rather than forcing third-party dependants onto the new
path. An update SHALL NOT succeed if an owned direct use remains unmigrated.

#### Scenario: Old major still in use transitively

- **WHEN** migrating a direct dependency to `/v3` while a third-party dependency still requires `/v2`
- **THEN** direct uses move to `/v3` and the graph may retain `/v2` indirectly

#### Scenario: Destination is newer

- **WHEN** a proposed migration would lower an existing destination requirement
- **THEN** that target is ineligible and applying it fails with `InvalidInput`

### Requirement: Unsafe migrations fail explicitly

If a required rewrite would edit generated source, or package ownership cannot be determined, the plugin SHALL fail with
`Unsupported` identifying the affected file rather than guessing, running a generator or returning a manifest-only
migration. A target missing an imported package SHALL NOT produce a successful update.

#### Scenario: Generated client

- **WHEN** a generated Go file imports a package that must migrate
- **THEN** the plugin reports `Unsupported` naming the file and does not hand-edit it
