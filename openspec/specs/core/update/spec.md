# core/update Specification

## Purpose

Defines doup's update pipeline: how every repo the bot is configured for has its dependencies updated through pull
requests, how much work runs at once, & how failures, cancellation & dry runs behave.

## Requirements

### Requirement: Every configured repo is updated

A run SHALL update every repo in the bot config's `repos`. Each repo SHALL go through the same stages, in order: clone,
load its config & lock file, load its plugins, discover its dependencies, look up their versions, observe its existing
doup branches & pull requests, reconcile, & execute.

#### Scenario: Two repos

- **GIVEN** a bot config with two repos, each with a valid repo config & lock file
- **WHEN** a run is made
- **THEN** each repo is cloned, its dependencies discovered & its actions reconciled & executed, & the report has one
  entry per repo, in the order of `repos`

### Requirement: A repo is cloned shallowly with its auth

A repo SHALL be cloned from its `origin`, with only its default branch's latest commit, into a temporary directory,
using the `auth` the bot config gives it (its own, else the shared `auth` for its transport). Without any `auth`, the
user's own git setup SHALL be used.

#### Scenario: Shared https auth

- **GIVEN** a repo with an `https://` origin & no `auth`, & a top-level `auth.https`
- **WHEN** it is cloned
- **THEN** the clone authenticates with the top-level `auth.https`

#### Scenario: Clone fails

- **WHEN** a repo's origin doesn't exist
- **THEN** that repo fails with a clone error, & every other repo is still updated

### Requirement: A repo's config is loaded as the bot allows

A repo's config SHALL be found in its clone & loaded with the `DOUP_REPO_*` & `DOUP_REPO_<index>_*` env overrides, its
`${env:...}` references limited to the bot config's `repo_env`, & its `${secret:...}` references checked against the bot
config's secrets. Its lock file SHALL be read from beside it. A config that can't be loaded SHALL fail the repo before
any plugin is started.

#### Scenario: Repo config missing

- **WHEN** a cloned repo has no `doup.json`, `doup.yaml` or `doup.yml`
- **THEN** that repo fails with a config error, & no plugin is started for it

#### Scenario: Per-repo override

- **GIVEN** the repo at index 1 & `DOUP_REPO_1_PLATFORM__WITH__DRAFT=true`
- **WHEN** its config is loaded
- **THEN** its platform plugin's `with` has `draft` set to `"true"`, & no other repo's does

#### Scenario: Env var not allowed

- **GIVEN** a bot config whose `repo_env` doesn't list `SOME_TOKEN`
- **WHEN** a repo config references `${env:SOME_TOKEN}`
- **THEN** that repo fails with a config error naming the reference

### Requirement: One plugin host serves the whole run

Every repo of a run SHALL load its plugins through one plugin host, so that every plugin of every repo shares one proxy.
The host SHALL be closed once every repo is done.

#### Scenario: Shared proxy

- **GIVEN** two repos whose plugins need network access
- **WHEN** a run updates both
- **THEN** one proxy is started for the run, & each plugin has its own session in it

### Requirement: A repo's plugins are loaded before any work

A repo's platform plugin & every ecosystem plugin SHALL be loaded, concurrently, before any dependency is discovered. A
plugin that can't be loaded, eg: one that isn't locked, SHALL fail the repo.

#### Scenario: Unlocked plugin

- **GIVEN** a repo config with an ecosystem plugin that has no entry in `doup.lock`
- **WHEN** the repo is updated
- **THEN** the repo fails with a plugin error naming the plugin & saying to run `doup lock`, & nothing is discovered

### Requirement: Dependencies are discovered by every ecosystem

Every ecosystem plugin SHALL discover its dependencies concurrently, on the clone mounted read-only. A dependency
belongs to the plugin that discovered it. An ecosystem whose discovery fails SHALL fail the repo, so that none of its
pull requests are closed for want of its dependencies.

#### Scenario: Two ecosystems

- **GIVEN** a repo config with ecosystem plugins `cargo` & `npm`
- **WHEN** the repo is updated
- **THEN** both discover their dependencies, & each dependency is attributed to the plugin that found it

#### Scenario: Discovery fails

- **GIVEN** an ecosystem plugin whose discovery fails
- **WHEN** the repo is updated
- **THEN** the repo fails with a discovery error naming the plugin, & no pull request or branch is changed

### Requirement: A failed version lookup only affects its dependency

The versions of every discovered dependency SHALL be looked up. A lookup that fails SHALL be recorded as a dependency
error, & the repo SHALL carry on with every other dependency. The branches & pull requests of that dependency, & of
every group a rule would put either of its updates in, SHALL be left alone.

#### Scenario: One lookup fails

- **GIVEN** dependencies `serde` & `tokio`, & a lookup of `serde` that fails
- **WHEN** the repo is updated
- **THEN** the report has a dependency error for `serde`, `tokio`'s updates are still made, & `serde`'s pull requests &
  branches are untouched

#### Scenario: A grouped dependency's lookup fails

