# Proposal

## Why

Adding an ecosystem to a repo means editing `doup.yaml` by hand, looking up the plugin's published versions, picking a
range, then running `doup lock`. The original Rust doup had `doup add` for this, & `add-doup-cli` &
`add-doup-lock-command` both left it out of scope. Now that `doup lock` exists & the official plugin images are
published with version tags, `doup add` can do it all in one command, the way `cargo add` & `npm install` do.

Rust's `add` can't be ported as is. It was built on wkg packages, where `cargo@0.1.7` meant `^0.1.7`, & a `--registry`
remapped namespaces. Under npm semantics
([ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)) a bare version is an exact
tag, & an image reference already names its registry.

## What Changes

- **`doup add PLUGIN... [--dir DIR] [--dry-run]`.** Adds ecosystem plugins to the repo config found at, or above, `DIR`
  (the current dir by default), & locks them into the `doup.lock` beside it:
  - Each `PLUGIN` is a plugin reference, as a `use` is (eg: `go`, `go@^0.2`, `ghcr.io/acme/doup-foo:1.0.0`).
  - A plugin given without a tag, range or digest is written with a caret range on its image's highest released version,
    eg: `go` becomes `go@^0.1.7`. An image with no version tags is written as given, ie: `latest`.
  - A plugin given with a tag, range or digest is written as given.
  - A plugin whose name or image is already among the ecosystems is reported as present & left alone, whatever its
    version.
  - Script plugins are rejected, as `doup update` can't run them yet. So are the official platform plugins, as `add`
    only adds ecosystems.
  - Every plugin, & the whole edited config's lock, is resolved before anything is written. A failure leaves both files
    as they were.
  - The config keeps its comments & formatting. It is read as written, ignoring env overrides.
  - `--dry-run` resolves everything & reports what would be added & locked, but writes nothing.
  - When it ends, it writes a report to stdout: each plugin as added (or would add) or present with its `use`, then the
    lock report `doup lock` writes.
  - Its exit statuses, Ctrl+C handling, registry credentials & logging are the same as `doup lock`'s.
- **Out of scope**:
  - Flags that shape the added plugin, eg: `--id`, `--with` or `--network`. Those are added by hand.
  - Changing the platform plugin, or a plugin that is already present, eg: rewriting `go@^0.1` to `go@^0.2`.
  - Script plugins, until doup can run them.
  - Making config saves atomic, as lock writes are.
  - Every other command: `init`, `remove`, `cache` & `self-update`.

## Capabilities

### New Capabilities

- `core/add`: adding ecosystem plugins to a repo config & locking them. Covers how each requested plugin is parsed,
  pinned, found present or rejected, resolving everything before writing, & what adding reports.
- `cli/add`: the `doup add` command. Covers its flags & arguments, the report on stdout, exit statuses & interrupts.

### Modified Capabilities

None. `core/lock` & `config/lock-file` already define what locking does & the file it writes. `config/loading` already
defines saving a config with its comments kept. `cli/logging` already applies to every command.

## Impact

- **`projects/doup_config`**: `ImageRef` records whether its reference gave a tag, digest or range, so `Add` can tell
  `go` from `go:latest`. No behavior changes.
- **`projects/doup_core`**:
  - A new `Add` (with `AddOptions` & `AddReport`), re-exported from `lib.go`.
  - `Lock` is split into planning a lock for a config in memory & writing it, so `Add` can resolve everything before it
    writes. `doup lock`'s behavior doesn't change.
- **`projects/doup_cli`**:
  - A new `cmd/add.go` with its unit tests, registered on the root command.
  - Its README documents `doup add`.
  - Its `tests/` module gets end to end tests of `doup add` against the official images on ghcr.io.
- **Dependencies**: none new. `doup_core` already uses `doup_config` & `doup_registry`.
- **ADRs**: none new. The change relies on
  [ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md),
  [ADR-0016](../../../docs/decisions/0016-describe-config-files-with-json-schema.md),
  [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md) &
  [ADR-0029](../../../docs/decisions/0029-talk-to-oci-registries-with-go-containerregistry.md).
