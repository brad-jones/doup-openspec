## MODIFIED Requirements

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

## REMOVED Requirements

### Requirement: Tasks are shown as a start & a finish line

**Reason**: How tasks are shown now depends on whether progress is live or plain, so it moves to the `cli/progress`
capability, which every command showing a run's progress shares.

**Migration**: See "Live progress keeps only results in the scrollback", "A small run shows a row per repo & pull" &
"Plain progress skips the noise" in `cli/progress`.