- **GIVEN** a rule putting `golang.org/x/*` in group `golang-x`, dependencies `golang.org/x/net`, `golang.org/x/text` &
  `tokio`, & a lookup of `golang.org/x/net` that fails
- **WHEN** the repo is updated
- **THEN** the report has a dependency error for `golang.org/x/net`, `golang-x`'s grouped pull requests & branches are
  untouched, & `tokio`'s updates are still made

### Requirement: Existing doup work is observed

Before reconciling, the repo's `doup/` branches SHALL be inspected (each branch's tip, the authors of its own commits &
whether it is behind the default branch), its open pull requests from `doup/` branches listed, & the pull requests
closed without merging on the branches of every available update listed, a group's branches included.

#### Scenario: Observed

- **GIVEN** a repo with a `doup/` branch, an open doup pull request & a closed one
- **WHEN** the repo is updated
- **THEN** reconciliation sees the branch with its tip, authors & whether it is behind, & both pull requests

#### Scenario: Closed grouped pull request

- **GIVEN** a group `types` with a `next` grouped update, & a pull request on its branch closed without merging
- **WHEN** the repo is updated
- **THEN** reconciliation sees the closed pull request

### Requirement: The hour's new pull requests are observed when an hourly limit is set

When the repo's `pull_requests.max_new_per_hour` is above `0` & the run isn't a rebase (a dry run lists them too),
observing SHALL also list the pull requests from `doup/` branches created since the start of the current UTC hour,
whatever their state. Otherwise they SHALL NOT be listed.

#### Scenario: This hour's pull requests

- **GIVEN** `max_new_per_hour: 2`, a run at 10:20 UTC, & doup pull requests created at 09:59 & at 10:05 UTC, the second
  since merged
- **WHEN** the repo is updated
- **THEN** reconciliation counts one pull request created this hour

#### Scenario: Listing new pull requests fails

- **GIVEN** `max_new_per_hour: 2` & a platform plugin whose `listNewPrs` fails
- **WHEN** the repo is updated
- **THEN** the repo fails with an observe error, & no action is executed

#### Scenario: Hourly limit off

- **GIVEN** `max_new_per_hour: 0` & a platform plugin whose `listNewPrs` fails
- **WHEN** the repo is updated
- **THEN** the hour's pull requests aren't listed, & the repo doesn't fail for it

#### Scenario: A rebase doesn't count

- **GIVEN** `max_new_per_hour: 2`
- **WHEN** one doup pull request is rebuilt with `doup rebase`
- **THEN** the hour's pull requests aren't listed

### Requirement: Branches are inspected by the platform when it can

Branches SHALL be inspected by the platform plugin when it supports branch inspection. When it doesn't, they SHALL be
inspected with git, without changing the clone. When the platform's inspection fails for any other reason, the repo
SHALL fail rather than fall back to git.

#### Scenario: Platform without branch inspection

- **GIVEN** a platform plugin that answers branch inspection as unsupported
- **WHEN** the repo is updated
- **THEN** every `doup/` branch is inspected with git, & the repo carries on

#### Scenario: Platform inspection fails

- **GIVEN** a platform plugin whose branch inspection fails with an HTTP error
- **WHEN** the repo is updated
- **THEN** the repo fails with an observe error, & no action is executed

### Requirement: Observed tips lease every branch change

The tip a branch was observed at SHALL be the lease for rebuilding or deleting it, & a branch observed as missing SHALL
only be created if it is still missing. A branch someone pushed to since it was observed SHALL never be overwritten or
deleted: that action SHALL fail.

#### Scenario: Pushed to since observed

- **GIVEN** a doup branch observed at one tip, that someone pushes to before doup rebuilds it
- **WHEN** doup pushes its rebuild
- **THEN** the push is refused, the action fails, & the branch keeps the other person's commit

### Requirement: Updates are built in their own worktree

Each update SHALL be applied in a fresh worktree of its branch, started from the default branch, by a fresh writable
container of its ecosystem plugin, & a grouped update by a fresh writable container of each ecosystem plugin with an
update in it (see the core/grouping capability). Whatever changed SHALL be committed as doup & pushed. An update that
changes nothing SHALL fail its action, & nothing SHALL be pushed.

#### Scenario: Update applied

- **WHEN** an update of `serde` to `1.4.0` is executed
- **THEN** the plugin applies it in a worktree of the update's branch, & the change is committed as doup & pushed to
  that branch

#### Scenario: Nothing changed

- **GIVEN** an ecosystem plugin whose update changes no file
- **WHEN** the update is executed
- **THEN** its action fails saying nothing changed, & no branch is pushed & no pull request opened

#### Scenario: Grouped update applied

- **WHEN** a grouped update holding `golang.org/x/net` & `golang.org/x/text` is executed
- **THEN** both are applied in one worktree of the group's branch, & the change is committed once as doup & pushed to
  that branch

### Requirement: Actions are executed in order

A repo's updates SHALL be executed first, each pushing its branch then creating or updating its pull request. Pull
requests SHALL then be closed, then branches deleted. A failed action SHALL NOT stop the others, except that a branch
SHALL NOT be deleted when closing its pull request failed.

