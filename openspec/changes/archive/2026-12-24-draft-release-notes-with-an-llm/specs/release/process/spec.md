# Spec Delta

## MODIFIED Requirements

### Requirement: The release pull request carries the changelog

The release pull request SHALL add the release's entry to the repo's `CHANGELOG.md`, above the entries of earlier
releases, which it SHALL leave unchanged. Its description SHALL start with that release's notes, which are editable,
followed by the coverage report (or, when the notes fall back, the failure warning) & a table of every artifact the
merge will publish, each linked to the build that produced it. Neither the notes nor the entry SHALL have a section
named after a commit type.

#### Scenario: Pull request contents

- **WHEN** the release pull request for `0.2.0` is opened
- **THEN** it changes `CHANGELOG.md`, & its description has the `0.2.0` notes followed by the coverage report & the
  table of artifacts

#### Scenario: Earlier entries are kept

- **GIVEN** a `CHANGELOG.md` holding the entries of `0.1.0` & `0.1.1`
- **WHEN** the release pull request for `0.2.0` is opened
- **THEN** its `CHANGELOG.md` has a `0.2.0` entry above the `0.1.1` entry, & the `0.1.0` & `0.1.1` entries are unchanged

#### Scenario: Changelog sections

- **GIVEN** a `feat`, a `fix` & a `docs` commit since the last release, each changing what users get
- **WHEN** the release pull request is opened
- **THEN** the notes & the `CHANGELOG.md` entry group them under Keep a Changelog's categories (`Added`, `Changed`,
  `Deprecated`, `Removed`, `Fixed` & `Security`), & neither has a section named after a commit type

### Requirement: Merging the release pull request publishes it

Merging the release pull request SHALL publish its version: the images, then the tag & a release holding the archives,
with the pull request's notes, edits included but without the coverage report or the artifact table, as the release
notes. Images SHALL be published first, so a downloadable `doup` never lacks its proxy image. The proxy image is the
exception to being built at release time: it is only tagged, see the artifacts spec.

#### Scenario: Release published

- **WHEN** the release pull request for `0.2.0` is merged
- **THEN** the `0.2.0` images are published, then tag `v0.2.0` & a release with every archive & the pull request's notes

#### Scenario: Edited notes

- **GIVEN** the release pull request's notes were edited by hand
- **WHEN** it is merged
- **THEN** the release notes are the edited notes

#### Scenario: Coverage report left out

- **WHEN** the release pull request for `0.2.0` is merged
- **THEN** the `0.2.0` release notes hold neither the coverage report nor the table of artifacts

## ADDED Requirements

### Requirement: Release notes are drafted for users

When a draft can be written, the release's notes & its `CHANGELOG.md` entry SHALL be a draft written for doup's users
from the changes since the last release: the commits, their pull requests & the OpenSpec changes they archive. They
SHALL group changes by impact on users under Keep a Changelog's categories, leave out changes that don't affect users &
`release` commits, & SHALL NOT list the commits one by one. Only the notes MAY add a summary, highlights, breaking
changes & new contributors.

#### Scenario: Internal changes left out

- **GIVEN** since the last release, a `feat` commit that adds a CLI flag, a `ci` commit & a `chore` commit that updates
  a dependency without changing any behavior
- **WHEN** the release pull request is opened
- **THEN** its notes describe the new flag under `Added`, & mention neither the CI change nor the dependency update

#### Scenario: One change, many commits

- **GIVEN** since the last release, a `feat` commit adding a command & two `fix` commits to that same unreleased command
- **WHEN** the release pull request is opened
- **THEN** its notes describe the command once, under `Added`, & list no fix for it

#### Scenario: Release commit

- **GIVEN** an earlier `release: v0.1.0` commit since the last release
- **WHEN** the release pull request is opened
- **THEN** neither its notes nor its `CHANGELOG.md` entry mention that commit

#### Scenario: Breaking change

- **GIVEN** since the last release, a `feat!` commit that renames a config key
- **WHEN** the release pull request is opened
- **THEN** its notes have a `Breaking Changes` section saying what users must change, & its `CHANGELOG.md` entry lists
  the rename under `Changed` or `Removed`, with no section other than Keep a Changelog's categories

#### Scenario: No user-facing changes

- **GIVEN** since the last release, only `ci` & `chore` commits that change nothing users get
- **WHEN** the release pull request is opened
- **THEN** its notes say the release has no user-facing changes, & its `CHANGELOG.md` entry is a `Changed` section
  saying the same

### Requirement: The release pull request shows what the notes cover

When the notes are drafted, the release pull request's description SHALL include a coverage report that lists every
commit since the last release as included, omitted or uncertain in the notes, each with a reason, so a reviewer can see
what was left out. The report SHALL be collapsed. A report too long for the description SHALL be cut, saying where the
whole report is.

#### Scenario: Omitted commit is reported

- **GIVEN** since the last release, a `ci` commit the notes leave out
- **WHEN** the release pull request is opened
- **THEN** its coverage report lists that commit as omitted, with the reason

#### Scenario: Long report

- **GIVEN** a release with so many commits that the whole coverage report doesn't fit the pull request's description
- **WHEN** the release pull request is opened
- **THEN** its description holds the start of the report & says where the whole report is, & the notes & the table of
  artifacts are complete

### Requirement: Release notes fall back to the commit list

When no draft can be written, the release pull request SHALL still be opened or updated. Its notes & `CHANGELOG.md`
entry SHALL then list the commits since the last release, grouped into `Added` (`feat`), `Fixed` (`fix`) & `Changed`
(every other type), with breaking changes marked by a `BREAKING CHANGE:` footer also in a section of their own, without
`release` commits, & its description SHALL say, in place of the coverage report, that the draft failed & why.

#### Scenario: Drafting fails

- **GIVEN** the release notes can't be drafted, eg: the model provider is unreachable
- **WHEN** a passing push to master has something to release
- **THEN** the release pull request is opened or updated as usual, its notes list the commits, & its description says
  the draft failed & why

#### Scenario: Fallback sections

- **GIVEN** drafting fails, & a `feat`, a `fix`, a `docs` & an earlier `release: v0.1.0` commit since the last release
- **WHEN** the release pull request is opened
- **THEN** the notes list the `feat` under `Added`, the `fix` under `Fixed` & the `docs` under `Changed`, & not the
  `release` commit

#### Scenario: Fallback description

- **GIVEN** drafting fails
- **WHEN** the release pull request is opened
- **THEN** its description has the commit list notes, then the failure warning, then the table of artifacts, & no
  coverage report

### Requirement: Release notes can be drafted locally

A maintainer SHALL be able to draft the notes of the unreleased commits in their own checkout, seeing the notes & the
coverage report, without changing any file tracked by git, any pull request or any release.

#### Scenario: Local draft

- **GIVEN** a checkout of master with commits since the last release, the model provider's key & access to GitHub
- **WHEN** a maintainer drafts the release notes locally
- **THEN** the draft notes & coverage report are printed, & `git status` shows no change
