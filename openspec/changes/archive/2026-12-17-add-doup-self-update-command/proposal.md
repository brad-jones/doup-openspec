# Proposal

## Why

doup now ships releases (`v0.1.2` is out), but the only way to move to a newer one is to find & download the right
archive by hand, & then edit `doup.yaml` & run `doup lock` to move the plugins along with it. The official plugins are
released under doup's own version, so a repo that uses `go@^0.1` stays on `0.1.x` plugins after doup moves to `0.2.0`.
The original Rust doup had `doup self-update` for exactly this: it updated doup from its GitHub releases, then had the
new doup upgrade the plugins of the repo you're in. It's the last Rust command but `init` still to port.

Rust's `self-update` can't be ported as is:

- It downloaded a bare gzipped binary & only checked GitHub's digest of it. doup's releases are now archives
  (`doup-<os>-<arch>.tar.gz`, or `.zip` on Windows) with a build provenance attestation each (see `release/artifacts`),
  & the GitHub Action already refuses an archive whose provenance it can't verify. The binary that handles every secret
  of a bot shouldn't settle for less when it replaces itself.
- Its plugin upgrade was `cargo upgrade`: it raised every caret or tilde requirement to the version resolved, even
  within range, & warned about plugins of another major (or `0.x` minor) than the host. Here `doup.lock` already pins
  what's used, so a range only needs raising when it no longer reaches the newest release.
- It upgraded wasm modules & wkg packages, which no longer exist.

## What Changes

