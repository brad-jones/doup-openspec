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
login enables it again. Any test of the pull request still running SHALL stop.

#### Scenario: Author pushes a fix

- **GIVEN** a queued pull request
- **WHEN** its author pushes a new commit
- **THEN** its auto-merge is off, its queue status says auto-merge must be enabled again, & it can't merge without an
  allowed login enabling auto-merge again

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
next pull request without waiting for someone to act. It SHALL also look periodically, so a missed event can't leave a
ready pull request waiting.

#### Scenario: Next pull request after a failure

- **GIVEN** #41 & #42 queued & ready
- **WHEN** #41 fails
- **THEN** #42's test starts without anyone acting

#### Scenario: Pull request becomes ready

- **GIVEN** a queued pull request waiting for its checks
- **WHEN** its checks pass & it is approved
- **THEN** the queue picks it up without anyone acting

### Requirement: A passed pull request that doesn't merge is released

When a passed pull request hasn't merged within a configurable time, the queue SHALL report it as failed, saying it
passed but didn't merge & why GitHub is blocking it if known, turn its auto-merge off & move on.

#### Scenario: Blocked after passing

- **GIVEN** #41 has passed but a new review thread is left unresolved, so it can't merge
- **WHEN** the time runs out
- **THEN** #41's queue status says it passed but didn't merge, its auto-merge is off, & the next pull request is tested

### Requirement: Every open pull request shows where it stands

Every open pull request into `master` SHALL have a queue status that says where it stands: being tested, its place in
the queue & who is ahead of it, what it is waiting for, passed, or failed & why.

#### Scenario: Not queued

- **GIVEN** an open pull request without auto-merge
- **WHEN** the queue updates its statuses
- **THEN** its queue status is waiting, saying auto-merge isn't enabled

#### Scenario: Conflicted & queued

- **GIVEN** a queued pull request that conflicts with `master`
- **WHEN** the queue updates its statuses
- **THEN** its queue status says it conflicts with `master` & must be rebased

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
