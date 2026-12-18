## ADDED Requirements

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

## MODIFIED Requirements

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
