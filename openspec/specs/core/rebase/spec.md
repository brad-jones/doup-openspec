# core/rebase Specification

## Purpose

Defines how doup brings one of its pull requests up to date on request: how the pull request & its repo are found, what
work is done for it, which outcomes it can have, & when it fails.

## Requirements

### Requirement: The URL picks a repo of the bot config

A rebase SHALL be given a pull request's URL, & SHALL pick the bot config's repo whose origin is on the URL's host, at a
path the URL's path starts with, in whole, case-sensitive path segments. The longest path SHALL win, & of equally long
ones the first in the bot config. A URL that isn't `http` or `https`, or that no repo matches, SHALL fail the rebase
before any repo is cloned.

#### Scenario: Pull request of a repo

- **GIVEN** a bot config with the repos `https://github.com/acme/app.git` & `git@github.com:acme/api.git`
- **WHEN** `https://github.com/acme/api/pull/42` is rebased
- **THEN** only `git@github.com:acme/api.git` is cloned

#### Scenario: Nested path

- **GIVEN** a bot config with the repos `https://gitlab.com/acme/app.git` & `https://gitlab.com/acme/app/web.git`
- **WHEN** `https://gitlab.com/acme/app/web/-/merge_requests/7` is rebased
- **THEN** only `https://gitlab.com/acme/app/web.git` is cloned

#### Scenario: Partial segment

- **GIVEN** a bot config whose only repo is `https://github.com/acme/app.git`
- **WHEN** `https://github.com/acme/application/pull/1` is rebased
- **THEN** it fails saying no repo of the bot config has that pull request, & nothing is cloned

#### Scenario: Same repo listed twice

- **GIVEN** a bot config whose repos 0 & 1 are both `https://github.com/acme/app.git`, with different auth
- **WHEN** `https://github.com/acme/app/pull/42` is rebased
- **THEN** only repo 0 is cloned, with its own auth

#### Scenario: Different case

- **GIVEN** a bot config whose only repo is `https://github.com/Acme/app.git`
- **WHEN** `https://github.com/acme/app/pull/42` is rebased
- **THEN** it fails saying no repo of the bot config has that pull request, & nothing is cloned

#### Scenario: Not a URL

- **WHEN** `42` is rebased
- **THEN** it fails saying `42` isn't a pull request's URL, & nothing is cloned

### Requirement: The pull request is found among the repo's open doup pull requests

The repo SHALL be cloned, & its config & plugins loaded, as for an update. The pull request SHALL then be found among
the repo's open pull requests from doup branches by its URL, as the platform gives it, before any dependency is
discovered. When none has that URL, the repo SHALL fail saying so, & nothing SHALL be discovered or changed.

#### Scenario: Found

- **GIVEN** an open pull request from `doup/cargo/next/serde-<hash>` at `https://github.com/acme/app/pull/42`
- **WHEN** `https://github.com/acme/app/pull/42` is rebased
- **THEN** the rebase carries on for the branch `doup/cargo/next/serde-<hash>`

#### Scenario: Not a doup pull request

- **GIVEN** an open pull request at `https://github.com/acme/app/pull/7` from the branch `fix-login`
- **WHEN** it is rebased
- **THEN** the repo fails saying `https://github.com/acme/app/pull/7` isn't an open doup pull request, & no branch or
  pull request is changed

#### Scenario: Already merged

- **GIVEN** a doup pull request at `https://github.com/acme/app/pull/42` that was merged
- **WHEN** it is rebased
- **THEN** the repo fails saying it isn't an open doup pull request

### Requirement: URLs are compared without their decoration

Two pull request URLs SHALL be the same when their hosts are the same, ignoring case, & their paths are the same,
ignoring a trailing `/`. Their scheme, user info, port, query & fragment SHALL be ignored.

#### Scenario: Copied from the browser

- **GIVEN** an open doup pull request at `https://github.com/acme/app/pull/42`
- **WHEN** `https://GitHub.com/acme/app/pull/42/?notification_referrer_id=1#issuecomment-9` is rebased
- **THEN** that pull request is found

#### Scenario: Another page of the pull request

- **GIVEN** an open doup pull request at `https://github.com/acme/app/pull/42`
- **WHEN** `https://github.com/acme/app/pull/42/files` is rebased
- **THEN** the repo fails saying it isn't an open doup pull request

