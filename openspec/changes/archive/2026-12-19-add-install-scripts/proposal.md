## Why

Installing doup today means downloading the right archive from a GitHub release by hand, or building it with Go. People
expect a one line install, `curl -fsSL <url> | sh` on Linux & macOS & `irm <url> | iex` on Windows, that works without
Go or a package manager. Releases already ship cross compiled archives for six platforms, so the scripts mainly need to
pick the right one & check it is genuine before running it (issue #23).

## What Changes

- Add `install.sh` (POSIX `sh`) & `install.ps1` (PowerShell 5.1+ & 7+) that detect the OS & CPU, download the matching
  `doup` archive from the GitHub release, verify it, & install the `doup` binary.
- Install the latest release, or a specific version chosen with `DOUP_VERSION`. The install directory is chosen with
  `DOUP_INSTALL_DIR`, defaulting to `~/.local/bin` (`%LOCALAPPDATA%\Programs\doup` on Windows).
- Verify every download against a `checksums.txt` published with the release, & additionally against its build
  provenance with `gh attestation verify` when the GitHub CLI is installed. A failed check installs nothing.
- `install.sh` never edits shell profiles, & prints how to add the directory to `PATH` when it isn't on it.
  `install.ps1` adds the directory to the user's `PATH` unless `DOUP_NO_MODIFY_PATH` is set.
- Publish `checksums.txt`, `install.sh` & `install.ps1` as assets of every release, so
  `https://github.com/brad-jones/doup-openspec/releases/latest/download/install.sh` is the stable URL. Attest them like
  the archives.
- Document the one liners in the root README & `docs/releasing.md`.
- Record the decision in ADR-0045.

Out of scope: a custom domain, package managers (Homebrew, winget, apt), installing `doup_bindgen`, & uninstalling.
After install, `doup self-update` keeps doup current.

## Capabilities

### New Capabilities

- `release/install`: what the install scripts do: platform detection, version & location choice, verification, `PATH`
  handling & failure behavior.

### Modified Capabilities

- `release/artifacts`: adds that each release publishes `checksums.txt` & the two install scripts, all with provenance.
- `release/process`: the release checks & publishes those assets too, not only the archives.

## Impact

- `scripts/install/install.sh`, `scripts/install/install.ps1` & tests (`scripts/install.test.ts`).
- `scripts/package.ts` writes `dist/checksums.txt` & copies the scripts into `dist/`; `scripts/release-artifacts.ts`,
  `scripts/release.ts` & `scripts/release-prepare.ts` (artifacts table) include the new assets.
- `Taskfile.yaml`: the lint task runs shellcheck on `install.sh`, & the script tests run with `task test`.
- `README.md`, `docs/releasing.md`, `docs/decisions/` (ADR-0045 & index).
