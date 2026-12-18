# cli/progress Specification

## Purpose

Defines how a doup command shows a run's progress on standard error: drawn live in a terminal, or written as structured
records elsewhere, & how that mixes with logs, interrupts & the run's report.

## Requirements

### Requirement: Progress is live or plain

A command showing a run's progress SHALL show it live or plain, as `--progress` says: `tty` is live, `plain` is plain, &
`auto`, the default, is live only when standard error is a terminal that can redraw (not `TERM=dumb`) & logs are human.
Any other value SHALL fail with a usage error naming `auto`, `tty` & `plain`, before the command does anything.

#### Scenario: Terminal

- **GIVEN** standard error is a terminal & logs are human
- **WHEN** `doup update` is run
- **THEN** its progress is live

#### Scenario: Redirected

- **GIVEN** standard error is redirected to a file
- **WHEN** `doup update` is run
- **THEN** its progress is plain & the file holds no terminal escape codes

#### Scenario: JSON logs in a terminal

- **GIVEN** standard error is a terminal
- **WHEN** `doup update --log-format json` is run
- **THEN** its progress is plain

#### Scenario: Forced plain

- **GIVEN** standard error is a terminal
- **WHEN** `doup update --progress plain` is run
- **THEN** its progress is plain

#### Scenario: Invalid mode

- **WHEN** `doup update --progress fancy` is run
- **THEN** it fails with a usage error naming `auto`, `tty` & `plain`, & runs nothing

### Requirement: Progress is never on standard output

Progress, live or plain, SHALL only be written to standard error, & SHALL be silenced as the quiet levels say.

#### Scenario: Piped report

- **WHEN** `doup update > report.txt` is run in a terminal
- **THEN** `report.txt` holds only the report, & the progress is drawn on the terminal

### Requirement: Live progress keeps only results in the scrollback

Live progress SHALL write a permanent line for: the run's start; each update available; each branch that couldn't be
compared; each top level task of no one repo, eg: a pull, finishing, with its outcome; each action planned in a dry run;
each action finished, with its outcome; each repo finishing, with its outcome; & the run's end. Nothing else SHALL get a
permanent line.

#### Scenario: One update

- **GIVEN** a repo with one update available & a plugin image to pull
- **WHEN** `doup update` is run in a terminal
- **THEN** the scrollback holds the run's start, the pull's finish, the update, the pull request's URL, the repo's
  outcome & the run's end, & no line for any stage, lookup or part

#### Scenario: Dry run

- **WHEN** `doup update --dry-run` is run in a terminal
- **THEN** each planned action has a permanent line

### Requirement: Live progress shows the work in progress below the results

Live progress SHALL keep a region below the permanent lines, redrawn in place as the run goes, showing what is in
progress & how long the run has taken, never wider than the terminal nor taller than it. The region SHALL be cleared
once the run ends, before the report is written.

#### Scenario: Run ends

- **WHEN** a live run ends
- **THEN** the region is gone, the permanent lines remain, & the report follows them

#### Scenario: Narrow terminal

- **GIVEN** a terminal narrower than a row of the region
- **WHEN** the region is drawn
- **THEN** the row is cut to the terminal's width, & the region is redrawn in place without leaving copies behind

### Requirement: A small run shows a row per repo & pull

For a run of at most 5 repos, the region SHALL show a row per repo in progress, with its stage, what it's doing in it
(how many dependencies of how many are looked up, how many branches of how many are inspected, or the action being
carried out) & how long it has taken, a row per pull in progress with its parts downloading, & a summary line of how
many repos are done & failed.

#### Scenario: Lookup

- **GIVEN** a run of 2 repos, one looking up 23 of 40 dependencies
- **WHEN** the region is drawn
- **THEN** that repo's row shows its lookup stage & 23 of 40

#### Scenario: Pull with parts

