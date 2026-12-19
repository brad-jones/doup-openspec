# release/artifacts Specification

## Purpose

Defines what each doup release publishes, & how it's named, so that people & doup itself can find the right binary or
image for a version: the supported platforms, the archives & their contents, the images & their tags, provenance, & the
version every artifact reports.

## Requirements

### Requirement: Every release ships for six platforms

Each release SHALL publish `doup` & `doup_bindgen` for `linux`, `darwin` & `windows`, each on `amd64` & `arm64`.

#### Scenario: Platforms of a release

- **WHEN** version `0.1.0` is released
- **THEN** it has a `doup` & a `doup_bindgen` archive for each of `linux-amd64`, `linux-arm64`, `darwin-amd64`,
  `darwin-arm64`, `windows-amd64` & `windows-arm64`

### Requirement: Archive names

Each binary SHALL be published as an archive named `<binary>-<os>-<arch>.<ext>`, with no version in the name, so the
latest release's archives always have the same download URLs. `<ext>` SHALL be `zip` for `windows` & `tar.gz` otherwise.

#### Scenario: Linux archive

- **WHEN** version `0.1.0` is released
- **THEN** its `doup` for `linux-arm64` is published as `doup-linux-arm64.tar.gz`

#### Scenario: Windows archive

- **WHEN** version `0.1.0` is released
- **THEN** its `doup_bindgen` for `windows-amd64` is published as `doup_bindgen-windows-amd64.zip`

### Requirement: Archive contents

Each archive SHALL hold, at its root & with nothing else, the binary named after itself with no platform suffix (`doup`
or `doup_bindgen`, plus `.exe` on Windows), the project's `LICENSE`, & a `README.md` for its users. For `doup` that is
the project's main README. For `doup_bindgen` it is the README of the bindings generator. The binary SHALL be executable
once extracted.

#### Scenario: Extracting an archive

- **WHEN** `doup-darwin-arm64.tar.gz` is extracted
- **THEN** it gives an executable `doup`, a `LICENSE` & a `README.md`, & nothing else

#### Scenario: Windows binary name

- **WHEN** `doup-windows-arm64.zip` is extracted
- **THEN** it gives `doup.exe`, a `LICENSE` & a `README.md`

### Requirement: Binaries report the release's version

Every released binary SHALL report the version of the release it was published in. A binary built outside a release
SHALL report `0.0.0-dev`.

#### Scenario: Released binary

- **GIVEN** the `doup` from release `0.1.0`
- **WHEN** `doup --version` is run
- **THEN** it reports version `0.1.0`

#### Scenario: Development build

- **GIVEN** a `doup` built locally without a version
- **WHEN** `doup --version` is run
- **THEN** it reports version `0.0.0-dev`

### Requirement: Official images

Each release SHALL publish these images under `ghcr.io/brad-jones/doup-openspec`, each for `linux/amd64` & `linux/arm64`
under one tag: `proxy`, `platform-github` & `ecosystem-go`.

#### Scenario: Pulled on arm64

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/platform-github:0.1.0` is pulled on a `linux/arm64` host
- **THEN** the `linux/arm64` image is pulled

### Requirement: Image tags

Each official image SHALL be tagged with the release version, without a `v` prefix, so version ranges can match it.
Every official image, the proxy included, SHALL also be tagged `latest`, pointing at the newest release. The `latest`
tag is for people & tooling that want the newest proxy; a doup by default runs the proxy image it was released with, by
digest, see the requirement below.

#### Scenario: Image tags

- **WHEN** version `0.2.0` is released
- **THEN** each of `ghcr.io/brad-jones/doup-openspec/proxy` & `ghcr.io/brad-jones/doup-openspec/ecosystem-go` has the
  tags `0.2.0` & `latest`, both for the same image

#### Scenario: Short name resolves to a release

- **GIVEN** a repo config whose ecosystem's `use` is `go@^0.2`, & releases `0.1.0` & `0.2.0`
- **WHEN** its plugins are locked
- **THEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.2.0` is picked

### Requirement: A release's doup runs its proxy image by digest

Every released `doup` SHALL run, by default, the proxy image published in the same release, named by the image's digest
& not by a tag. The digest SHALL be that of the multi-platform image the release publishes under the tags of its version
& `latest`, so `ghcr.io/brad-jones/doup-openspec/proxy@<digest>` & `...:0.2.0` are the same image.

#### Scenario: Proxy of a release

- **GIVEN** the `doup` from release `0.2.0`
- **WHEN** it runs the default proxy image
- **THEN** it runs `ghcr.io/brad-jones/doup-openspec/proxy@<digest>`, where `<digest>` is the digest of
  `ghcr.io/brad-jones/doup-openspec/proxy:0.2.0`

#### Scenario: Provenance of the pinned image

- **GIVEN** the `doup` from release `0.2.0`
- **WHEN** the provenance of the proxy image it runs by default is verified against `brad-jones/doup-openspec`
- **THEN** verification succeeds

### Requirement: Images are reproducible

Building an official image again from the same binaries SHALL give the same image, digest included, wherever & whenever
it is built, so the digest of an image can be known before it is published.

#### Scenario: Built again

- **GIVEN** the binaries of an image, & a copy of them with other file times
- **WHEN** the image is built from each
- **THEN** both builds have the same digest

### Requirement: Images are public

Official images SHALL be pullable without credentials, so doup can run them with no registry login.

#### Scenario: Anonymous pull

- **GIVEN** no registry credentials
- **WHEN** `ghcr.io/brad-jones/doup-openspec/proxy:0.1.0` is pulled
- **THEN** the pull succeeds

### Requirement: Artifacts have build provenance

Every published archive, image, `checksums.txt` & install script SHALL have a build provenance attestation that ties it
to the source commit & the CI run that built it, so anyone can verify where it came from.

#### Scenario: Verifying an archive

- **GIVEN** `doup-linux-amd64.tar.gz` from release `0.1.0`
- **WHEN** its provenance is verified against `brad-jones/doup-openspec`
- **THEN** verification succeeds & names the commit & the run that built it

#### Scenario: Verifying an install script

- **GIVEN** `install.sh` from release `0.1.0`
- **WHEN** its provenance is verified against `brad-jones/doup-openspec`
- **THEN** verification succeeds & names the commit & the run that built it

### Requirement: Every release's tag is a GitHub Action

The commit each release's tag points to SHALL hold the GitHub Action, used from the repo's root & built with that
release's version, ready to run with no build step. A workflow SHALL be able to use it by that tag or by that commit's
SHA.

#### Scenario: Used by tag

- **GIVEN** release `0.2.0`
- **WHEN** a workflow step uses `brad-jones/doup-openspec@v0.2.0`
- **THEN** the action runs, with nothing built first, & runs doup `0.2.0`

#### Scenario: Used by SHA

- **GIVEN** release `0.2.0`, whose tag points to commit `abc123...`
- **WHEN** a workflow step uses `brad-jones/doup-openspec@abc123...`
- **THEN** the action runs doup `0.2.0`

### Requirement: Releases publish checksums & install scripts

Each release SHALL also publish `checksums.txt`, holding the SHA-256 & name of every archive of the release in the
format of `sha256sum`, & the install scripts `install.sh` & `install.ps1`, with no version in their names so the latest
release's URLs are stable.

#### Scenario: Checksums of a release

- **WHEN** version `0.1.0` is released
- **THEN** its `checksums.txt` has a line for each of its 12 archives, whose hashes match the published archives

#### Scenario: Install scripts of a release

- **WHEN** version `0.1.0` is released
- **THEN** `install.sh` & `install.ps1` are among its assets