### Requirement: Only the pull request's dependency is looked up

Every ecosystem SHALL discover its dependencies, as for an update. Versions SHALL only be looked up for the dependencies
that have an update on the pull request's branch, whatever their versions. For a group's branch, they SHALL be looked up
for every dependency a rule would put either of whose updates in that group, so both of the group's grouped updates are
reconciled.

#### Scenario: One lookup

- **GIVEN** a repo with dependencies `serde` & `tokio`, & a rebase of the pull request on `serde`'s `next` branch
- **WHEN** it runs
- **THEN** only `serde`'s versions are looked up

#### Scenario: Dependency removed

- **GIVEN** a rebase of a pull request whose branch no discovered dependency has
- **WHEN** it runs
- **THEN** no versions are looked up, the pull request is closed, saying the dependency is no longer used, & its branch
  is deleted

#### Scenario: Grouped pull request

- **GIVEN** a rule putting `golang.org/x/*` in group `golang-x`, dependencies `golang.org/x/net`, `golang.org/x/text` &
  `github.com/spf13/cobra`, & a rebase of `golang-x`'s `next` grouped pull request
- **WHEN** it runs
- **THEN** only `golang.org/x/net` & `golang.org/x/text` have their versions looked up, & the grouped pull request is
  decided from both

### Requirement: The pull request is decided as an update decides

The pull request SHALL be decided by the same rules as in an update, from what was observed in the repo, & only the
actions on its branch SHALL be carried out. So a pull request SHALL be rebuilt on the latest default branch when an
update would rebuild it, skipped when it is up to date or someone else pushed to it, & closed with its branch deleted
when no update claims it.

#### Scenario: Behind

- **GIVEN** a doup pull request at its update's version & fingerprint, whose branch is behind the default branch
- **WHEN** it is rebased
- **THEN** its update is applied on the latest default branch, pushed to its branch, & its pull request updated, saying
  it is rebuilt on the latest default branch

#### Scenario: Up to date

- **GIVEN** a doup pull request at its update's version & fingerprint, whose branch isn't behind
- **WHEN** it is rebased
- **THEN** it is skipped as up to date, & nothing is pushed

#### Scenario: Someone else pushed

- **GIVEN** a doup pull request whose branch has a commit by `dev@acme.com`
- **WHEN** it is rebased
- **THEN** it is skipped, saying someone else has pushed to it, & nothing is pushed

#### Scenario: Superseded

- **GIVEN** a doup pull request updating `serde` to `1.4.0`, & `serde` is now at its newest version on the default
  branch
- **WHEN** it is rebased
- **THEN** the pull request is closed, saying the dependency is already up to date, & its branch is deleted

#### Scenario: Newer version

- **GIVEN** a doup pull request at `1.3.0`, & its update is now to `1.4.0`
- **WHEN** it is rebased
- **THEN** it is rebuilt at `1.4.0`, & its pull request updated, saying a newer version is available

### Requirement: A pair's unopened pull request doesn't rebuild the pull request

An update rebuilds an up-to-date pull request to link it to its pair's pull request being created. A rebase doesn't
create that pull request, so it SHALL NOT rebuild the pull request for that reason alone, & SHALL skip it as up to date.

#### Scenario: Pair's other update not yet opened

- **GIVEN** an up-to-date `next` pull request for `serde`, linked to no other pull request, & a new `latest` version of
  `serde` that has no pull request yet
- **WHEN** the `next` pull request is rebased
- **THEN** it is skipped as up to date, nothing is pushed, & no `latest` pull request is created

#### Scenario: Pair's other pull request no longer needed

- **GIVEN** an up-to-date `next` pull request for `serde` linked to an open `latest` pull request, & `serde` no longer
  has a `latest` update
- **WHEN** the `next` pull request is rebased
- **THEN** it is rebuilt to drop its link, & the `latest` pull request isn't closed

### Requirement: A pull request closed mid-rebase isn't reopened

A rebase SHALL NOT create a pull request. When the pull request is no longer open by the time the repo's branches & pull
requests are observed, eg: someone closed or merged it after it was found, the repo SHALL fail saying it isn't an open
doup pull request, & nothing SHALL be changed.

#### Scenario: Closed while rebasing

- **GIVEN** a doup pull request that is open when it is found, & merged before the repo's pull requests are observed
- **WHEN** the rebase carries on
- **THEN** the repo fails saying the pull request isn't an open doup pull request, no pull request is created, & its
  branch isn't pushed to

