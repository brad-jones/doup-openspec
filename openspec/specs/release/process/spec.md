# release/process Specification

## Purpose

Defines how a doup release happens: how the next version is chosen from the commit history, how the release pull request
proposes it & is kept current, & how merging that pull request publishes exactly the artifacts built for it.

## Requirements

### Requirement: One version for every artifact

Every artifact of a release SHALL share one version, the release's. The release's git tag SHALL be that version with a
`v` prefix.

#### Scenario: Tag & artifacts agree

- **WHEN** version `0.2.0` is released
- **THEN** the git tag is `v0.2.0`, & every archive & image of the release is version `0.2.0`

### Requirement: The next version comes from conventional commits

The next version SHALL be the last release's version, bumped by the conventional commits since then. A breaking change
bumps the major version, or the minor while the major is `0`. A `feat` bumps the minor. Every other type bumps the
patch, except a release pull request's own `release` commit, which bumps nothing. With no releases yet, the last version
SHALL be taken as `0.0.0`.

#### Scenario: First release

- **GIVEN** no releases & a history with `feat` commits
- **WHEN** the next version is worked out
- **THEN** it is `0.1.0`

#### Scenario: Breaking change before 1.0

- **GIVEN** the last release is `0.1.0` & a later `feat!` commit
- **WHEN** the next version is worked out
- **THEN** it is `0.2.0`

#### Scenario: Breaking change after 1.0

- **GIVEN** the last release is `1.0.0` & a later `feat!` commit
- **WHEN** the next version is worked out
- **THEN** it is `2.0.0`

#### Scenario: Fix only

- **GIVEN** the last release is `2.0.0` & only `fix` commits since
- **WHEN** the next version is worked out
- **THEN** it is `2.0.1`

#### Scenario: Other types

- **GIVEN** the last release is `2.0.0` & only `docs` & `ci` commits since
- **WHEN** the next version is worked out
- **THEN** it is `2.0.1`

#### Scenario: Release commit

- **GIVEN** the last release is `2.0.0` & only its `release: v2.0.0` commit since
- **WHEN** the next version is worked out
- **THEN** it is `2.0.0`

### Requirement: Releasable changes are proposed as a release pull request

After every push to master that has passed checks & tests, & whose next version differs from the last release, one
release pull request SHALL propose releasing the next version. Its title SHALL be `release: v<version>`. When the next
version is the last release's, no release pull request SHALL be opened or updated.

#### Scenario: Release proposed

- **GIVEN** the last release is `0.1.0`
- **WHEN** a `feat` commit is pushed to master & its checks & tests pass
- **THEN** a pull request titled `release: v0.2.0` is open

#### Scenario: Nothing to release

- **GIVEN** the last release is `0.1.0`
- **WHEN** master has nothing since the release but its `release: v0.1.0` commit
- **THEN** no release pull request is opened or updated

#### Scenario: Failing build

- **WHEN** a push to master fails its checks or tests on any platform
- **THEN** the release pull request is left as it was

### Requirement: The release pull request follows master

The release pull request SHALL always propose the newest commit on master that has passed. A later push SHALL update the
existing pull request, with its new version, changelog & artifacts, rather than open another. When a push is no longer
the newest commit on master by the time its run finishes, it SHALL leave the pull request as it is.

#### Scenario: Refreshed by a later push

- **GIVEN** an open release pull request for `0.2.0`
- **WHEN** a `fix` commit is pushed to master & passes
- **THEN** the same pull request now proposes the artifacts built from that commit

#### Scenario: Outrun by a newer push

- **WHEN** commit A is pushed, then commit B, & A's run finishes after B was pushed
- **THEN** A's run doesn't change the release pull request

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

### Requirement: The changelog entry is the release notes

The release's `CHANGELOG.md` entry SHALL be its notes under a heading with the version, its comparison with the last
release & the date. An edit of the notes in the open release pull request's description SHALL be committed to the entry,
which SHALL keep its heading.