#### Scenario: Close fails

- **GIVEN** a pull request to close & its branch to delete
- **WHEN** closing the pull request fails
- **THEN** that action fails, the branch deletion is reported as not attempted, & the branch is left alone

### Requirement: Concurrency limits bound the work

A run SHALL update at most `concurrency.repos` repos at once. Within a repo, at most `concurrency.plugin_calls` plugin
calls SHALL be in flight & at most `concurrency.git_operations` git operations SHALL reach its remote at once. At most
`concurrency.apply_updates` updates SHALL be applied at once across every repo.

#### Scenario: Repo limit

- **GIVEN** `concurrency.repos: 2` & five repos
- **WHEN** a run is made
- **THEN** no more than two repos are being updated at any time, & all five are updated

#### Scenario: Apply limit across repos

- **GIVEN** `concurrency.apply_updates: 1` & two repos with updates
- **WHEN** a run is made
- **THEN** no two updates are ever applied at once, even in different repos

### Requirement: Several updates of a repo may run at once

Updates of the same repo SHALL be able to be applied & pushed at the same time, within the limits, each in its own
worktree. Operations that write to the clone SHALL never fail because another is in progress.

#### Scenario: Concurrent updates

- **GIVEN** `concurrency.apply_updates: 2` & a repo with two updates
- **WHEN** the repo is updated
- **THEN** both updates are applied & pushed, each from its own worktree, & neither fails on a lock held by the other

### Requirement: A run reports every outcome

A run SHALL return a report & never fail as a whole. Per repo, the report SHALL hold its origin, its error if it failed,
its dependency errors, & each action with its reason & outcome: planned, skipped, done (with the pull request's URL),
failed (with its error) or not attempted.

#### Scenario: Mixed outcomes

- **GIVEN** a run where one repo fails to clone & another creates a pull request
- **WHEN** the run ends
- **THEN** the report has the first repo's clone error, & the second repo's create action as done with its URL

### Requirement: A run is successful only without errors

A repo SHALL be successful when it has no error, no dependency error & no failed action. A run SHALL be successful when
every repo is. The report SHALL list the repos that weren't. An update deferred by a pull request limit is a skipped
action, never a failed one.

#### Scenario: One failed action

- **GIVEN** a run where every action succeeds except one push
- **WHEN** the run ends
- **THEN** the run isn't successful, & the repo of the failed push is listed as failed

#### Scenario: Deferred updates

- **GIVEN** a repo whose limits defer 5 of its updates, & whose other actions all succeed
- **WHEN** the run ends
- **THEN** the 5 updates are reported as skipped with their reasons, & the run is successful

### Requirement: Errors describe their own context

Every error in a report SHALL say which stage or action it hit & keep the error that caused it, so the whole chain can
be shown. For image acquisition, the report SHALL substitute a safe cause for raw runtime diagnostics, retaining the
operation, safe image name & any plugin context. No error SHALL hold a secret's value, a credential or a URL's password.

#### Scenario: Clone error chain

- **GIVEN** a repo whose clone fails as the repository wasn't found
- **WHEN** its error is shown with its causes
- **THEN** it reads as a failure to clone the repo, caused by the repository not being found, with the URL's password
  redacted

#### Scenario: Denied plugin image

- **GIVEN** access to a plugin image was denied & the runtime's explanation contains credentials
- **WHEN** the run returns its report, with or without an observer
- **THEN** the failure identifies the stage, plugin, pull & image, with access denied as its cause & no raw diagnostic
  anywhere in the error chain

#### Scenario: Missing local image

- **WHEN** a plugin's local image disappears before startup
- **THEN** the report describes a missing local image, not a registry failure

### Requirement: A dry run changes nothing

A dry run SHALL clone every repo, run its plugins & work out its actions, & report each action as planned or skipped. It
SHALL NOT apply any update, push or delete any branch, or create, update or close any pull request.

#### Scenario: Dry run

- **GIVEN** a repo with an update available & a stale pull request
- **WHEN** a dry run is made
- **THEN** the report plans a create & a close, & no branch or pull request changes on the remote

### Requirement: A run can be cancelled

When a run is cancelled, repos that haven't started SHALL fail as cancelled, & repos in progress SHALL stop at their
next stage & fail as cancelled. Plugin calls in flight SHALL be stopped. The run SHALL still return its report, once
everything it created is cleaned up.

#### Scenario: Cancelled mid-run

- **GIVEN** a run with five repos & `concurrency.repos: 1`
- **WHEN** it is cancelled while the first repo is applying an update
- **THEN** the update stops, the first repo fails as cancelled & so do the four that hadn't started, & the run returns
  its report

### Requirement: Nothing is left behind

Once a repo is done, whether it succeeded, failed or was cancelled, its plugin containers, clone & worktrees SHALL be
removed. Once the run is done, the plugin host & proxy SHALL be closed.

#### Scenario: Failed repo cleaned up

- **GIVEN** a repo that fails while applying an update
- **WHEN** the run returns
- **THEN** none of its containers, its clone or its worktrees remain
