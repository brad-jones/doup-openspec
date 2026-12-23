# ci/merge-queue Specification

## Purpose

Defines how pull requests are merged into `master` one tested change at a time: how a pull request enters & leaves the
merge queue, how it is tested against the latest `master`, how a result stops counting, & how the queue reports itself.

## Requirements

### Requirement: Enabling auto-merge queues a pull request

A pull request SHALL enter the queue when auto-merge is enabled on it by an allowed login. The allowed logins SHALL be
configurable & SHALL start as `brad-jones` only. No label or other step SHALL be needed.

#### Scenario: Maintainer enables auto-merge

- **GIVEN** an approved pull request whose checks have passed
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it enters the queue

#### Scenario: Someone else enables auto-merge

- **GIVEN** a login that isn't allowed, eg: an agent acting with its own credentials
- **WHEN** it enables auto-merge on a pull request
- **THEN** the pull request doesn't enter the queue, & its queue status says auto-merge must be enabled by an allowed
  login

#### Scenario: Allowing the App later

- **GIVEN** `brad-jones[bot]` is added to the allowed logins
- **WHEN** it enables auto-merge on one of its dependency update pull requests
- **THEN** that pull request enters the queue with no other change

### Requirement: Only mergeable pull requests are tested

The queue SHALL only test a queued pull request that targets the default branch, is not a draft, comes from this
repository, is approved, has passed its pull request checks & has no conflicts. A queued pull request that isn't ready
SHALL wait, & its queue status SHALL say what it waits for.

#### Scenario: Not yet approved

- **GIVEN** a queued pull request that has no approval yet
- **WHEN** the queue looks for work
- **THEN** it skips that pull request, & its queue status says it is waiting for approval

#### Scenario: Pull request from a fork

- **GIVEN** a pull request from a fork with auto-merge enabled
- **WHEN** the queue looks for work
- **THEN** it never tests it, & its queue status says pull requests from forks aren't accepted

#### Scenario: Checks still running

- **GIVEN** a queued, approved pull request with a pull request run on its head that is still going
- **WHEN** the queue looks for work
- **THEN** it skips that pull request, & its queue status says it is waiting for its checks

#### Scenario: Checks failed

- **GIVEN** a queued, approved pull request whose pull request runs on its head have all finished, & the one that
  finished last failed or was cancelled
- **WHEN** the queue looks for work
- **THEN** it skips that pull request, & its queue status says its checks didn't pass

#### Scenario: Two runs on one head, one cancelled

- **GIVEN** a queued, approved pull request with two pull request runs on its head, started by the same push, one of
  which was cancelled straight away while the other ran & passed, whichever of the two started first
- **WHEN** the queue looks for work
- **THEN** its checks count as passed, & while the other run was still going they counted as running, not cancelled

#### Scenario: A run re-run on the same head

- **GIVEN** a queued, approved pull request whose run on its head failed, & a maintainer re-ran it & the re-run passed
- **WHEN** the queue looks for work
- **THEN** its checks count as passed

### Requirement: One pull request is tested at a time, in order

The queue SHALL test one pull request at a time, taking the ready pull request with the lowest number first. A pull
request already being tested, or already passed against the current `master`, SHALL keep its place.

#### Scenario: Two queued pull requests

- **GIVEN** pull requests #41 & #42, both queued & ready
- **WHEN** the queue looks for work
- **THEN** it tests #41, & #42's queue status says it is 2nd in the queue, behind #41

#### Scenario: A lower number arrives mid-test

- **GIVEN** the queue is testing #42
- **WHEN** #40 becomes queued & ready
- **THEN** #42's test carries on, & #40 is tested next

### Requirement: A pull request is tested on the latest master

The queue SHALL run the full checks on the pull request's commits rebased onto the commit `master` is at when the test
starts, which only lint a docs-only pull request. It SHALL NOT push to the pull request's branch & SHALL NOT merge the
pull request itself.

#### Scenario: Pull request behind master

- **GIVEN** a queued pull request branched from an older `master`
- **WHEN** the queue tests it
- **THEN** the full checks run on its commits on top of the current `master`, & its branch is unchanged

#### Scenario: Docs-only pull request

- **GIVEN** a queued pull request that only changes documentation
- **WHEN** the queue tests it
- **THEN** only its commit messages & formatting are linted, on top of the current `master`, & it passes without any
  test running

