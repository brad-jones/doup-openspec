# Design

## Context

See proposal.md for why, & the delta specs for the behavior. What exists today:

- A repo's update runs in stages (`projects/doup_core/src/repo.go`): clone, config, plugins, discover, look up,
  **observe**, **reconcile**, execute. `observe` (`observe.go`) lists the repo's open `doup/` pull requests
  (`listOpenPrs`), the closed ones of every candidate branch (`listClosedPrs`) & inspects the branches, concurrently,
  into a `RepoState`. `reconcile` (`reconcile.go`) is pure: it decides every action from that `RepoState` alone, & is
  unit tested without any plugin.
- `reconcile` walks the dependencies sorted by plugin, name & registry, & each dependency's `next` then `latest` update,
  deciding create, update or skip. `linkPairs` then links each pair's pull requests, & the closes & deletes follow.
- A skip carries a typed `SkipReason` (`reason.go`), rendered as sentences in the report & logs. Skipped actions never
  make a repo unsuccessful (`report.go`).
- doup keeps no state between runs. Everything it decides from is read back from git & the platform each run, eg: a
  declined version is a closed pull request at that version, & what built a pull request is its fingerprint.
- The platform plugin interface (`projects/doup_plugin/platform.openrpc.yaml`) has no way to ask when a pull request was
  created, & `listClosedPrs` leaves merged pull requests out.
- The bot config's `concurrency` limits fill a `0` with the default (`doup_config/src/bot.go`), as `0` is invalid there.

This change records
[ADR-0063](../../../docs/decisions/0063-count-pull-request-limits-from-the-platform-per-utc-clock-hour.md).

## Goals / Non-Goals

**Goals:**

- The decision of what to hold back stays in `reconcile`, pure & unit tested from a `RepoState`.
- doup stays stateless: the limits are counted from what the platform reports each run.
- Holding an update back never loses it: a later run proposes it with no one acting.

**Non-Goals:**

- Limiting anything but new pull requests (eg: rebuilds, which keep open pull requests mergeable).
- A bot config ceiling, a per-plugin or per-ecosystem limit, a limit on branches, or a configurable window (eg: per
  day). Each can be added later beside these without changing them.
