# self-update/releases Specification

## Purpose

Defines how doup finds its own latest release & the archive for the platform it runs on, & how it verifies that archive
is genuine before anything unpacks or runs it.

## Requirements

### Requirement: The latest release is doup's latest GitHub release

The latest release SHALL be the one GitHub marks as the latest release of `brad-jones/doup-openspec`, which is never a
draft or a pre-release. Its version SHALL be its tag without the `v` prefix. A tag that isn't a version SHALL fail,
naming the tag.

#### Scenario: Latest release

- **GIVEN** releases `v0.1.2` & `v0.2.0`, with `v0.2.0` marked latest
- **WHEN** the latest release is found
- **THEN** it is version `0.2.0`, with the URL of its release page

#### Scenario: Tag that isn't a version

- **GIVEN** the latest release is tagged `nightly`
- **WHEN** the latest release is found
- **THEN** it fails naming `nightly`

### Requirement: GitHub is used anonymously unless a token is set

GitHub's API SHALL be used anonymously, unless `GITHUB_TOKEN` is set, else `GH_TOKEN`, when that token SHALL be sent to
GitHub's API to lift its rate limit. The token SHALL never be sent anywhere else, eg: to download an archive, & SHALL
never be shown in any output, log or error.

#### Scenario: No token

- **GIVEN** neither `GITHUB_TOKEN` nor `GH_TOKEN` is set
- **WHEN** the latest release is found & its archive downloaded & verified
- **THEN** every request is anonymous

#### Scenario: Token set

- **GIVEN** `GITHUB_TOKEN` is set
- **WHEN** the latest release is found & its archive downloaded
- **THEN** the token is sent to GitHub's API, & not with the archive's download

### Requirement: A refused request says to set a token

When GitHub refuses to list doup's releases or attestations because of its rate limit (eg: status `403` or `429`), it
SHALL fail saying GitHub refused, probably because of its rate limit, & to set `GITHUB_TOKEN` & try again.

#### Scenario: Rate limited

- **GIVEN** GitHub answers `403` for the latest release
- **WHEN** the latest release is found
- **THEN** it fails saying GitHub refused, probably because of its rate limit, & to set `GITHUB_TOKEN`

### Requirement: The archive for the running platform

The release's archive for the running platform SHALL be its `doup-<os>-<arch>.tar.gz`, or `doup-<os>-<arch>.zip` on
Windows, as `release/artifacts` names them. A release without that archive SHALL be reported as having none for the
platform, with its release page's URL, & SHALL NOT be downloaded.

#### Scenario: Linux arm64

- **GIVEN** doup runs on Linux arm64
- **WHEN** the archive of release `0.2.0` is picked
- **THEN** it is `doup-linux-arm64.tar.gz`

#### Scenario: Windows

- **GIVEN** doup runs on Windows amd64
- **WHEN** the archive of release `0.2.0` is picked
- **THEN** it is `doup-windows-amd64.zip`

#### Scenario: No archive for the platform

- **GIVEN** a release without a `doup-darwin-arm64.tar.gz`
- **WHEN** doup running on macOS arm64 picks its archive
- **THEN** it says the release has no archive for `darwin-arm64`, with the release page's URL, & downloads nothing

### Requirement: The archive matches GitHub's digest

When GitHub gives a `sha256` digest for the archive, the downloaded archive SHALL match it. An archive that doesn't
SHALL fail as corrupt, naming the archive & both digests. A digest of any other algorithm SHALL fail as one doup can't
check.

#### Scenario: Corrupt download

- **GIVEN** an archive whose bytes don't match the digest GitHub gives for it
- **WHEN** it is downloaded
- **THEN** it fails as corrupt, naming the archive, its digest & GitHub's, & the archive is never unpacked

### Requirement: The archive's build provenance is verified

Every downloaded archive SHALL have its build provenance verified before it is unpacked: an attestation of that exact
archive's `sha256` digest, fetched from GitHub, that is a SLSA provenance, signed for a GitHub Actions workflow of
`brad-jones/doup-openspec` & recorded in a public transparency log. It SHALL be verified whether or not GitHub gave a
digest, & there SHALL be no way to skip it.

#### Scenario: Genuine archive

- **GIVEN** `doup-linux-amd64.tar.gz` from release `v0.1.2`
- **WHEN** its provenance is verified
- **THEN** verification succeeds

#### Scenario: Tampered archive

- **GIVEN** an archive whose bytes differ from every archive doup's repo attested
- **WHEN** its provenance is verified
- **THEN** it fails saying its provenance couldn't be verified, & the archive is never unpacked

#### Scenario: Attested by another repo

- **GIVEN** an archive whose only attestation was signed for a workflow of another repo
- **WHEN** its provenance is verified
- **THEN** it fails saying its provenance couldn't be verified, & the archive is never unpacked

### Requirement: Verification keeps nothing between runs

Verifying provenance SHALL write no file that outlives it, neither in doup's cache dir nor anywhere else, eg: the user's
home, cache or config dirs.

#### Scenario: Nothing written

- **GIVEN** `HOME`, the user's cache & config dirs & doup's cache dir are all empty temp dirs
- **WHEN** an archive's provenance is verified
- **THEN** every one of them is still empty

### Requirement: The verified archive holds doup

A verified archive SHALL be unpacked in memory to the `doup` executable at its root (`doup.exe` on Windows). An archive
that can't be unpacked, or has no such executable, SHALL fail naming the archive.

#### Scenario: Archive without doup

- **GIVEN** a verified archive that holds only a `LICENSE` & a `README.md`
- **WHEN** it is unpacked
- **THEN** it fails naming the archive & saying it holds no `doup`