### Requirement: Passing the queue lets auto-merge merge

When the full checks pass & nothing they were based on has changed, the queue SHALL report the pull request as passed on
its head commit. Passing the queue SHALL be required to merge into `master`, & SHALL be all a queued pull request needs
for GitHub's auto-merge to merge it. Only the queue SHALL be able to report a pull request as passed.

#### Scenario: Two pull requests merge one after the other

- **GIVEN** #41 & #42 queued & ready, & `master` at `M1`
- **WHEN** the queue runs
- **THEN** #41 is tested on `M1`, passes & merges, making `master` `M2`, then #42 is tested on `M2`, passes & merges

#### Scenario: Behind master but passed

- **GIVEN** a pull request the queue passed on the current `master`, whose branch is behind `master`
- **WHEN** auto-merge acts on it
- **THEN** it merges, without anyone updating its branch

#### Scenario: Someone else reports a pass

- **GIVEN** a workflow or token other than the queue's reports the queue status as passed on a pull request
- **WHEN** GitHub decides whether the pull request can merge
- **THEN** that report doesn't satisfy the requirement

### Requirement: A changed input invalidates a result

The queue SHALL NOT report a pass when, by the time its test ends, the pull request's head, `master`, or the pull
request's auto-merge has changed since the test started. It SHALL leave the pull request queued & test it again if it is
still queued.

#### Scenario: Master moves mid-test

- **GIVEN** the queue is testing #41 on `M1`
- **WHEN** `master` moves to `M2` before the test ends, eg: the release pull request merges
- **THEN** #41 isn't reported as passed, & it is tested again on `M2`

#### Scenario: Pull request pushed mid-test

- **GIVEN** the queue is testing #41
- **WHEN** a new commit is pushed to #41
- **THEN** #41 isn't reported as passed, & that test stops

### Requirement: A pass stops counting when master moves

A pass SHALL only count against the `master` it was tested on. When `master` moves before a passed pull request merges,
the queue SHALL report it as waiting again & test it again.

#### Scenario: Passed but not yet merged

- **GIVEN** #41 passed on `M1` but hasn't merged yet
- **WHEN** `master` moves to `M2`
- **THEN** #41's queue status is no longer passed, & #41 is tested again on `M2`

### Requirement: Pushing to a queued pull request unqueues it

A push to a pull request with auto-merge enabled SHALL turn its auto-merge off, so it leaves the queue until an allowed
login enables it again, unless it is doup's own push: a push by the `brad-jones[bot]` App to a pull request from a
`doup/` branch of this repository that the App opened SHALL leave its auto-merge on. Any test of the pull request still
running SHALL stop, whoever pushed.

#### Scenario: Author pushes a fix

- **GIVEN** a queued pull request
- **WHEN** its author pushes a new commit
- **THEN** its auto-merge is off, its queue status says auto-merge must be enabled again, & it can't merge without an
  allowed login enabling auto-merge again

#### Scenario: doup rebuilds its pull request

- **GIVEN** a queued pull request from `doup/go/latest/<name>-<hash>`, opened by `brad-jones[bot]`, that the queue is
  testing
- **WHEN** doup, as `brad-jones[bot]`, pushes a rebuild of it
- **THEN** its auto-merge stays on & it stays queued, the test of its old head stops, & its new head is tested once its
  checks pass & it is approved again, with nobody acting

#### Scenario: Someone else pushes to a doup pull request

- **GIVEN** a queued pull request from a `doup/` branch, opened by `brad-jones[bot]`
- **WHEN** `brad-jones` pushes a commit to it
- **THEN** its auto-merge is off, & it leaves the queue

#### Scenario: The App pushes to a doup branch someone else opened

- **GIVEN** a queued pull request from a `doup/` branch that `brad-jones` opened
- **WHEN** `brad-jones[bot]` pushes to it
- **THEN** its auto-merge is off, & it leaves the queue

#### Scenario: The App pushes to another pull request it opened

- **GIVEN** a queued pull request that `brad-jones[bot]` opened from a branch outside `doup/`
- **WHEN** `brad-jones[bot]` pushes to it
- **THEN** its auto-merge is off, & it leaves the queue

