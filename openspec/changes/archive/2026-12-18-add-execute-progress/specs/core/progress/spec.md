# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
committing, pushing, fetching release notes & creating or updating its pull request. A step that fails SHALL be the last
reported before the action's end. A close or a deletion SHALL report no steps.

#### Scenario: Applied update

- **WHEN** an update is applied & its pull request created
- **THEN** its steps are reported in that order, between its start & its end

#### Scenario: Apply fails

- **GIVEN** a plugin that fails to apply an update
- **WHEN** the update is executed
- **THEN** its last step is applying, then it is reported finished as failed

### Requirement: Tools are reported with their outcome

Each tool a plugin runs while applying an update SHALL be reported starting, with its image & command, & finishing, with
its exit code or, when it couldn't be run or was killed, why. Both SHALL identify the update's repo & action, & come
while the update is applying.

#### Scenario: Two tools

- **WHEN** a plugin runs `go get` then `go mod tidy` while applying an update
- **THEN** the observer is told of each tool's start & finish, with its image, command & exit code, in that order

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
