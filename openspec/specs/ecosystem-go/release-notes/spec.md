# ecosystem-go/release-notes Specification

## Purpose

Defines the release history returned by the Go plugin for module updates, major migrations and Go releases.

## Requirements

### Requirement: One note per version

`fetchReleaseNotes` SHALL return one entry per distinct published version after the canonical current version through
the target inclusive, in ascending order across the relevant module paths. Each entry SHALL contain the version, a
human-readable URL & only that version's notes. A pseudo-version target SHALL be included even if absent from tag lists;
unpublished intermediate commits SHALL NOT be invented.

#### Scenario: Crossing a major

- **GIVEN** `v1.2.0` in use and published `v1.3.0`, `v2.0.0`, `v2.1.0` & `v2.2.0`
- **WHEN** requesting notes through `v2.1.0`
- **THEN** the versions are exactly `v1.3.0`, `v2.0.0`, `v2.1.0`, each once

### Requirement: Module release sources

For an identified GitHub repository the plugin SHALL prefer the matching release, then the module's changelog, then the
repository changelog. It SHALL respect the module's tag prefix in a multi-module repository, including when a vanity
module path maps to a known repository. It SHALL NOT attribute a different module's release to it.

#### Scenario: Two tags with the same version

- **WHEN** a submodule under `service/s3` publishes `service/s3/v1.2.3` and the repository also publishes `v1.2.3`
- **THEN** the submodule's entry links to and describes `service/s3/v1.2.3` only

#### Scenario: Changelog only

- **WHEN** the release is missing but the module changelog contains sections for `v1.2.3` and `v1.2.2`
- **THEN** the `v1.2.3` entry contains only its own section & links to that section

### Requirement: Large changelogs

The plugin SHALL read a changelog of any size the GitHub API can serve, not only those it inlines in a contents
response, & SHALL NOT read more than a bounded amount of one. It SHALL cap the body of each version's entry, ending a
shortened body with a link to the full section.

#### Scenario: Changelog over 1 MB

- **WHEN** the changelog is too large for the contents API to inline
- **THEN** the entry for a version is still taken from its section, shortened to the cap with a link to the full section

### Requirement: Official Go history

The `go` & `toolchain` dependencies SHALL use official Go release notes for new language releases and release history
entries for patches. Each entry SHALL identify the exact release without a `go` prefix in its version.

#### Scenario: Patch notes

- **WHEN** requesting notes from `1.27.4` through `1.27.5`
- **THEN** the sole entry is for `1.27.5` and links to its official release history

### Requirement: Unpublished notes and service failures

Where there is no supported publication or version-specific text, the plugin SHALL return the body `No release notes
published` and a link to that version, not omit the entry. Failed requests other than confirmed absence SHALL fail the
call with `Http`, and malformed service responses with `InvalidResponse`.

#### Scenario: Tag without release text

- **WHEN** a module has a published tag but no matching release or changelog section
- **THEN** the version is present with `No release notes published` and a version-specific URL

#### Scenario: Rate limit

- **WHEN** the release service refuses a request because of a rate limit
- **THEN** the call fails with `Http`, not an entry claiming no notes were published