- **GIVEN** a run of 1 repo waiting on an image whose parts are downloading
- **WHEN** the region is drawn
- **THEN** the image has a row with its bytes so far, & each part downloading has a row with its bytes of its size, or
  just its bytes when its size is unknown

#### Scenario: Many parts

- **GIVEN** an image with more parts downloading than fit
- **WHEN** the region is drawn
- **THEN** it shows some parts' rows, then how many more are downloading & how many are complete

#### Scenario: More repos than fit

- **GIVEN** a terminal too short for every repo in progress
- **WHEN** the region is drawn
- **THEN** it shows the repos that fit, then how many more are in progress

### Requirement: A large run shows a single summary line

For a run of 6 repos or more, the region SHALL be a single line summing up the run: how many repos are done of how many,
& failed, the bytes pulled so far, how many repos are in each stage, & how long the run has taken.

#### Scenario: Eight repos

- **GIVEN** a run of 8 repos, 1 done, 2 in lookup & 2 in clone, & an image being pulled
- **WHEN** the region is drawn
- **THEN** it is one line saying 1 of 8 repos is done, the bytes pulled, 2 repos in lookup & 2 in clone

### Requirement: Logs are written above live progress

A log record written while progress is live SHALL be written whole above the region, as a permanent line, & the region
redrawn below it. No log record SHALL split, or be split by, the region.

#### Scenario: Verbose live run

- **WHEN** `doup update -v` is run in a terminal
- **THEN** every info record appears whole in the scrollback, above the region

### Requirement: Live progress shows the run stopping

After a first interrupt, live progress SHALL show in the region that the run is stopping, until the run ends & the
region is cleared.

#### Scenario: Ctrl+C

- **GIVEN** a live run with repos in progress
- **WHEN** the user presses Ctrl+C once
- **THEN** the region says the run is stopping until everything is cleaned up, & then the report is written

### Requirement: Plain progress is a structured record per event

Plain progress SHALL write a record per progress event, in the log format: a timestamped human record, or a JSON record
with JSON logs. Each SHALL have a time, a level (error for a failure, warn for a branch that couldn't be compared, info
otherwise), a message naming the event, & its details as attributes. A JSON record SHALL also name its event in an
attribute.

#### Scenario: CI

- **GIVEN** standard error isn't a terminal
- **WHEN** `doup update` finds an update
- **THEN** standard error has a record with a timestamp, `INFO`, `update available` & the repo, plugin, dependency,
  current & next versions as attributes

#### Scenario: JSON

- **WHEN** `doup update --log-format json` finds an update
- **THEN** standard error has a JSON object with its time, level, message, event & the update's details

#### Scenario: Failed action

- **WHEN** an action fails in a plain run
- **THEN** its record has the level error & the error as an attribute

### Requirement: Plain progress skips the noise

Plain progress SHALL write no record for a branch starting to be inspected, a task's updates, a task's child tasks or a
task done for one repo, eg: looking up its versions. A top level task of no one repo, eg: a pull, SHALL get a record
when it starts & one when it finishes, naming it & saying whether it succeeded or failed & why.

#### Scenario: Image pulled

- **GIVEN** a plugin image that isn't present
- **WHEN** `doup update` is run with plain progress
- **THEN** there is a record when its pull starts & one when it finishes, naming the image, & none for its parts or
  updates

#### Scenario: Pull fails

- **WHEN** a plugin image can't be pulled in a plain run
- **THEN** its finishing record has the level error & says why

#### Scenario: Lookup task

- **GIVEN** a repo with dependencies to look up
- **WHEN** `doup update` is run with plain progress
- **THEN** there is no record for its lookup task's start, updates or end

### Requirement: Progress holds no secrets

No progress, live or plain, SHALL show a secret's value, a credential or a URL's password that doup knows of.

#### Scenario: Token in origin

- **GIVEN** a repo whose `origin` is `https://x-access-token:ghp_secret@github.com/acme/app`
- **WHEN** its progress is shown, live or plain
- **THEN** `ghp_secret` appears nowhere on standard error
