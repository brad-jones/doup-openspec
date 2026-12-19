# release/process Specification

## Purpose

Defines how a doup release happens: how the next version is chosen from the commit history, how the release pull request
proposes it & is kept current, & how merging that pull request publishes exactly the artifacts built for it.

## Requirements

### Requirement: One version for every artifact

Every artifact of a release SHALL share one version, the release's. The release's git tag SHALL be that version with a
`v` prefix.

#### Scenario: Tag & artifacts agree

- **WHEN** version `0.2.0` is released
- **THEN** the git tag is `v0.2.0`, & every archive & image of the release is version `0.2.0`

### Requirement: The next version comes from conventional commits

The next version SHALL be the last release's version, bumped by the conventional commits since then. A breaking change
bumps the major version, or the minor while the major is `0`. A `feat` bumps the minor. Every other type bumps the
patch, except a release pull request's own `release` commit, which bumps nothing. With no releases yet, the last version
SHALL be taken as `0.0.0`.

#### Scenario: First release

- **GIVEN** no releases & a history with `feat` commits
- **WHEN** the next version is worked out
- **THEN** it is `0.1.0`

#### Scenario: Breaking change before 1.0

- **GIVEN** the last release is `0.1.0` & a later `feat!` commit
- **WHEN** the next version is worked out
- **THEN** it is `0.2.0`

#### Scenario: Breaking change after 1.0

- **GIVEN** the last release is `1.0.0` & a later `feat!` commit
- **WHEN** the next version is worked out
- **THEN** it is `2.0.0`

#### Scenario: Fix only

- **GIVEN** the last release is `2.0.0` & only `fix` commits since
- **WHEN** the next version is worked out
- **THEN** it is `2.0.1`

#### Scenario: Other types

- **GIVEN** the last release is `2.0.0` & only `docs` & `ci` commits since
- **WHEN** the next version is worked out
- **THEN** it is `2.0.1`

#### Scenario: Release commit

- **GIVEN** the last release is `2.0.0` & only its `release: v2.0.0` commit since
- **WHEN** the next version is worked out
- **THEN** it is `2.0.0`

### Requirement: Releasable changes are proposed as a release pull request

After every push to master that has passed checks & tests, & whose next version differs from the last release, one
release pull request SHALL propose releasing the next version. Its title SHALL be `release: v<version>`. When the next
version is the last release's, no release pull request SHALL be opened or updated.

#### Scenario: Release proposed

- **GIVEN** the last release is `0.1.0`
- **WHEN** a `feat` commit is pushed to master & its checks & tests pass
- **THEN** a pull request titled `release: v0.2.0` is open

#### Scenario: Nothing to release

- **GIVEN** the last release is `0.1.0`
- **WHEN** master has nothing since the release but its `release: v0.1.0` commit
- **THEN** no release pull request is opened or updated

#### Scenario: Failing build

- **WHEN** a push to master fails its checks or tests on any platform
- **THEN** the release pull request is left as it was

### Requirement: The release pull request follows master

The release pull request SHALL always propose the newest commit on master that has passed. A later push SHALL update the
existing pull request, with its new version, changelog & artifacts, rather than open another. When a push is no longer
the newest commit on master by the time its run finishes, it SHALL leave the pull request as it is.

#### Scenario: Refreshed by a later push

- **GIVEN** an open release pull request for `0.2.0`
- **WHEN** a `fix` commit is pushed to master & passes
- **THEN** the same pull request now proposes the artifacts built from that commit

#### Scenario: Outrun by a newer push

- **WHEN** commit A is pushed, then commit B, & A's run finishes after B was pushed
- **THEN** A's run doesn't change the release pull request

### Requirement: The release pull request carries the changelog

The release pull request SHALL add the release to the repo's `CHANGELOG.md`, generated from the conventional commits &
grouped into `Added` (`feat`), `Fixed` (`fix`) & `Changed` (every other type). `release` commits SHALL be left out. Its
description SHALL start with that release's notes, which are editable, followed by a table of every artifact the merge
will publish, each linked to the build that produced it.

#### Scenario: Pull request contents

- **WHEN** the release pull request for `0.2.0` is opened
- **THEN** it changes `CHANGELOG.md`, & its description has the `0.2.0` notes followed by the table of artifacts

#### Scenario: Changelog sections

