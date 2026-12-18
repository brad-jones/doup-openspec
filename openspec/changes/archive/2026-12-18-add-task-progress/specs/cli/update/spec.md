## ADDED Requirements

### Requirement: Tasks are shown as a start & a finish line

`doup update` SHALL show a top level task not done for one repo, eg: an image pull, as a line when it starts & a line
when it finishes, naming the task, eg: the image, & saying whether it succeeded or failed & why. It SHALL show no line
for a task's updates, for its child tasks, or for a task done for one repo, eg: looking up its versions.

#### Scenario: Image pulled

- **GIVEN** a plugin image that isn't present
- **WHEN** `doup update` is run
- **THEN** standard error shows a line when its pull starts & another when it finishes, naming the image, & no line for
  each part or for each update of the pull

#### Scenario: Pull fails

- **WHEN** a plugin image can't be pulled
- **THEN** its finishing line says it failed & why

#### Scenario: Lookup task

- **GIVEN** a repo with dependencies to look up
- **WHEN** `doup update` is run
- **THEN** standard error shows no line for its lookup task's start, updates or end

## MODIFIED Requirements

### Requirement: Errors show their whole chain

Every error `doup update` shows, in progress lines, the report or when it fails, SHALL show its whole chain of causes,
from what failed down to the root cause. For image acquisition the chain SHALL end at the safe cause, never the raw
runtime diagnostic. No error, progress line or report SHALL show a secret's value, a credential or a URL's password.

#### Scenario: Push rejected

- **GIVEN** an update whose push is rejected by the remote
- **WHEN** the report is written
- **THEN** the failed action shows that pushing failed, followed by git's reason

#### Scenario: Token in origin

- **GIVEN** a repo whose `origin` is `https://x-access-token:ghp_secret@github.com/acme/app`
- **WHEN** it is shown in progress or the report
- **THEN** its password is redacted & `ghp_secret` appears nowhere in the output

#### Scenario: Denied pull

- **WHEN** a plugin image pull fails with an access denial containing credentials
- **THEN** the finish line & report name the image & say access was denied, the report retains the plugin & stage, &
  neither stream contains the raw diagnostic

### Requirement: Progress is shown as it happens

While a run is in progress, `doup update` SHALL write one line to standard error for each progress event, as it happens,
except that a branch inspected with git gets a single line, once it is inspected, & tasks get only the lines "Tasks are
shown as a start & a finish line" gives them. Every line about a repo SHALL identify that repo by its origin, its
password redacted. Progress SHALL never be written to standard output, & SHALL be silenced by `-q` or `-qq`.

#### Scenario: Update found & opened

- **GIVEN** a repo with one update available
- **WHEN** `doup update` is run
- **THEN** standard error shows, as they happen, lines naming the repo for each stage, the available update with its
  current, next & latest versions, the planned pull request, & the pull request's URL once it's done

#### Scenario: Quiet

- **WHEN** `doup update -q` is run
- **THEN** no progress line is written, & the report is still written to standard output

#### Scenario: Branch inspection

- **GIVEN** a repo whose branches are inspected with git
- **WHEN** `doup update` is run
- **THEN** standard error shows how many of the repo's branches have been inspected out of how many
