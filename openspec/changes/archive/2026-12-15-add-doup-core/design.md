# Design

## Context

See proposal.md for why. Everything `doup_core` builds on exists:

| Module                                              | What core uses                                                                                                                                                                                                                         |
| --------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`doup_config`](../../../projects/doup_config/)     | `Load` / `LoadBotOrDefault` & their options, `LocateFile`, `FromFile` (the literal view), `LoadLock`, `DoupLockFile.Find`/`Insert`/`Retain`/`Write`, `PluginRef`, `Range.HighestMatchingTag`, `RepoEnvPrefix`, `DoupBotAuth.ForOrigin` |
| [`doup_host`](../../../projects/doup_host/)         | `New`, `Resolve`, `LoadEcosystem`/`LoadPlatform`, `Start`, the typed calls, `IsUnsupported`, its errors                                                                                                                                |
| [`doup_git`](../../../projects/doup_git/)           | `Clone`, `DiscoverLocal`, `SameRepo`, `RedactURL`, `RemoteHeads`, `BranchStatusIsolated`, `WorktreeAddAt`, `Commit`, `PushForce`, `DeleteRemoteBranchAt`, `UpdateBranch`, `BranchPrefix`, `Identity`                                   |
| [`doup_registry`](../../../projects/doup_registry/) | `New`, `ListTags`, `Resolve`                                                                                                                                                                                                           |
| [`doup_sandbox`](../../../projects/doup_sandbox/)   | `OpenDocker`, when the caller gives no runtime                                                                                                                                                                                         |

The design is a port of the Rust version's [`core`](https://github.com/brad-jones/doup/tree/master/projects/core) &
doup-bun's [`@doup/core`](https://github.com/brad-jones/doup-bun/tree/master/projects/doup-core). Both have the same
pipeline, reconciliation, pull request content & fingerprints, & doup-bun already ran container plugins behind a shared
proxy. Where this design says "ported", it keeps their behaviour & wording unless the specs say otherwise.

Constraints from the ADRs: plugins are containers reached only through `doup_host`
([ADR-0002](../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md),
[ADR-0025](../../../docs/decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)), one proxy
is shared by every plugin ([ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md)), git goes through
`doup_git` ([ADR-0019](../../../docs/decisions/0019-drive-git-through-the-git-cli.md)), plugins run only what was locked
([ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)), core joins config with
the registry & host without coupling them ([ADR-0018](../../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md)),
& logging & tracing use slog & OpenTelemetry
([ADR-0011](../../../docs/decisions/0011-log-with-slog-and-trace-with-opentelemetry.md)).

## Goals / Non-Goals

**Goals:**

- A Go API that the CLI maps onto one to one: `doup update [--dry-run] [--local [DIR]]` & `doup lock [--upgrade
  [PLUGIN...]]`, with nothing left for the CLI to decide beyond flags, rendering & exit codes.
- The whole pipeline testable without Docker or a network: real git remotes on disk, fake plugins & an in-memory
  registry.
- Every git, plugin & registry error mapped into the report with its stage, never a panic or a half-finished run.

**Non-Goals:**

- Rendering of any kind: the report & events are data. Text, colours & spinners are the CLI's.
- Caching plugin answers (lookups, release notes) across runs, see D12.
- Retrying failed actions within a run. The next run reconciles again from scratch.

## Decisions

### D1. Module layout

A library, `projects/doup_core` (package `doupcore`), with `projects/doup_core/tests`. Both are registered in `go.work`.

| File                         | Holds                                                                          |
| ---------------------------- | ------------------------------------------------------------------------------ |
| `lib.go`                     | Re-exports only.                                                               |
| `src/update.go`              | `Update`, `UpdateLocal`, `Options`, the run: host, semaphores, repos, cleanup. |
| `src/repo.go`                | One repo's pipeline, stage by stage.                                           |
| `src/local.go`               | Finding the checkout, matching the bot repo, loading the local config.         |
| `src/plugins.go`             | `PluginLoader` & friends (D3), & the `doup_host` backed loader.                |
| `src/observe.go`             | Branch inspection (platform or git), open & closed pull requests.              |
| `src/reconcile.go`           | `reconcile(RepoState) []Action`, pure.                                         |
| `src/action.go`, `reason.go` | `Action`, its kinds & the typed reasons, with `Describe` & `Reason.String`.    |
| `src/execute.go`             | Carrying out actions in order, with the per-clone write lock (D5).             |
| `src/content.go`             | Title, commit message, body & close comment.                                   |
| `src/release_notes.go`       | Fetching once per dependency, lenient versions, filtering & trimming.          |
| `src/fingerprint.go`         | `HostRevision`, building & comparing fingerprints.                             |
| `src/events.go`              | The event types & the serialising observer (D8).                               |
| `src/report.go`, `errors.go` | `UpdateReport`, `RepoReport`, outcomes, & the error types (D9).                |
| `src/lock.go`                | `Lock`, `LockOptions` & `LockReport` (D11).                                    |
| `src/telemetry.go`           | Spans & log attributes (D13).                                                  |