- **GIVEN** a `feat`, a `fix`, a `docs` & an earlier `release: v0.1.0` commit since the last release
- **WHEN** the release pull request is opened
- **THEN** the notes list the `feat` under `Added`, the `fix` under `Fixed` & the `docs` under `Changed`, & not the
  `release` commit

### Requirement: Merging the release pull request publishes it

Merging the release pull request SHALL publish its version: the images, then the tag & a release holding the archives,
with the pull request's notes, edits included but without the artifact table, as the release notes. Images SHALL be
published first, so a downloadable `doup` never lacks its proxy image.

#### Scenario: Release published

- **WHEN** the release pull request for `0.2.0` is merged
- **THEN** the `0.2.0` images are published, then tag `v0.2.0` & a release with every archive & the pull request's notes

#### Scenario: Edited notes

- **GIVEN** the release pull request's notes were edited by hand
- **WHEN** it is merged
- **THEN** the release notes are the edited notes

### Requirement: A release publishes exactly what was built for it

A release SHALL publish the artifacts built & tested for its pull request (the archives, `checksums.txt` & the install
scripts), & SHALL NOT rebuild them. Before publishing anything, it SHALL check that those artifacts exist & report the
version being released, & that the merged commit holds the GitHub Action built with that version, & fail without
publishing anything if they don't.

#### Scenario: Published bytes are the tested bytes

- **WHEN** the release pull request is merged
- **THEN** each published archive, `checksums.txt` & install script is byte for byte the one its pull request's build
  produced & tested

#### Scenario: Version mismatch

- **GIVEN** artifacts that report a version other than the release pull request's
- **WHEN** the release pull request is merged
- **THEN** the release fails & nothing is published

#### Scenario: Artifacts no longer available

- **GIVEN** the artifacts built for the release pull request have expired
- **WHEN** it is merged
- **THEN** the release fails & nothing is published

#### Scenario: An asset is missing

- **GIVEN** the artifacts built for the release pull request lack `checksums.txt` or an install script
- **WHEN** it is merged
- **THEN** the release fails & nothing is published

#### Scenario: Action missing from the merged commit

- **GIVEN** a merged release pull request whose commit doesn't hold the GitHub Action
- **WHEN** the release runs
- **THEN** the release fails & nothing is published

#### Scenario: Action built with another version

- **GIVEN** a merged release pull request for `0.2.0` whose action was built with version `0.1.1`
- **WHEN** the release runs
- **THEN** the release fails & nothing is published

### Requirement: The proxy image is built before doup

A build of a version SHALL build the proxy image, without publishing it, before it builds `doup`, & build `doup` with
the image's digest, so a release's `doup` runs the proxy image the release publishes, by digest. A build with no version
SHALL build `doup` with no digest, to run the proxy image built locally.

A release SHALL build the proxy image again from the artifacts it publishes, & SHALL fail, before publishing anything,
when its digest isn't the one the release's `doup` of every platform was built with.

#### Scenario: Doup is built with the proxy image's digest

- **WHEN** version `0.2.0` is built
- **THEN** its `doup` was built with the digest of the proxy image of `0.2.0`, built before it

#### Scenario: Development build

- **WHEN** `doup` is built with no version
- **THEN** it was built with no proxy image digest

#### Scenario: Proxy image differs

- **GIVEN** a `doup`, of any platform, built with a proxy image digest, & binaries that build a proxy image with another
  digest
- **WHEN** the release pull request is merged
- **THEN** the release fails & nothing is published

### Requirement: The release pull request carries the GitHub Action

The release pull request SHALL commit the GitHub Action's build, so that merging it puts a runnable action in the commit
the release's tag points to. The build SHALL be the one its run made with the version being released, & SHALL NOT be
rebuilt. No other commit SHALL change the action's build.

#### Scenario: Pull request contents

- **WHEN** the release pull request for `0.2.0` is opened
- **THEN** it commits the GitHub Action's build, made with version `0.2.0`, as well as changing `CHANGELOG.md`

#### Scenario: Refreshed by a later push

- **GIVEN** an open release pull request for `0.2.0`
- **WHEN** a `feat` commit is pushed to master & passes
- **THEN** the pull request's action build is the one made from that commit, with version `0.3.0`

#### Scenario: Building locally

- **WHEN** a developer builds the action in their checkout
- **THEN** no file tracked by git changes
