# release/install Specification

## Purpose

Defines the scripts that install doup from a GitHub release with one command: `install.sh` for Linux & macOS &
`install.ps1` for Windows. It covers which release & binary they pick, where they put it, how they check it is genuine,
& how they treat `PATH`.

## Requirements

### Requirement: Install the doup binary for this machine

The scripts SHALL detect the operating system & CPU architecture, download the `doup` archive of that platform from the
GitHub release, & install its `doup` executable (`doup.exe` on Windows) into the install directory. They SHALL need
nothing installed beyond tools the operating system normally ships (`install.sh`: `curl` or `wget`, `tar`, & `sha256sum`
or `shasum`; `install.ps1`: PowerShell 5.1 or later), & SHALL NOT install `doup_bindgen`.

#### Scenario: Linux on arm64

- **WHEN** `install.sh` runs on `linux` with an `aarch64` CPU
- **THEN** it downloads `doup-linux-arm64.tar.gz` & installs `doup`

#### Scenario: macOS on Intel

- **WHEN** `install.sh` runs on `darwin` with an `x86_64` CPU
- **THEN** it downloads `doup-darwin-amd64.tar.gz` & installs `doup`

#### Scenario: Windows on amd64

- **WHEN** `install.ps1` runs on a 64 bit Intel or AMD Windows
- **THEN** it downloads `doup-windows-amd64.zip` & installs `doup.exe`

#### Scenario: Missing tool

- **GIVEN** a machine with neither `curl` nor `wget`
- **WHEN** `install.sh` runs
- **THEN** it exits non zero naming the tool it needs, & installs nothing

#### Scenario: Unsupported platform

- **WHEN** a script runs on a platform without a doup archive, eg: `freebsd` or a 32 bit CPU
- **THEN** it exits non zero, naming the unsupported platform & the supported ones, & installs nothing

### Requirement: Choose the release

The scripts SHALL install the latest release unless the `DOUP_VERSION` environment variable names one, with or without a
leading `v`. A version that has no release SHALL fail, installing nothing.

#### Scenario: Latest by default

- **GIVEN** `DOUP_VERSION` is unset & the latest release is `0.2.0`
- **WHEN** a script runs
- **THEN** it installs doup `0.2.0`

#### Scenario: Specific version

- **GIVEN** `DOUP_VERSION=v0.1.4`, or `0.1.4`
- **WHEN** a script runs
- **THEN** it installs doup `0.1.4`

#### Scenario: Unknown version

- **GIVEN** `DOUP_VERSION=9.9.9` & no such release
- **WHEN** a script runs
- **THEN** it exits non zero saying the release was not found, & installs nothing

### Requirement: Verify before installing

The scripts SHALL verify the downloaded archive against its SHA-256 in the release's `checksums.txt`, & SHALL install
nothing, & leave any existing doup untouched, when it does not match or has no entry.

#### Scenario: Checksum matches

- **GIVEN** an archive whose SHA-256 equals its entry in `checksums.txt`
- **WHEN** a script runs
- **THEN** it installs `doup`

#### Scenario: Checksum mismatch

- **GIVEN** an archive whose SHA-256 differs from its entry in `checksums.txt`
- **WHEN** a script runs
- **THEN** it exits non zero, reports the mismatch, & installs nothing

#### Scenario: Failure keeps the existing doup

- **GIVEN** a working `doup` in the install directory & a download that fails verification
- **WHEN** a script runs
- **THEN** the existing `doup` is unchanged

#### Scenario: No checksum entry

- **GIVEN** a `checksums.txt` with no line for the archive
- **WHEN** a script runs
- **THEN** it exits non zero saying the archive has no checksum, & installs nothing

### Requirement: Verify provenance when possible

When the GitHub CLI (`gh`) is installed & logged in, the scripts SHALL also verify the archive's build provenance
against `brad-jones/doup-openspec`, installing nothing when it is rejected. Otherwise, as verifying needs a login, they
SHALL say provenance was not verified & only the checksum was, & carry on.