### Requirement: A failing pull request leaves the queue

When a pull request fails its full checks in the queue, including a rebase onto `master` that conflicts, the queue SHALL
report it as failed with a link to the failed run, turn its auto-merge off, & move on to the next pull request.

#### Scenario: Failure doesn't block the others

- **GIVEN** #41 & #42 queued & ready
- **WHEN** #41 fails in the queue
- **THEN** #41's queue status is failed & links to the run, its auto-merge is off, & #42 is tested next

#### Scenario: Conflicts with master

- **GIVEN** a queued pull request that conflicts with the current `master`
- **WHEN** the queue tests it
- **THEN** it fails saying it conflicts with `master` & must be rebased

### Requirement: The queue never stalls

After every test, pass or fail, & after every change that could make a pull request ready, the queue SHALL look for its
next pull request without waiting for someone to act. A pull request run finishing is such a change. The queue SHALL
also look periodically, so a missed event can't leave a ready pull request waiting.

#### Scenario: Next pull request after a failure

- **GIVEN** #41 & #42 queued & ready
- **WHEN** #41 fails
- **THEN** #42's test starts without anyone acting

#### Scenario: Pull request becomes ready

- **GIVEN** a queued pull request waiting for its checks
- **WHEN** its checks pass & it is approved
- **THEN** the queue picks it up without anyone acting

#### Scenario: Approved at the end of its run

- **GIVEN** a queued pull request whose own run approves it once its reviewers are happy
- **WHEN** that run finishes
- **THEN** the queue looks for work straight away, rather than at its next periodic look

### Requirement: A passed pull request that doesn't merge is released

When a passed pull request hasn't merged within a configurable time, the queue SHALL report it as failed, saying it
passed but didn't merge & why GitHub is blocking it if known, turn its auto-merge off & move on.

#### Scenario: Blocked after passing

- **GIVEN** #41 has passed but a new review thread is left unresolved, so it can't merge
- **WHEN** the time runs out
- **THEN** #41's queue status says it passed but didn't merge, its auto-merge is off, & the next pull request is tested

### Requirement: Every open pull request shows where it stands

Every open pull request into `master` SHALL have a queue status that says where it stands: being tested, its place in
the queue & who is ahead of it, what it is waiting for, passed, or failed & why. A pull request that conflicts with
`master` SHALL say so, whether or not it is queued, & while doup is due to rebuild it or is rebuilding it, SHALL say
that instead of asking for a rebase.

#### Scenario: Not queued

- **GIVEN** an open pull request without auto-merge, that isn't a draft & doesn't conflict with `master`
- **WHEN** the queue updates its statuses
- **THEN** its queue status is waiting, saying auto-merge isn't enabled

#### Scenario: Conflicted & queued

- **GIVEN** a queued pull request that conflicts with `master`, & that doup isn't rebuilding
- **WHEN** the queue updates its statuses
- **THEN** its queue status says it conflicts with `master` & must be rebased

#### Scenario: Conflicted & not queued

- **GIVEN** an open pull request without auto-merge that conflicts with `master`, eg: one whose run was stopped when
  `master` moved
- **WHEN** the queue updates its statuses
- **THEN** its queue status says it conflicts with `master` & must be rebased, not that auto-merge isn't enabled

#### Scenario: Rebuild started

- **GIVEN** a queued doup pull request that conflicts with `master`
- **WHEN** the queue starts its rebuild
- **THEN** its queue status says `conflicts with master, doup is rebuilding it`

#### Scenario: Rebuild waiting for a dependency update

- **GIVEN** a queued doup pull request that conflicts with `master`, while a dependency update is running
- **WHEN** the queue updates its statuses
- **THEN** its queue status says `conflicts with master, doup is rebuilding it`

### Requirement: A noticeboard shows the queue

A pinned issue SHALL show the queue: the pull request being tested & against which `master`, the queued pull requests in
order with what each waits for, & the recent outcomes with links to their runs. The queue SHALL create the issue if it
is missing, & SHALL keep showing the queue correctly if the issue's contents are edited or lost.

#### Scenario: Looking at the queue

- **GIVEN** #41 being tested & #42 & #43 queued
- **WHEN** a maintainer opens the noticeboard issue
- **THEN** it shows #41 being tested against the current `master`, then #42 & #43 in order

