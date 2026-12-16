# Proposal

## Why

`doup add` adds an ecosystem plugin & locks it in one step. To take one away, a user still has to edit `doup.yaml` by
hand & then run `doup lock` to remove its entry from `doup.lock`. The original Rust doup had `doup remove` for this, &
`add-doup-add-command` left it out of scope. With `doup add` done, `doup remove` is the other half of the pair, the way
`cargo remove` goes with `cargo add`.

Rust's `remove` can't be ported as is:

- It matched wkg package names, & several entries could share a name, so it removed every entry of that name. Here every
  plugin's name is unique in a repo config (see `config/repo-config`), so a name picks out exactly one plugin.
- It refused wasm module paths, because their names could clash with packages. Script plugins, the nearest thing here,
  have a unique name like any other plugin, & removing one needs nothing resolved.
- It saved the config & then locked it, so a failure while locking left `doup.yaml` edited with no lock for it. `doup
  add` resolves everything before it writes either file, & `remove` should work the same way.

Saving a YAML config also has gaps that `remove` would hit first. Saving edits a sequence position by position, so
removing an ecosystem from the middle of the list moves the comments of each later ecosystem onto the one before it. And
a value saved as another type than written (eg: a plugin's `network: "false"`, saved as `false`) keeps its quotes, so
the edit doesn't read back right & the whole file is written without its comments.

## What Changes

- **`doup remove PLUGIN... [--dir DIR] [--dry-run]`.** Removes ecosystem plugins from the repo config found at, or
  above, `DIR` (the current dir by default), & locks the edited config into the `doup.lock` beside it:
  - Each `PLUGIN` is an ecosystem's name as the config names it (its `id`, or the name derived from its `use`, eg: `go`,
    `acme-doup-npm`, `apm`), or a plugin reference without a version, matched by image (eg:
    `ghcr.io/brad-jones/doup-openspec/ecosystem-go`) or script path. A script path is read from the config's dir, as a
    `use` is.
  - A plugin is removed whatever its version, so a `PLUGIN` with a tag, range or digest is rejected.
  - A `PLUGIN` that matches no ecosystem is reported as not present & skipped. It isn't an error.
  - A reference whose image more than one ecosystem uses (eg: two instances with different `id`s) is rejected as
    ambiguous, naming each instance so the user can pick one by name.
  - The platform plugin can't be removed. A `PLUGIN` that is the platform's name, image or script path, or an official
    platform plugin, is rejected.
  - A removal that would leave no ecosystem is rejected, as a repo config needs at least one.
  - The config must load, as for `doup lock`, so a script plugin whose file was already deleted must be removed by hand.
  - Every plugin is checked, & the whole edited config's lock is resolved, before anything is written. A failure leaves
    both files as they were. Removing only prunes entries, so when every other plugin is already locked, no registry is
    contacted.
  - The config keeps its comments & formatting, & each remaining ecosystem keeps its own comments. The config is read as
    written, ignoring env overrides.
  - `--dry-run` checks & resolves everything & reports what would be removed & locked, but writes nothing.
  - When it ends, it writes a report to stdout: each plugin as removed (or would remove) with its `use`, or not present,
    then the lock report `doup lock` writes.
  - Its exit statuses, Ctrl+C handling, registry credentials & logging are the same as `doup add`'s.
- **Saving a YAML config removes sequence items in place.** When the saved sequence is the original with items taken
  out, the removed items are dropped along with their comments, & every other item keeps its own node & comments. Items
  are compared as they save, so one written in another form than it saves in (eg: `network: true`, saved as `network:
  {}`) still keeps its comments.
- **Saving a YAML config drops quoting a value no longer needs.** A value saved as another type than written (eg:
  `network: "false"`, saved as `network: false`) is written unquoted, so the file keeps its comments. This applies to
  every save, `doup add`'s included.
- **Out of scope**:
  - Removing or replacing the platform plugin.
  - Removing a plugin's `with` settings, or a top-level `with` key that only the removed plugin used.
  - Making config saves atomic, as lock writes are.
  - Every other command: `init`, `cache` & `self-update`.

## Capabilities

### New Capabilities

- `core/remove`: removing ecosystem plugins from a repo config & locking the result. Covers how each requested plugin is
  matched, found not present or rejected, the last-ecosystem check, checking & resolving everything before writing, &
  what removing reports.
- `cli/remove`: the `doup remove` command. Covers its flags & arguments, the report on stdout, exit statuses &
  interrupts.

### Modified Capabilities

- `config/loading`: gains "Saving keeps the comments of a sequence's other items". When items are removed from a
  sequence, the remaining items keep their comments, even one saved in another form than written, & the removed items'
  comments go with them. Its "Saving a config" requirement, which keeps a YAML file's quoting, now drops the quoting of
  a value saved as another type than written, so the file keeps its comments.

`core/lock` & `config/lock-file` already define what locking does & the file it writes, including pruning entries no
plugin uses. `cli/logging` already applies to every command.

## Impact

- **`projects/doup_config`**: `patchYAML`'s sequence patching aligns the updated sequence with the original when it is
  the original with items removed, instead of patching position by position. `save` gives it the original as it would
  save, so items are compared like with like. `patchInPlace` drops a scalar's quoting when its value changes type. No
  API changes.
- **`projects/doup_core`**:
  - A new `Remove` (with `RemoveOptions` & `RemoveReport`), re-exported from `lib.go`.
  - It reuses `planLock`, `loadRepoConfigFile`, `NoConfigError` & `ConfigWrittenError` from `Lock` & `Add`.
- **`projects/doup_cli`**:
  - A new `cmd/remove.go` with its unit tests, registered on the root command. It reuses the lock report's entry lines.
  - Its README documents `doup remove`.
  - Its `tests/` module gets end to end tests of `doup remove` against the official images on ghcr.io.
- **Dependencies**: none new.
- **ADRs**: none new. The change relies on
  [ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md),
  [ADR-0016](../../../docs/decisions/0016-describe-config-files-with-json-schema.md),
  [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md) &
  [ADR-0029](../../../docs/decisions/0029-talk-to-oci-registries-with-go-containerregistry.md).
