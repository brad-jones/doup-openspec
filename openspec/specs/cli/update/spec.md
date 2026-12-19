# cli/update Specification

## Purpose

Defines the `doup update` command: how a user runs doup's update pipeline over the bot config's repos or the one repo
checked out locally, what they see while it runs & at its end, & what its exit status means.

## Requirements

### Requirement: Update runs over the bot config's repos

`doup update` SHALL update every repo of the bot config, found & merged with its env overrides as config loading
defines. A bot config that can't be loaded, or has no repos, SHALL fail the command before any repo is cloned, with an
error saying why.

#### Scenario: Two repos

- **GIVEN** a `doupbot.yaml` with two repos
- **WHEN** `doup update` is run
- **THEN** both repos are updated & both appear in the report

#### Scenario: No bot config

- **GIVEN** no `doupbot.*` file & no `DOUP_BOT_*` env vars
- **WHEN** `doup update` is run
- **THEN** it fails with an error saying the bot config has no repos, & nothing is cloned

### Requirement: Local mode updates the checked out repo

`doup update --local [DIR]` SHALL update only the repo checked out at, or above, `DIR`, as local mode defines. `DIR`
SHALL be optional & default to the current directory. A bot config SHALL be optional in local mode. When local mode
can't start (eg: not a repo, no `origin`, or a repo config that can't be loaded), the command SHALL fail with that error
& nothing SHALL run.

#### Scenario: Current directory

- **GIVEN** the current directory is inside a checkout with a valid `doup.yaml`, & no bot config
- **WHEN** `doup update --local` is run
- **THEN** only that checkout's repo is updated

#### Scenario: Given directory

- **WHEN** `doup update --local ../app` is run
- **THEN** only the repo checked out at, or above, `../app` is updated

#### Scenario: Not a repo

- **WHEN** `doup update --local /tmp` is run & `/tmp` isn't in a working tree
- **THEN** it fails with a "not a repo" error, exits with a failure status, & no report is written

### Requirement: Dry runs change nothing

`doup update --dry-run` SHALL run as a dry run, in bot or local mode: every action is worked out & reported as planned
or skipped, & nothing is pushed, deleted, opened, updated or closed.

#### Scenario: Local dry run

- **GIVEN** a checkout with an update available
- **WHEN** `doup update --local --dry-run` is run
- **THEN** the report lists the update as planned, & no branch or pull request changes on the remote

### Requirement: Unlocked local images are opt-in

`doup update --allow-unlocked` SHALL run a plugin whose `use` has an exact tag missing from `doup.lock`, & a proxy image
that is an exact tag missing from it, as the image the container runtime already has under that tag, without pulling it.
Without the flag, such a plugin or proxy image SHALL fail its repo as not locked.

#### Scenario: Locally built plugin

- **GIVEN** a repo config whose ecosystem's `use` is `go:0.0.0-dev`, no lock entry for it, & a local image with that tag
- **WHEN** `doup update --local --allow-unlocked` is run
- **THEN** the ecosystem runs that local image, & it is never pulled

#### Scenario: Locally built proxy

- **GIVEN** `proxy.image: ghcr.io/brad-jones/doup-openspec/proxy:0.0.0-dev`, no lock entry for it, & a local image with
  that tag
- **WHEN** `doup update --local --allow-unlocked` is run
- **THEN** the proxy runs that local image, & it is never pulled

#### Scenario: Without the flag

- **GIVEN** the same repo config & image
- **WHEN** `doup update --local` is run
- **THEN** the repo fails, saying the plugin is not locked & to run `doup lock`

### Requirement: Update uses doup's own version

A run SHALL give the plugin host doup's own version, so plugins asking for the host's version get it. The version SHALL
NOT choose the proxy image, which `doup.lock` pins.

#### Scenario: Development build

- **GIVEN** a `doup` built as version `0.0.0-dev`
- **WHEN** a plugin asks for the host's version
- **THEN** it is `0.0.0-dev`

### Requirement: Progress is shown as it happens

While a run is in progress, `doup update` SHALL show its progress on standard error as it happens, live or plain as the
`cli/progress` capability defines. Every line or record about a repo SHALL identify that repo by its origin, its
password redacted.

#### Scenario: Update found & opened