### D2. Public API

As a sketch:

```go
report := doupcore.Update(ctx, doupcore.Options{
    Bot:           bot,      // the merged *doupconfig.DoupBotConfigFile, loaded by the caller
    Runtime:       nil,      // *doupsandbox.Runtime; nil opens Docker & closes it after the run
    Version:       "1.2.3",  // the doup version, handed to the host (host.version, default proxy tag)
    DryRun:        false,
    AllowUnlocked: false,    // run unlocked exact tags the runtime has locally (D4)
    Observer:      func(e doupcore.Event) { ... }, // optional, D8
    Logger:        logger,   // optional, discarded by default
    CacheDir:      "", TempDir: "", IDToken: nil,  // passed through to douphost.Options
    Plugins:       nil,      // optional PluginLoader, the doup_host one by default (D3)
})
if !report.Success() { ... }

report, err := doupcore.UpdateLocal(ctx, ".", opts) // err: not a repo, no origin, or config

lockReport, err := doupcore.Lock(ctx, doupcore.LockOptions{
    StartDir: ".",        // default: the current dir
    Upgrade:  []string{}, // plugin names to re-resolve
    UpgradeAll: false,
    Registry: nil,        // *doupregistry.Client, a default one when nil
    Logger:   logger,
})
```

- **The caller loads the bot config**: `Load` for bot mode, `LoadBotOrDefault` for local mode. So config errors surface
  before core starts, & core only ever deals in the typed config.
- **`Update` returns no error.** Anything that goes wrong is in the report, including failing to open the runtime or
  host, which fails every repo with that error. `UpdateLocal` can still return an error, because it fails before
  anything runs when it can't find the repo or load its config (`core/local-mode`).
- **Functions, not a builder.** Rust & TypeScript used builders. Go's idiom is an options struct, & a zero value of
  every field is a sensible default.

**Rejected:** core loading the bot config itself. The CLI has to choose `Load` or `LoadBotOrDefault` & report config
errors its own way anyway, & tests get to build configs in memory.

### D3. The plugin seam

The pipeline uses plugins only through small interfaces, exported so that `tests/` can swap in fakes through the public
API:

```go
type PluginLoader interface {
    LoadPlatform(ctx context.Context, p *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile) (Platform, error)
    LoadEcosystem(ctx context.Context, p *doupconfig.DoupRepoPlugin, lock *doupconfig.DoupLockFile) (Ecosystem, error)
}
type Ecosystem interface { Digest() string; Start(ctx, dir string, readOnly bool) (EcosystemContainer, error); Close(ctx) error }
type Platform interface  { Digest() string; Start(ctx) (PlatformContainer, error); Close(ctx) error }
// EcosystemContainer & PlatformContainer: the typed calls of doup_host's containers, & Close.
```

- The default loader wraps one `*douphost.Host` per run. It resolves each plugin (D4) & loads it. `Digest()` is the
  digest the plugin runs, for the fingerprint.
- Fakes in `tests/` script answers per dependency & record every call. They write to the worktree they were started on,
  so commits & pushes are real.
- Errors keep `doup_host`'s types, so `douphost.IsUnsupported(err)` still tells the optional `inspectBranches` apart.
  Fakes return `doupplugin`'s errors.

**Rejected:** testing the pipeline only against real container plugins. It would need Docker & fixture images for every
reconciliation scenario. `doup_host`'s own tests already cover the real containers.

### D4. Unlocked local images

- **`doup_sandbox`**: gains `(*Runtime).LocalImage(ctx, ref) (id string, ok bool, err error)`, which never pulls. The
  Docker strategy implements it with an image inspect, giving the image's ID (`sha256:<hex>`, a content digest of the
  image as the daemon stores it). A container spec's image may be such an ID. The runtime then never pulls it: a missing
  ID fails with an `*ImagePullError` naming it, as the `sandbox/runtime` delta says. Image IDs are content digests every
  OCI runtime has, so nothing Docker specific is exposed.