- Listing deferred updates in a dashboard issue (#26).
- Rate limits of the platform's API: the GitHub plugin already handles those
  (`openspec/specs/platform-github/requests`).

## Decisions

### Two limits in the repo config, `0` meaning off

`DoupRepoConfigFile` gets `PullRequests PullRequestLimits` (`json:"pull_requests,omitzero"`), with `MaxOpen` &
`MaxNewPerHour` as `*int`, so a missing limit (nil) is told apart from `0`. `hydrate` fills a nil with its default in
the merged view only, as the spec's "Pull request limits" asks. The literal view stays exactly what is in the file
(`openspec/specs/config/loading`): it is the only view that can be saved, & `doup add`, `remove` & `upgrade` save it, so
a default filled in there would be written into every repo's `doup.yaml` they touch. The accessors `MaxOpen()` &
`MaxNewPerHour()` return the limit as a plain `int`, its default when nil, so a consumer never reads a nil whichever
view it holds. `PullRequestLimits` gets an `IsZero()` (both limits nil), as `doup_config/README.md`'s "Adding a field"
asks, so `omitzero` leaves an untouched `pull_requests` out when saving. The schema gives `pull_requests`
`additionalProperties: false`, & each limit a `nonNegativeInteger`: an integer `0` or more, or a string of digits, as
the `DOUP_REPO_*` env vars are strings, the same way the bot schema's `positiveInteger` does. The defaults are in the
schema's `default` too, for editors. The defaults are the exported constants `DefaultMaxOpen` (`10`) &
`DefaultMaxNewPerHour` (`0`), which the accessors & `hydrate` use; no defaults constructor is needed.

Names: `max_open` & `max_new_per_hour` read as what they bound, & sit under `pull_requests`, which leaves room for other
pull request settings. Renovate's `prConcurrentLimit` & `prHourlyLimit` were considered, but doup's config is snake_case
& grouped. `0` for off matches Renovate & is what someone coming from it would try. `false` or `null` were considered &
rejected: a number that is sometimes a boolean is harder to override from an env var.

**Defaults: `max_open: 10`, `max_new_per_hour: 0`.** See the proposal's Assumptions: doup's default schedule is daily,
so an hourly cap on by default would throttle a first run's backlog to a couple of pull requests a day, while `10` open
already bounds what reviewers & CI face. Renovate's defaults (10 & 2) assume it runs many times an hour.

**Repo level only.** See the proposal's Assumptions. The existing `DOUP_REPO_PULL_REQUESTS__MAX_OPEN` (every repo) &
`DOUP_REPO_<index>_PULL_REQUESTS__MAX_OPEN` (one repo) overrides give a bot operator control without a new bot setting.

### The counts come from the platform, per UTC clock hour

[ADR-0063](../../../docs/decisions/0063-count-pull-request-limits-from-the-platform-per-utc-clock-hour.md) decides it;
this is how:

- The platform interface gets a required method, `listNewPrs(headBranchPrefix, since)`, `since` an RFC 3339 string,
  returning `PullRequest[]` of any state created at or after `since`. The bindings are regenerated (`task
  plugin:generate`), `lib.go` re-exports `ListNewPrsParams`, & `doup_host`'s `PlatformContainer` gets `ListNewPrs(ctx,
  prefix, since time.Time)`, formatting `since` in UTC with `time.RFC3339`.
- `observe` lists them concurrently with its other calls, within `concurrency.plugin_calls`, with `since` the start of
  the current UTC hour (`now().UTC().Truncate(time.Hour)`), `now` read once per repo when observing starts. `now` is an
  unexported `func() time.Time` on the run, set to `time.Now` by `newRun`, which unit tests in `src/` replace to check
  the `since` sent to a fake platform (the core's public `Options` gain no clock). It stores the count in
  `RepoState.NewThisHour`, & the repo config's limits in `RepoState.Limits`, so `reconcile` stays pure. `Limits` is a
  core type of two plain `int`s (`MaxOpen`, `MaxNewPerHour`), `0` meaning off, filled from the config's accessors, so a
  zero `RepoState` (as reconcile's existing tests build) has no limits & decides as today. The call is skipped when
  `max_new_per_hour` is `0`, as nothing reads it, which saves a call per repo by default. It is skipped for `doup
  rebase` too (`p.target != nil`), which never creates a pull request, so a rebase neither pays for the call nor fails
  on it. A failure fails the repo as an observe error, as the other listings do, since an undercount would break the
  limit.
- The GitHub plugin lists `state=all`, `sort=created`, `direction=desc`, 100 a page, keeping pull requests whose head
  branch is in the repository & starts with the prefix, & stops at the first one created before `since`. A busy repo is
  then one page, not its whole history. It parses `since` first & fails with "invalid input" when it isn't RFC 3339.

Alternatives considered:

- **A rolling 60 minutes.** Rejected, as an hourly schedule would see the previous run's pull requests made just under
  an hour ago & create nothing every other run (see the proposal's Assumptions).
- **Adding `createdAt` to `PullRequest` & reusing the existing listings.** Rejected: they don't return merged pull
  requests, which a creation limit must count, & `listClosedPrs` only covers this run's candidate branches.
- **Keeping a record of what doup created**, eg: in a file, a branch or a cache. Rejected by ADR-0063: a new kind of
  state to keep consistent across runs, machines & CI, for a fact the platform already has.
- **A per-run cap instead of an hourly one.** Simpler, & needs no new method, but depends on how often doup is run, & a
  rerun or a manual run would double it. The hourly limit with a once a day schedule already behaves as a daily cap.
- **An optional method**, falling back to a per-run cap. Rejected as two behaviors for one setting, for platform plugins
  that don't exist (see the proposal's Assumptions).

### `reconcile` decides creates in two passes

`reconcile` first decides every update as today, with `default:` meaning "would be created". It then counts the room:

```text
open    = open doup PRs - PRs this reconcile closes
room    = unbounded
room    = min(room, max_open - open)              if max_open > 0
room    = min(room, max_new_per_hour - new_hour)  if max_new_per_hour > 0
room    = max(room, 0)
```

The would-be creates are ordered `next` before `latest`, then by their dependency's order (already the walk's order, so
a stable sort on kind is enough). The first `room` stay creates; the rest become `ActionSkip` with `SkipReason{Kind:
SkipDeferred, Limit: ..., Value: ..., Count: ...}`. `Limit` is a typed `DeferLimit` (`DeferMaxOpen` or
`DeferMaxNewPerHour`, re-exported from `lib.go` with `SkipDeferred`, & rendering as the setting's name), the limit that
left no room (`max_open` when both did, as merging pull requests is what frees it), `Value` its value, & `Count` what it
counts once this run's creates are added: `open + creates` for `max_open`, `new_hour + creates` for `max_new_per_hour`.
So with 8 open, `max_open: 10` & 5 would-be creates, 2 are created & the 3 deferred say 10 are open; when already over
the limit (7 open, `max_open: 5`), they say 7. Their branch stays in `used`, so an existing branch of a deferred update
is kept for the later run to rebuild with its lease. `linkPairs` runs after this, so a created update whose pair was
deferred links to nothing, & is rebuilt to add the link once the pair is created, as today.

The closes are decided before the room is counted, which needs the close pass to move ahead of the limit pass but after
the update pass; the actions' order in the result (updates, closes, deletes) doesn't change.

Rendered, stating the count & the limit apart so an over-limit repo reads right: "doup has 10 open pull requests, &
`pull_requests.max_open` allows 10, so this update waits for a later run. Merge or close some of them, or raise the
limit." & "doup has opened 2 pull requests this hour, & `pull_requests.max_new_per_hour` allows 2, so this update waits
for a later run. It goes out in a later hour, or raise the limit." The report shows the action as `skip: <update>` with
that reason, & a skip never makes a repo unsuccessful, so no change to `report.go` is needed.

Alternatives considered:

- **Interleaving per dependency** (a dependency's `next` then its `latest`), the walk's natural order. Rejected: when
  room is short, a breaking `latest` would take the place of another dependency's safe `next`.
- **A new action kind, `ActionDefer`.** Rejected: it is a skip with a reason, & everything that handles skips (the
  report, progress, dry runs) then handles it unchanged.
- **Prioritizing by something richer**, eg: security fixes or a configured priority. No plugin reports such a thing yet;
  a later change can sort by it ahead of the kind.

### Counting what stays open

Every open pull request from a `doup/` branch counts, including foreign, protected & skipped plugins' ones, minus those
being closed. See the proposal's Assumptions for why. A pull request doup is rebuilding stays open, so it counts.

## Risks / Trade-offs

- [A create that fails, eg: nothing changed, still used one of the run's slots] → The updates it held back wait for the
  next run rather than taking its place in this one. Reconcile decides before execution, & a failed create is reported
  as failed, so this only delays them by a run.

- [Over the limit for a moment: the creates run before the closes they made room for] → Seconds at most; if a close
  fails, the repo is over its limit by the failed closes until a later run closes them. The limit is then simply full, &
  nothing more is created.
- [Concurrent runs on one repo (eg: a manual run during the scheduled one) both see the same room & both create] → Each
  run's own limit holds; together they can create up to twice the room once. The scheduled workflow already runs in one
  concurrency group, & a one-off overshoot only brings forward pull requests that would come anyway.
- [Clock skew between doup & the platform near the top of the hour] → `since` is doup's clock & `created_at` the
  platform's; a few seconds' skew can put a pull request in the wrong hour, so an hour may see one more or one fewer
  than its limit. Acceptable for a limit meant to smooth load.
- [Starvation: the same updates always go first] → They only go first until created; deferred ones are chosen once the
  earlier ones have pull requests (which no longer need room). An update can only wait forever if pull requests are
  never merged or closed, which is the limit doing its job.
- [`listNewPrs` adds a GitHub request per repo per run when `max_new_per_hour` is set] → One page in almost every case,
  & none when the hourly limit is off, the default.
- [Branches of deferred updates are kept] → Only branches that already exist & have no open pull request, eg: left by a
  failed earlier create. They are rebuilt with their lease once the update is created, or deleted as today once the
  update goes away.

## Migration Plan

None needed: the limits are new & default to a bound of 10 open pull requests. Rolling back the change removes the
limits, & any deferred updates are created by the next run.
