# platform-github/pull-requests Specification

## Purpose

Defines how doup's official GitHub platform plugin manages pull requests on GitHub: creating, updating, closing &
listing them, & how it keeps doup's version & fingerprint on each one.

## Requirements

### Requirement: Version & fingerprint live in hidden markers

The plugin SHALL keep a pull request's version & fingerprint in two hidden comments at the very top of its body, one per
value, which GitHub doesn't render, eg: `<!-- doup:version=1.4.0 -->`. They SHALL be read back from the body on every
method, so they survive a person editing the title, or the rest of the body.

#### Scenario: Round trip

- **GIVEN** a pull request created with version `1.4.0` & fingerprint `abc123`
- **WHEN** `listOpenPrs` lists it
- **THEN** it has version `1.4.0` & fingerprint `abc123`

#### Scenario: Title edited by hand

- **GIVEN** a pull request created by the plugin, whose title a person then changed
- **WHEN** it is listed
- **THEN** its version & fingerprint are unchanged

### Requirement: Only the first marker counts

For each value, only the first marker in the body SHALL count. A first marker that is empty or malformed SHALL read as
an empty value. A body without a marker SHALL read as an empty version & fingerprint.

#### Scenario: Quoted marker further down

- **GIVEN** a body whose first fingerprint marker is empty, followed by release notes quoting `<!--
  doup:fingerprint=spoofed -->`
- **WHEN** the pull request is listed
- **THEN** its fingerprint is empty

#### Scenario: Pull request not made by doup

- **GIVEN** an open pull request from `doup/cargo/serde` whose body has no markers
- **WHEN** it is listed
- **THEN** its version & fingerprint are both empty

### Requirement: Content is checked before anything is sent

`createPr` & `updatePr` SHALL fail with an "invalid input" error, sending nothing to GitHub, when the head branch (for
`createPr`), the base branch or the title is blank, or when the version or fingerprint is empty, holds whitespace or
holds `-->`.

#### Scenario: Version with a space

- **WHEN** `createPr` is called with version `1.4.0 beta`
- **THEN** it fails with an "invalid input" error naming the version, & no request reaches GitHub

#### Scenario: Blank title

- **WHEN** `updatePr` is called with the title ` `
- **THEN** it fails with an "invalid input" error naming the title

### Requirement: Bodies & comments fit GitHub's limit

A pull request body, markers included, & a closing comment SHALL each be at most 65,536 characters. One that is longer
SHALL be cut short, on a character boundary, & end with a note saying it was truncated. The markers SHALL never be cut.

#### Scenario: Long body

- **WHEN** `createPr` is called with a 100,000 character body
- **THEN** the pull request's body is 65,536 characters, starts with both markers & ends with the truncation note

#### Scenario: Multi-byte characters

- **WHEN** a body of 70,000 `é` characters is truncated
- **THEN** the result is valid UTF-8 & at most 65,536 characters

### Requirement: Create a pull request

`createPr` SHALL open a pull request in the configured repository from the given head branch of that repository into the
given base branch, with the given title & body, & return it with its number & web URL. When GitHub refuses it, eg: a
pull request from that branch is already open, the call SHALL fail with an "invalid input" error holding GitHub's
reason.

#### Scenario: Created

- **GIVEN** a pushed branch `doup/cargo/serde`
- **WHEN** `createPr` is called with it, base branch `main` & title `chore(deps): bump serde`
- **THEN** it returns an open pull request from `doup/cargo/serde` into `main`, with its number & a URL like
  `https://github.com/acme/app/pull/12`

#### Scenario: Already open

- **GIVEN** an open pull request from `doup/cargo/serde`
- **WHEN** `createPr` is called with `doup/cargo/serde` again
- **THEN** it fails with an "invalid input" error whose causes hold GitHub's message

### Requirement: Update a pull request

`updatePr` SHALL replace the base branch, title & body (with fresh markers) of the given pull request, & return it. A
number that isn't positive SHALL fail with an "invalid input" error, sending nothing to GitHub.

#### Scenario: New version

- **GIVEN** pull request 12 at version `1.4.0`
- **WHEN** `updatePr` is called on 12 with version `1.5.0` & a new title
- **THEN** pull request 12 has the new title & it is returned with version `1.5.0` & the same head branch

#### Scenario: Bad number

- **WHEN** `updatePr` is called with number `0`
- **THEN** it fails with an "invalid input" error

### Requirement: Close a pull request

`closePr` SHALL close the given pull request without merging it & return it. A comment that isn't blank SHALL be posted
on the pull request first. When the comment can't be posted, the call SHALL fail & the pull request SHALL be left open.
A blank comment SHALL not be posted. Closing a closed pull request SHALL succeed.

