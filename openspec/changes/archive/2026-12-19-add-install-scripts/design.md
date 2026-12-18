## Context

Releases publish 12 archives, attested by the `package`/`attest` steps of the `build` job, which attests `dist/*` &
uploads it as the `archives` artifact; the `release` job then creates the GitHub release with `archiveNames()`
(`scripts/release.ts`). GitHub gives each asset a digest, but there is no checksum file & no install script. Issue #23
leaves open the hosting URL, whether to edit `PATH`, & how this relates to `doup_selfupdate`.

## Goals / Non-Goals

**Goals:** one line installs for Linux, macOS & Windows, verified, with stable URLs, published by the existing release
flow.

**Non-Goals:** a custom domain, package managers, `doup_bindgen`, uninstalling, any change to `doup self-update`.

## Decisions

### D1: Hosting, verification & PATH

Recorded in
[ADR-0045](../../../docs/decisions/0045-install-with-release-asset-scripts-verified-by-checksum-and-provenance.md):
release assets, checksum always, provenance when `gh` is present, `install.sh` leaves `PATH` to the user & `install.ps1`
updates it.

### D2: The scripts ship through `dist/`

`scripts/package.ts` already feeds everything in `dist/` to the attestation, the `archives` artifact & (via the release
job's download) the release. So `packageAll` also writes `dist/checksums.txt` (`<sha256>  <archive>` lines, sorted by
name, as `sha256sum -c` reads) & copies `scripts/install/install.sh` & `install.ps1` into `dist/`. Nothing in the
workflow changes except that `release.ts github` uploads `releaseAssetNames()` (the archives, `checksums.txt` & the
scripts) instead of `archiveNames()`, `verify` checks they all exist, & the release PR's artifacts table lists them.
Alternative: a separate job & artifact; rejected as more moving parts for the same result.

### D3: Script behavior

- Inputs are environment variables, so they work through a pipe: `DOUP_VERSION`, `DOUP_INSTALL_DIR`,
  `DOUP_NO_MODIFY_PATH` (PowerShell only), & `DOUP_DOWNLOAD_URL` (default
  `https://github.com/brad-jones/doup-openspec/releases`), which the tests point at a local server & which also serves
  mirrors.
- URLs: latest is `<base>/latest/download/<file>`, a version is `<base>/download/v<version>/<file>`; no GitHub API call,
  so no rate limit or token. A 404 on `checksums.txt` is reported as "release not found".
- `install.sh` is POSIX `sh`, uses `curl` or `wget`, `tar`, & `sha256sum` or `shasum -a 256`; `uname -s`/`uname -m` map
  to `linux|darwin` & `amd64|arm64` (`x86_64`, `aarch64`, `arm64`). It downloads into a `mktemp -d` removed by a `trap`,
  verifies, extracts, & `mv`s the binary into place as `doup.new.$$` then renames, so a failure never leaves a partial
  binary. Wrapped in a `main` function called last, so a truncated pipe runs nothing.
- `install.ps1` uses `Invoke-WebRequest`, `Get-FileHash`, `Expand-Archive`, `$ErrorActionPreference = 'Stop'`, picks the
  arch from `PROCESSOR_ARCHITECTURE`/`PROCESSOR_ARCHITEW6432`, & writes the user `PATH` with
  `[Environment]::SetEnvironmentVariable(..., 'User')` after checking for the entry. A running `doup.exe` can be renamed
  but not overwritten, so it renames the old one to `doup.exe.old`, installs the new one, tries to delete the old, &
  deletes any leftover `doup.exe.old` at the start of every run. That case is only testable on Windows, so it runs in
  the `pwsh` test there & is skipped elsewhere.
- Provenance: `gh attestation verify <archive> --repo brad-jones/doup-openspec` when `gh` is on `PATH` & `gh auth
  status` succeeds (verifying needs a login, & failing a bare machine's install over it would defeat ADR-0045's driver).
  Otherwise it says only the checksum was verified.

### D4: Tests

`scripts/install.test.ts` (bun test) builds a fake release directory (archive with a stub `doup`, `checksums.txt`),
serves it with `Bun.serve`, & runs `install.sh` via `sh` with `DOUP_DOWNLOAD_URL` pointing at it: install, specific
version, bad checksum, missing release, unsupported platform (via a stubbed `uname` on `PATH`), existing binary kept on
failure, no checksum entry, a failed download leaving nothing behind, default & custom directories, reinstall, the PATH
message, & a missing `curl`/`wget` (a `PATH` holding only stubs). `gh` is stubbed on `PATH` too (accept, reject, logged
out), as is `uname`. The PowerShell script gets the equivalent smoke test when `pwsh` is on `PATH`, else it is skipped.
`install.sh` is linted with shellcheck.

## Risks / Trade-offs

- Windows PowerShell 5.1 defaults to old TLS & has a slow `Expand-Archive` → `install.ps1` enables TLS 1.2 & sets
  `$ProgressPreference = 'SilentlyContinue'`.
- Without `gh` provenance isn't checked → printed on every run, & documented.
- The latest-release scripts are tied to the release layout → the layout is specified (`release/artifacts`).

## Migration Plan

Revert the change; nothing outside this repo's release assets depends on it.
