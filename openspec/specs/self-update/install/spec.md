# self-update/install Specification

## Purpose

Defines when the running doup is replaced by its latest release, & how it is replaced so that a failure or an interrupt
never leaves the user without a working doup.

## Requirements

### Requirement: Only a newer release replaces doup

The running doup SHALL be replaced only by a release whose version is higher than its own, by semver. Otherwise it SHALL
be reported as up to date, & nothing SHALL be downloaded.

#### Scenario: Newer release

- **GIVEN** doup `0.1.2` & a latest release `0.2.0`
- **WHEN** doup checks whether to update
- **THEN** it updates to `0.2.0`

#### Scenario: Same release

- **GIVEN** doup `0.2.0` & a latest release `0.2.0`
- **WHEN** doup checks whether to update
- **THEN** it reports doup `0.2.0` is up to date, & downloads nothing

### Requirement: A development build is never replaced

A doup reporting version `0.0.0-dev`, or a version that isn't semver, SHALL never be replaced. It SHALL be reported as a
development build that isn't updated, naming the latest release, & nothing SHALL be downloaded.

#### Scenario: Local build

- **GIVEN** a doup built locally, reporting `0.0.0-dev`, & a latest release `0.2.0`
- **WHEN** doup checks whether to update
- **THEN** it reports it is a development build, so isn't updated, names `0.2.0`, & downloads nothing

#### Scenario: Version that isn't semver

- **GIVEN** a doup built reporting version `foo`
- **WHEN** doup checks whether to update
- **THEN** it reports it is a development build, so isn't updated, & downloads nothing

### Requirement: The executable's dir must be writable

Before downloading anything, doup SHALL check it can create a file in the dir of the executable it will replace. When it
can't, it SHALL fail naming the executable, saying to run doup as a user who can write there or to download the release
from its page, & SHALL leave the executable as it was.

#### Scenario: Installed by root

- **GIVEN** doup at `/usr/local/bin/doup`, run by a user who can't write to `/usr/local/bin`
- **WHEN** it would update to `0.2.0`
- **THEN** it fails naming `/usr/local/bin/doup` & the release page, & downloads nothing

### Requirement: A symlinked doup replaces the file it links to

When doup is run through a symlink, the file the link resolves to SHALL be replaced, & the link SHALL be left as it is.

#### Scenario: Linked into the PATH

- **GIVEN** `~/.local/bin/doup` is a symlink to `/opt/doup/doup`
- **WHEN** doup is updated through `~/.local/bin/doup`
- **THEN** `/opt/doup/doup` is the new doup, & `~/.local/bin/doup` is still a symlink to it

### Requirement: The new executable is proven before it replaces doup

The new executable SHALL be written beside the one it replaces, made executable, & run with `--version`. Unless it exits
with status `0` & reports the release's version, doup SHALL fail saying the new executable doesn't work, with what it
reported, remove it, & leave the old executable as it was.

#### Scenario: Wrong version

- **GIVEN** a release `0.2.0` whose executable reports `doup version 0.1.9`
- **WHEN** doup installs it
- **THEN** it fails saying the new executable doesn't work & reported `0.1.9`, & the old doup is unchanged

### Requirement: Replacing is atomic

The executable SHALL be swapped for the proven one in a single step, so that whenever installing fails or is
interrupted, the path holds the old executable, working & unchanged, & once it succeeds, the path holds the new one with
the old one's permissions. On Windows, where the swap is two renames, only a forced kill between them can leave the old
executable aside under its `.doup-old-` name instead.

#### Scenario: Interrupted while downloading

- **GIVEN** doup is downloading release `0.2.0`
- **WHEN** the user presses Ctrl+C
- **THEN** the old doup is still at its path, working & unchanged, & no new executable is left beside it

#### Scenario: Replaced

- **GIVEN** doup `0.1.2` at `~/.local/bin/doup`
- **WHEN** it is updated to `0.2.0`
- **THEN** `~/.local/bin/doup --version` reports `0.2.0`

### Requirement: Replacing leaves nothing behind

On Linux & macOS, replacing SHALL leave no file of its own beside the executable. On Windows, where a running executable
can't be deleted, the old executable SHALL be moved aside under a hidden name beginning `.doup-old-`, & every such file
beside the executable SHALL be deleted, as far as it can be, by the next self-update.

#### Scenario: Windows leftover

- **GIVEN** a `.doup-old-` file beside `doup.exe`, left by an earlier update
- **WHEN** `doup self-update` is run again
- **THEN** that file is deleted

### Requirement: Package managed installs are warned about

An executable whose path looks installed by a package manager SHALL be warned about, naming the manager, saying it won't
know doup was updated & that updating doup through it may be better. doup SHALL recognise at least `go install`,
Homebrew, Nix, Scoop, mise, aqua & pixi. A path that matches none SHALL get no warning.

#### Scenario: Homebrew

- **GIVEN** doup at `/opt/homebrew/bin/doup`
- **WHEN** it would update
- **THEN** it warns that the executable looks installed by Homebrew

#### Scenario: go install

- **GIVEN** doup at `/home/me/go/bin/doup`
- **WHEN** it would update
- **THEN** it warns that the executable looks installed by `go install`

#### Scenario: Unmanaged

- **GIVEN** doup at `/home/me/.local/bin/doup`
- **WHEN** it would update
- **THEN** no package manager is warned about
