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
under one tag: `proxy`, `platform-github`, `ecosystem-go`, `ecosystem-doup`, `ecosystem-cargo`, `ecosystem-javascript` & `notes-github`.

#### Scenario: Pulled on arm64

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/platform-github:0.1.0` is pulled on a `linux/arm64` host
- **THEN** the `linux/arm64` image is pulled

#### Scenario: Notes plugin image

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/notes-github:0.1.0` &
  `ghcr.io/brad-jones/doup-openspec/notes-github:latest` are pulled
- **THEN** both are the same image, for `linux/amd64` & `linux/arm64`, & it starts & exits successfully when its
  standard input closes

#### Scenario: The doup ecosystem image

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-doup:0.1.0` is pulled
- **THEN** it is an image for `linux/amd64` & `linux/arm64` that starts & exits successfully when its standard input
  closes

#### Scenario: JavaScript ecosystem image

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.1.0` is pulled
- **THEN** it is an image for `linux/amd64` & `linux/arm64` that starts & exits successfully when its standard input
  closes

### Requirement: Image tags

Each official image SHALL be tagged with the release version, without a `v` prefix, so version ranges can match it.
Every official image, the proxy included, SHALL also be tagged `latest`, pointing at the newest release. The `latest`
tag is for people & tooling that want the newest proxy; a doup by default runs the proxy by the digest it was built
with.

#### Scenario: Image tags

- **WHEN** version `0.2.0` is released
- **THEN** each of `ghcr.io/brad-jones/doup-openspec/proxy` & `ghcr.io/brad-jones/doup-openspec/ecosystem-go` has the
  tags `0.2.0` & `latest`, both for the same image

#### Scenario: Short name resolves to a release

- **GIVEN** a repo config whose ecosystem's `use` is `go@^0.2`, & releases `0.1.0` & `0.2.0`
- **WHEN** its plugins are locked
- **THEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.2.0` is picked

### Requirement: Images declare the notes plugins they depend on

An official image that depends on a notes plugin SHALL declare it with a label `dev.doup.notes.<name>`, pinned by the
digest the notes plugin's image was pushed as in the same release, so the notes plugin of release `0.1.0` is the one
that release's ecosystem plugin runs. The notes plugin's image SHALL be pushed before the images that declare it. A
local build SHALL pin the locally built notes plugin by its image ID.

#### Scenario: Release

- **GIVEN** release `0.1.0` pushed `notes-github` as digest `sha256:aaaa...`
- **WHEN** `ecosystem-javascript:0.1.0` is inspected
- **THEN** its `dev.doup.notes.github` label is `github@sha256:aaaa...`

#### Scenario: Local build

- **WHEN** the plugin images are built locally
- **THEN** `ecosystem-javascript`'s `dev.doup.notes.github` label is the image ID of the local `notes-github` image

### Requirement: doup runs the proxy image built beside it

Every build of `doup` for a release candidate SHALL first build the proxy image & push it as `next`, then be built
holding that image's digest, so the proxy `doup` runs by default is exactly that image. The release SHALL NOT rebuild
the proxy image: it SHALL add the tags `latest` & the release version to the image `doup` holds the digest of, & fail
without publishing anything if the released `doup` doesn't hold the digest the build pushed.

#### Scenario: Proxy of a release

- **GIVEN** the `doup` from release `0.2.0`
- **WHEN** it runs the default proxy image
- **THEN** it pulls `ghcr.io/brad-jones/doup-openspec/proxy@<digest>`, which is also tagged `0.2.0` & `latest`

#### Scenario: Digest mismatch

- **GIVEN** a release whose `doup` doesn't hold the digest of the proxy image its build pushed
- **WHEN** the release pull request is merged
- **THEN** the release fails before anything is published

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

### Requirement: Images declare the dependencies of the same release

An official image that depends on another official image (the Go, doup & Cargo ecosystem plugins' notes plugin) SHALL
declare it as the label its plugin interface names, holding the dependency's image of the same release pinned by digest.

#### Scenario: Cargo ecosystem image of a release

- **GIVEN** release `0.2.0`
- **WHEN** the labels of `ghcr.io/brad-jones/doup-openspec/ecosystem-cargo:0.2.0` are read
- **THEN** `dev.doup.notes.github` is `github@sha256:<digest>`, & that digest is the one of
  `ghcr.io/brad-jones/doup-openspec/notes-github:0.2.0`

#### Scenario: Ecosystem image of a release

- **GIVEN** release `0.2.0`
- **WHEN** the labels of `ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.2.0` are read
- **THEN** `dev.doup.notes.github` is `github@sha256:<digest>`, & that digest is the one of
  `ghcr.io/brad-jones/doup-openspec/notes-github:0.2.0`

### Requirement: Dependencies are built first

The release SHALL publish an image's dependency before the images that declare it, & SHALL smoke test each image built
with the label's argument. A locally built image SHALL declare the locally built dependency by its image ID, building
the dependency first.

#### Scenario: The doup ecosystem image

- **GIVEN** release `0.2.0`
- **WHEN** the labels of `ghcr.io/brad-jones/doup-openspec/ecosystem-doup:0.2.0` are read
- **THEN** `dev.doup.notes.github` is `github@sha256:<digest>` of `notes-github:0.2.0`, &
  `org.opencontainers.image.source` names this repository

#### Scenario: Local build

- **WHEN** the local image of the Go ecosystem plugin is built
- **THEN** the local `notes-github` image is built first, & `dev.doup.notes.github` is its image ID

#### Scenario: Release order

- **WHEN** a release publishes its images
- **THEN** `notes-github` is pushed before `ecosystem-go` & `ecosystem-cargo`, & `ecosystem-go` is built with
  `dev.doup.notes.github` set to `github@` & the digest `notes-github` was pushed as

#### Scenario: Smoke test

- **WHEN** a release smoke tests the `ecosystem-go` image
- **THEN** it is built with a value for the `NOTES_GITHUB` build argument, which its `Dockerfile` requires
