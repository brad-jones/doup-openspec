# Design

## Context

See [proposal.md](proposal.md) for why, & the [core/remove](specs/core/remove/spec.md),
[cli/remove](specs/cli/remove/spec.md) & [config/loading](specs/config/loading/spec.md) specs for what. `doup add` built
almost everything `doup remove` needs:

| Piece                                           | What it gives `doup remove`                                                                                                                                        |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| [`doup_config`](../../../projects/doup_config/) | `FromFile` (the literal view), `DoupRepoPlugin.Name` & `Reference`, `ParsePluginRef` with `ImageRef.DefaultTag`, & `Save`, which patches YAML in place             |
| [`doup_core`](../../../projects/doup_core/)     | `loadRepoConfigFile`, `planLock` & `(*lockPlan).write`, `NoConfigError`, `PluginLockError` & `ConfigWrittenError`, & `Add`'s shape (options, report, span, errors) |
| [`doup_cli`](../../../projects/doup_cli/)       | The root command, `writeReportLine`, `writeLockEntries`, `lockFileLine`, `writeMasked`, & the `runAdd` seam & `fakes` hooks its unit tests swap for a fake         |

One gap shapes the design. `patchYAML`'s `patchSequence` edits a sequence by position: item `i` of the original is
patched into item `i` of the update, & then the tail is cut off. Removing `bun` from `[go, bun, npm]` patches `npm`'s
values into `bun`'s node, which still has `bun`'s comments, & then drops `npm`'s node along with `npm`'s comments. The
saved file reads back right, so `patchYAML`'s read back check passes, but the comments end up on the wrong plugins.

A second gap is in `patchInPlace`. When it patches a scalar it keeps the original's quoting, even when the value is
saved as another type. A plugin's `network: "false"` (or `cache: "true"`), valid as the schema allows the strings, saves
as the boolean `false`, but the patched node stays `"false"`, which reads back as a string. The read back check then
fails, & `save` falls back to writing the whole file without a single comment. This already happens today when `doup
add` saves such a config, & D1's alignment would hit it on every kept item written that way.

Constraints from the ADRs:

- The command is a cobra command on the fang root & stays thin
  ([ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md)).
- The config is edited in its own file & format, & keeps its comments
  ([ADR-0016](../../../docs/decisions/0016-describe-config-files-with-json-schema.md)).
- `use` syntax, short names & what is locked follow
  [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md).
- Registry credentials come only from the docker config
  ([ADR-0029](../../../docs/decisions/0029-talk-to-oci-registries-with-go-containerregistry.md)). They're only needed
  when another plugin isn't locked yet.

## Goals / Non-Goals

**Goals:**

- Every check, & every registry call the lock needs, happens before either file is written.
- Removing an ecosystem keeps every other ecosystem's comments with that ecosystem.
- `doup add` & `doup lock` behave exactly as their specs say. Their existing tests pass unchanged.
- Every `core/remove` scenario is unit tested in `doup_core` against the fake registry. Scenarios written with official
  short names (eg: `go@^0.1`) are adapted, as `add_test.go` does, to images on the fake registry, digest pinned plugins
  or entries already in `doup.lock`, so no unit test reaches ghcr.io & "no registry is reached" is really observed.
  Every `cli/remove` scenario that doesn't need a registry is unit tested in `doup_cli/cmd` with `Remove` swapped for a
  fake.
- The binary is tested end to end against the real official images, with nothing but the network.

**Non-Goals:**

