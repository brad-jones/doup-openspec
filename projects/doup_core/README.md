# doup_core

The programmatic interface of doup as a whole. It updates the dependencies of every repo the bot is configured for,
opening, updating & closing pull requests as needed, sets up a repo for doup, & adds, removes & locks a repo config's
plugins. doup's CLI (`doup_cli`) is a thin layer over it: flags in, a report & events out. It joins up:

- [`doup_config`](../doup_config/): the bot & repo configs & the lock file;
- [`doup_host`](../doup_host/): running plugins, in containers, behind the proxy;
- [`doup_git`](../doup_git/): cloning, inspecting branches, worktrees, commits & leased pushes;
- [`doup_registry`](../doup_registry/): tags & digests, for adding & locking.

It is a port of the Rust version's [`core`](https://github.com/brad-jones/doup/tree/master/projects/core) & doup-bun's
[`@doup/core`](https://github.com/brad-jones/doup-bun/tree/master/projects/doup-core), onto these modules.

## Layout

| Path                   | What it holds                                                                    |
| ---------------------- | -------------------------------------------------------------------------------- |
| `lib.go`               | The public API, re-exported from `src`.                                          |
| `src/update.go`        | `Update`, `Options`, the run: the plugin host, the repo & apply limits, cleanup. |
| `src/repo.go`          | One repo's pipeline, stage by stage: clone, config, plugins, discover & lookup.  |
| `src/observe.go`       | Inspecting branches (with the platform or git) & listing pull requests.          |
| `src/reconcile.go`     | `reconcile`, which decides the actions, without any I/O.                         |
| `src/action.go`        | `Action`, `PlannedUpdate` & their kinds.                                         |
| `src/reason.go`        | The typed reasons & their sentences.                                             |
| `src/execute.go`       | Carrying out actions, the clone's write lock & fetching release notes once.      |
| `src/fill_notes.go`    | Filling in release notes from an ecosystem's notes plugins.                      |
| `src/content.go`       | Titles, commit messages, bodies & close comments.                                |
| `src/release_notes.go` | Lenient versions & the notes worth showing.                                      |
| `src/neutralize.go`    | Release notes as HTML that mentions no one & links back to nothing.              |
| `src/fingerprint.go`   | `HostRevision`, building & comparing fingerprints.                               |
| `src/local.go`         | `UpdateLocal`.                                                                   |
| `src/rebase.go`        | `Rebase`: picking the repo & the pull request, & narrowing the pipeline to it.   |
| `src/plugins.go`       | `PluginLoader` & friends, & the `doup_host` backed loader.                       |
| `src/events.go`        | The progress events & the serialising observer.                                  |
| `src/action_report.go` | An update's container observer: its tools & output lines as events, throttled.   |
| `src/tasks.go`         | The task reporter: throttling, ending open tasks & turning pulls into tasks.     |
| `src/safe.go`          | Masking secrets & replacing raw image pull errors with safe ones.                |
| `src/report.go`        | `UpdateReport`, `RepoReport` & outcomes.                                         |
| `src/errors.go`        | `Stage`, the error types & sentinels.                                            |
| `src/lock.go`          | `Lock`, planning a lock & writing it.                                            |
| `src/add.go`           | `Add`.                                                                           |
| `src/remove.go`        | `Remove`.                                                                        |
| `src/upgrade.go`       | `PlanUpgrade` & applying its `UpgradePlan`.                                      |
| `src/init.go`          | `DiscoverInit`, `Init` & `IsRelease`, rendering the repo config.                 |
| `src/init_catalog.go`  | The official platforms & ecosystems, & detecting them.                           |
| `src/init_github.go`   | `GitHubSettings`, its checks, finding an existing app & rendering the workflow.  |
| `src/init_schedule.go` | `Schedule`, its cron expression, `ValidateCron` & `SpreadMinute`.                |
| `src/cache.go`         | doup's cache dir, its caches, `ReadCaches` & `ClearCaches`.                      |
| `src/telemetry.go`     | Spans & a small semaphore.                                                       |
| `tests/`               | The whole pipeline against git remotes on disk, with fake plugins.               |

## Usage

```go
import (
	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

loaded, err := doupconfig.Load[doupconfig.DoupBotConfigFile]() // the caller loads the bot config
report := doupcore.Update(ctx, doupcore.Options{
	Bot:      loaded.Merged,
	Version:  "1.2.3",       // doup's version, for the plugin host & the default proxy image
	DryRun:   false,         // true: work everything out, but push nothing & touch no pull request
	Observer: render,        // optional, see Progress events
	Logger:   logger,        // optional
})
for _, repo := range report.Repos {
	for _, result := range repo.Actions {
		fmt.Println(repo.Repo.Origin, result.Action.Describe(), result.Outcome.Kind)
		fmt.Println("  because:", result.Action.Reason)
	}
}
if !report.Success() {
	fmt.Printf("%d repo(s) failed\n", len(report.FailedRepos()))
}
```

[tests/example_test.go](tests/example_test.go) compiles this, local mode & locking, as the CLI would use them.

| `Options`       | Default                         | What it is                                                                      |
| --------------- | ------------------------------- | ------------------------------------------------------------------------------- |
| `Bot`           | an empty bot config             | Repos, concurrency, repo env, secrets, network & proxy.                         |
| `Runtime`       | the Docker daemon, closed after | Runs every container, see `doup_sandbox`.                                       |
| `Version`       | `douphost.DefaultVersion`       | `host.version` & the default proxy image's tag.                                 |
| `DryRun`        | `false`                         | Plan every action, carry none out.                                              |
| `AllowUnlocked` | `false`                         | Run unlocked exact tags the runtime has locally, see [local mode](#local-mode). |
| `Observer`      | none                            | Told of the run's progress, see [Progress events](#progress-events).            |
| `Logger`        | discarded                       | The logs of the run, the plugin host, its plugins & the proxy.                  |
| `CacheDir`      | `CacheDir(os.Getenv)`           | doup's cache dir, see [Caches](#caches). The proxy gets its `proxy` subdir.     |
| `TempDir`       | `os.TempDir()`                  | Where repos are cloned, & the plugin host's private dir.                        |
| `IDToken`       | GitHub Actions'                 | OIDC ID tokens for the proxy's OIDC secrets.                                    |
| `Plugins`       | the `doup_host` backed loader   | Loads plugins instead, eg: fakes. Nothing is opened for plugins then.           |

`Update` never fails as a whole, see [Report & errors](#report--errors). A zero value of every field is a sensible
default, & the caller owns a `Runtime` it gives.

## How a repo is updated

Every repo goes through the same stages, in order:

1. **Clone** its default branch, with only its latest commit, into a temp dir, with its own `auth`, else the bot
   config's shared `auth` for its transport, else the user's own git setup.
2. **Config**: its repo config, with the `DOUP_REPO_*` & `DOUP_REPO_<index>_*` env overrides, `${env:...}` limited to
   the bot config's `repo_env` & `${secret:...}` checked against its secrets, & the `doup.lock` beside it. A repo
   without a config file fails with `ErrNoRepoConfig`.
3. **Plugins**: the platform & every ecosystem, loaded concurrently. Each ecosystem starts one read-only container on
   the clone, & the platform one container. One plugin host, so one proxy, serves every repo of the run. An unlocked
   plugin fails the repo, saying to run `doup lock`.
4. **Discover** every ecosystem's dependencies, concurrently. A failed discovery fails the repo, so none of its pull
   requests are closed for want of its dependencies.
5. **Lookup** every dependency's versions. A failed lookup is a `*DependencyError`: the repo carries on, & the
   dependency's branches & pull requests are left alone.
6. **Observe**, concurrently: the `doup/` branches (tip, authors & whether behind), the open pull requests from them, &
   the pull requests closed without merging on the branches of every available update. Branches are inspected by the
   platform when it implements the optional `inspectBranches`, otherwise with git, each fetched into a throwaway repo. A
   platform whose inspection fails for any other reason fails the repo. The default branch is learnt here. When the repo
   config's `pull_requests.max_new_per_hour` is set, the pull requests from `doup/` branches created since the start of
   the current UTC hour are listed too (`listNewPrs`, whatever their state), & counted for the hourly limit; failing to
   list them fails the repo, as an undercount would break the limit.
7. **Reconcile**: decide the actions, see [below](#reconciliation). This stage is pure.
8. **Execute**, unless it's a dry run: build & push every update, opening or updating its pull request, then close pull
   requests, then delete branches.

Every container, plugin, worktree & the clone are removed once the repo is done, whatever happened. Repos start in the
order of `repos`.

**Leases.** The tip a branch was observed at is the lease for rebuilding or deleting it, & a branch observed missing
must still be missing to be created. A branch someone pushed to since is never overwritten or deleted: the action fails
with `doup_git`'s `*StaleLeaseError`.

**Building an update.** Once it holds its `concurrency.apply_updates` slot, a fresh worktree of its branch, started from
the default branch, & a fresh writable container of its ecosystem on it. The slot is released once applied. Whatever
changed is committed as `doup[bot]` & pushed. An update that changes nothing fails with `ErrNothingChanged`, & nothing
is pushed.

### Concurrency

| Limit                        | Default | Bounds                                                                    |
| ---------------------------- | ------- | ------------------------------------------------------------------------- |
| `concurrency.repos`          | 4       | Repos updated at once.                                                    |
| `concurrency.plugin_calls`   | 8       | Per repo: version lookups, release notes, pull request & branch calls.    |
| `concurrency.apply_updates`  | 2       | Updates applied at once across **every** repo, as each runs containers.   |
| `concurrency.git_operations` | 4       | Per repo: git reaching the remote (inspecting branches, pushes, deletes). |

git isn't built for concurrent writes to one clone: worktree bookkeeping & commits take locks that fail, rather than
wait, when contended. So adding & removing worktrees & committing hold a per-clone lock. They're local, so quick.
Everything reaching the remote runs outside it, as none of it writes to the clone: isolated branch inspection fetches
into throwaway repos, & leased pushes & deletes don't touch it. So several updates of one repo are applied & pushed at
once, each in its own worktree.

### Dry runs & cancellation

A dry run clones, runs plugins & reconciles as usual, then reports each action as planned (or skipped), without
applying, pushing, deleting or touching any pull request.

Cancelling `ctx` stops a run: repos not started fail as cancelled, & repos in progress stop at their next stage & fail
as cancelled (`errors.Is(err, context.Canceled)`). Plugin calls in flight are stopped, eg: an update's container.
`Update` still returns its report, once everything is cleaned up.

## Local mode

`UpdateLocal(ctx, dir, opts)` updates only the repo checked out at, or above, `dir`, eg: to try out a `doup.yaml` change
before committing it. It's what `doup update --local [DIR]` does.

- The repo is found with `doup_git`'s `DiscoverLocal`. Not a working tree (`*doupgit.NotARepoError`) or no `origin`
  (`*doupgit.NoOriginError`) fails before anything runs.
- A bot config is optional: load it with `doupconfig.LoadBotOrDefault`. Its concurrency, secrets, network & proxy still
  apply.
- The repo config & lock are read from the checkout as they are, uncommitted changes included, before anything is
  cloned, & may reference any env var. A broken config fails before anything runs.
- Everything else runs in a fresh clone of `origin`'s default branch, so unpushed commits & stray files never end up in
  an update, & the checkout is never changed.
- The bot config's repo that is the same repo as `origin` (by host & path, whatever the transport) is cloned instead,
  with its auth & its `DOUP_REPO_<index>_*` overrides, eg: an SSH checkout updated over HTTPS with a token. Without one,
  `origin` is cloned with the shared auth for its transport, if any, & only `DOUP_REPO_*` overrides apply. The report's
  `RepoID.Index` is the matched repo's, else -1.
- Without a dry run, pull requests really are opened, updated & closed.

**Unlocked local images.** To try out a plugin image built locally (never pushed), set `AllowUnlocked`: a plugin whose
`use` has an exact tag & no lock entry runs the image the runtime has under that tag, pinned to its local image ID,
which is also its fingerprint's digest. It's never pulled. A range, or a tag the runtime doesn't have, still fails as
not locked. Alternatively push it to a registry on `localhost` & run `doup lock`.

## Rebasing one pull request

`Rebase(ctx, prURL, opts)` brings the one doup pull request at `prURL` up to date with its default branch, as `Update`
would, without touching any other pull request or branch. It's what `doup rebase PR_URL` does, eg: for a merge queue to
fix a doup pull request that a merge ahead of it left conflicting. See
[ADR-0061](../../docs/decisions/0061-address-a-doup-pull-request-by-its-url-matched-to-a-bot-repo-and-to-the-platforms-own-url.md).

- **The repo** is the bot config's repo whose origin, parsed by `doupgit.ParseRemoteLocation` whatever its transport, is
  on the URL's host (ignoring case & port) at a path the URL's path starts with, in whole, case-sensitive segments. The
  longest path wins, & of equally long ones the first. An origin that isn't a URL (eg: a local path) never matches. A
  URL that isn't `http`/`https` (`*NotAPullRequestURLError`) or that no repo matches (`*NoRepoForPullRequestError`)
  fails before anything runs, with no report.
- It is cloned & its config & plugins loaded as for an update, then a **find** stage (`StageFind`, only a rebase's repo
  goes through it) lists its open doup pull requests & keeps the one whose URL has the same host & path, ignoring a
  trailing `/`, the scheme, user info, port, query & fragment. None is a `*PullRequestNotFoundError`.
- Every ecosystem discovers as usual, but only the dependencies with an update (`next` or `latest`) on the pull
  request's branch have their versions looked up.
- Observe is an update's, except that a rebase never lists the hour's new pull requests, as it never creates one. The
  dependency is reconciled as a whole, so its pair links as an update's would. Then only the actions on the pull
  request's branch are kept: it's rebuilt when an update would rebuild it, skipped when it is up to date or foreign,
  closed & its branch deleted when no update claims it. Others are dropped, as the narrowed state makes every other pull
  request & branch look unwanted.
- It is reconciled as the only open pull request on its branch, so another open pull request from the same branch (eg:
  into another base branch) is never the one rebuilt or closed, & the branch isn't deleted while that one uses it.
- A rebase never creates: if the pull request closed or merged after it was found, the repo fails with a
  `*PullRequestNotFoundError`. An up-to-date pull request only rebuilt to link to its pair's pull request being created
  is skipped instead, as the rebase doesn't create it.
- A pull request reconcile protects (a failed lookup, which is already a `*DependencyError`, or a skipped implicit
  plugin, a `*PullRequestUndecidedError`) is left alone, & the repo isn't successful.
- Dry runs, cancellation, limits, leases, redaction, clean up & the report are an update's.

## Reconciliation

`reconcile` takes what was observed & returns the actions, each with a reason. The same observations always give the
same actions, in the same order: grouped updates by group & kind, then the other updates by plugin, dependency & kind,
then closes by number, then deletes by branch.

Each dependency with new versions gets up to two updates, each on a branch (`doup/<plugin>/<next|latest>/<dep>-<hash>`,
see `doupgit.UpdateBranch`) & pull request of its own:

- `next`: the newest version within its declared constraints, unless it's the current version;
- `latest`: the newest version of all, likely breaking, unless it's the current or `next` version.

**Grouping.** The repo config's `dependency_rules` (`Rules` in the `RepoState`) put updates in groups
([ADR-0064](../../docs/decisions/0064-group-updates-in-the-host-applying-a-group-one-dependency-at-a-time.md),
[ADR-0065](../../docs/decisions/0065-match-dependencies-with-ordered-rules-the-last-match-winning.md)). An update takes
the `group` of the last rule that matches it: every criterion its `match` gives must match (`ecosystems` the plugin's
name, `names` the dependency's whole name as a glob where `*` is any run of characters, `/` included, & `?` any one,
case-sensitively, & `kinds` its kind), & a criterion left out matches everything. Every update of one kind in a group
becomes a member of one grouped update (a `PlannedUpdate` with `Group` & `Members`, members in dependency order), so a
group has up to one `next` & one `latest` grouped update, even with a single member. A grouped update:

- lives on `doup/group/<next|latest>/<group>-<hash>` (see `doupgit.GroupBranch`), which doesn't change as members do;
- has as its version `group-<16 hex>`, a hash of every member's plugin, name, registry & version, so it changes when a
  member joins, leaves or moves on. A pull request at another version is rebuilt (`UpdateGroupChanged`), & closing one
  declines exactly that set of updates: doup proposes the group again once anything in it changes;
- has a fingerprint combining every member plugin's image & `with` (see Fingerprints);
- is decided exactly as an update is (the table below), counts as one pull request against the limits, & goes before the
  other updates of its kind when the limits choose. A group's `next` & `latest` pull requests link to each other, & an
  update left alone whose other kind is grouped links to that group's pull request.

Declines are per branch, so they don't carry across a change of grouping: a version declined on a dependency's own
branch is proposed again once a rule moves its update into a group, & a declined group's updates come back one by one
once its rule is removed.

Then, for each update, in this order:

| Its branch & pull requests                              | Action                                       |
| ------------------------------------------------------- | -------------------------------------------- |
| Branch foreign (see below)                              | skip: never overwrite someone's work         |
| A pull request closed without merging at this version   | skip: that's how a maintainer declines it    |
| Open, at another version                                | update: a newer version is available         |
| Open, at this version, fingerprint differs              | update: doup changed, saying what            |
| Open, at this version, branch behind the default branch | update: rebuild on the latest default branch |
| Open, at this version, up to date                       | skip                                         |
| None open (closed at other versions only, or none)      | create, within the limits (see below)        |

**Limits.** The repo config's `pull_requests` caps how many pull requests are created (`Limits` in the `RepoState`, 0
for off): at most `max_open` (default 10) minus the open pull requests from `doup/` branches that stay open (every one,
foreign & protected ones included, less those being closed), & at most `max_new_per_hour` (default off) minus those
created this UTC hour. `next` updates get the room before `latest` ones, each in dependency order. The rest are skips
with a `SkipDeferred` reason, naming the limit that left no room (`DeferMaxOpen` when both did), its value & its count
once the run's creates are added, eg: _"doup has 10 open pull requests, & `pull_requests.max_open` allows 10, so this
update waits for a later run. Merge or close some of them, or raise the limit."_ A deferred update keeps its branch & is
decided afresh by a later run. Updates of open pull requests, closes & deletes are never limited.

A branch is **foreign** when anyone other than doup authored one of its own commits, or it can't be compared with the
default branch. Foreign branches are never deleted: deleting one is how a maintainer lets doup propose its update again.

Then cleanup:

- every open pull request from a `doup/` branch no update claims is closed: its dependency is no longer used, is up to
  date, or no longer needs that update, its update is now in a group (`CloseGrouped`, naming it), or it's a group's with
  no updates of its kind left (`CloseGroupEmpty`) or that no rule makes any more (`CloseGroupGone`);
- every `doup/` branch that isn't foreign, & that no update & no remaining open pull request uses, is deleted: the
  branch of a pull request being closed, of one closed without merging, or one merged (or otherwise unused).

The branches of a dependency whose lookup failed are **protected**: nothing on them is closed or deleted. So are the
branches of every group a rule would put either of its updates in, & of every group whose rules could match a skipped
plugin (a rule without `ecosystems`, or naming it): such a grouped update is **held back**, skipped with a
`SkipHeldBack` reason naming the dependency or the plugin, as it can't be built in full. A dependency's own pull request
whose update moved into a held back group stays open, & so does one whose group failed to build this run (its close is
not attempted), so an update is always proposed somewhere.

Reasons are typed: `CreateReason`, `UpdateReason`, `SkipReason`, `CloseReason` & `DeleteReason`. Each renders, with
`String()`, as sentences for maintainers, eg: _"Pull request #7, which proposed this version, was closed without being
merged, so doup won't propose it again."_ A grouped update's carry `Group`, so they read right for a group.
`Action.Describe()` is a one line summary, eg: `create PR: cargo serde 1.2.3 -> 2.0.0 (latest)`, or `create PR: group
golang-x (next, 3 updates)`.

## Pull requests

- **Title & commit message**: `chore(doup): update <name> from <current> to <version>` (`Title` & `CommitMessage`). A
  grouped update's title is `chore(doup): update group <group>`, with ` (latest)` for its `latest` one, & its commit
  message adds a blank line & an `update <name> from <current> to <version>` line per member.
- **Body**: a summary, a warning on a `latest` update that it may break, a note pointing at the dependency's other
  update, why it was rebuilt (when it was), a table of the dependency (plugin, registry, versions) & one of every
  manifest & lock file it occurs in, its release notes, & a footer on how doup manages it. Values a plugin gave are
  shown as code that keeps tables intact, whatever they hold.
- **Release notes**: fetched once per dependency, up to its newest update, & shared by its updates. Each pull request
  shows only those up to its version, newest first, in collapsible sections (the newest open). Versions are read
  leniently (`v1.3` is `1.3.0`), & notes that can't be read are kept, after the rest. Notes that can't be fetched never
  fail a pull request: the body says so.
- **Neutralised release notes**: a note's body is rendered to HTML & defused as a tree
  ([ADR-0059](../../docs/decisions/0059-render-release-notes-to-html-and-defuse-the-html-tree-before-posting-them.md)),
  so posting it notifies no one & links back to no upstream repository. Text outside `<pre>` & `<code>` gets a zero
  width space in every `@user`, `#123` & `GH-123`, & GitHub issue, pull request & discussion addresses go via
  `redirect.github.com` (one in text becomes a link there, as GitHub takes it in text as a reference on any host). Code
  & other link addresses are left as written. Comments, & elements whose content isn't markup, are dropped. Each note is
  one `<div>` on one line, so nothing it leaves open runs on into the rest of the body, which stays markdown.
  `NeutralizeReleaseNotes` exposes it, for the end to end test that checks it against GitHub's own renderer.
- **Notes plugins**: notes the ecosystem returned without a body (null or blank) are filled in, once per dependency,
  from the ecosystem's notes plugins
  ([ADR-0047](../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)):
  `ResolveSources` is asked, once, where those versions' notes are, then each source's notes plugin, once, for only the
  versions asked for that no earlier source covers (a source left with none is skipped). A note it returns replaces the
  empty note's URL & body, but never a note with a body, & blank ones & extras are ignored. Each call takes its own
  `concurrency.plugin_calls` slot. A version still without notes is shown as such, linking to the ecosystem's URL. An
  unsupported `ResolveSources` is logged at debug, & any other failure as a warning; none fails a pull request.
- **Grouped body**: a summary naming the group & how many updates it holds, the `latest` warning, a note pointing at the
  group's other grouped pull request, a table of every update & one of where each dependency is used, each dependency's
  release notes under its own heading (each says so when its notes couldn't be fetched or none were found), & a footer
  saying closing it declines this set of updates until one changes. Notes budgets are handed out smallest need first, at
  most an equal share of what's left each, so a dependency needing less passes room on.
- **Size**: a body is at most `MaxBodyLen` (60,000) bytes, below GitHub's 65,536 characters. Older notes become links,
  then a count; a huge table of occurrences is cut down too, & so is a huge group's table of updates.
- **Closing**: the close reason is posted as a comment.

### Fingerprints

Every pull request records a fingerprint of what built it, rendered as `host=<rev>,platform=<8 hex>,platform-with=<8
hex>,ecosystem=<8 hex>,ecosystem-with=<8 hex>`:

- `host` is `HostRevision`. **Bump it whenever a change here should rebuild every open pull request**, eg: a change to
  the body or commit message. It isn't doup's version, so a release that changes nothing here rebuilds nothing.
- `platform` & `ecosystem` are the start of the digest of the image each plugin runs (from `doup.lock`, its pinned
  `use`, or its local image ID).
- `*-with` is a short hash of the plugin's `with` as written in the config file (the shared `with` merged in,
  `${env:...}` & `${secret:...}` unresolved, env overrides ignored, keys in any order), so rotating a secret never
  rebuilds anything.

A grouped pull request's `ecosystem` & `ecosystem-with` are each a short hash of every member plugin's name & part,
plugins sorted by name, so a change to any of them rebuilds it, saying an ecosystem plugin changed.

Comparing is lenient: unknown parts are ignored & a missing part counts as changed. A fingerprint with none of the known
parts (eg: an empty one) is "unrecorded", & rebuilt.

## Report & errors

`UpdateReport.Repos` holds a `RepoReport` per repo, in the order of `repos`: its `RepoID` (index & redacted origin), its
`*RepoError` if it failed, its `*DependencyError`s, & each `ActionResult` (the action & its `Outcome`: planned, skipped,
done with the pull request's URL, failed with an `*ActionError`, or not attempted). A branch isn't deleted when closing
its pull request failed, as that would close it without the comment saying why.

| Error              | Holds                                   | Stops                            |
| ------------------ | --------------------------------------- | -------------------------------- |
| `*RepoError`       | `Stage`, `Plugin` (if one was to blame) | The repo. Other repos carry on.  |
| `*DependencyError` | `Plugin`, `Dependency`, `Registry`      | One dependency's updates.        |
| `*ActionError`     | `Action` (its description), `Op`        | One action. The others carry on. |

Each says what failed followed by its cause, & `Unwrap`s to it, so `errors.As` reaches `doup_git`'s, `doup_host`'s &
`doup_config`'s errors. `ErrNothingChanged` & `ErrNoRepoConfig` are sentinels. No error holds a secret, a credential or
a URL's password. `RepoReport.Success()` & `UpdateReport.Success()` are false when any of them happened.

## Progress events

Per [ADR-0030](../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md), `Options.Observer` is told
of a run's progress through typed events, so a UI never depends on log messages. It is never called concurrently, & a
repo's events arrive in order. Every event about a repo names its `RepoID`. No event holds a secret.

| Event              | When                                                                             |
| ------------------ | -------------------------------------------------------------------------------- |
| `RunStarted`       | First, with how many repos & whether it's a dry run.                             |
| `RepoStarted`      | A repo starts, its first event.                                                  |
| `StageEntered`     | A repo enters a stage, in pipeline order.                                        |
| `UpdateAvailable`  | A dependency has new versions: its plugin, current, next & latest.               |
| `BranchInspecting` | A branch starts being inspected with git.                                        |
| `BranchInspected`  | It's done, `Done` of `Total`, with `Err` when it couldn't be compared.           |
| `TaskStarted`      | A task starts: slow work, with an id, a parent, a kind, a label & a unit.        |
| `TaskProgress`     | A task's `Done` of `Total` (0 when unknown), throttled to one per 100ms.         |
| `TaskFinished`     | A task ends, with `Err` when it failed, after its parts.                         |
| `ActionPlanned`    | An action is decided, with its reason.                                           |
| `ActionStarted`    | An action starts being carried out, once it no longer waits its turn.            |
| `ActionStep`       | An update enters a `Step`: worktree, start, apply, commit, push, notes, pr.      |
| `ToolStarted`      | A tool the update's plugin runs starts, with its image, command & working `Dir`. |
| `ActionOutput`     | The latest line of an applying update's tools or plugin, throttled.              |
| `ToolFinished`     | A tool ends, with its `ExitCode`, or `Err` when it couldn't run or was killed.   |
| `ActionFinished`   | An action is carried out or skipped, with its outcome. Never in dry runs.        |
| `RepoFinished`     | A repo is done & cleaned up, its last event, with its report.                    |
| `RunFinished`      | Last, with the report.                                                           |

Tasks (see [ADR-0042](../../docs/decisions/0042-report-slow-work-as-generic-task-events.md)) report slow work. The run
reports two kinds: an image pull, by `doup_sandbox`'s pull listener, as a `TaskPull` with a `TaskPullPart` child, in
bytes, per downloaded part (`UnitNone` for the pull itself, which has no updates); & a repo's lookup of its
dependencies' versions, a `TaskLookup` counted in `UnitCount` for each repo with dependencies. A pull is named for no
repo (`Repo` is nil) as several may wait on it; a lookup names its repo. Pulls are only reported when core opens the
runtime itself: one given in `Options.Runtime` is configured by its caller. Task ids are opaque & unique within the run,
a task's start comes before its updates & its parts' ends before its own, & every task has ended before `RunFinished` (a
pull still going when the run ends is ended as failed with `context.Canceled`). Labels & failure reasons hold no secret
& no raw runtime diagnostic: a failed image pull's error is replaced with one naming the image & its
`ImagePullError.SafeCause()`, in the report too.

Actions (see
[ADR-0044](../../docs/decisions/0044-stream-tool-output-to-the-hosts-logs-and-to-progress-as-an-actions-latest-line.md))
are identified within their repo by an `ActionID`, their index in the plan, the same in every event about them. An
update starts once it holds its `concurrency.apply_updates` slot, before its worktree is added, so an action that has
started is never just waiting; a close or a deletion starts when its turn comes, & a skip, an action not attempted or
any in a dry run never starts. An update's steps, tools & output lines come between its start & its end. Its writable
container is started with an observer, so the host's reports of its tools & plugin messages become `ToolStarted`,
`ActionOutput` & `ToolFinished`, masked like every event. Output lines are plain text, at most 500 runes, throttled to
one per 100ms per action, a held back line being emitted before its tool's `ToolFinished` or when the apply ends. They
are raw diagnostics, so never a label or a failure reason. The host logs every line at debug, tagged with the `repo` &
`action`.

Branches inspected by the platform aren't reported one by one. An observer should only update state & render elsewhere,
as a slow one slows the run.

## Telemetry

Spans come from OpenTelemetry's global tracer provider, as
[ADR-0031](../../docs/decisions/0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md) asks:
`core.update`, `core.repo` (index & redacted origin), one per stage (`core.clone` … `core.execute`) & `core.action` (its
description), with `doup_git`'s & `doup_host`'s spans beneath. `core.lock` wraps locking. Failures are recorded on their
span. Logs go to `Options.Logger`: `info` for progress (`update available: …`, `planned …`, `done …`), `warn` for
problems that fail nothing (eg: release notes), `error` for failures. A plugin's config is never logged.

## Locking

`Lock(ctx, opts)` is what `doup lock` runs. It pins every image plugin of the repo config to a tag & digest in the
`doup.lock` beside it, through `doup_registry` (with the docker config's credentials):

- The config is found from `StartDir` (the current dir) up to the repo's root, & read as written: env overrides are
  ignored, as the lock is for the file. No config fails with a `*NoConfigError`.
- A range is locked to the highest tag that is a version in it, & its digest. None fails with a `*NoMatchingTagError`.
  An exact tag (or none, ie: `latest`) is locked to its digest.
- Plugins pinned to a digest & scripts aren't locked, & no registry is asked about them.
- **Locked plugins stay locked**, without reaching their registry, even when a newer tag is in range or the tag moved.
  Editing a plugin's `use` makes its entry stale, so it is resolved again.
- **Upgrading**: `Upgrade` names plugins (by their name in the config) to re-resolve as though unlocked, `UpgradeAll`
  every one. Naming one the config doesn't have fails with an `*UnknownPluginError` before anything is resolved. The
  repo config is never changed.
- **The `doup` ecosystem**: with a `Version` that is a release (`IsRelease`), the ecosystem plugin `doup:<version>` doup
  adds to every repo (see [Plugins & testing](#plugins--testing)) is locked & upgraded as the listed plugins are, & its
  entry is never pruned, unless an ecosystem named `doup` is listed, which then wins. A development build adds nothing.
  `AddOptions`, `RemoveOptions`, `UpgradeOptions` & `InitOptions` take the same `Version`.
- Entries no plugin uses are removed.
- The file is written only when it changed (atomically, see `doup_config`), & only once every plugin is locked: any
  failure, eg: a `*PluginLockError` from a registry, leaves it as it was. Identical references are resolved once, up to
  4 at once.

`LockReport` has the lock's `Path`, every locked plugin in config order (`Name`, its `Use`, its `ID` only when that
isn't the name its `use` gives, `Image`, `Tag`, `Digest` & `Status`: kept, added or upgraded), the `Removed` entries
(each a `LockRemoved`: its `Name` as a `use` would name its image, ie: an official plugin's short name or any other
image's repository, its `Image`, `Requirement`, `Tag` & `Digest`, & `Ref()`, `<image>@<range>` or `<image>:<tag>`) &
whether it was `Written`.

## Adding

`Add(ctx, opts)` is what `doup add` runs. It adds the ecosystem plugins in `Plugins` (images & TypeScript scripts) to
the repo config, like `cargo add`, then locks the edited config as `Lock` does:

- The config is found & read as `Lock` finds & reads it. Each plugin is parsed as an ecosystem's `use`, so `go` is the
  official `ecosystem-go`. An invalid one fails with its `*doupconfig.InvalidPluginRefError`, & no plugins at all with
  `ErrNoPluginsToAdd`.
- **Scripts**: a plugin starting with `./` or `../` is a script. A TypeScript one (`.ts`, `.mts`, `.js` or `.mjs`) is
  read from the config's dir, as a `use` is & as `Remove` reads one, not from `StartDir`, with
  `doupconfig.ResolveScript`: a missing one fails with its `*doupconfig.ScriptNotFoundError` & one outside the
  repository (eg: through a symlink) with its `*doupconfig.ScriptOutsideRepoError`. It is written as the path given,
  cleaned of `.` & `..` parts & with `/` separators, keeping its leading `./` or `../` (`./.doup/../.doup/apm.ts` is
  written `./.doup/apm.ts`), so its name is the file's, eg: `apm`. It is never pinned or locked & reaches no registry.
- **Pinning**: a plugin given without a tag, range or digest (`ImageRef.DefaultTag`) is written with a caret range on
  its image's highest released version, eg: `go@^0.1.7`, pre-releases & tags that aren't versions ignored. An image
  without any is written as given, ie: `latest`, & flagged `NoVersionTags`. A plugin given with a version is written as
  given.
- **A script's name is its own**: a script whose name is that of an ecosystem with another script file or an image, or
  of a plugin earlier in `Plugins` that isn't the same script file, & an image whose name is that of a script ecosystem,
  are rejected with an `*UnsupportedPluginError` saying the name is already an ecosystem's (or asked for twice, naming
  both) & to add it to the config by hand with an `id`. So `./tools/go.ts` is never reported present because of
  `go@^0.1`. This rule comes before the one for present plugins.
- **Present plugins**: a plugin with the same name, image or script file (the same file once symlinks are resolved,
  whatever its spelling or `id`) as an ecosystem, or as a plugin earlier in `Plugins`, is left alone whatever its
  version, & reported with the existing `use`. It reaches no registry.
- **Rejected**, with an `*UnsupportedPluginError` before any registry is reached: Python scripts (Python script plugins
  are not supported yet), official platform images & a plugin with the platform's name.
- **Nothing is written unless everything resolves**: the new plugins are pinned, appended after the ecosystems & the
  whole edited config is locked in memory, keeping what's locked, resolving what isn't & pruning unused entries. Only
  then is the config saved (a YAML file keeps its comments), then the lock. Any failure before that, eg: a
  `*PluginLockError` or `*NoMatchingTagError` for any plugin, leaves both files as they were. Should the lock's write
  alone fail, a `*ConfigWrittenError` says so, & `doup lock` finishes the job.
- With every plugin present, nothing is resolved or written. `DryRun` resolves everything but writes nothing.

`AddReport` has the config's `ConfigPath`, every plugin asked for in order (`Requested`, `Name`, `Use`, `Status`: added
or present, & `NoVersionTags`), whether the config was `Written`, `DryRun`, & the `Lock` report of the edited config
(nil when nothing was added, & not `Written` in a dry run). A script has no entry in the `Lock` report.

## Removing

`Remove(ctx, opts)` is what `doup remove` runs. It removes the ecosystem plugins in `Plugins` from the repo config, like
`cargo remove`, then locks the edited config as `Lock` does:

- The config is found & read as `Lock` finds & reads it, & must load. So a script plugin whose file was already deleted
  can't be removed: the config fails to load with its `*doupconfig.ScriptNotFoundError`, naming the script, & nothing is
  written. Remove the plugin before its script, or edit the config by hand. No plugins at all fail with
  `ErrNoPluginsToRemove`.
- **Matching**: a plugin matches the ecosystem whose name (its `id`, or the name derived from its `use`) it is, first.
  Otherwise it is parsed as an ecosystem's `use` (an invalid one fails with its `*doupconfig.InvalidPluginRefError`) &
  matches the ecosystem with the same image, whatever its version or `id` (so `go` matches `id: go-frontend` with `use:
  go@^0.1`), or the script whose `use` is the same path. A script path is read as a `use` is, from the config's dir, &
  both paths are cleaned before they are compared as text.
- **Not present**: a plugin that matches no ecosystem is reported as not present, with no `Use`, & skipped. Its script
  file isn't looked for. A plugin asked for twice is removed once & reported twice.
- **Rejected**, with an `*UnremovablePluginError` before any registry is reached: a plugin with a tag, range or digest
  (plugins are removed by name alone), the platform by name, image or script path, an official platform image, & an
  image more than one ecosystem uses (ambiguous, naming each, so one can be removed by its name). The checks run in that
  order, so `github@^0.1` fails as versioned.
- **The last ecosystem**: removing every ecosystem fails with a `*LastEcosystemError`, as a repo config needs one.
- **Named by a rule**: removing an ecosystem a dependency rule names in its `match.ecosystems` fails with a
  `*RuleNamesEcosystemError` naming it & each rule's index, as the config would no longer load. Change the rule first.
- **Nothing is written unless everything resolves**: every plugin is checked first, so any rejection fails the whole
  request. Then the matched ecosystems are taken out & the whole edited config is locked in memory, keeping what's
  locked, resolving what isn't & pruning the removed plugins' entries. When every remaining plugin is locked, no
  registry is reached. Only then, & if not cancelled meanwhile, is the config saved (a YAML file keeps every other
  ecosystem's comments), then the lock. Any failure before that leaves both files as they were. Should the lock's write
  alone fail, a `*ConfigWrittenError` says so, & `doup lock` finishes the job.
- With no plugin present, nothing is resolved or written. `DryRun` resolves everything but writes nothing.

`RemoveReport` has the config's `ConfigPath`, every plugin asked for in order (`Requested`, `Name`, `Use`, `Entry` &
`Status`: removed or not present), whether the config was `Written`, `DryRun`, & the `Lock` report of the edited config
(nil when nothing was removed, & not `Written` in a dry run). A removed plugin's `Entry` is the `Ref()` of the lock
entry its `use` matched, when locking the edited config removed it, so a report can tell it from other removed entries.
It is empty for a script, a plugin pinned to a digest or not locked, & an entry another ecosystem still uses.

## Setting up a repo

`DiscoverInit(ctx, dir)` & `Init(ctx, opts)` are what `doup init` runs. The CLI asks the questions; core knows what to
suggest, what to write & how.

### Discovery

`DiscoverInit` finds the repo checked out at, or above, `dir` (the current dir when empty), changing nothing. Its
`*InitDiscovery` has the working tree's `Root`, & relative to it, with `/`:

- `Origin`, the `origin` remote's URL without any password (`doupgit.RedactURL`), "" without one. A repo without an
  origin is still discovered; outside a working tree it fails with a `*doupgit.NotARepoError`.
- `Location`, the origin's host & path (`doupgit.ParseRemoteLocation`), nil without an origin or for one with no host,
  eg: a local path.
- `Platform`, the official platform whose hosts include the origin's host, ignoring case (`DetectPlatform`), nil for any
  other host, eg: a GitHub Enterprise Server.
- `Ecosystems`, the official ecosystems with a manifest among the files git sees (`doupgit.ListFiles`, so ignored files
  never count), each with its manifests shallowest first, then by path (`DetectEcosystems`).
- `ExistingConfig`, the repo config already at the root under any of its names, eg: `doup.json`, "" for none.

### The catalogs

`Platforms` & `Ecosystems` are the official plugins `init` knows: GitHub (`github`, detected for `github.com`), Go
(`go`, detected by a `go.mod` or `go.work`) & Cargo (`cargo`, detected by a `Cargo.toml`). Each entry is a short name, a
label & how it is detected. Adding an official ecosystem is a new `EcosystemInfo` entry. Adding a platform is a new
`PlatformInfo` entry & a new implementation of `InitPlatform`, whose unexported methods give its shared & own `with`
entries & its CI files, so only core implements it. `GitHubSettings` is GitHub's: the `Repository`, the `APIURL` of an
Enterprise Server ("" for github.com) & the `Actions` workflow (nil for none) with its `Schedule`, `TimeZone` ("" for
UTC) & `App` (nil for the workflow's own token). Its `LocalSecret()` is the bot secret a local run needs,
`github_token`, & the only hosts it may be sent to: `api.github.com`, `github.com` & `*.githubusercontent.com`, or the
API URL's host & port.

The checks the questions use are exported: `ValidateRepository`, `ValidateAPIURL`, `ValidateTimeZone` (with Go's time
zone database, which a binary should embed with `time/tzdata`), `ValidateCron` & `ParseActionsRef` (`NAME`,
`secrets.NAME` or `vars.NAME`, optionally as `${{ ... }}`). `DefaultAPIURL(host)` suggests an Enterprise Server's API,
`FindGitHubApp(root)` the GitHub App an existing workflow already mints tokens with (the first
`actions/create-github-app-token` step with a `client-id` & a `private-key` reference, by file name) &
`ExistingGitHubWorkflow(root)` finds a `.github/workflows/doup.yaml` or `doup.yml`. A schedule runs at
`SpreadMinute(repository)`, the first two bytes of the repository's SHA-256 modulo 60, so repos set up alike don't all
run at once.

### Writing

`Init` takes the `Discovery`, an `InitPlan` (a `Platform` & the short names of its `Ecosystems`), the doup release to
pin to (`Version`, which `IsRelease` must accept, eg: `0.2.0` but not `0.0.0-dev`) & optionally a `Registry` & `Logger`.
**Everything is resolved before anything is written**, so a failure, or `ctx` being done by then, writes nothing:

1. The plan is checked: a platform with valid settings (else `ErrNoInitPlatform`), at least one ecosystem
   (`ErrNoInitEcosystems`), each in the catalog (`*UnknownEcosystemError`) & used once, & the version
   (`*NotAReleaseError`). No registry is reached.
2. An existing `doup.lock` that can't be read fails with an `*UnreadableLockError`, as it may hold pins worth seeing.
3. Every plugin is pinned as `Add` pins one, eg: `go@^0.1.7`, or written by short name alone without a release. A
   registry failure is a `*PluginLockError` naming the plugin.
4. `doup.yaml` is rendered as text, with its comments, a `$schema` at the release & the shared `github_token: ${secret:
   github_token}`, quoting only values YAML would misread, then loaded to check it. Any CI files are rendered, eg: the
   GitHub Actions workflow running `brad-jones/doup-openspec@v<version>`.
5. The config is locked in memory against any `doup.lock` already there, keeping the entries it still uses.

Only then are the files written, in this order, without checking `ctx` again: `doup.yaml`, removing `doup.json` &
`doup.yml` at the root, each CI file (removing `.github/workflows/doup.yml`), then `doup.lock` (only when it changed). A
failure part way is an `*InitWriteError` listing what was already written & removed; when it's the lock, `doup lock`
retries. The `*InitReport` has the `ConfigPath`, the files `Removed`, every plugin's `use` (`Plugins`, the platform
first), the `CIFiles` written & the `Lock` report (its `Path` is `doup.lock`). Every path is relative to the root.

## Upgrading

`PlanUpgrade(ctx, opts)` is what `doup self-update` runs to upgrade the plugins, once doup itself is updated. It works
out the upgrade without writing anything, & returns an `*UpgradePlan` whose `Report()` says exactly what `Apply()`
writes:

- The config is found & read as `Lock` finds & reads it. No config fails with a `*NoConfigError`.
- **Every image plugin is re-resolved**, the platform's included, as `Lock` with `UpgradeAll` does: a range to its
  highest matching tag, an exact tag (`latest` among them) to its digest now. Plugins pinned to a digest & scripts are
  left out & reach no registry. Entries no plugin uses are removed.
- **Newer releases outside a range**: for each plugin whose `use` has a range, its image's newest release (its highest
  tag that is a version & not a pre-release) is newer when the range doesn't match it, & matches no tag or only lower
  ones. Each is reported as the plugin's `NewerRelease`, & the range is left as it is. A range that matches no tag while
  its image has a newer release fails with a `*NoMatchingTagError` whose `Newest` names that release, its message adding
  that `--latest` upgrades to it (`Lock` leaves `Newest` empty).
- **`Latest`** raises each such range in the config, in memory, to a caret range on the newest release, the rest of the
  `use` kept as written (`go@^0.1` becomes `go@^0.2.0`, as `Add` writes it), before the config is locked. The old
  range's entry is removed. Exact tags are never raised.
- **Planning, then applying**: everything is resolved by `PlanUpgrade`, so any failure, eg: a `*PluginLockError` naming
  the plugin whose registry failed, leaves both files as they were. `Apply` reaches no registry: it saves the config
  only when a range was raised (a YAML file keeps its comments), then writes the lock only when it changed. Should the
  lock's write alone fail after the config's, a `*ConfigWrittenError` says so. A plan that's never applied is a dry run.
  So the CLI can show the plan, ask, & write exactly what it showed.

`Lock` is unchanged by this: it still never changes the repo config, whatever is published.

`UpgradeReport` has the `ConfigPath` & `LockPath`, every upgraded plugin in config order (`Name`, `Image`, `FromUse` &
`Use`, which only differ when a range was raised, `FromTag`, the tag it was locked to before, if any, `Tag`, `Digest`,
`Status`: kept, added or upgraded, a raised plugin that had an entry being upgraded, & `NewerRelease`), the `Removed`
entries (as `LockReport`'s), whether `Apply` writes each file (`ConfigChanged`, `LockChanged`) & whether it wrote it
(`ConfigWritten`, `LockWritten`).

## Caches

doup keeps what it caches between runs in **doup's cache dir**. `CacheDir(getenv)` is `DOUP_CACHE_DIR` when it is set &
not empty (a relative path is made absolute from the current dir), else `DefaultCacheDir()`: the `doup` dir in the OS's
per-user cache dir (`os.UserCacheDir`), eg: `~/.cache/doup` on Linux. When the OS has none either, eg: on Linux with
`XDG_CACHE_HOME` & `HOME` both unset, both fail with an error wrapping `ErrNoCacheDir`, which says to set
`DOUP_CACHE_DIR`. `Options.CacheDir` is doup's cache dir too (`CacheDir(os.Getenv)` when empty), so `Update` &
`UpdateLocal` give the plugin host its `proxy` subdir, before any container runtime is opened.

doup has one cache (`CacheNames()`), **`proxy`**: the responses the proxy cached for plugins, in `<cache dir>/proxy`.
Caches are always read & cleared in that order. `ReadCaches` & `ClearCaches` work on the files alone, through
`doup_proxy`'s `StatCache` & `ClearCache`, so neither needs a container runtime or any config:

```go
statuses, err := doupcore.ReadCaches(ctx, doupcore.CacheOptions{Dir: dir}) // Dir: CacheDir(os.Getenv) when empty
for _, cache := range statuses {
	fmt.Println(cache.Name, cache.Dir, cache.Responses, cache.Size)
}
cleared, err := doupcore.ClearCaches(ctx, doupcore.CacheOptions{Dir: dir, Caches: []string{"proxy"}})
```

- `ReadCaches` gives a `CacheStatus` per cache. A cache whose dir doesn't exist holds 0 responses of 0 bytes, & reading
  never creates, changes or removes anything.
- `ClearCaches` clears the caches named in `Caches` (every cache when empty), each once, returning the names cleared. A
  name that is no cache fails with an `*UnknownCacheError` (`"plugins" is no cache, the caches are: proxy`) before
  anything is cleared. A cache whose dir doesn't exist is cleared without creating anything. The proxy's salt is kept.
- A cache that can't be read or cleared fails with a `*CacheError` naming it & the op (`failed to clear the proxy cache:
  …`), which unwraps to why. They run under `core.cache.read` & `core.cache.clear` spans, & log at `debug`.

Plugin, tool & proxy images aren't doup's caches: they are kept by the container runtime & pruned with it, eg: `docker
image prune`, see
[ADR-0037](../../docs/decisions/0037-keep-doups-own-caches-under-one-cache-dir-and-leave-images-to-the-container-runtime.md).
`src/cache.go` never imports `doup_sandbox` or `doup_host`, & a test checks it.

## Plugins & testing

The pipeline uses plugins only through `PluginLoader`, `Platform`, `Ecosystem`, `PlatformContainer` &
`EcosystemContainer`, the typed calls of `doup_host`'s containers, & `Workspace`, `doup_host`'s, whose `Observer` a
writable container tells of its tools. The default loader resolves each plugin with `douphost.Resolve` (or
`Host.ResolveUnlocked` with `AllowUnlocked`) & loads it through one `douphost.Host`. `Options.Plugins` swaps it out, eg:
for fakes.

### The `doup` ecosystem

When `Options.Version` is a release, every repo's ecosystems also include `doup:<version>` (the official
`ecosystem-doup`, which keeps the plugin pins of the repo config & `doup.lock` up to date), after the listed ones & with
the repo config's shared `with`. It isn't in the repo config & is never saved to it. An ecosystem named `doup`, by its
`use` or `id`, replaces it. A development build adds nothing. It is the one plugin that fails softly: when it isn't
locked or its container can't start, a warning says so & it is skipped, rather than failing the repo.

```sh
task test:unit        # src/: reconciliation, content, fingerprints, release notes, events, & locking against an
                      # in-memory registry on loopback
task test:integration # tests/: the whole pipeline, & local mode, against git remotes on disk, with fake plugins
task test:e2e         # tests/e2e/: neutralised release notes, checked with GitHub's markdown API (honours
                      # GITHUB_TOKEN, if set, against the rate limit)
```

`tests/` needs `git` only, no Docker. Its fake plugins resolve plugins as the host would, edit the worktree they were
started on & keep pull requests in memory, finding branches on the bare remote. Each test checks the run left nothing in
its temp dir. `doup_host`'s & `doup_sandbox`'s own tests cover real containers.