#### Scenario: Noticeboard edited by hand

- **GIVEN** the noticeboard issue's contents were edited & no longer make sense to the queue
- **WHEN** the queue next runs
- **THEN** it rebuilds the noticeboard from the pull requests, & retests anything whose result it can no longer trust

### Requirement: The release pull request passes when it is current

The release pull request SHALL NOT be tested by the queue. Its queue status SHALL be passed whenever it was built from
the current `master`, & waiting otherwise.

#### Scenario: Release pull request built from master

- **GIVEN** the release pull request was built from the current `master`
- **WHEN** the queue updates its statuses
- **THEN** the release pull request's queue status is passed

#### Scenario: Master moved after the release pull request was built

- **GIVEN** `master` has moved since the release pull request was built
- **WHEN** the queue updates its statuses
- **THEN** its queue status is waiting, saying the release pull request is being rebuilt

### Requirement: Queued pull requests on their way to merging carry a label

A queued pull request SHALL carry the `will-merge` label while it needs nobody to act for it to merge, once its tests
pass: while it is being tested, has passed, waits its turn, or waits only for its running checks to finish or for GitHub
to settle whether it conflicts. The queue SHALL remove it from any other pull request the next time it runs.

#### Scenario: Queued & ready

- **GIVEN** an approved pull request whose checks passed, with no unresolved threads & no conflicts
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it carries the `will-merge` label

#### Scenario: Queued while its checks run

- **GIVEN** a queued, approved pull request whose checks are still running
- **WHEN** the queue updates its labels
- **THEN** it carries the `will-merge` label, & its queue status says it is waiting for checks

#### Scenario: Queued while GitHub checks for conflicts

- **GIVEN** a queued, approved pull request whose checks passed, & GitHub hasn't settled yet whether it conflicts
- **WHEN** the queue updates its labels
- **THEN** it carries the `will-merge` label, & its queue status says GitHub is checking for conflicts

#### Scenario: Auto-merge enabled by someone else

- **GIVEN** a login that isn't allowed
- **WHEN** it enables auto-merge on a pull request
- **THEN** the pull request doesn't carry the `will-merge` label

#### Scenario: Release pull request with auto-merge

- **GIVEN** the release pull request
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it doesn't carry the `will-merge` label, as the queue never tests it

#### Scenario: Pull request from a fork

- **GIVEN** a pull request from a fork
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it doesn't carry the `will-merge` label, as the queue never accepts it

### Requirement: A queued pull request that needs attention has no label

A queued pull request SHALL NOT carry the `will-merge` label while it needs someone to act before it can merge: while it
is a draft, isn't approved, has unresolved review threads, conflicts with `master`, has no checks run on its head, or
its checks finished without passing. A conflicting pull request that doup is rebuilding SHALL NOT carry it either, as it
can't merge as it is.

#### Scenario: Waiting for approval

- **GIVEN** a pull request that isn't approved yet
- **WHEN** `brad-jones` enables auto-merge on it
- **THEN** it doesn't carry the `will-merge` label, its queue status says it is waiting for approval, & it carries the
  label once it is approved

#### Scenario: Draft

- **GIVEN** a queued draft pull request
- **WHEN** the queue updates its labels
- **THEN** it doesn't carry the `will-merge` label, & it carries the label once it is marked ready for review

#### Scenario: Unresolved review thread

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** a reviewer leaves a review thread on it
- **THEN** it loses the label, & carries it again once every thread is resolved

#### Scenario: Conflicts with master

- **GIVEN** a queued pull request carrying the `will-merge` label, that isn't a doup pull request
- **WHEN** `master` moves & the pull request now conflicts with it
- **THEN** it loses the label, & its queue status says it conflicts with `master` & must be rebased

#### Scenario: doup pull request conflicts with master

- **GIVEN** a queued doup pull request carrying the `will-merge` label
- **WHEN** `master` moves & the pull request now conflicts with it
- **THEN** it loses the label while doup rebuilds it, & its queue status says doup is rebuilding it

#### Scenario: No checks run on its head

- **GIVEN** a queued, approved pull request with no checks run on its head, eg: one retargeted onto `master`
- **WHEN** the queue updates its labels
- **THEN** it doesn't carry the `will-merge` label, & its queue status says it is waiting for checks