- Progress lines. Like `Add`, `Remove` emits no events.
- Tidying up after a removed plugin, eg: a top-level `with` key only it used, or `.doup/` scripts.
- A general sequence diff in `patchYAML`. Only pure removals are aligned (D1).
- Saving a config (eg: a scalar's quoting) differently than today, beyond D1's alignment & a scalar that changes type.

## Decisions

### D1. `patchSequence` aligns pure removals

When the updated sequence is shorter than the original, `patchSequence` first checks whether `updated` is a subsequence
of the original. It walks the original's items greedily, matching each item of `updated` in order with
`reflect.DeepEqual`. If every item of `updated` matches, the sequence node's `Content` becomes just the matched original
nodes, in order. The removed nodes are dropped along with their comments. A kept node whose raw value differs from its
updated item is patched in place with `patchInPlace`, exactly as an unaligned item is today, so it keeps its comments.
Otherwise the positional patch runs as it does today.

The match can't compare the raw original items, because some valid items don't save as written: `network: true` (or
`"true"`) saves as `network: {}`, `network: "false"` as `network: false`, & a `with` number like `1.0` as `1`. Compared
raw, a kept item like that would never match. The walk would fail & fall back to the positional patch, & the comments
would land on the wrong plugins with no error, as the saved file still reads back right. So the match compares the
original's items _as they save_:

- `save` (in `config_file.go`) builds a normalized original. `save` takes the config as `any`, so it makes the fresh
  value with `reflect.New(reflect.TypeOf(config).Elem())`, a `*DoupRepoConfigFile` or `*DoupBotConfigFile`. It decodes
  the original bytes into that value the way `decode` does (`decodeYAML`, then a JSON round trip with `decodeOptions`,
  no schema check & no hydration), & serializes it with `toYAML`. When any step fails, there is no normalized original
  (nil).
- `patchYAML` becomes `patchYAML(original, normalized, updated []byte)`, & threads the decoded normalized value through
  `patchMapping`, `patchInPlace` & `patchSequence` alongside `old` & `updated`. A nil `normalized` (or one that doesn't
  parse) means there is none, so every level uses `old`. Where it is missing or of another shape at some level, that
  level uses `old`. The two existing `patchYAML` calls in `src/yaml_test.go` only gain a `nil` argument. Their
  assertions stay as they are.
- Only the alignment uses the normalized values. Whether a value changed, & what is patched in place, still compares the
  raw `old` with `updated`, so `patchYAML`'s read back check is unchanged. A normalized `network: {}` that is left as
  the original `network: true` wouldn't read back the same, so `patchInPlace` patches it to `{}`, as `Save` already does
  today.

Sequences keep their length & order through the round trip, so the normalized original's items line up one to one with
the original's. Where a normalized sequence's length differs anyway, that sequence uses `old`.

A kept item patched in place must also read back as saved, or the whole patch is thrown away (see Context). So
`patchInPlace`, when it patches a scalar whose decoded value changes type (`reflect.TypeOf(old) !=
reflect.TypeOf(updated)`, eg: the string `"false"` becoming the boolean `false`), takes the new node's style along with
its value & tag, dropping quoting the value no longer needs. A scalar that keeps its type keeps its quoting, as today.
This applies to every save, so `doup add` keeps a config's comments in this case too. A prototype of D1 with this fix
kept every comment for `network: true`, `network: "false"` & a `with` value of `1.0`, & without it lost every comment
for `network: "false"`.

This covers block & flow sequences alike, & any sequence in any config, not just `ecosystems`. When identical items
repeat, the greedy walk keeps the earliest ones. They read back the same either way, so only which copy's comments
survive can differ.

_Alternative: match the raw original items._ It is simpler, but silently misplaces comments for the valid configs above,
breaking the core/remove "Comments kept on a value saved in another form" scenario.

_Alternative: leave `patchInPlace`'s quoting alone & make `patchYAML` retry without the alignment._ The positional patch
hits the same quoted scalar, so it would fail too & still lose every comment.

_Alternative: a full LCS diff of old & updated._ It would also align a removal mixed with edits, but nothing produces
that today. `Remove` only drops items, & `Add` only appends. It costs more code & tests for no caller.

_Alternative: remove the YAML nodes in `doup_core`._ That would leak YAML into `doup_core` & bypass `Save`, which is the
one place that keeps formatting.

### D2. `Remove` in `doup_core`

```text
Remove(ctx, RemoveOptions{StartDir, Plugins, DryRun, Registry, Logger})
  |
  | 0. no plugins                 -> ErrNoPluginsToRemove (before looking for a config)
  | 1. loadRepoConfigFile         no config -> NoConfigError (shared with Lock & Add)
  |                               doesn't load (eg: a script missing) -> FromFile's error
  | 2. for each requested plugin, in order (no registry, nothing written):
  |      equals the platform's Name()                  -> UnremovablePluginError (platform)
  |      equals an ecosystem's Name()                  -> match that one
  |      else ParsePluginRef(p, RoleEcosystem)         invalid -> its parse error
  |        image, !DefaultTag (tag, range or digest)   -> UnremovablePluginError (version)
  |        official .../platform-*, or the platform's
  |        image repository                            -> UnremovablePluginError (platform)
  |        image: ecosystems with that Image.Repository
  |          one  -> match it
  |          many -> UnremovablePluginError (ambiguous, naming each)
  |        script with the same path as the platform's
  |          `use` (filepath.Clean of both)            -> UnremovablePluginError (platform)
  |        script: ecosystem whose `use` is a script with the
  |          same path (filepath.Clean of both)        -> match it
  |        none                                        -> not present
  | 3. any removed & no ecosystem left -> LastEcosystemError{ConfigPath}
  | 4. none removed                    -> report, nothing resolved or written
  | 5. config.Ecosystems = the ecosystems not matched, in order
  | 6. planLock(edited config)  any failure -> returned, nothing written
  | 7. DryRun? -> report (Written false)
  | 8. ctx.Err() != nil -> returned, nothing written
  |    config.Save(), then plan.write()
  |      lock write fails -> ConfigWrittenError (shared with Add)
  v
RemoveReport{ConfigPath, Plugins []RemovedPlugin, Written, DryRun, Lock *LockReport}
RemovedPlugin{Requested, Name, Use, Status (RemoveRemoved | RemoveNotPresent)}
```

- Every requested plugin goes through step 2 before step 3 runs. So a rejected plugin anywhere in the list fails the
  whole request, & nothing is written. Within one plugin the checks run in the order above, so eg: `github@^0.1` fails
  as versioned, not as the platform. Tests assert the error the order gives.
- A name match is exact & checked first, so an `id` or derived name always wins. Names are unique in a loaded config
  (the repo-config capability), so a name picks at most one ecosystem. Ids (`^[a-z][a-z0-9-]*$`) & names derived from an
  image never contain `@` or `:`, so a versioned image reference never matches one of those & reaches the version check.
  A script's derived name is its file name, which may (eg: `./a@b.ts` is `a@b`), & then the name match wins, as it
  should.
- Image matching compares `Image.Repository` after short names are expanded, so `go` &
  `ghcr.io/brad-jones/doup-openspec/ecosystem-go` match `go@^0.1`, `ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.1.0`
  & an `id: go-frontend` instance alike. Script ecosystems have no image, so they never match an image.
- A script `PLUGIN` is read as a `use` is, relative to the config's dir, not the current dir (or `--dir`). It matches
  the script ecosystem whose `use`, cleaned, is the same path. The comparison is textual, against `use` as written, not
  against the resolved `Reference().Script.Path`. The platform may be a script too, & a `PLUGIN` with its path is
  rejected as the platform rather than reported as not present.
- The config must load to be edited, as for `Lock` & `Add`. Loading checks that every script plugin's file exists, so a
  config whose script was deleted before its plugin was removed fails with `FromFile`'s `ScriptNotFoundError`, naming
  the script, & nothing is written. The user removes the plugin first, or edits the config by hand. Loading without
  those checks would need a new `doup_config` option, which is out of scope.
- A plugin asked for twice matches the same ecosystem again. Each request gets its own `RemovedPlugin` with the same
  `Name` & `Use`, & the ecosystem is removed once.
- For a not present plugin, `Name` is the parsed reference's `Name()` (for a plain name, the name itself) & `Use` is
  empty.
- The new error types:
  - `UnremovablePluginError{Plugin, Reason}` gives "cannot remove plugin %q: %s". The reasons are "plugins are removed
    by name alone, eg: `<name>`", "it is the platform, only ecosystem plugins can be removed" & "it is ambiguous, more
    than one ecosystem uses its image: `<a>`, `<b>`, remove one by its name".
  - `LastEcosystemError{ConfigPath}` gives "removing the plugins would leave %s without an ecosystem, it needs at least
    one".
  - Errors name plugins & ecosystems by the requested text & their names. Ids & `use`s must be written literally (the
    repo schema forbids `${env:...}` in them) & are never secret, so this keeps to config/loading's "Errors never
    contain config values", as `Add`'s errors do.
- Step 8 checks the context once more before writing, so an interrupt that lands after resolving still writes nothing.
  Once `Save` has started, the writes run to the end.
- `ConfigWrittenError`'s doc comment is updated to say `Add` & `Remove` return it. Its message ("`doup lock` retries")
  fits both.
- `Remove` runs under a span named `remove`, as `Add` does under `add`.
- `lib.go` re-exports `Remove`, `RemoveOptions`, `RemoveReport`, `RemovedPlugin`, `RemoveStatus` & its constants,
  `UnremovablePluginError`, `LastEcosystemError` & `ErrNoPluginsToRemove`.

### D3. The edited config is valid by construction

`Remove` only takes ecosystems out. Names stay unique, the platform is untouched, & step 3 keeps at least one ecosystem,
so the edited config still satisfies the schema & the name rules without being reloaded. That matches `Add`'s D4 (see
[its design](../archive/2026-12-16-add-doup-add-command/design.md)). A unit test reloads every saved config with
`FromFile` to hold this.

