# Design

## Context

See proposal.md for why. Today, in `projects/doup_cli/cmd/`:

- `lock.go`'s `writeLockEntries` writes a line for every plugin in `doup_core`'s `LockReport.Plugins` (kept, added or
  upgraded) & every `Removed` entry. `lockFileLine` writes the last line: `wrote <lock>`, `<lock> is up to date` or `no
  plugins to lock`.
- `add.go`'s `writeAddReport` & `remove.go`'s `writeRemoveReport` write the plugin rows, then `wrote <config>` when the
  config was written, then `writeLockEntries` & `lockFileLine`. With nothing to edit they end at `<config> is
  unchanged`; in a dry run they end at `dry run: nothing written`.

`doup_core`'s `Add` & `Remove` (`addPlugins`, `Remove`) resolve the plugins & plan the lock (`planLock`) before writing
anything. Then they save the config once & write the lock once, & `lockPlan.write` skips the lock when its content is
unchanged. When the lock fails after the config was written, they return a `ConfigWrittenError`, which relies on that
order.

## Goals / Non-Goals

**Goals:**

- The reports carry each fact once: what was asked for, what changed in the lock, & which files were written.

**Non-Goals:**

- Changing `doup_core`'s reports or the `core/*` specs. Locking still reports kept plugins. Only the CLI leaves them
  out, so other callers (eg: a future JSON output) can still see every pin.
- Changing how or when either file is written (issue #69's third point). See the decision below.
- `doup self-update`'s report, whose writer isn't touched. It keeps listing kept plugins, as their rows carry the
  "outside its range" note its spec requires, & keeps its own `wrote` line per file. It isn't part of issue #69.
- A machine-readable report format, or a flag to list every pin. `doup.lock` is that list.

## Decisions

No ADR is created or relied on. Each decision below is either the report's observable format, which the `cli/add`,
`cli/lock` & `cli/remove` specs hold, or how this change is built.

### Leave kept entries out of the report, at every log level

`writeLockEntries` skips plugins whose `Status` is `LockKept`, for `doup lock`, `doup add` & `doup remove` alike. The
name column is as wide as the longest name it does print, so a long name that is only kept doesn't pad the others. When
no plugin row is printed at all, the name column is dropped, so `removed` rows go straight from their status to the
entry, as they do today when no plugin is locked. Whether the lock has nothing to lock still depends on the whole
report, not on the lines printed, so an up to date lock still says `<lock> is up to date` rather than `no plugins to
lock`. A lock rewritten without any entry changing (eg: one reformatted by hand) prints no rows, only `wrote <lock>`.

- _Alternative: list kept entries only when logging at `debug` (`-vv`), as the issue also suggested._ The report goes to
  standard output & logs to standard error (see the `cli/logging` spec), so the report would change with a flag that is
  meant to change only the logs. A script capturing standard output would also see different output at different log
  levels. Anyone who needs every pin can read `doup.lock`.
- _Alternative: leave `doup lock`'s own report as it is & only trim `add`'s & `remove`'s._ `add` & `remove` print the
  lock part "as `doup lock` writes it", so they would need a second way of printing it. A `doup lock` that changed
  nothing would also still print a row per plugin to say so.

### One last line for both files in `add` & `remove`

The separate `wrote <config>` line is dropped. When the config was written, the last line says so together with what
became of the lock, using the same full paths as today:

| Lock            | Last line                              |
| --------------- | -------------------------------------- |
| written         | `wrote <config> & <lock>`              |
| unchanged       | `wrote <config>, <lock> is up to date` |
| nothing to lock | `wrote <config>, no plugins to lock`   |

A helper next to `lockFileLine` builds it, so `doup lock`'s last line & this one can't say the same thing differently.
The dry run's `dry run: nothing written` & the unchanged `<config> is unchanged` stay as they are.

- _Alternative: drop both `wrote` lines._ The report would no longer say which files were written, & the lock can be
  unchanged after a config edit (eg: a plugin pinned to a digest), which the user can't tell from the rows alone.
- _Alternative: write only the directory, eg: `wrote doup.yaml & doup.lock in /repo`._ The config's name varies
  (`doup.{json,yaml,yml}`), & full paths keep the last line's paths the same as `doup lock`'s.

### An added plugin keeps both its rows

`doup add javascript` still prints its config row (`added  javascript  javascript@^0.1.6`) & its lock row (`added
javascript  ghcr.io/.../ecosystem-javascript:0.1.6@sha256:...`). They say different things, the `use` written & the pin.
They are also not one to one: the lock part can list plugins that were not asked for (one that wasn't locked yet, or the
implicit `doup` ecosystem) & removed entries.

- _Alternative: one row per added plugin, eg: `added  javascript  javascript@^0.1.6 -> <image>:<tag>@<digest>`._ It
  would need the config & lock rows matched up, & would still need separate rows for the other lock changes, so the
  report would have two row formats instead of one.

### Writing stays as it is

Issue #69 asked whether `doup add` writes twice. It doesn't: the config & the lock are two files, each written at most
once, & only after everything has resolved. The lock isn't written at all when its content didn't change, & neither file
is when every plugin was present. The config is written before the lock so that a lock that can't be written leaves a
config that `doup lock` can retry from, as `ConfigWrittenError` says. Nothing in `doup_core` changes.

## Risks / Trade-offs

- [A user can no longer see from `doup lock` which version a kept plugin is pinned to] → `doup.lock` is plain TOML &
  committed, & `doup lock --upgrade` reports the new pin of any plugin it changes.
- [Scripts that parse the report break] → doup has no users yet, & standard output's format isn't a stable interface.

## Migration Plan

Rolling back is reverting the change's commits. No file format changes.