#### Scenario: Provenance fails

- **GIVEN** `gh` is installed & logged in, & `gh attestation verify` rejects the archive
- **WHEN** a script runs
- **THEN** it exits non zero & installs nothing

#### Scenario: Provenance verified

- **GIVEN** `gh` is installed & logged in, & `gh attestation verify` accepts the archive
- **WHEN** a script runs
- **THEN** it installs `doup`, & says provenance was verified

#### Scenario: No GitHub CLI

- **GIVEN** `gh` is not installed
- **WHEN** a script runs
- **THEN** it installs after the checksum matches, & says only the checksum was verified

#### Scenario: GitHub CLI not logged in

- **GIVEN** `gh` is installed but not logged in
- **WHEN** a script runs
- **THEN** it installs after the checksum matches, & says only the checksum was verified

### Requirement: Install location

The scripts SHALL install into the directory named by `DOUP_INSTALL_DIR`, creating it when missing. Without it they
SHALL use `$HOME/.local/bin` on Linux & macOS & `%LOCALAPPDATA%\Programs\doup` on Windows. They SHALL replace an
existing `doup` there, & SHALL NOT need elevated privileges for the defaults.

#### Scenario: Default directory

- **GIVEN** `DOUP_INSTALL_DIR` is unset
- **WHEN** `install.sh` runs for user `alice`
- **THEN** `doup` is at `/home/alice/.local/bin/doup`

#### Scenario: Custom directory

- **GIVEN** `DOUP_INSTALL_DIR=/opt/tools`
- **WHEN** `install.sh` runs
- **THEN** `doup` is at `/opt/tools/doup`

#### Scenario: Reinstall while running

- **GIVEN** an older `doup.exe` that is running
- **WHEN** `install.ps1` runs
- **THEN** the running file is renamed aside, the new `doup.exe` is installed, & the renamed file is removed by the next
  run once it is no longer in use

#### Scenario: Reinstall

- **GIVEN** an older `doup` in the install directory
- **WHEN** a script runs
- **THEN** it is replaced by the new one

### Requirement: Tell the user about PATH

`install.sh` SHALL NOT edit any shell profile; when the install directory is not on `PATH` it SHALL print the line that
adds it. `install.ps1` SHALL add the install directory to the user's `PATH`, unless `DOUP_NO_MODIFY_PATH` is set, when
it is missing, never adding it twice, & SHALL say a new terminal is needed. Both SHALL finish by naming the installed
version.

#### Scenario: Directory not on PATH (sh)

- **GIVEN** the install directory is not on `PATH`
- **WHEN** `install.sh` finishes
- **THEN** it prints how to add the directory, & no profile file is changed

#### Scenario: Directory added on Windows

- **GIVEN** the install directory is not on the user's `PATH` & `DOUP_NO_MODIFY_PATH` is unset
- **WHEN** `install.ps1` finishes
- **THEN** the directory is added to the user's `PATH` once, & running it again adds nothing

#### Scenario: Version named

- **WHEN** a script installs doup `0.2.0`
- **THEN** its output ends by naming version `0.2.0` & where it was installed

#### Scenario: New terminal needed

- **GIVEN** `install.ps1` added the directory to the user's `PATH`
- **WHEN** it finishes
- **THEN** it says a new terminal is needed

#### Scenario: Windows opt out

- **GIVEN** `DOUP_NO_MODIFY_PATH` is set
- **WHEN** `install.ps1` finishes
- **THEN** the user's `PATH` is unchanged

### Requirement: Fail clearly & leave nothing behind

The scripts SHALL stop at the first error with a message saying what failed, exit non zero, & remove their temporary
files, whether they succeed or fail. A download that fails SHALL never leave a partial `doup` in the install directory.

#### Scenario: Download fails

- **GIVEN** the release's archive can't be downloaded
- **WHEN** a script runs
- **THEN** it exits non zero with the failure, the install directory is unchanged & no temporary files remain