- **`doup_host`**: `PluginSpec` gains `Digest`, the digest the plugin runs (from the lock, the pinned `use`, or the
  local ID). A new `(*Host).ResolveUnlocked(ctx, plugin, lock)` calls `Resolve` first. Only on a `*NotLockedError` for
  an exact tag does it ask the runtime for that tag's local ID, & runs the ID as the image. Without one it returns the
  original `*NotLockedError`. `Resolve` itself is unchanged, & stays the only rule when the option is off.
- **Core**: the default loader calls `ResolveUnlocked` when `Options.AllowUnlocked` is set, & `Resolve` otherwise.

**Rejected:** running the tag as is. It would let the daemon pull whatever the registry serves under the tag, & leave no
digest for the fingerprint. **Rejected:** allowing ranges. Resolving a range needs a registry, which is `doup lock`'s
job.

### D5. The pipeline & its concurrency

One `Update` call:

1. Opens the runtime (unless given) & one `douphost.Host`. Failing either fails every repo.
2. Starts every repo in the order of `repos`, at most `concurrency.repos` at once (a semaphore acquired before each
   repo's goroutine starts), & waits for all of them. Repos not started when the run is cancelled fail as cancelled.
3. Closes the host, then the runtime if it opened it, with `context.WithoutCancel`.

The limits are semaphores:

| Limit            | Scope    | Held around                                                       |
| ---------------- | -------- | ----------------------------------------------------------------- |
| `repos`          | the run  | a whole repo                                                      |
| `apply_updates`  | the run  | one update's `ApplyUpdates` call, its container's start & stop    |
| `plugin_calls`   | per repo | each `LookupVersions`, `FetchReleaseNotes` & pull request call    |
| `git_operations` | per repo | each `BranchStatusIsolated`, `PushForce` & `DeleteRemoteBranchAt` |

A repo's stages (`core/update`):

- **Clone**: `doupgit.Clone` with `Depth: 1` & the repo's auth, mapped from `DoupBotRepoAuth` to `doupgit.Auth`.
- **Config**: `Load[DoupRepoConfigFile]` with `WithStartDir(clone)`, `WithEnvScope(RepoEnvPrefix(i))`,
  `WithEnvAllow(bot.RepoEnv.Allows)` & `WithBotConfig(bot)`. Then `LoadLock(File.LockPath())`, & the literal view
  (`File`) is kept for fingerprints (D7).
- **Plugins**: the platform & every ecosystem are loaded concurrently. Each ecosystem starts one read-only container on
  the clone, & the platform one container. They are used for every call except `ApplyUpdates`.
- **Discover**: `DiscoverDeps` on every ecosystem container, concurrently. Discovery calls aren't bounded by
  `plugin_calls`, as there is one per ecosystem.
- **Lookup**: `LookupVersions` per dependency, bounded by `plugin_calls`. A failure becomes a `*DependencyError` & its
  branches are protected.
- **Observe**: concurrently:
  - `InspectBranches("doup/")` on the platform. When `IsUnsupported`, `RemoteHeads` once, then `BranchStatusIsolated`
    for every `doup/` branch, bounded by `git_operations`. A branch whose status fails to be compared is treated as
    foreign, as `RemoteBranch.comparison` is null for the platform.
  - `ListOpenPrs("doup/")`.
  - `ListClosedPrs(<every available update's branch>)`, after lookups.
- **Reconcile**: pure (D6).
- **Execute** (skipped in a dry run, where every action is `planned` or `skipped`):
  - **Updates**, concurrently: `WorktreeAddAt(branch, observedTip)` (an empty lease when the branch wasn't observed),
    then a fresh writable ecosystem container on the worktree & `ApplyUpdates`. Then `Commit(title)`, where
    `ErrNothingToCommit` fails the action as "nothing changed", then `PushForce`, then `CreatePr` or `UpdatePr` with the
    content (D7). The worktree & container are always removed.
  - **Closes**, concurrently: `ClosePr(number, closeComment)`.
  - **Deletes**, concurrently: `DeleteRemoteBranchAt(branch, observedTip)`. A branch whose pull request failed to close
    is `not attempted`.
- **Cleanup**: every container, then the plugins, the worktrees & the clone, with `context.WithoutCancel`, whatever
  happened.

**One writer per clone.** git takes locks on a clone that fail, rather than wait, when contended. So `WorktreeAddAt`,
`Commit` & `Worktree.Remove` hold a per-clone mutex, as Rust's & doup-bun's `SharedRepo` did. Pushes, deletions with a
lease & isolated branch status don't write to a single-branch clone, so they run outside it, as `doup_git`'s README
documents.

**Foreign authors.** A branch is foreign when any author email differs from the clone's `Identity().Email`
(`doup[bot]@users.noreply.github.com`), or when it has no comparison.

### D6. Reconciliation

Ported. `RepoState` holds the dependencies with their plugin & versions, the observed branches (tip, authors, behind,
comparable), the open pull requests, the closed ones by branch, the protected branches & the current fingerprint for
each plugin pair. `reconcile` returns `[]Action`, sorted by plugin, dependency & kind (`next` before `latest`), then
closes by number, then deletes by branch name.

- Action kinds: `CreatePr`, `UpdatePr`, `ClosePr`, `DeleteBranch` & `Skip`, each with the update (dependency, plugin,
  kind, from, to, branch) or the pull request & branch it is about.
- Reasons are typed per action kind (`CreateReason`, `UpdateReason`, `SkipReason`, `CloseReason`, `DeleteReason`). Each
  has a `String()` with the maintainer facing sentences ported from Rust. `UpdateReason`'s doup-changed reason holds the
  list of fingerprint changes (D7).
- `Action.Describe()` is the one line summary, eg: `create PR: cargo serde 1.2.3 -> 2.0.0 (latest)`.

### D7. Pull request content & fingerprints

Content is ported from Rust's `content.rs`: the title & commit message, the summary, the breaking change warning, the
other update's note, the two tables, collapsible release notes, the rebuild note & the footer. Values a plugin gave are
shown as inline code that survives backticks & `|` in table cells, & are HTML escaped in text. `MaxBodyLen` is 60,000
bytes, under GitHub's 65,536 characters, leaving room for what the platform plugin adds (its version & fingerprint
markers).

**Release notes.** Fetched lazily during execute, once per dependency (a `sync.OnceValues` per dependency), up to the
highest target among its create & update actions, bounded by `plugin_calls`. A failure is logged at warn & the body says
the notes couldn't be fetched. Versions are read with `Masterminds/semver`'s `NewVersion`, already lenient in exactly
the spec's way (a leading `v`, a missing minor or patch) & already in the dependency graph through `doup_config`.

**Fingerprint.** Rendered as `host=<rev>,platform=<8 hex>,platform-with=<8 hex>,ecosystem=<8 hex>,ecosystem-with=<8
hex>`:

- `host` is `HostRevision`, an int constant starting at 1. **Bump it whenever a change to core should rebuild every open
  pull request**, eg: a body change. It isn't the doup version, so a release that changes nothing core does rebuilds
  nothing.
- `platform` & `ecosystem` are the first 8 hex chars of the plugin's `Digest()`, ie: of the image it runs.
- `*-with` is the first 8 hex chars of the SHA-256 of the plugin's `with` as canonical JSON (keys sorted). It is read
  from the literal view, with the literal shared `with` merged in by core (plugin keys win), as the literal view doesn't
  merge it. `${env:...}` & `${secret:...}` stay as written. A config built from env vars alone has no literal view, so
  its `with` hashes as empty.
- Comparing is lenient, as the `core/pull-requests` spec says: parts are `key=value` pairs, unknown keys are ignored, a
  missing known key counts as changed, & none known is "unrecorded".

### D8. Progress events

Per [ADR-0030](../../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md). `Options.Observer` is a
`func(Event)`. `Event` is a sealed interface (an unexported marker method) implemented by:

| Event              | Fields                                                                  |
| ------------------ | ----------------------------------------------------------------------- |
| `RunStarted`       | `Repos int`, `DryRun bool`                                              |
| `RepoStarted`      | `Repo RepoID` (`Index`, redacted `Origin`)                              |
| `StageEntered`     | `Repo`, `Stage` (`Clone` … `Execute`, the same enum as errors)          |
| `UpdateAvailable`  | `Repo`, `Plugin`, `Dependency`, `Registry`, `Current`, `Next`, `Latest` |
| `BranchInspecting` | `Repo`, `Branch`                                                        |
| `BranchInspected`  | `Repo`, `Branch`, `Done`, `Total`, `Err`                                |
| `ActionPlanned`    | `Repo`, `Action` (with its reason)                                      |
| `ActionFinished`   | `Repo`, `Action`, `Outcome`                                             |
| `RepoFinished`     | `Repo`, `Report *RepoReport`                                            |
| `RunFinished`      | `Report *UpdateReport`                                                  |

The run wraps the observer in a mutex, so calls are serialised. Each event is sent from the goroutine where it happened,
right after it happened, so a repo's events keep their order. In local mode the `RepoID`'s index is that of the matched
bot repo, else -1. A panicking observer is not recovered: it is a bug in the caller.

**Rejected:** a channel of events. It needs a buffer size & a reader, & blocks or drops when the reader falls behind,
for no gain over a callback.

### D9. Report & errors

- `UpdateReport{Repos []*RepoReport}` with `Success()` & `FailedRepos()`. `RepoReport{Repo RepoID, Err *RepoError,
  DependencyErrors []*DependencyError, Actions []ActionResult}` with `Success()`. `ActionResult{Action, Outcome}`, where
  `Outcome` has a `Kind` (`Planned`, `Skipped`, `Done`, `Failed`, `NotAttempted`), the `URL` when done & the `Err` when
  failed.
- `*RepoError{Stage, Err}`, `*DependencyError{Plugin, Dependency, Err}` & `*ActionError{Action, Op, Err}` (`Op` being
  `apply`, `commit`, `push`, `create_pr`, …). Each `Error()` describes its own context followed by its cause's message,
  as Go's errors do, & `Unwrap` gives the cause, so `errors.As` reaches `doup_git`'s, `doup_host`'s & `doup_config`'s
  types. `ErrNothingChanged` & `ErrNoRepoConfig` are sentinels.
- Cancellation wraps `ctx.Err()` in the stage's `*RepoError`, so `errors.Is(err, context.Canceled)` holds.
- Secrets: every error below core already redacts (doup_git URLs, doup_host masks plugin messages, doup_config never
  holds values). Core adds origins only through `RedactURL`.

### D10. Local mode

`UpdateLocal(ctx, dir, opts)`:

1. `doupgit.DiscoverLocal(ctx, dir)` gives the root & `origin`. Its errors return as is.
2. Match the first `bot.Repos[i]` where `SameRepo(repo.Origin, origin)`. When there's a match, clone its origin & auth &
   use env scope `RepoEnvPrefix(i)`. Otherwise clone the checkout's origin with `bot.Auth.ForOrigin(origin)`, & use no
   scope.
3. Load the repo config with `WithStartDir(dir)`, the scope, no `WithEnvAllow` (so any var), & `WithBotConfig(bot)`, &
   the lock from beside it. An error returns before cloning.
4. Run the repo's pipeline from **Plugins** on, with this config & lock & a fresh clone of the chosen origin. The clone
   stage runs, but the clone's own config is never read.

The report then has one repo.

### D11. Locking

`Lock(ctx, opts)`:

1. `LocateFile[DoupRepoConfigFile](StartDir)`. None fails with `*NoConfigError{StartDir}`. `FromFile` reads it as
   written, without env overrides, & `LoadLock(LockPath())` reads the lock (or none).
2. Check every `Upgrade` name against `plugin.Name()`. An unknown one fails with `*UnknownPluginError` before any
   request.
3. For each lockable plugin (`Reference().Lockable()`, so not pinned or scripts), in config order: keep the entry
   `lock.Find(ref)` gives, unless the plugin is being upgraded. Otherwise resolve it: a range with `ListTags` &
   `HighestMatchingTag` (none fails with `*NoMatchingTagError{Plugin, Image, Range}`), then `Resolve(tag)` for the
   digest. Identical references are resolved once. Up to 4 resolve at once.
4. Build the new lock: `Insert` each resolved version, then `Retain` the config's references. Compare the
   `MarshalTOML()` bytes with the file's. Write atomically with `Write` only when they differ, & only after every plugin
   resolved. Any failure returns before writing.
5. Return `LockReport{Path, Plugins []LockedPlugin{Name, Image, Tag, Digest, Status}, Removed []string, Written bool}`,
   where `Status` is `Kept`, `Added` or `Upgraded`. An upgrade that resolves to the same tag & digest is `Kept`.

Registry errors are wrapped in `*PluginLockError{Plugin, Err}`, so `doup_registry`'s types stay reachable.

### D12. No cache of plugin answers across runs

`add-doup-host` left an open question: should `lookupVersions` & `fetchReleaseNotes` answers be cached across runs, as
the Rust version cached packages? It is settled here with no. The proxy already keeps a response cache between runs
(`proxy.cache`, kept in `CacheDir`), which is where the cost of a lookup really is: registry & release note HTTP
requests. A second cache in core would have to be keyed & invalidated on plugin digests & config, & would hide plugin
fixes. The `add-doup-host` archive is left as is & this design records the answer.

### D13. Telemetry

Spans from OpenTelemetry's global tracer provider, under this module's path: `core.update` (repos, dry run), `core.repo`
(index, redacted origin), one per stage (`core.clone`, `core.config`, …, `core.execute`) & `core.action` (its
description), with `doup_host`'s, `doup_git`'s & `doup_registry`'s spans beneath them. `core.lock` wraps locking. Errors
are recorded on their span. Logs go to `Options.Logger` with the same attributes: `info` for progress (an update
available, an action planned or done), `warn` for problems that don't fail anything (eg: release notes), `error` for
failures & `debug` for detail. The logger is also handed to the host. No log holds a plugin's config.

### D14. Testing

- **Unit (`src/`)**:
  - `reconcile`: one test per `core/reconciliation` scenario, plus the protected & ordering rules.
  - Content: titles, the tables with hostile values, release notes filtering, ordering & lenient versions, & trimming to
    `MaxBodyLen` with many & huge notes.
  - Fingerprint: building it, the `with` hash ignoring key order & leaving references unresolved, & the lenient
    comparison.
  - The serialising observer: calls are never concurrent, under `-race`.
  - Lock: against `go-containerregistry`'s in-memory registry on `httptest` (loopback, so plain HTTP is allowed), as
    `doup_registry`'s own tests do. Covers ranges, exact tags, sticky entries, upgrades, pruning, unknown names, no
    match, failures leaving the file as it was, & not writing an unchanged lock.
- **Integration (`tests/`)**, through the public API, no Docker:
  - Bare git repos on disk as remotes (`file://`), seeded with a `doup.yaml`, `doup.lock` & manifests.
  - A fake `PluginLoader` whose ecosystem edits files in the worktree & whose platform keeps pull requests in memory,
    reading branches from the bare remote.
  - One test per `core/update`, `core/local-mode` & `core/progress` scenario. Leases are tested by pushing to a branch
    between observe & execute from a fake's hook.
  - Each test checks that no temp dir of the run is left behind.
- **`doup_sandbox`**: unit tests of the ID being accepted as an image, & integration tests per new `sandbox/runtime`
  scenario against the daemon, building tiny local images with the docker CLI as its tests already do.
- **`doup_host`**: unit tests of `ResolveUnlocked` with a fake runtime lookup, & an integration test per new
  `host/plugins` scenario.

## Risks / Trade-offs

- [The fake plugin seam could drift from the real host's behaviour] → The interfaces mirror `doup_host`'s typed calls &
  errors one to one, & the host's own integration tests cover the real containers. A later end to end test in `doup_cli`
  with real official plugins closes the gap.
- [A run's report holds every action of every repo, in memory] → Repos have tens of actions, not millions. Same as prior
  versions.
- [Hand bumped `HostRevision` will be forgotten] → The README & a comment beside the constant say when to bump it. The
  cost of forgetting is only that old pull requests keep their old body until their next version.
- [Two pull requests per dependency can be noisy] → Ported behaviour, & a maintainer closes the `latest` one to decline
  it for good. Config to turn `latest` off can come later without a spec change to reconciliation's core rules.
- [A slow observer slows the run] → Calls are serialised & synchronous. Documented: observers update state, & render
  elsewhere.
- [Local images run with `AllowUnlocked` aren't reproducible] → They are opt-in, the fingerprint holds their ID, & the
  flag is meant for trying out a plugin before publishing it.
- [Many repos at once exhaust Docker's default network pools] → Each repo's plugins are closed when it finishes, &
  `concurrency.repos` bounds how many are loaded at once, as `doup_host`'s design noted.

## Migration Plan

New module & small additions only. To roll back:

- delete `projects/doup_core` & remove it & its `tests` from `go.work`;
- revert `LocalImage`, running by image ID & their tests in `doup_sandbox`, & `PluginSpec.Digest`, `ResolveUnlocked` &
  their tests in `doup_host`;
- delete ADR-0030 & its row in the index.