### D4. `cmd/remove.go`, a thin command reusing the lock report

`cmd/remove.go` holds `removeCommand()` & `remove()`, & is registered after `add`. The app gets a `runRemove
func(context.Context, doupcore.RemoveOptions) (*doupcore.RemoveReport, error)` seam that defaults to `doupcore.Remove`.
`fakes`/`run` in the test helpers gain a `remove` hook, as for `add`.

- `Args: cobra.MinimumNArgs(1)`. The flags are `--dir DIR` & `--dry-run`, worded as `add`'s are.
- The report goes to stdout through the same color profile & masking as `writeAddReport`:

  ```text
    removed       bun  bun@^0.1
    not present   npm
  wrote /repo/doup.yaml
    kept          github  ghcr.io/brad-jones/doup-openspec/platform-github:0.1.1@sha256:5b10…
    kept          go      ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.1.7@sha256:9122…
    removed               ghcr.io/brad-jones/doup-openspec/ecosystem-bun@^0.1
  wrote /repo/doup.lock
  ```

  The status column fits `would remove` & `not present` (`len("would remove") + 2`). A `not present` line has no `use`,
  so it ends at the name with no trailing spaces. `writeReportLine` always pads the name, so the line is trimmed or
  written without the name's padding. A dry run says `would remove`, & ends with `dry run: nothing written` in place of
  both `wrote` lines. When nothing was removed, the report is the `not present` lines & then `/repo/doup.yaml is
  unchanged`, with no lock section. `removed` is styled like `added`, & `not present` like `present`.
