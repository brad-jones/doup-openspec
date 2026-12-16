# Design

## Context

See [proposal.md](proposal.md) for why, & the [core/add](specs/core/add/spec.md) & [cli/add](specs/cli/add/spec.md)
specs for what. Almost everything `doup add` needs already exists:

| Piece                                               | What it gives `doup add`                                                                                                                                            |
| --------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`doup_config`](../../../projects/doup_config/)     | `LocateFile`, `FromFile` (the literal view), `ParsePluginRef`, `PluginRef.Name`, `Range.HighestMatchingTag`, & `Save`, which patches YAML in place to keep comments |
| [`doup_core`](../../../projects/doup_core/)         | `Lock`, which locates & loads the config, plans every entry against the registry, then writes `doup.lock`, & its errors (`NoConfigError`, `PluginLockError`, …)     |
| [`doup_registry`](../../../projects/doup_registry/) | `ListTags` & `Resolve`, with docker config credentials & an anonymous fallback                                                                                      |
| [`doup_cli`](../../../projects/doup_cli/)           | The root command, `writeLockReport`, & the `runLock` seam its unit tests swap for a fake                                                                            |

Two gaps shape the design:

- `Lock` locates, loads & writes in one call, so it can't lock a config that only exists in memory. `Add` needs to lock
  the _edited_ config before writing anything.
- A parsed `ImageRef` can't tell `go` from `go:latest`: `Tag` defaults to `latest`. `Add` needs to know whether a
  version was given.

The official images on ghcr.io today are `platform-github` & `ecosystem-go`, so `ecosystem-go` is the only official
ecosystem an end to end test can add.

Constraints from the ADRs:

- The command is a cobra command on the fang root & stays thin
  ([ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md)).
- The config is edited in its own file & format, & keeps its comments
  ([ADR-0016](../../../docs/decisions/0016-describe-config-files-with-json-schema.md)).
- `use` syntax, short names, npm ranges & what is locked are
  [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)'s. This is why the pin is
  `^<version>`, not a bare `<version>` as in Rust doup, where wkg read a bare version as a caret range.
- Registry credentials come only from the docker config
  ([ADR-0029](../../../docs/decisions/0029-talk-to-oci-registries-with-go-containerregistry.md)).

## Goals / Non-Goals

**Goals:**

- Every registry call `add` makes, for the new plugins & for the lock, happens before either file is written.
- `doup lock` behaves exactly as `cli/lock` & `core/lock` specify. Its existing tests pass unchanged.
- Every `core/add` scenario is unit tested in `doup_core` against a fake registry, & every `cli/add` scenario that
  doesn't need a registry is unit tested in `doup_cli/cmd` with `Add` swapped for a fake.
- The binary is tested end to end against the real `ecosystem-go` image, with nothing but the network.

**Non-Goals:**

- Progress lines. Like `Lock`, `Add` emits no events. `-v`/`-vv` show the registry's logs.
- Loading the bot config. Adding is about a repo config, & its credentials are the docker config's.
- Validating the edited config by reloading it (see D4).

## Decisions

### D1. Split `Lock` into a plan & a write

`doup_core`'s `Lock` becomes two internal steps:

- `planLock(ctx, config, opts) (*lockPlan, error)` takes a loaded `*doupconfig.DoupRepoConfigFile`, reads the lock
  beside it, keeps, resolves & prunes entries exactly as `Lock` does today, & returns the `LockReport` (with `Written`
  false), the marshalled lock & whether its bytes changed. It writes nothing.
- `(*lockPlan).write()` writes the lock when it changed, & sets `Written`.

`Lock` is then: locate, `FromFile`, `planLock`, `write`. Its behavior, errors & report are unchanged, so `core/lock`
needs no delta & its tests are the regression check. `Add` calls `planLock` on the edited config.

_Alternative: call `Lock` after saving the config, as Rust doup did._ It's simpler, but a registry failure while locking
would leave `doup.yaml` edited with no lock for it. The spec rules that out.

_Alternative: give `LockOptions` a `Config` & a `DryRun`._ That would widen `Lock`'s public API for one caller's needs.
The split keeps the public surface to one new function, `Add`.

### D2. `ImageRef` records whether its tag was given

`doup_config`'s `ImageRef` gains `DefaultTag bool`: true when `Tag` is `latest` only because the reference gave no tag,
digest or range (`go`, `ghcr.io/acme/foo`, `localhost:5000/foo`). `go:latest` & `go@latest` leave it false. A reference
is unversioned when `DefaultTag` is true.

_Alternative: sniff the string `Add` was given._ That means re-implementing the `:`-tag vs registry-port rules
`ParsePluginRef` already owns, which is how they'd drift apart.

### D3. `Add` in `doup_core`

```text
Add(ctx, AddOptions{StartDir, Plugins, DryRun, Registry, Logger})
  |
  | 1. locate + FromFile        no config -> NoConfigError (shared with Lock)
  | 2. for each requested plugin, in order (no registry yet):
  |      ParsePluginRef(p, RoleEcosystem)      invalid -> its parse error
  |      script                                -> UnsupportedPluginError
  |      official .../platform-*               -> UnsupportedPluginError
  |      not present, but the platform's name   -> UnsupportedPluginError
  |      same Name() or Image.Repository as an
  |      ecosystem, or as one added earlier    -> present (existing use)
  |      else                                  -> new
  | 3. no new plugins?          -> report, nothing resolved or written
  | 4. new + DefaultTag: ListTags, HighestMatchingTag of `*` (errgroup, lockConcurrency)
  |      found  -> use = p + "@^" + tag
  |      none   -> use = p, NoVersionTags
  |      failed -> PluginLockError{Plugin: name}
  | 5. append new ecosystems to config.Ecosystems, in order
  | 6. planLock(edited config)  any failure -> returned, nothing written
  | 7. DryRun? -> report (Written false)
  | 8. config.Save(), then plan.write()
  |      lock write fails -> ConfigWrittenError: "wrote <config> but failed to write
  |                          <lock>, `doup lock` retries", wrapping the cause
  v
AddReport{ConfigPath, Plugins []AddedPlugin, Written, DryRun, Lock *LockReport}
AddedPlugin{Requested, Name, Use, Status (AddAdded | AddPresent), NoVersionTags}
```