#### Scenario: Entry matches the notes

- **GIVEN** drafted notes with a summary, an `Added` section & a `Breaking Changes` section
- **WHEN** the release pull request is opened
- **THEN** its `CHANGELOG.md` entry has the same summary, sections & text, with the section headings a level below the
  version's

#### Scenario: Edited notes reach the changelog

- **GIVEN** an open release pull request for `0.2.0`
- **WHEN** a maintainer edits the notes in its description
- **THEN** a commit to the release pull request updates the `0.2.0` entry to the edited notes, under the same heading

#### Scenario: Description edited outside the notes

- **WHEN** the release pull request's description is edited without changing its notes
- **THEN** no commit is made

### Requirement: Release notes are drafted for users

When a draft can be written, the release's notes, & so its `CHANGELOG.md` entry, SHALL be a draft written for doup's
users from the changes since the last release: the commits, their pull requests & the OpenSpec changes they archive.
They SHALL group changes by impact on users under Keep a Changelog's categories, leave out changes that don't affect
users & `release` commits, & SHALL NOT list the commits one by one. They MAY add a summary, highlights, breaking changes
& new contributors.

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
- **THEN** its notes & its `CHANGELOG.md` entry have a `Breaking Changes` section saying what users must change

#### Scenario: No user-facing changes

- **GIVEN** since the last release, only `ci` & `chore` commits that change nothing users get
- **WHEN** the release pull request is opened
- **THEN** its notes & its `CHANGELOG.md` entry say the release has no user-facing changes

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

### Requirement: A release publishes exactly what was built for it

A release SHALL publish the artifacts built & tested for its pull request (the archives, `checksums.txt` & the install
scripts), & SHALL NOT rebuild them. Before publishing anything, it SHALL check that those artifacts exist & report the
version being released, & that the merged commit holds the GitHub Action built with that version, & fail without
publishing anything if they don't.

#### Scenario: Published bytes are the tested bytes

- **WHEN** the release pull request is merged
- **THEN** each published archive, `checksums.txt` & install script is byte for byte the one its pull request's build
  produced & tested

#### Scenario: Version mismatch

- **GIVEN** artifacts that report a version other than the release pull request's
- **WHEN** the release pull request is merged
- **THEN** the release fails & nothing is published

#### Scenario: Artifacts no longer available

- **GIVEN** the artifacts built for the release pull request have expired
- **WHEN** it is merged
- **THEN** the release fails & nothing is published

#### Scenario: An asset is missing

- **GIVEN** the artifacts built for the release pull request lack `checksums.txt` or an install script
- **WHEN** it is merged
- **THEN** the release fails & nothing is published

#### Scenario: Action missing from the merged commit

- **GIVEN** a merged release pull request whose commit doesn't hold the GitHub Action
- **WHEN** the release runs
- **THEN** the release fails & nothing is published

#### Scenario: Action built with another version

- **GIVEN** a merged release pull request for `0.2.0` whose action was built with version `0.1.1`
- **WHEN** the release runs
- **THEN** the release fails & nothing is published

### Requirement: The release pull request carries the GitHub Action

The release pull request SHALL commit the GitHub Action's build, so that merging it puts a runnable action in the commit
the release's tag points to. The build SHALL be the one its run made with the version being released, & SHALL NOT be
rebuilt. No other commit SHALL change the action's build.

#### Scenario: Pull request contents

- **WHEN** the release pull request for `0.2.0` is opened
- **THEN** it commits the GitHub Action's build, made with version `0.2.0`, as well as changing `CHANGELOG.md`

#### Scenario: Refreshed by a later push

- **GIVEN** an open release pull request for `0.2.0`
- **WHEN** a `feat` commit is pushed to master & passes
- **THEN** the pull request's action build is the one made from that commit, with version `0.3.0`

#### Scenario: Building locally

- **WHEN** a developer builds the action in their checkout
- **THEN** no file tracked by git changes
