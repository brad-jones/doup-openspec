# Proposal

## Why

On its first run in a repo, or after a batch of upstream releases, doup opens a pull request for every update it finds
at once, which can be dozens. That floods the repo's reviewers & its CI. Renovate solves this with `prConcurrentLimit` &
`prHourlyLimit` ([#30](https://github.com/brad-jones/doup-openspec/issues/30)), & doup has no equivalent yet.

## What Changes

- **A repo config can cap doup's new pull requests**, with a new optional `pull_requests` object:
  - `max_open` (default `10`): at most this many open doup pull requests at once. Every open pull request from a `doup/`
    branch counts, except those the run itself is closing.
  - `max_new_per_hour` (default `0`): at most this many new doup pull requests in each UTC clock hour, counting those
    created earlier in the hour, whatever became of them.
  - `0` turns a limit off. Both are whole numbers, `0` or more.
- **Only new pull requests are limited.** Rebuilding an open pull request, closing one & deleting a branch are never
  held back, so doup keeps the pull requests it already has current.
- **An update held back by a limit is deferred, not failed.** It is reported as skipped, with a reason naming the limit
  that held it back & how to raise it, & is proposed by a later run once there is room. A deferred update keeps its
  branch, & never makes the repo or the run unsuccessful.
- **Which updates go first is fixed.** When the limits leave room for only some new pull requests, `next` updates go
  before `latest` ones (as they are less likely to break), then in the dependency order reconciliation already uses
  (plugin, name, registry). The same observations always give the same choice.
- **The platform plugin interface gets a new method, `listNewPrs`**, returning the pull requests created since a given
  time whose head branch starts with a prefix, open, closed or merged. doup counts the hour's new pull requests with it,
  so it keeps no state of its own between runs. The official GitHub platform plugin implements it.
- **A new ADR** records counting limits from the platform's own record of pull requests, per UTC clock hour, rather than
  from state doup keeps.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `config/repo-config`: the new `pull_requests` limits & their defaults.
- `core/reconciliation`: new updates are created only within the limits, in a fixed order, & the rest are deferred with
  a reason.
- `core/update`: observing a repo also counts the pull requests created this hour, & a deferred update is neither a
  failure nor an error.
- `plugin-interface/platform`: the new `listNewPrs` method.
- `platform-github/pull-requests`: how the GitHub plugin lists new pull requests.

## Impact

- `projects/doup_config`: the repo schema (`repo.schema.json`) & `DoupRepoConfigFile` gain `pull_requests`, with
  defaults in the merged view.
- `projects/doup_plugin`: `platform.openrpc.yaml` gains `listNewPrs`, its bindings are regenerated & `lib.go` re-exports
  its params type.
- `projects/doup_host`: the platform client gets a typed `ListNewPrs` call, & the host's e2e fixture plugin implements
  it.
- `projects/doup_core`: `observe` lists the hour's new pull requests, `RepoState` carries them & the limits, `reconcile`
  applies the limits, & a new skip reason says an update was deferred. Its test fakes implement the new method.
- `projects/doup_plugins/platform/github`: `ListNewPrs`, paging GitHub's pull requests newest first & stopping at the
  first one older than the given time, with its tests & README.
- Docs: the repo config's reference & the platform interface's README, & a new ADR.
- Dashboard issue listing of deferred updates is not part of this change (see Assumptions).

## Assumptions

- **The limits are set per repo, in the repo config.** They protect the repo's reviewers & CI, which its maintainers
  own, as Renovate's do. A bot operator who wants one ceiling for every repo sets it through the existing env overrides,
  eg: `DOUP_REPO_PULL_REQUESTS__MAX_OPEN=5`, which apply to every repo. A bot config setting is left until someone needs
  one.
- **`max_new_per_hour` is off by default.** doup's default schedule (`doup init`) is daily, so an hourly cap would in
  practice cap each day's run, & a first run's backlog would drain at a couple of pull requests a day. `max_open: 10`
  already bounds the flood, as Renovate's default does. Repos that run doup hourly, or want CI spread out, set it.
- **The hour is the UTC clock hour, not a rolling 60 minutes.** A repo run hourly at `:17` would otherwise see the last
  run's pull requests, made a few seconds less than an hour ago, & create nothing every other run. Renovate counts the
  same way.
- **Closing frees room in the same run.** Pull requests the run decides to close don't count towards `max_open`, even
  though the closes run after the creates. A repo may be over its limit for the few seconds in between, or until the
  next run if a close fails. Counting them would hold a slot for a pull request that is going away.
- **Every open doup pull request counts towards `max_open`**, including ones doup leaves alone, eg: one someone else has
  pushed to, or one of a dependency whose lookup failed. They are still open pull requests for reviewers to deal with.
- **`listNewPrs` is required, not optional.** Every hosting platform can list pull requests by when they were created, &
  doup has no other way to count them without keeping state. There are no third party platform plugins to keep working
  (doup has no users yet).
- **Deferred updates are not listed in a dashboard issue.** doup has no dashboard issue yet; #26 tracks it, & can list
  deferred updates once it exists. Until then they are in the run's report & logs.
- **Limits apply in dry runs & local mode too**, as both run the same reconciliation, so a dry run shows which updates
  would be deferred.