- The present check compares image repositories after short names are expanded, so `go`,
  `ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.1.0` & `go@^0.2` all match each other. A script ecosystem already in
  the config has no image, so it only matches by name.
- A plugin given twice is matched against the earlier one in step 2. Once step 4 has pinned the first, the later one's
  `Use` is set to the first's final `use`, so the report matches the spec's "Asked for twice" scenario.
- A plugin that was given a version is written byte for byte as given. Only unversioned plugins are rewritten.
- `UnsupportedPluginError{Plugin, Use, Reason}` mirrors `doup_host`'s wording: "script plugins are not supported yet,
  add it to the config by hand", "it is a platform plugin, only ecosystem plugins can be added" & "its name, `<name>`,
  is the platform's, add it to the config by hand with an `id`".
- `Add` runs under a span named `add`, as `Lock` does under `lock`.
- `Add` given no plugins fails with `ErrNoPluginsToAdd`, before looking for a config.
- `lib.go` re-exports `Add`, `AddOptions`, `AddReport`, `AddedPlugin`, `AddStatus` & its constants,
  `UnsupportedPluginError`, `ConfigWrittenError` & `ErrNoPluginsToAdd`.

### D4. The edited config is valid by construction

`Add` only appends ecosystems with a parsed `use` & no `with`, `network` or `id`. The present check rules out a name
clash with any ecosystem, & a new plugin with the platform's name is rejected, so no name can clash. So the edited
config satisfies the schema & the name rules without being reloaded. A unit test reloads every saved config with
`FromFile` to hold this.

_Alternative: reload the serialized config before writing._ `FromYAML`/`FromJSON` resolve scripts against the current
dir, not the config's, so a config that already has a script plugin would fail when run from elsewhere. Fixing that
means a new `doup_config` entry point, for a check that can't fail today.

### D5. `cmd/add.go`, a thin command reusing the lock report

`cmd/add.go` holds `addCommand()` & `add()`, & is registered beside `update` & `lock`. The app gets a `runAdd
func(context.Context, doupcore.AddOptions) (*doupcore.AddReport, error)` seam defaulting to `doupcore.Add`, &
`fakes`/`run` in the test helpers gain an `add` hook, as for `lock`.

- `Args: cobra.MinimumNArgs(1)`. The flags are `--dir DIR` & `--dry-run`.
- The report goes to stdout through the same color profile & masking as `writeLockReport`:

  ```text
    added      go    go@^0.1.7
    added      foo   ghcr.io/acme/foo  (no version tags, using latest)
    present    npm   npm@^2.0
  wrote /repo/doup.yaml
    kept       github  ghcr.io/brad-jones/doup-openspec/platform-github:0.1.1@sha256:5b10…
    added      go      ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.1.7@sha256:9122…
  wrote /repo/doup.lock
  ```

  A dry run says `would add`, & ends with `dry run: nothing written`, in place of both `wrote` lines. With nothing to
  add it's the `present` lines & `/repo/doup.yaml is unchanged`, with no lock section.
- `writeLockReport` is split into its entry lines & its last line, so `add` reuses the entries & writes its own last
  line in a dry run. `doup lock`'s output is unchanged.
- Errors go back unchanged to fang's handler, masked & with their whole chain, as with `lock`.

### D6. End to end tests against `ecosystem-go`

`projects/doup_cli/tests/add_test.go` builds `doup`, as `lock_test.go` does, & runs it with an empty docker config
against a temp repo. That repo's `doup.yaml` uses `github@^0.1`, plus one placeholder ecosystem pinned to a digest, so
it is valid but never locked or reached. The tests cover:

- `doup add go`: written as `go@^0.1.<n>`, comments kept, & both `github` & `go` locked;
- `--dry-run`: neither file changed;
- `doup add ghcr.io/brad-jones/doup-openspec-does-not-exist/missing`: fails, & neither file changed. It is outside the
  official namespace, so no future official image can ever make it exist.

Like `lock_test.go`, they never name an exact release & are skipped by `go test -short`.

## Risks / Trade-offs

- [The config is saved with a plain write, not atomically like the lock] → A crash mid-save could truncate `doup.yaml`.
  It is tracked by git, so it can be recovered, & atomic config saves are out of scope (proposal).
- [Config written, then the lock write fails] → Only a local disk failure can cause it, as every registry call is
  already done. The `ConfigWrittenError` says so & that `doup lock` finishes the job.
- [An unversioned plugin's tags are listed twice: once to pin it, once by `planLock`] → It's one extra registry call per
  new plugin. If a release lands in between, the lock picks the newer tag, which is still in the written range.
- [Locking the whole config can fail on a plugin the user didn't ask to add] → The error names that plugin, & both files
  stay as they were. The spec makes this deliberate: `add` never leaves a config that `doup lock` would reject.
- [Same-image matching stops `add` from adding a second instance of a plugin] → Adding a second instance on purpose
  means giving it an `id`, which is done by hand until an `--id` flag exists.

## Migration Plan

Rolling back is reverting the change: `doup add` goes away, & `Lock` goes back to a single function with the same
behavior.
