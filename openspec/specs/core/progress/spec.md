# core/progress Specification

## Purpose

Defines the typed progress events an update run reports as it goes, so a user interface can show live progress without
depending on log messages, which stay purely diagnostic.

## Requirements

### Requirement: A run reports progress to an optional observer

A run SHALL be able to be given an observer, which it SHALL tell of its progress through typed events. A run without an
observer SHALL behave exactly as one with an observer that ignores every event.

#### Scenario: No observer

- **WHEN** a run is made without an observer
- **THEN** it updates every repo & returns its report as usual

### Requirement: Events cover the whole run

A run SHALL report:

- its start, with the number of repos;
- each repo starting, & each stage it enters;
- each update found available;
- each branch inspected with git;
- each task started, updated & finished;
- each action planned, each action starting, each step it goes through, each tool run for it & its latest output line, &
  each action finished, with its outcome;
- each repo finishing, with its outcome;
- its end.

#### Scenario: One update

- **GIVEN** a run with one repo & one update available
- **WHEN** it is made with an observer
- **THEN** the observer is told of the run's start, the repo's start & stages, the available update, the planned create,
  its start, steps, tools & output, its outcome, the repo's end & the run's end

### Requirement: Events identify their repo

Every event about a repo SHALL identify that repo by its index & its origin, its password redacted, so that events from
repos updated at once can be told apart. A task done for one repo, eg: looking up its versions, SHALL identify that
repo. A task not done for one repo, eg: pulling an image, which any number of repos may wait on, SHALL identify none.

#### Scenario: Interleaved repos

- **GIVEN** two repos updated at once
- **WHEN** their events interleave
- **THEN** every event about a repo names its index & origin

#### Scenario: Lookup task

- **GIVEN** a repo with dependencies to look up
- **WHEN** its lookup task is reported
- **THEN** the task's start, every one of its updates & its end name the repo's index & origin

#### Scenario: Shared task

- **GIVEN** a pull task that two repos wait on
- **WHEN** it is reported
- **THEN** its events name no repo

### Requirement: Events arrive in order, one at a time

The observer SHALL never be called concurrently, so it needs no locking of its own, including for events caused by work
below the run, eg: a pull. A repo's events SHALL arrive in the order they happened: its start first, its stages in
pipeline order, & its end last. A task's events SHALL arrive in the order they happened. The run's start SHALL be the
first event & its end the last, & no task event SHALL arrive after the run's end.

#### Scenario: Ordered stages

- **WHEN** a repo is updated
- **THEN** the observer gets its start, then its stages in pipeline order, then its end, & never two calls at once

#### Scenario: Pull alongside repos

- **GIVEN** a pull running while a repo's stages are reported
- **WHEN** both report at once
- **THEN** the observer is never called by both at the same time, & no task event comes after the run's end

### Requirement: Git branch inspection reports its progress

When branches are inspected with git, each branch SHALL be reported as it starts & as it finishes, with how many of the
repo's branches have been inspected so far & how many there are. Branches inspected by the platform SHALL NOT be
reported one by one.

#### Scenario: Three branches

- **GIVEN** a platform without branch inspection & a repo with three `doup/` branches
- **WHEN** the repo is updated
- **THEN** each branch is reported starting & finishing, the last finishing as 3 of 3

### Requirement: Actions are reported with their reasons