### Requirement: Nothing else is changed

A rebase SHALL NOT create, update or close any other pull request, & SHALL NOT push to or delete any other branch, even
when an update of the repo would.

#### Scenario: Other work pending

- **GIVEN** a repo with an update that has no pull request yet, a stale doup pull request & an orphaned doup branch
- **WHEN** another doup pull request of the repo is rebased
- **THEN** no pull request is created or closed, the orphaned branch is kept, & only the rebased pull request's branch
  may change

#### Scenario: Pair kept linked

- **GIVEN** a dependency with open `next` & `latest` pull requests, linked to each other
- **WHEN** the `next` pull request is rebased & rebuilt
- **THEN** it still links to the `latest` pull request, & the `latest` pull request isn't changed

### Requirement: A pull request doup can't decide on fails the rebase

When doup can't tell whether the pull request is still wanted, because its dependency's versions couldn't be looked up
or the plugin of its branch couldn't be loaded & was skipped, or, for a grouped pull request, its group is held back as
a plugin its rules could match was skipped, the pull request SHALL be left alone & the repo SHALL NOT be successful.

#### Scenario: Lookup failed

- **GIVEN** a rebase of a pull request on `serde`'s branch, & a lookup of `serde` that fails
- **WHEN** it runs
- **THEN** the report has a dependency error for `serde`, the pull request & its branch are untouched, & the repo isn't
  successful

#### Scenario: Plugin skipped

- **GIVEN** a rebase of a pull request on a branch of the plugin doup adds to every repo, which couldn't be loaded
- **WHEN** it runs
- **THEN** the repo fails saying doup can't tell whether the pull request is still wanted, & the pull request & its
  branch are untouched

#### Scenario: Group held back by a skipped plugin

- **GIVEN** a rebase of a grouped pull request whose rule has no `ecosystems`, & the plugin doup adds to every repo
  couldn't be loaded
- **WHEN** it runs
- **THEN** the repo fails saying doup can't tell whether the pull request is still wanted, & the pull request & its
  branch are untouched

#### Scenario: Group held back by a failed lookup

- **GIVEN** a rebase of `golang-x`'s `next` grouped pull request, & a lookup of `golang.org/x/net`, which a rule puts in
  `golang-x`, that fails
- **WHEN** it runs
- **THEN** the report has a dependency error for `golang.org/x/net`, the grouped pull request & its branch are
  untouched, & the repo isn't successful

### Requirement: A rebase reports, cleans up & is cancelled as an update is

A rebase SHALL return a report like an update's, with one repo whose actions are only those on the pull request's
branch. Its dry run, cancellation, concurrency limits, error chains, redaction & clean up SHALL behave as an update's.

#### Scenario: Dry run

- **GIVEN** a doup pull request whose branch is behind
- **WHEN** it is rebased as a dry run
- **THEN** the report plans its update, & nothing is pushed & no pull request changes

#### Scenario: Cleaned up

- **GIVEN** a rebase whose update fails to apply
- **WHEN** the rebase returns
- **THEN** the report has the failed action, & none of its containers, its clone or its worktrees remain

### Requirement: Rebasing a pull request whose update moved into a group closes it

When a rebased pull request's update is now in a group that isn't held back, the pull request SHALL be closed, saying
the group proposes it, & its branch deleted, as an update would. To tell, every dependency a rule would put in that
group SHALL be looked up too. As a rebase never creates a pull request, the group's pull request SHALL be left for the
next update to create.

#### Scenario: Moved into a group

- **GIVEN** an open pull request on `doup/cargo/next/serde-<hash>`, & a new rule putting `serde`'s `next` update in
  group `rust`, which has no pull request yet
- **WHEN** the pull request is rebased
- **THEN** it is closed, saying its update is now proposed by group `rust`'s pull request, its branch is deleted, & no
  pull request is created

#### Scenario: Moved into a held back group

- **GIVEN** an open pull request on `doup/cargo/next/serde-<hash>`, a new rule putting `serde`'s `next` update &
  `tokio`'s in group `rust`, & a lookup of `tokio` that fails
- **WHEN** the pull request is rebased
- **THEN** `tokio`'s versions are looked up, the report has a dependency error for it, & the pull request & its branch
  are untouched