#### Scenario: Checks failed

- **GIVEN** a queued pull request
- **WHEN** its checks finish without passing
- **THEN** it doesn't carry the `will-merge` label

### Requirement: A pull request regains the label once it qualifies

A queued pull request that lost the `will-merge` label, or never had it, SHALL carry it as soon as it qualifies while
still queued, eg: once it is approved, marked ready, its threads are resolved or its checks are re-run & pass. A push to
fix it turns its auto-merge off, so it is labelled again only once it is queued again, unless it is doup's own push to
its own pull request, after which it is labelled again as soon as it qualifies.

#### Scenario: Approved after queueing

- **GIVEN** a queued pull request without the label, waiting for approval
- **WHEN** it is approved
- **THEN** it carries the `will-merge` label

#### Scenario: Checks re-run & pass

- **GIVEN** a queued, approved pull request without the label, as its checks failed
- **WHEN** its checks are re-run & pass, without a push
- **THEN** it carries the `will-merge` label

#### Scenario: Fixed by a push

- **GIVEN** a queued pull request without the label, as it conflicts with `master`
- **WHEN** its author rebases it & pushes
- **THEN** its auto-merge is off & it doesn't carry the label, until an allowed login enables auto-merge again

#### Scenario: Rebuilt by doup

- **GIVEN** a queued doup pull request without the label, as it conflicts with `master`
- **WHEN** doup rebuilds it, & its new head's checks pass & it is approved
- **THEN** it carries the `will-merge` label, with nobody queueing it again

### Requirement: Leaving the queue removes the label

When a pull request leaves the queue, for any reason, the queue SHALL remove its `will-merge` label, including when the
pull request merges or is closed.

#### Scenario: Auto-merge turned off by hand

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** a maintainer disables its auto-merge
- **THEN** it no longer carries the label

#### Scenario: Pushed to

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** its author pushes a new commit, turning its auto-merge off
- **THEN** it no longer carries the label

#### Scenario: Fails in the queue

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** it fails in the queue, or passes but doesn't merge in time
- **THEN** its auto-merge is off & it no longer carries the label

#### Scenario: Merged

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** it passes the queue & auto-merge merges it
- **THEN** the merged pull request no longer carries the label

#### Scenario: Closed

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** it is closed without merging
- **THEN** the closed pull request no longer carries the label

#### Scenario: Retargeted away from master

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** its base is changed to a branch other than `master`
- **THEN** the queue removes the label the next time it runs

### Requirement: The label only shows the queue

The `will-merge` label SHALL NOT change what the queue does: adding it SHALL NOT queue a pull request & removing it
SHALL NOT unqueue one. The next time the queue runs, it SHALL put the label back on a pull request that qualifies for
it, & take it off one that doesn't.

#### Scenario: Label added by hand

- **GIVEN** an open pull request without auto-merge
- **WHEN** someone adds the `will-merge` label to it
- **THEN** it doesn't enter the queue, its queue status still says auto-merge isn't enabled, & the queue removes the
  label the next time it runs

#### Scenario: Label removed by hand

- **GIVEN** a queued pull request carrying the `will-merge` label
- **WHEN** someone removes the label
- **THEN** it keeps its place in the queue, & the queue puts the label back the next time it runs

### Requirement: The label follows the queue promptly

The label SHALL be updated within about a minute of any pull request event that wakes the queue, eg: auto-merge being
enabled or disabled, a draft being marked ready or converted, a pull request closing, or its checks finishing, even
while another pull request is being tested. Changes no event announces, eg: a person approving or resolving a thread,
SHALL be reflected the next time the queue runs.

#### Scenario: Queued while another is tested

- **GIVEN** the queue is testing #41, & #42 is approved with no threads or conflicts
- **WHEN** `brad-jones` enables auto-merge on #42
- **THEN** #42 carries the `will-merge` label within about a minute, before #41's test ends

### Requirement: A label failure never affects the queue

A failure to read which pull requests carry the `will-merge` label, or to add or remove it, SHALL NOT stop the queue,
delay a test or change any queue status. The labels SHALL be corrected the next time the queue runs.

#### Scenario: Reading the labels fails

