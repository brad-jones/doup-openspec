# Proposal

## Why

Every building block of doup now exists, but nothing yet does what doup is _for_: keeping a repo's dependencies up to
date through pull requests. The pieces stop short of it on purpose:

- `doup_config` loads the bot & repo configs & the lock file, & has a local mode (`LoadBotOrDefault`) & the
  `concurrency` limits, but nothing acts on them.
- `doup_host` runs plugins & says "the update flow & the CLI use it".
- `doup_git` names update branches, inspects them & pushes with leases, but nothing decides which to push or delete.
- `doup_registry` lists tags & resolves digests "which is all `doup lock` needs", & both it & ADR-0018 name `doup_core`
  as the module that joins it with config.
- `douphost.Resolve` fails an unlocked plugin with "run `doup lock`", which doesn't exist yet.

`doup_core` is the programmatic interface of doup as a whole: it joins these into the update pipeline & `doup lock`. The
CLI (`doup_cli`, a later change) is then a thin cobra & fang layer over it
([ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md)). Both the
[Rust version's `core` crate](https://github.com/brad-jones/doup/tree/master/projects/core) &
[doup-bun's `@doup/core`](https://github.com/brad-jones/doup-bun/tree/master/projects/doup-core) did this job with the
same design, which this change ports onto the Go modules.

## What Changes

- **A new Go library module, `projects/doup_core`**, with integration tests in `projects/doup_core/tests`.
- **The update pipeline.** For every repo in the bot config (up to `concurrency.repos` at once):
  1. clone it;
  2. load its config & lock file;
  3. load its platform & ecosystem plugins;
  4. discover the dependencies;
  5. look up their versions;
  6. observe existing doup branches & pull requests;
  7. reconcile, which purely decides the actions;
  8. execute them: build & push each update, open or update its pull request, close stale pull requests & delete stale
     branches.

  The pipeline has these properties:
  - **Shared host**: one plugin host, so one proxy, is shared by every repo in a run
    ([ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md)).
  - **Limits**: the bot config's four `concurrency` limits bound the work.
  - **Errors stay local**: an error is confined to the repo, dependency or action it hit, & is recorded in a report. A
    run never fails as a whole.
  - **Cancellation**: cancelling a run stops it & cleans up every container, clone & worktree.
  - **Dry run**: works out every action without pushing anything or touching any pull request.
- **Local mode.** Runs the same pipeline for the one repo checked out at, or above, a directory. Its config & lock come
  from the checkout as they are, uncommitted changes included, & everything else runs in a fresh clone of `origin`. This
  is for trying out a `doup.yaml` change before committing it.
- **Reconciliation.** Each dependency with an update available gets up to two updates, `next` & `latest`, each on its
  own branch & pull request. Existing work is respected:
  - someone else's commits are never overwritten;
  - a version a maintainer closed is never proposed again;
  - a pull request is rebuilt when it is behind or was built by a different doup;
  - pull requests & branches no update claims are closed & deleted.

  Every action carries a typed reason, written for maintainers.
- **Pull requests.** doup controls each pull request's title, body & fingerprint:
  - **Title**: also used as the commit message.
  - **Body**: a summary, tables of the dependency & where it occurs, & release notes, cut down to fit a size limit.
  - **Fingerprint**: records the host revision, the plugins' images & their literal `with`, so a change to any of them
    rebuilds the pull request & rotating a secret doesn't.
- **Progress events.** A run reports typed progress events to an optional observer, so a UI can render live progress
  without depending on log text. Logs & spans stay diagnostic
  ([ADR-0011](../../../docs/decisions/0011-log-with-slog-and-trace-with-opentelemetry.md)). This is recorded in a new
  ADR.
- **Locking (`doup lock`).** Finds the repo config & pins every image plugin to a tag & digest in `doup.lock`, using the
  registry: a range resolves to its highest matching tag & an exact tag to its digest.
  - **Sticky by default**: entries already locked are kept as they are.
  - **Upgrade**: re-resolves the named plugins, or all of them, within their ranges.
  - **Pruning**: entries no plugin uses are removed, & the file is only written when it changed.
  - It never edits `doup.yaml`.
- **Unlocked local images.** An opt-in lets a plugin with an exact tag missing from the lock run the image the runtime
  already has under that tag, pinned to its local identity, eg: a plugin image built locally to try out with local mode.
  An unlocked tag is never pulled.
- **Out of scope**:
  - The CLI (`doup_cli`).
  - `doup add`, `doup remove` & `doup init` (with its platform & ecosystem catalogs & CI files), & raising a plugin's
    range in `doup.yaml` (Rust's `upgrade`). These come in a later core change.
  - `doup self-update` & `doup cache`.
  - Script plugins ([ADR-0010](../../../docs/decisions/0010-script-plugins-declare-dependencies-inline.md)), a separate
    host change.
  - A doup ecosystem plugin that opens pull requests to update a repo's own `doup.lock`.

## Capabilities

### New Capabilities

- `core/update`: the update pipeline over the bot config's repos. Covers its stages, sharing one host, the concurrency
  limits, confining errors, the report, cancellation, cleanup & dry runs.
- `core/local-mode`: updating the one repo checked out at, or above, a directory. Covers finding it, reading its config
  from the checkout, cloning `origin` & matching it to the bot config's repo.
- `core/reconciliation`: deciding the actions from what was observed. Covers `next` & `latest` updates, respecting
  foreign commits & closed versions, rebuilding, closing, deleting, protected branches & reasons.
- `core/pull-requests`: what doup puts in a pull request. Covers the title & commit message, the body, release notes &
  the size limit, close comments & the fingerprint.
- `core/progress`: the typed progress events a run reports to an observer, & their order.
- `core/lock`: locking a repo config's image plugins. Covers finding the config, resolving ranges & tags, sticky
  entries, upgrading, pruning & the report.

### Modified Capabilities

- `host/plugins`: with an explicit opt-in, a plugin with an exact tag & no lock entry runs the image the runtime already
  has for that tag, pinned to its local identity. It still fails as "not locked" when the runtime doesn't have it.
  Without the opt-in nothing changes.
- `sandbox/runtime`: a runtime reports the local identity of an image it already has, without pulling it. A container's
  image may be given as such a local identity, which is never pulled.

## Impact

- **New modules**, each registered in `go.work`: `projects/doup_core` (library) & `projects/doup_core/tests`
  (integration tests: the whole pipeline against `file://` git remotes with fake plugins, & locking against an in-memory
  registry).
- **Changed modules**:
  - `projects/doup_host`: the unlocked opt-in when resolving a plugin.
  - `projects/doup_sandbox`: looking up an image's local identity, & running a container by it, in the front end & the
    Docker strategy.
- **Dependencies**: doup modules (`doup_config`, `doup_host`, `doup_git`, `doup_registry`, `doup_plugin`,
  `doup_sandbox`), plus OpenTelemetry's trace API & `Masterminds/semver`, which they already use. The unit tests also
  use `go-containerregistry`'s in-memory registry, as `doup_registry`'s do. Everything stays pure Go & CGO free.
- **ADRs**: one new, [ADR-0030](../../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md), for
  reporting progress as typed events apart from logs. The index is updated. `add-doup-host`'s open question on caching
  plugin answers across runs is settled in design.md.
- **Taskfile**: nothing new, `doup_core` is a library. Its tests need no Docker daemon. Only `doup_sandbox`'s tests of
  local image identities do, as its integration tests already do.