#### Scenario: Closed with a comment

- **WHEN** `closePr` is called on open pull request 12 with the comment `Superseded by #13`
- **THEN** the comment is posted on 12, then 12 is closed & returned

#### Scenario: Comment refused

- **GIVEN** GitHub refuses comments on pull request 12, eg: its conversation is locked
- **WHEN** `closePr` is called on 12 with a comment
- **THEN** the call fails & 12 is still open

#### Scenario: Blank comment

- **WHEN** `closePr` is called with the comment `  `
- **THEN** no comment is posted & the pull request is closed

#### Scenario: Already closed

- **WHEN** `closePr` is called on a closed pull request with no comment
- **THEN** it returns the pull request, still closed

### Requirement: List open pull requests

`listOpenPrs` SHALL return every open pull request of the configured repository whose head branch starts with the given
prefix, however many there are, & SHALL leave out any whose head branch is in another repository, eg: a fork.

#### Scenario: More than one page

- **GIVEN** 250 open pull requests from branches under `doup/`
- **WHEN** `listOpenPrs` is called with `doup/`
- **THEN** all 250 are returned

#### Scenario: Pull request from a fork

- **GIVEN** an open pull request from a fork's `doup/cargo/serde` & one from the repository's own
  `doup/cargo/serde-json`
- **WHEN** `listOpenPrs` is called with `doup/`
- **THEN** only the one from `doup/cargo/serde-json` is returned

### Requirement: List closed pull requests

`listClosedPrs` SHALL return every pull request of the configured repository that was closed without being merged &
whose head branch is exactly one of the given branches, in that repository. A branch given twice SHALL be looked up
once. No branches SHALL return an empty list without asking GitHub.

#### Scenario: Merged & declined

- **GIVEN** `doup/cargo/serde` has pull request 9, closed without merging, & pull request 10, merged
- **WHEN** `listClosedPrs` is called with `["doup/cargo/serde"]`
- **THEN** it returns only pull request 9

#### Scenario: Exact branch

- **GIVEN** closed, unmerged pull requests from `doup/cargo/serde` & `doup/cargo/serde-json`
- **WHEN** `listClosedPrs` is called with `["doup/cargo/serde"]`
- **THEN** only the one from `doup/cargo/serde` is returned

#### Scenario: No branches

- **WHEN** `listClosedPrs` is called with `[]`
- **THEN** it returns `[]` & no request reaches GitHub

### Requirement: List new pull requests

`listNewPrs` SHALL return every pull request of the configured repository, whatever its state, whose head branch is in
that repository & starts with the given prefix, & that GitHub says was created at or after the given time. It SHALL read
GitHub's pull requests newest first & stop reading at the first one created before that time.

#### Scenario: Stops at older pull requests

- **GIVEN** 250 pull requests, of which the 3 newest were created after the given time
- **WHEN** `listNewPrs` is called
- **THEN** those of the 3 from branches under the prefix are returned, & only the first page is read

#### Scenario: The hour spans pages

- **GIVEN** 150 pull requests created after the given time, then 100 older ones
- **WHEN** `listNewPrs` is called
- **THEN** those of the 150 from branches under the prefix are returned, from the first two pages, & the third page
  isn't read

#### Scenario: Merged & closed

- **GIVEN** a pull request from `doup/cargo/serde` created after the given time & since merged, & one from
  `doup/cargo/tokio` created after it & closed without merging
- **WHEN** `listNewPrs` is called with `doup/`
- **THEN** both are returned

#### Scenario: Pull request from a fork

- **GIVEN** a new pull request from a fork's `doup/cargo/serde`
- **WHEN** `listNewPrs` is called with `doup/`
- **THEN** it isn't returned

### Requirement: GitHub's failures map onto error kinds

A failure answered by GitHub SHALL be reported as: "not found" when the repository or pull request doesn't exist or the
token can't see it; "invalid input" when GitHub rejects the request's content; "invalid response" when its answer can't
be understood; & "HTTP" for any other failure, including the network & authentication. Each error's causes SHALL hold
GitHub's own message when it gave one.

#### Scenario: Unknown pull request

- **WHEN** `updatePr` is called on a pull request number that doesn't exist
- **THEN** it fails with a "not found" error

#### Scenario: Bad credentials

- **GIVEN** GitHub answers `401 Bad credentials`
- **WHEN** any method is called
- **THEN** it fails with an "HTTP" error whose causes hold `Bad credentials`
