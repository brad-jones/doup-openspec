# Proposal

## Why

`doup update` only runs plugin images pinned in `doup.lock`, but nothing can write one. `doup_core.Lock` already pins a
repo config's plugins to tags & digests (`core/lock`), & the release pipeline now publishes the official plugin images
to ghcr.io, tagged with each version. The CLI is the only missing piece: `add-doup-cli` left `doup lock` out of scope.
Until it exists, every run needs `--allow-unlocked` & locally built images, & no repo, this one included, can run the
published plugins.

## What Changes

- **`doup lock [NAME...] [--upgrade] [--dir DIR]`.** Locks the image plugins of the repo config found at, or above,
  `DIR` (the current dir by default) into the `doup.lock` beside it, as `core/lock` defines:
  - Plugins already locked are kept, new ones are resolved & entries no plugin uses are removed.
  - `--upgrade` re-resolves every plugin, & `--upgrade NAME...` only those named. Names without `--upgrade` are a usage
    error.
  - When it ends, it writes a report to stdout: each locked plugin as kept, added or upgraded with its image, tag &
    digest, each removed entry, & whether the lock was written or already up to date.
  - It exits non-zero when anything fails, & then the lock is left as it was. Logging & telemetry are the same as for
    every command (`cli/logging`).
- **Dogfooding.**
  - This repo's `doup.yaml` uses version ranges for its official plugins, `github@^0.1` & `go@^0.1`, in place of
    `latest`.
  - A `doup.lock` written by `doup lock` is committed beside it.
  - `task run:update` is unchanged. Its env overrides & `--allow-unlocked` still point it at the locally built
    `0.0.0-dev` images.
- **Tests.**
  - Unit tests in `projects/doup_cli/cmd` cover the flags, usage errors, the report & exit statuses.
  - A new `projects/doup_cli/tests` module builds `doup` & runs `doup lock` against the official images on ghcr.io. Lock
    needs only the network, not Docker or a token, so the binary is tested end to end.
- **Out of scope**:
  - A check mode for CI or git hooks (eg: `doup lock --check`) that fails when the lock doesn't match the config.
  - Pinning the proxy image by digest. It is still the official proxy tagged with doup's version (`host/proxy`).
  - Keeping `doup.lock` up to date automatically, eg: an ecosystem plugin that opens pull requests bumping it.
  - Every other command: `init`, `add`, `remove`, `cache` & `self-update`.

## Capabilities

### New Capabilities

- `cli/lock`: the `doup lock` command. Covers finding the repo config, upgrading every or named plugins, usage errors,
  the report on stdout & exit statuses.

### Modified Capabilities

None. `core/lock` & `config/lock-file` already define what locking does & the file it writes. `cli/logging` already
applies to every command.

## Impact

- **`projects/doup_cli`**:
  - A new `cmd/lock.go` with its unit tests, registered on the root command.
  - Its README documents `doup lock`.
  - A new `tests/` module, registered in `go.work`, that needs network access to ghcr.io. It runs with the other
    integration tests, on every CI runner, as it needs no Docker.
- **Dependencies**: `doup_cli` already depends on `doup_core`, which depends on `doup_registry`. No new third party
  modules are expected. The new `tests` module requires what `task tidy` gives it.
- **ADRs**: none new. The change relies on
  [ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md),
  [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md) &
  [ADR-0029](../../../docs/decisions/0029-talk-to-oci-registries-with-go-containerregistry.md).
- **Repo root**: `doup.yaml` uses ranges, & a new `doup.lock` is committed.