- Errors go back unchanged to fang's handler, masked & with their whole chain, as with `add`.

### D5. End to end tests against the official images

`projects/doup_cli/tests/remove_test.go` builds `doup` & runs it as `add_test.go` does, with an empty docker config,
against a temp repo. That repo's `doup.yaml` uses `github@^0.1`, `go@^0.1` & the pinned placeholder ecosystem from
`add_test.go`, each ecosystem under its own comment. The tests cover:

- `doup lock`, then `doup remove go`. `go` & its comment are gone, the placeholder & its comment are kept, & the lock
  keeps `github` & reports `go`'s entry removed.
- `doup lock`, then `doup remove go --dry-run`. Neither file's bytes change.
- `doup remove bun`. It exits `0`, reports `bun` as not present & `doup.yaml` as unchanged, & leaves both files as they
  were.

Like the other end to end tests, they never name an exact release & are skipped by `go test -short`.

## Risks / Trade-offs

- [YAML attaches a comment directly under `ecosystems:` to the first item, as its head comment, along with that item's
  own comment] → Removing the first ecosystem also drops a comment meant for the whole list. Only that one comment is at
  risk, & the file is tracked by git. The unit test that removes the first item pins the behavior so it doesn't change
  unnoticed.
- [Locking the whole edited config can reach a registry, & fail, on a plugin the user didn't ask about] → That only
  happens when another plugin isn't locked yet. The error names that plugin, & both files stay as they were. It is
  `Add`'s trade-off too: neither command leaves a config that `doup lock` would reject.
- [Script `PLUGIN`s are compared as text] → `./x/../apm.ts` matches `./apm.ts` after cleaning, but a path that only
  resolves the same through a symlink doesn't match. Removing by name (`apm`) always works.
- [A script deleted before its plugin is removed] → The config no longer loads, so `doup remove` fails naming the
  missing script & writes nothing, as `doup lock` would. The error says which script, & the README says to remove the
  plugin first or edit the config by hand.
- [The normalized original can't be built, eg: a value the config type can't decode] → The alignment falls back to the
  raw original items, & at worst to the positional patch as today. The saved file still reads back right.
- [The config is saved with a plain write, not atomically like the lock] → As with `Add`, a crash mid-save could
  truncate `doup.yaml`, which git can recover. Atomic saves are out of scope.

## Migration Plan

Rolling back is reverting the change: `doup remove` goes away, `save` no longer builds a normalized original,
`patchSequence` goes back to patching by position, & `patchInPlace` keeps a scalar's quoting whatever its type.
