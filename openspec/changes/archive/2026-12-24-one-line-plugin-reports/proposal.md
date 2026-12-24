# Proposal

## Why

`doup add`, `doup remove` & `doup lock` print a report that says too much for a small edit: a table row per plugin asked
for, a `wrote <path>` line for the config, a row for every lock entry (even the ones kept as they were) & a `wrote
<path>` line for the lock (issue [#69](https://github.com/brad-jones/doup-openspec/issues/69)). The research in
`docs/research/add-remove-examples.md` compared npm, pnpm, Bun, Deno, Pixi & Cargo: none of them names the files it
writes at the normal log level, & Pixi gets it down to one `✔ Added deno >=2.9.10,<2.10` line per package. An earlier
attempt (PR #112, closed unmerged) only trimmed the table, which the research found still wasn't good enough.

## What Changes

- `doup add` writes one line per plugin asked for: `✔ Added <use> (<image>:<tag>@<short digest>)` for an added plugin, &
  `○ Skipped <use>, already present` for one the config already had. The added plugin's own lock entry is folded into
  its line rather than repeated below it.
- `doup remove` writes one line per plugin asked for: `✔ Removed <name>`, or `○ Skipped <as asked>, not present`. The
  removed plugin's lock entries are folded into its line.
- `doup add` & `doup remove` still write a line for any _other_ lock change the edit caused (an entry added for a plugin
  that wasn't locked yet, or an unused entry removed), in `doup lock`'s form. Entries kept as they were get no line.
- `doup lock` writes one line per locked plugin & removed entry, in config order then the removed entries: `✔ Added`, `✔
  Upgraded`, `○ Kept` & `✔ Removed`, each with the plugin's `use` & its pin in brackets. A removed entry is named after
  its image, eg: `javascript@^0.1`.
- No report says which files were written. The `wrote <path>`, `<path> is unchanged` & `<path> is up to date` lines go;
  each file written is logged at `debug` instead (seen with `-vv`). The `no plugins to lock` & dry run endings stay, as
  sentences: `No plugins to lock` & `Dry run: nothing written`.
- A dry run writes the same lines with `●` & `Would add` / `Would remove` in place of `✔ Added` / `✔ Removed`.
- Digests in a pin are shortened in reports to `sha256:` & their first 12 hex digits. `doup.lock` still holds them in
  full.
- The `doup self-update` report is unchanged. Its spec stops saying it lists plugins "as `doup lock` reports them", as
  that would no longer be true.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli/add`: the report's lines & what it no longer says (the files written, kept lock entries).
- `cli/remove`: the same, for removing.
- `cli/lock`: the report's lines, kept entries named by their `use`, removed entries named & pinned, no file line.
- `cli/self-update`: the report requirement is reworded to describe its own lines, without pointing at `doup lock`'s.
- `core/lock`: locking reports each locked plugin's `use` (& its id, when it has one), & each removed entry's name,
  image, requirement or tag, & digest, so a report can name & pin it.
- `core/remove`: removing reports the lock entry each removed plugin's `use` referred to, so it can be told apart from
  other removed entries.

## Assumptions

Made unattended by `openspec-factory`, for a human to confirm (the reasoning & rejected options are in `design.md`):

1. **No progress bar.** The research asks for one if adding downloads the image. It doesn't: adding & locking only list
   tags & read digests from the registry, so there is nothing to show progress for.
2. **`doup lock` keeps its `Kept` lines**, as the research's `doup lock` example has them, while `doup add` & `doup
   remove` hide kept entries, as their examples show only the plugins asked for.
3. **One style for every line**: a mark, a capitalized verb & a subject, like Pixi's. The research's `doup lock` example
   uses lowercase verbs & leaves the mark open; it is given the same style as `add` & `remove` for consistency.
4. **`Upgraded`, not `updated`**, to match `doup lock --upgrade`.
5. **`doup remove` names the plugin only** (`✔ Removed javascript`), as in the research, not its `use`.
6. **The files written are logged at `debug`**, rather than dropped altogether, so `-vv` still shows them.
7. **No ADR.** The line form, marks & short digest are what the user sees, so the specs hold them.
8. **A removed lock entry is named as a `use` would name its image**: an official plugin's short name, any other image's
   repository.

## Impact

- `projects/doup_cli/cmd/add.go`, `remove.go`, `lock.go`: new report writers; `self_update.go` adapts to the new shape
  of the lock report's removed entries without changing its output.
- `projects/doup_core/src/lock.go` (`LockedPlugin` gains `Use` & `ID`, `LockReport.Removed` becomes structured),
  `remove.go` (`RemovedPlugin` gains `Entry`) & `upgrade.go` (passes the structured removed entries on).
- Unit tests in `projects/doup_cli/cmd/` & `projects/doup_core/src/`, & the e2e tests in `projects/doup_cli/tests/e2e/`
  for `add`, `lock` & `remove`.
- `projects/doup_cli/README.md`: the `doup lock`, `doup add` & `doup remove` report examples, & the self-update report's
  wording.
- `projects/doup_core/README.md` (the `LockReport`, `RemoveReport` & `UpgradeReport` docs) &
  `projects/doup_core/tests/example_test.go` (`Example_lock` prints removed entries).
- No dependency, config, lock file or plugin interface change.
