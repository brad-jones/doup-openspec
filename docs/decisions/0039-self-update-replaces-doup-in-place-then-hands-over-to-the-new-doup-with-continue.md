---
status: accepted
date: 2026-12-17
decision-makers: Brad Jones
tags:
  - architecture
  - cli
  - release
---

# Self-update replaces doup in place, then hands over to the new doup with `--continue`

## Context and Problem Statement

`doup self-update` replaces the running executable with doup's latest release, & then upgrades the plugins of the repo
it runs in. The old doup is still the process that's running once the executable is replaced, so whichever doup upgrades
the plugins, the logic it uses is that release's. Windows can't delete or overwrite a running executable.

How does doup replace itself, & which doup upgrades the plugins?

## Decision Drivers

- A failure or an interrupt must never leave a user without a working doup.
- Plugins should be upgraded with the logic of the release they're upgraded for, eg: a new `use` syntax.
- It must work on Linux, macOS & Windows ([ADR-0032](0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)),
  CGO free.
- The Rust version did this & worked: replace in place, then run the new binary with a hidden `--continue`.

## Considered Options

Replacing:

- Write the new executable beside the old, prove it with `--version`, then rename it over the old one
- Install to a versioned dir & switch a symlink
- Use a self-update library (eg: `minio/selfupdate`)

Upgrading the plugins:

- The new doup does it, run with the same arguments plus a hidden `--continue`
- The new doup does it, run with the same arguments (re-checking for a release)
- The old doup does it, before or after replacing itself

## Decision Outcome

We chose "Write the new executable beside the old, prove it, then rename it over the old one" & "The new doup does it,
run with the same arguments plus a hidden `--continue`":

- **Replacing.** The executable is resolved through any symlink. The new one is written to a hidden temp file in the
  same dir (so a rename is atomic, on one file system), given the old one's mode, & run with `--version`, which must
  report the release's version. On Linux & macOS it's then renamed over the old one. On Windows the old one is first
  renamed aside to a hidden `.doup-old-<random>.exe`, as a running executable can be renamed but not deleted, & the new
  one renamed into its place, with the old one renamed back if that fails. Leftover `.doup-old-` files are deleted by
  the next self-update.
- **Handing over.** Once replaced, doup runs the new executable with its own arguments plus `--continue`, which skips
  updating doup & only upgrades the plugins. It first runs it with those arguments plus `--help`, which cobra rejects
  for an unknown command or flag, & fails saying to run `doup self-update` again if that doesn't succeed. On Unix it
  then replaces the process (`exec`), keeping its terminal & PID. On Windows, which can't, it runs it as a child with
  the same streams, ignores Ctrl+C itself (the child gets it too) & exits with the child's status.
- **The contract.** `self-update --continue`, & the flags `self-update` takes, must be accepted by every release from
  the first one with `self-update` on. It's hidden from help. This is the one interface between releases that doup
  promises to keep.

We rejected "Install to a versioned dir & switch a symlink", because doup is installed as a single file wherever the
user put it, often straight onto their `PATH`, & it would change the layout under them.

We rejected "Use a self-update library", because the rename dance is a few dozen lines, while the libraries bring
verification schemes doup doesn't use
([ADR-0038](0038-verify-self-updates-against-their-build-provenance-natively-with-sigstore-go.md) verifies provenance).

We rejected "The new doup does it, run with the same arguments", because it re-checks GitHub for a newer release, a
second request that can fail or be rate limited after doup was already replaced, for nothing.

We rejected "The old doup does it", because the plugins would be upgraded with the old release's logic, the very thing
the update was for.

### Consequences

- Good, because the path always holds a working doup, old or new.
- Good, because the plugins are upgraded by the release they're upgraded for.
- Bad, because every future release must keep accepting `self-update --continue` & the flags it's handed, or updating to
  it from an older doup stops after the swap: the check before handing over catches it, & doup says it was updated but
  the plugins weren't upgraded, & to run `doup self-update` again.
- Bad, because on Windows an old executable is left behind until the next self-update.

### Confirmation

`doup_selfupdate`'s integration tests, which need no network, install over a copy of a built executable, through a
symlink, & check a failed `--version` leaves it unchanged. They run on Windows in the tier 2 CI run of the integration
tests that don't need Docker. `doup_cli`'s tests check the handed over arguments & a failed check before handing over.

## More Information

- The behavior is specified by the `self-update/install` & `cli/self-update` specs.
- This ports the Rust version's
  [`self_update`](https://github.com/brad-jones/doup/tree/master/projects/cli/src/commands/self_update), which used
  `self_replace` & `exec`. It's prior art, not a compatibility target.
- Decided while planning the `add-doup-self-update-command` OpenSpec change.
