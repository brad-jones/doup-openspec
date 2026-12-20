# notes-github/releases Specification

## Purpose

Defines how the GitHub notes plugin takes release notes from a repository's GitHub releases: which releases count, which
wins when several match, & how much it reads & returns.

## Requirements

### Requirement: Notes from releases

For each requested version the plugin SHALL use the GitHub release whose tag belongs to it, with the release's page as
the note's URL & its description as the note's body. It SHALL ignore draft releases & releases with a blank description,
& SHALL return prereleases like any other. A version without such a release SHALL be left to the changelogs.

#### Scenario: Release found

- **GIVEN** a published release `v1.3.0` with a description
- **WHEN** `fetchReleaseNotes` is called for `1.3.0`
- **THEN** the note links to that release's page & its body is the description

#### Scenario: Draft & empty releases

- **GIVEN** `v1.3.0` is a draft release & `v1.4.0` is published with a blank description
- **WHEN** `fetchReleaseNotes` is called for `1.3.0` & `1.4.0`
- **THEN** neither is taken from a release

### Requirement: Which release wins

When several releases it read belong to a version, the one whose tag matches the earliest of the source's `tagPrefixes`
SHALL win, & among those the one GitHub lists first, which is the newest. A release SHALL NOT be attributed to a version
through a prefix the source does not list.

#### Scenario: Two releases of one prefix

- **GIVEN** `tagPrefixes` of `["pkg"]` & releases `pkg@1.2.3` & `pkg-1.2.3`, the first listed newer
- **WHEN** `fetchReleaseNotes` is called for `1.2.3`
- **THEN** the note is that of `pkg@1.2.3`

#### Scenario: Two repositories' tags in one

- **GIVEN** `tagPrefixes` of `["service/s3"]` & releases `service/s3/v1.2.3` & `v1.2.3`
- **WHEN** `fetchReleaseNotes` is called for `v1.2.3`
- **THEN** the note links to & describes `service/s3/v1.2.3` only

### Requirement: Bounded reading

The plugin SHALL read GitHub's releases newest first, through every page, until every requested version has a release or
there are no more, but never more than 10 pages of 100. It SHALL NOT fail for a release it never reached.

#### Scenario: Stops when all found

- **GIVEN** every requested version's release is on the first page
- **WHEN** `fetchReleaseNotes` is called
- **THEN** only the first page is requested

#### Scenario: Very many releases

- **GIVEN** a repository with 2000 releases (20 pages) & a requested version only in the oldest
- **WHEN** `fetchReleaseNotes` is called
- **THEN** it requests no more than 10 pages & the version is left to the changelogs

### Requirement: Body size

A body longer than 16 KiB SHALL be cut at a line break within that size & end with a link to the full notes, as `[See
the full release notes](<url>)`, with the note's URL. A body within the limit SHALL be returned whole.

#### Scenario: Long release

- **GIVEN** a release description of 100 KiB
- **WHEN** it is returned
- **THEN** the body is under 17 KiB & ends with the link to the release

### Requirement: Absent versus failed

A repository GitHub answers is missing for, or a repository without releases, SHALL leave its versions without notes,
not fail the call. GitHub answers the same for a private repository the token can't see, so a token without access
leaves versions without notes.

#### Scenario: No releases

- **GIVEN** a repository with no releases
- **WHEN** `fetchReleaseNotes` is called
- **THEN** the versions are left to the changelogs, without failing

#### Scenario: Missing repository

- **WHEN** GitHub answers that the repository doesn't exist
- **THEN** the call returns no notes, without failing

### Requirement: Failed requests

Any other failed request, eg: a rate limit, a refused token or an unreachable GitHub, SHALL fail the call with `Http`, &
a response that isn't what the API documents with `InvalidResponse`, rather than leave versions out as if they had no
notes. Errors SHALL NOT include the token.

#### Scenario: Rate limit

- **WHEN** GitHub refuses a request because of a rate limit
- **THEN** the call fails with `Http`, not with no notes

#### Scenario: Malformed answer

- **WHEN** the list of releases isn't JSON
- **THEN** the call fails with `InvalidResponse`

### Requirement: Moved repositories

A redirect to another path of the same GitHub API, as GitHub answers for a renamed or transferred repository, SHALL be
followed. A redirect to any other origin SHALL NOT be followed, so the token never leaves the API, & SHALL fail the call
with `Http`.

#### Scenario: Renamed repository

- **GIVEN** `acme/foo` was renamed to `acme/bar`, & GitHub redirects the API's paths of the old name to the new
- **WHEN** `fetchReleaseNotes` is called with the source `acme/foo`
- **THEN** it returns the notes of `acme/bar`'s releases

#### Scenario: Redirect to another origin

- **WHEN** GitHub's API redirects a request to another host
- **THEN** the call fails with `Http`, & nothing is sent to that host