- **`doup self-update [--yes] [--latest] [--dir DIR]`.** Updates doup to its latest release, then upgrades the plugins
  of the repo config found at, or above, `DIR` (the current dir by default):
  - **Finding the release.** The latest release of `brad-jones/doup-openspec` on GitHub, never a draft or pre-release.
    GitHub's API is used anonymously, or with `GITHUB_TOKEN` (else `GH_TOKEN`) when set, to lift its rate limit. The
    token is only ever sent to GitHub's API, & never shown.
  - **Whether to update.** Only a release newer than the running doup is installed. A development build (`0.0.0-dev`) is
    never replaced. A release without an archive for this platform is reported & skipped.
  - **Verifying the download.** The archive is checked against the digest GitHub gives for it, & its build provenance
    attestation is verified: it must be a SLSA provenance of that exact archive, signed for a GitHub Actions workflow of
    doup's own repo & recorded in a public transparency log. Anything that fails to verify is never unpacked or run.
    There is no way to skip it.
  - **Replacing doup.** The executable is replaced where it is (through a symlink, the file linked to). doup first
    checks it can write to that dir, before downloading anything. The new executable is written beside it, run with
    `--version` to prove it works & is the release's version, & only then swapped in, atomically, so a failure or an
    interrupt at any point leaves the old doup working. On Windows the old executable is moved aside & deleted by the
    next self-update.
  - **Package managers.** An executable that looks installed by a package manager (eg: `go install`, Homebrew, Nix,
    Scoop, mise, aqua or pixi) is warned about, as that manager won't know it changed.
  - **Handing over.** Once replaced, the new doup is run with the same arguments plus a hidden `--continue`, which skips
    updating doup & only upgrades the plugins, so they are upgraded with the new release's logic. Every release from now
    on accepts `--continue`. doup first checks the new doup accepts it (running it with `--continue --help`), & fails
    saying to run `doup self-update` again when it doesn't.
  - **Upgrading the plugins.** Every image plugin of the repo config, the platform's included, is re-resolved as `doup
    lock --upgrade` does. A range that doesn't reach its image's newest release is reported, & with `--latest` raised to
    a caret range on it (eg: `go@^0.1` becomes `go@^0.2.0`, as `doup add` writes it) in `doup.yaml`. Pinned digests,
    exact tags & scripts are left as they are. With no repo config there's nothing to upgrade, which isn't an error.
  - **Asking first.** doup asks before replacing itself (defaulting to no for a package managed install) & before
    writing `doup.yaml` or `doup.lock`, showing what would change. `--yes` doesn't ask. Without a terminal, & without
    `--yes`, it fails before doing anything.
  - **Output.** Progress lines on stderr, & a report on stdout: what became of doup, each plugin as `doup lock` reports
    it plus any raised range or newer release, & what became of each file. Its exit statuses, Ctrl+C handling & logging
    are like `doup lock`'s.
- **Upgrading a repo config's plugins, in `doup_core`.** A new `PlanUpgrade`, whose plan is applied only once the user
  agrees, so what's written is exactly what was shown. `self-update` runs it. `doup lock` is unchanged, & still never
  changes the config.
- **A new `doup_selfupdate` library module**, which finds, downloads, verifies & installs a release, so the CLI stays
  thin & the verification's dependencies stay out of `doup_core`.
- **Out of scope**:
  - Updating `doup_bindgen`, or to any release but the latest (eg: a `--version` flag), or to a pre-release.
  - A standalone command to upgrade plugins (`doup self-update` does it whether or not doup itself was updated).
  - Raising exact tags, or ranges of images that publish no version tags.
  - Keeping any verification data between runs (so `doup cache` is unchanged).
  - `doup init`.

## Capabilities

### New Capabilities

- `self-update/releases`: finding doup's latest release & the archive for the running platform, & verifying that
  archive's digest & build provenance before anything uses it.
- `self-update/install`: deciding whether the running doup is replaced, & replacing it safely: the writable dir check,
  proving the new executable, the atomic swap, symlinks, Windows leftovers & package managed installs.
- `core/upgrade`: upgrading the plugins of a repo config: re-resolving them, finding newer releases outside their
  ranges, raising ranges when asked, dry runs, writing both files & what upgrading reports.
- `cli/self-update`: the `doup self-update` command: its flags, asking, handing over to the new doup, the report on
  stdout, exit statuses & interrupts.

### Modified Capabilities

None. `release/artifacts` already defines the archives, their names & provenance that `self-update/releases` relies on.
`core/lock` & `config/lock-file` already define locking & the file it writes, which `core/upgrade` reuses as is.
`cli/logging` already applies to every command.

## Impact

- **`projects/doup_selfupdate`** (new library module, registered in `go.work` with its `tests` module): finding the
  latest release through GitHub's REST API, downloading & verifying the archive, extracting `doup`, & installing it over
  the running executable. Its unit tests verify the real `v0.1.2` archive's attestation offline, from committed
  fixtures, & its integration tests verify the latest release's archive over the network & install over a copy of an
  executable.
- **`projects/doup_core`**: a new `PlanUpgrade` & `(*UpgradePlan).Apply` (with `UpgradeOptions` & `UpgradeReport`),
  re-exported from `lib.go`, reusing `loadRepoConfigFile`, `planLock`, `anyRelease`, `NoConfigError` &
  `ConfigWrittenError`.
- **`projects/doup_cli`**: a new `cmd/self_update.go` (plus its prompt & handover code & unit tests), registered on the
  root command, & end to end tests in `tests/`. Its README documents `doup self-update`.
- **Dependencies**: `github.com/sigstore/sigstore-go` in `doup_selfupdate` (CGO free), carried into `doup_cli`'s
  `go.mod` by `task tidy`. It grows the `doup` binary by roughly 10 to 18 MB.
- **ADRs**: two new ones, verifying self-updates against their build provenance natively, & replacing doup in place &
  handing over to the new doup with `--continue`. The change relies on
  [ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md),
  [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md),
  [ADR-0029](../../../docs/decisions/0029-talk-to-oci-registries-with-go-containerregistry.md),
  [ADR-0032](../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md),
  [ADR-0034](../../../docs/decisions/0034-ship-a-node24-github-action-that-runs-the-doup-release-it-was-built-with.md),
  [ADR-0035](../../../docs/decisions/0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)
  &
  [ADR-0037](../../../docs/decisions/0037-keep-doups-own-caches-under-one-cache-dir-and-leave-images-to-the-container-runtime.md).
