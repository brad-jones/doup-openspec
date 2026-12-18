---
status: accepted
date: 2026-12-19
decision-makers: Brad Jones
tags:
  - release
  - security
---

# Install with release asset scripts verified by checksum & provenance

## Context and Problem Statement

People expect `curl -fsSL <url> | sh` & `irm <url> | iex` to install doup, without Go or a package manager (issue #23).
A script that fetches a binary & runs it needs a stable place to be fetched from, & a way to know the binary is genuine.
Where are the install scripts hosted, & how do they verify what they download?

## Decision Drivers

- The scripts must be as trustworthy as the archives: released by the same CI, with the same provenance.
- They must work on a bare machine, so no dependency beyond what Linux, macOS & Windows ship.
- The URL must be stable & never need a domain or hosting of our own.
- `doup self-update` already verifies provenance natively
  ([ADR-0038](0038-verify-self-updates-against-their-build-provenance-natively-with-sigstore-go.md)), but a script can't
  use that as doup isn't installed yet.

## Considered Options

- Release assets: `install.sh`, `install.ps1` & `checksums.txt` published & attested with each release
- Raw files from the repo's default branch
- A custom domain redirecting to either
- Verifying provenance only, or the checksum only

## Decision Outcome

We chose release assets, so every release publishes `install.sh`, `install.ps1` & a `checksums.txt` of its archives,
attested like the archives. `https://github.com/brad-jones/doup-openspec/releases/latest/download/install.sh` is the
stable URL, & a pinned release's script is at `releases/download/v<version>/`. Master's raw files would hand out
unreleased code, & a custom domain adds hosting & a name to keep for no gain yet.

The scripts always check the archive against `checksums.txt`, which needs only `sha256sum`, `shasum` or `Get-FileHash`,
& so catches a corrupt or truncated download. When `gh` is installed they also run `gh attestation verify`, which proves
the archive was built by doup's CI. Requiring `gh` would break the bare machine driver, & a checksum alone can't tell a
swapped release asset, so the scripts say when provenance wasn't checked. Anyone wanting more can verify the script
itself or use `gh`.

`install.sh` never edits shell profiles, & prints the `PATH` line to add. `install.ps1` adds its directory to the user's
`PATH`, as that is how Windows users expect tools to appear & it is one idempotent registry value, with
`DOUP_NO_MODIFY_PATH` to opt out. Afterwards `doup self-update` keeps doup current.

### Consequences

- Good, because the install scripts have the same provenance as every other artifact.
- Good, because nothing is hosted outside GitHub.
- Bad, because without `gh` the install is only as trusted as the GitHub release.
- Bad, because the scripts of the latest release install the latest release's logic, so a bug in one is fixed only by a
  new release.