- **GIVEN** queued pull requests, one of them ready
- **WHEN** reading which pull requests carry the `will-merge` label fails, eg: GitHub's API errors
- **THEN** the queue still updates every queue status & tests the ready pull request, & changes no label that time

#### Scenario: Labelling fails

- **GIVEN** a queued pull request that qualifies for the label
- **WHEN** adding its `will-merge` label fails, eg: GitHub's API errors
- **THEN** the queue still updates every queue status & still tests the next pull request, & adds the label the next
  time it runs

### Requirement: A queued doup pull request that conflicts is rebuilt

A doup pull request is one from a `doup/` branch of this repository, opened by the `brad-jones[bot]` App. When a queued
doup pull request conflicts with `master`, the queue SHALL have doup bring that pull request up to date on the latest
`master`, as `doup update` would, without anyone acting & without changing any other pull request. Every other
conflicting pull request SHALL be left to its author.

#### Scenario: The pull request ahead of it merges

- **GIVEN** #41 & #42 queued, where #42 is from a `doup/` branch & was opened by `brad-jones[bot]`
- **WHEN** #41 merges & #42 now conflicts with `master`
- **THEN** doup rebuilds #42 on the new `master`, #42 stays queued, & it is tested once it is ready again

#### Scenario: Several conflict at once

- **GIVEN** queued doup pull requests #42 & #43, which both conflict with `master`
- **WHEN** the queue looks for work
- **THEN** doup rebuilds both, & no other pull request is changed

#### Scenario: Not a doup pull request

- **GIVEN** a queued pull request from the branch `fix-login` that conflicts with `master`
- **WHEN** the queue looks for work
- **THEN** nothing rebuilds it, & its queue status says it conflicts with `master` & must be rebased

#### Scenario: A doup branch someone else opened

- **GIVEN** a queued pull request from a `doup/` branch that `brad-jones` opened, which conflicts with `master`
- **WHEN** the queue looks for work
- **THEN** nothing rebuilds it

#### Scenario: A doup branch from a fork

- **GIVEN** a pull request from a fork's `doup/` branch with auto-merge enabled, which conflicts with `master`
- **WHEN** the queue looks for work
- **THEN** nothing rebuilds it, & its queue status says pull requests from forks aren't accepted

#### Scenario: Not queued

- **GIVEN** a doup pull request without auto-merge, which conflicts with `master`
- **WHEN** the queue looks for work
- **THEN** the queue doesn't rebuild it, & it waits for the next scheduled dependency update

#### Scenario: Failed in the queue

- **GIVEN** a queued doup pull request whose queue test fails because its rebase onto `master` conflicts
- **WHEN** the queue reports the failure
- **THEN** its auto-merge is off & it leaves the queue, & the queue doesn't rebuild it

### Requirement: A rebuild never runs alongside a dependency update

A rebuild SHALL NOT run at the same time as a dependency update, & SHALL NOT be started while a dependency update or
another rebuild is running or waiting to run, so neither replaces the other. The queue SHALL start it once none is.

#### Scenario: A dependency update is running

- **GIVEN** a queued doup pull request that conflicts with `master`, while the scheduled dependency update is running
- **WHEN** the queue looks for work
- **THEN** it doesn't start a rebuild yet, & the first time it looks after the update has ended, it starts one if the
  pull request still conflicts

#### Scenario: A rebuild is running

- **GIVEN** a rebuild of #42 is running
- **WHEN** doup pull request #43 starts to conflict with `master`
- **THEN** #43's rebuild starts once #42's has ended

### Requirement: A rebuild is asked for once per head & master

The queue SHALL ask for at most one rebuild of a pull request for each pair of its head & `master`. When that rebuild
has ended & the pull request still conflicts with the same `master`, the queue SHALL NOT ask again until the pull
request or `master` moves.

#### Scenario: The rebuild fails

- **GIVEN** a rebuild of #42 that failed, & left #42 & `master` as they were, & no dependency update or rebuild is
  running
- **WHEN** the queue looks for work again
- **THEN** it doesn't rebuild #42 again, & #42's queue status says it conflicts with `master` & must be rebased

#### Scenario: Master moves after a failed rebuild

- **GIVEN** a rebuild of #42 that failed on `M1`
- **WHEN** `master` moves to `M2` & #42 still conflicts
- **THEN** the queue rebuilds #42 again, on `M2`