- **GIVEN** a repo with one update available
- **WHEN** `doup update` is run
- **THEN** standard error shows, as they happen, the available update with its current, next & latest versions, & the
  pull request's URL once it's done

#### Scenario: Quiet

- **WHEN** `doup update -q` is run
- **THEN** no progress is written, & the report is still written to standard output

#### Scenario: Branch inspection

- **GIVEN** a repo whose branches are inspected with git
- **WHEN** `doup update` is run
- **THEN** standard error shows how many of the repo's branches have been inspected out of how many

### Requirement: A report is written at the end

Once a run ends, `doup update` SHALL write a report to standard output. For each repo it SHALL show the repo's origin,
its error if it failed, its dependency errors, & each action with its outcome, its reason, its pull request's URL when
done & its error when failed. A repo with nothing to do SHALL say so. The report SHALL end with how many repos weren't
successful.

#### Scenario: Mixed outcomes

- **GIVEN** a run where one repo opens a pull request & another fails to clone
- **WHEN** it ends
- **THEN** the report shows the first repo's action as done with its reason & URL, the second repo's clone error, & that
  1 repo wasn't successful

#### Scenario: Nothing to do

- **GIVEN** a repo whose dependencies are all up to date & that has no doup pull requests
- **WHEN** `doup update` is run
- **THEN** the report says that repo has nothing to do

### Requirement: Errors show their whole chain

Every error `doup update` shows, in progress, the report or when it fails, SHALL show its whole chain of causes, from
what failed down to the root cause. For image acquisition the chain SHALL end at the safe cause, never the raw runtime
diagnostic. No error, progress or report SHALL show a secret's value, a credential or a URL's password.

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
- **THEN** the pull's finish in the progress & the report name the image & say access was denied, the report retains the
  plugin & stage, & neither stream contains the raw diagnostic

### Requirement: The exit status says whether every repo succeeded

`doup update` SHALL exit with status `0` when every repo succeeded: no repo error, no dependency error & no failed
action. Otherwise it SHALL exit with a non-zero status, as it SHALL when it fails before any repo runs or is given
invalid flags or arguments.

#### Scenario: All successful

- **WHEN** a run updates every repo without any error
- **THEN** `doup update` exits with status `0`

#### Scenario: A dependency lookup failed

- **GIVEN** a run whose only problem is one dependency whose versions couldn't be looked up
- **WHEN** it ends
- **THEN** the report shows the dependency error & `doup update` exits with a non-zero status

#### Scenario: Unexpected argument

- **WHEN** `doup update foo` is run
- **THEN** it fails with a usage error & a non-zero status, & nothing is run

### Requirement: Interrupting cancels the run cleanly

An interrupt or termination signal SHALL cancel the run. doup SHALL then wait for everything the run created
(containers, clones & worktrees) to be removed, write the report of what happened, & exit with a non-zero status. A
second interrupt SHALL make doup exit straight away, without waiting.

#### Scenario: Ctrl+C mid-run

- **GIVEN** a run with plugin containers running
- **WHEN** the user presses Ctrl+C once
- **THEN** the run stops, its containers & clones are removed, the report shows the repos as cancelled, & doup exits
  with a non-zero status

#### Scenario: Ctrl+C twice

- **GIVEN** a run that is cleaning up after being cancelled
- **WHEN** the user presses Ctrl+C again
- **THEN** doup exits straight away with a non-zero status

### Requirement: Update runs the locked proxy image

`doup update` SHALL run the proxy as the repo's `doup.lock` pins the bot config's proxy image (`proxy.image`, else the
official proxy image, `latest`): at the locked digest, or as is when the image is pinned to a digest. A repo whose proxy
image isn't locked SHALL fail, saying to run `doup lock`, unless none of its plugins reaches the proxy because the proxy
is disabled or they have no network. There is one proxy per run, so a repo whose lock pins another image than the
running proxy's SHALL run on the running proxy, with a warning.

#### Scenario: Locked proxy

- **GIVEN** a `doup.lock` pinning the official proxy image to a digest
- **WHEN** `doup update` is run
- **THEN** the proxy runs `ghcr.io/brad-jones/doup-openspec/proxy@<digest>`

#### Scenario: Proxy not locked

- **GIVEN** a `doup.lock` without a proxy entry
- **WHEN** `doup update` is run
- **THEN** the repo fails, saying the proxy image is not locked & to run `doup lock`
