# Proposal

## Why

`doup add`, `doup remove` & `doup lock` print reports that say much the same thing more than once, which is a lot of
noise for a small edit ([#69](https://github.com/brad-jones/doup-openspec/issues/69)). `doup add javascript` prints six
lines: the plugin it added, `wrote .../doup.yaml`, a `kept` row for every plugin it didn't touch, the lock row of the
plugin it added & `wrote .../doup.lock`. Only the first, the added lock row & the fact that both files were written
carry anything new.

## What Changes

- The lock part of the `doup lock`, `doup add` & `doup remove` reports lists only the entries that changed: plugins
  added or upgraded, & entries removed. Plugins whose entry was kept as it was are no longer listed, whatever the log
  level. `doup.lock` itself still records every pin.
- `doup add` & `doup remove` no longer print the config's `wrote <path>` line on its own, between the plugin rows & the
  lock rows. One last line says what became of both files: `wrote <config> & <lock>` when both were written, or `wrote
  <config>, <lock> is up to date` / `wrote <config>, no plugins to lock` when only the config was.
- `doup lock`'s last line, the dry run's `dry run: nothing written` & the `<config> is unchanged` line when nothing was
  added or removed stay as they are.
- Nothing changes in how or when files are written. Each file is already written at most once, the lock only when its
  content changed, & both only once everything has resolved (see design.md).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli/lock`: the report lists only added, upgraded & removed entries, not kept ones.
- `cli/add`: the report's lock part lists only changed entries, & the config's & the lock's "written" lines become one
  last line.
- `cli/remove`: the same as `cli/add`.
- `cli/self-update`: wording only. Its report no longer says it lists plugins "as `doup lock` reports them", since it
  still lists kept plugins, whose rows carry the "outside its range" note. Its behavior is unchanged.

## Impact

- `projects/doup_cli/cmd/lock.go`, `add.go` & `remove.go`: how the reports are written. `doup_core`'s reports (& so the
  `core/*` specs) are unchanged: locking still reports kept plugins, the CLI just doesn't print them.
- `projects/doup_cli/cmd/*_test.go` & `projects/doup_cli/tests/e2e/{add,lock,remove}_test.go`: the expected output.
- `projects/doup_cli/README.md`: the lock, add & remove report sections & their examples, & one sentence of the
  self-update report section.
- `projects/doup_cli/cmd/self_update.go`: one doc comment, no code.
- No dependencies, config, lock file or plugin interface changes.

## Assumptions

This plan was written unattended (openspec-factory). Decisions taken on the user's behalf, with their reasoning in
design.md:

- Kept entries are left out at every log level, rather than shown when `DEBUG` logging is on, as the issue also offered.
- The config's & the lock's lines are folded into one, rather than both dropped, so the report still says which files
  were written.
- An added plugin keeps both its config row (the `use` written) & its lock row (the tag & digest pinned).
- `doup lock` gets the same treatment as `doup add` & `doup remove`, as the issue suggests, since its rows are the lock
  part of their reports.