Each action planned SHALL be reported with what it is & its reason, & each action finished with its outcome: done (with
the pull request's URL), failed (with its error), skipped or not attempted. In a dry run actions SHALL be planned but
never reported as finished.

#### Scenario: Dry run

- **WHEN** a dry run plans a create
- **THEN** the observer is told of the planned create & its reason, & of no finished action

### Requirement: Events hold no secrets

No event SHALL hold a secret's value, a credential or a URL's password. This includes task identifiers, labels & failure
reasons, before any rendering.

#### Scenario: Origin with a token

- **GIVEN** a repo whose `origin` is `https://user:token@github.com/acme/app.git`
- **WHEN** its events are reported
- **THEN** its origin is `https://user@github.com/acme/app.git` in every event

#### Scenario: Sensitive pull failure

- **WHEN** a pull fails with a diagnostic containing a credential, a configured secret & a URL password
- **THEN** the observer gets a failure reason without those values, including in any nested causes or reports

#### Scenario: Secret printed by a tool

- **GIVEN** a plugin given a configured secret's real value
- **WHEN** it passes the value in a tool's command, & the tool prints it
- **THEN** the observer gets the tool's command & the output line with the value masked

### Requirement: Tasks have a start, updates & an end

Each task SHALL have one start, zero or more updates & one end. The start SHALL give an id unique within the run, an
optional parent task, a kind, a human readable label, a unit (bytes, count or none) & the initial total. Updates SHALL
give how much is done & the current total. Zero means an unknown or inapplicable total. The end SHALL say whether the
task succeeded or failed & why it failed.

#### Scenario: A task's life

- **WHEN** a task is reported
- **THEN** the observer is told of its start before any of its updates, & of its end after all of them, & is told of
  nothing else about it afterwards

#### Scenario: A task with parts

- **GIVEN** a task for an image with a task for each of its parts, each naming the image's task as its parent
- **WHEN** the image is reported
- **THEN** every part's start comes after its parent's start & every part's end before its parent's end

### Requirement: Every task ends by the run's end

A run SHALL report the end of every task it reported starting, before the run's own end. A task still in progress when
the run ends, eg: a shared pull outliving a cancelled run, SHALL be ended as failed because it was cancelled, its
unfinished child tasks first.

#### Scenario: Run ends with a pull open

- **GIVEN** a pull still in progress when a cancelled run ends
- **WHEN** the run's end is reported
- **THEN** the pull's unfinished parts, then the pull, are first reported as ended, failed because they were cancelled,
  & nothing about them comes after the run's end

### Requirement: Image pulls are reported as tasks

When a container runtime the run opened itself pulls an image, the run SHALL report the pull as a task named for the
image, with a child task per part downloaded, in bytes. The pull's own task SHALL have no unit & no updates. This SHALL
include plugin images & the images of tools a plugin runs. An image already present SHALL NOT be reported, & one wanted
by several callers at once SHALL be reported once. Pulls by a runtime the caller gave the run SHALL NOT be reported.

#### Scenario: Plugin image pulled

- **GIVEN** a repo whose plugin image isn't present
- **WHEN** the repo's plugins are loaded
- **THEN** a pull task for the image is reported, with a child task per part, before the repo leaves its plugins stage

#### Scenario: Image already present

- **GIVEN** a plugin image that is already present
- **WHEN** the repo's plugins are loaded
- **THEN** no task is reported for it

#### Scenario: Shared pull

- **GIVEN** two repos that use the same missing plugin image
- **WHEN** they are updated at once
- **THEN** one pull task is reported for the image

#### Scenario: Tool image with a cached part

- **WHEN** a plugin runs a tool whose missing image needs one part downloaded & has one already cached
- **THEN** the observer sees a pull task with just one child, for the downloaded part

#### Scenario: Retry

- **WHEN** a later request retries a failed pull in the same run
- **THEN** the new pull & its parts have fresh task ids

#### Scenario: Failed pull

- **WHEN** an image can't be pulled
- **THEN** its task ends as failed with the reason, & so do its unfinished children

#### Scenario: Runtime given by the caller

- **GIVEN** a run given a container runtime by its caller
- **WHEN** an image is pulled for one of its repos
- **THEN** no task is reported for the pull

### Requirement: Looking up versions is reported as a counted task

The lookup stage SHALL report a task counting the dependencies whose versions have been looked up so far, out of how
many there are, for each repo with at least one dependency. A lookup that returns an error SHALL count; work cancelled
before it starts SHALL NOT. The count SHALL never go down. Cancellation of the stage SHALL end the task as cancelled.

#### Scenario: Forty dependencies

- **GIVEN** a repo with 40 dependencies
- **WHEN** it is updated
- **THEN** the task starts with a total of 40 before any lookup returns, reaches 40 of 40 & ends successfully

#### Scenario: No dependencies

- **WHEN** a repo reaches lookup without dependencies
- **THEN** no lookup task is reported

#### Scenario: Lookup cancelled

- **GIVEN** one lookup has returned & two are waiting to start
- **WHEN** the stage is cancelled before those two start
- **THEN** the task ends as cancelled before the repo ends, with only one of three counted

#### Scenario: A lookup fails

- **GIVEN** a repo whose lookup of one dependency fails
- **WHEN** it is updated
- **THEN** the lookup task still reaches its total & ends as succeeded, as the failure is the dependency's, not the
  task's

#### Scenario: Concurrent lookups

- **GIVEN** a repo whose dependencies are looked up several at once
- **WHEN** their lookups finish in any order
- **THEN** every update of its lookup task has a count no lower than the one before it

### Requirement: Task updates are throttled

After a task's first update, a run SHALL space updates of that task at least 100 ms apart, except that reaching a known
positive total SHALL be reported immediately, once. The first update & the end SHALL never be suppressed.

#### Scenario: Rapid updates

- **GIVEN** updates of 1, 2, 3 & 4 of 4 at 0, 50, 100 & 105 ms
- **WHEN** the task finishes at 106 ms
- **THEN** the observer sees 1, 3 & 4, then the end, without a duplicate 4

#### Scenario: Independent tasks with unknown totals

- **WHEN** two parts of unknown size each report 0 bytes then 10 bytes within 50 ms & immediately finish
- **THEN** each first update & each finish is delivered, but neither second update is replayed at completion

### Requirement: Events identify their action

Every event about an action SHALL identify it within its repo, the same way from its planning to its end, so that the
events of a repo's actions carried out at once can be told apart.

#### Scenario: Two updates at once

- **GIVEN** `concurrency.apply_updates: 2` & a repo with two updates
- **WHEN** both are applied at once & their events interleave
- **THEN** each event about either update identifies which of the two it is about

### Requirement: An action is reported starting when it is carried out

An action SHALL be reported starting once it is being carried out, not while it waits its turn: an update once it may be
applied within `concurrency.apply_updates`, before its worktree is added, & a close or a deletion once its turn comes.
An action skipped or not attempted SHALL be reported finished without starting. A dry run SHALL start no action. An
action's other events SHALL come after its start & before its end.

#### Scenario: Apply limit

- **GIVEN** `concurrency.apply_updates: 1` & a repo with two updates
- **WHEN** the repo is updated
- **THEN** the second update is reported starting only after the first has been applied

#### Scenario: Skipped

- **WHEN** an action is skipped
- **THEN** it is reported finished as skipped, with no start

#### Scenario: Dry run

- **WHEN** a dry run plans an update
- **THEN** no action is reported starting

### Requirement: An update reports its steps

An update SHALL report each step it enters, in order: adding its worktree, starting its plugin's container, applying,
committing, pushing, fetching release notes & creating or updating its pull request. A grouped update SHALL report
starting a container for each ecosystem plugin it uses, & applying for each of its updates, before committing. A step
that fails SHALL be the last reported before the action's end. A close or a deletion SHALL report no steps.

#### Scenario: Applied update

- **WHEN** an update is applied & its pull request created
- **THEN** its steps are reported in that order, between its start & its end

#### Scenario: Apply fails

- **GIVEN** a plugin that fails to apply an update
- **WHEN** the update is executed
- **THEN** its last step is applying, then it is reported finished as failed

#### Scenario: Grouped update

- **GIVEN** a grouped update holding one update from `bun` & two from `go`
- **WHEN** it is applied & its pull request created
- **THEN** it reports adding its worktree, starting `bun`'s container, applying, starting `go`'s container, applying
  twice, then committing, pushing, fetching release notes & creating its pull request

### Requirement: Tools are reported with their outcome

Each tool a plugin runs while applying an update SHALL be reported starting, with its image, command & working dir, &
finishing, with its exit code or, when it couldn't be run or was killed, why. Both SHALL identify the update's repo &
action, & come while the update is applying.

#### Scenario: Two tools

- **WHEN** a plugin runs `go get` then `go mod tidy` while applying an update
- **THEN** the observer is told of each tool's start & finish, with its image, command, working dir & exit code, in that
  order

#### Scenario: Tool exits non-zero

- **WHEN** a tool exits with code 1
- **THEN** its finish has exit code 1

#### Scenario: Tool image can't be pulled

- **WHEN** a plugin runs a tool whose image can't be pulled
- **THEN** its finish has no exit code & says the image couldn't be pulled

### Requirement: An action reports its latest output line

While an update is applying, each line its tools write, to standard output or error, & each message its plugin logs
SHALL be able to be reported as the action's latest output line, saying whether it came from a tool or the plugin. A
line MAY be skipped for a newer one, but reported lines SHALL be no more than 100 ms apart while lines keep coming, & a
tool's last line SHALL be reported before its finish.

#### Scenario: Chatty tool

- **WHEN** a tool writes 1000 lines within 1 second
- **THEN** the observer is told of some of them, at most 100 ms apart, & of its last line before the tool's finish

#### Scenario: Plugin message

- **WHEN** a plugin logs `rewriting imports` while applying an update
- **THEN** it is reported as the action's latest output line, from the plugin

### Requirement: Output lines are plain text

An output line SHALL be what a terminal would show last of the line: the text after its last carriage return, without
terminal control sequences, tabs as spaces & trimmed, cut to 500 characters. A line left blank SHALL NOT be reported.

#### Scenario: Progress bar

- **WHEN** a tool writes `\rfetching  12%\rfetching 100%\r` with colour codes
- **THEN** the output line is `fetching 100%`

#### Scenario: Blank line

- **WHEN** a tool writes a line holding only spaces & colour codes
- **THEN** no output line is reported for it
