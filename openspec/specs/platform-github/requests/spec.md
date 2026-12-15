# platform-github/requests Specification

## Purpose

Defines how doup's official GitHub platform plugin behaves towards GitHub's API: keeping answers fresh, limiting its
load, handling rate limits, identifying itself & never leaking its token.

## Requirements

### Requirement: Reads are never answered stale

Every read the plugin sends SHALL require any cache between it & GitHub, eg: the proxy's, to check with GitHub before
answering from a stored response. So a method always reflects GitHub's state when it was called, while an unchanged
answer can still be revalidated rather than sent again.

#### Scenario: Pull request opened since the last listing

- **GIVEN** the proxy cached a fresh listing of open pull requests, & a pull request was opened since
- **WHEN** `listOpenPrs` is called again through the proxy
- **THEN** the new pull request is returned, & the proxy revalidated or refetched the listing rather than serving it

### Requirement: Requests in flight are bounded

The plugin SHALL have at most 4 requests to GitHub in flight at once, across all the calls it is handling.

#### Scenario: Many branches

- **GIVEN** 50 branches under `doup/`
- **WHEN** `inspectBranches` & `listClosedPrs` are called at once
- **THEN** GitHub never sees more than 4 of the plugin's requests at a time

### Requirement: Secondary rate limits are waited out

When GitHub answers a request with a secondary rate limit, the plugin SHALL wait as long as GitHub asks, or one minute
when it doesn't say, & send the request again, up to 3 times. A wait longer than one minute, a 4th limit, or the call
being cancelled SHALL fail the call with an "HTTP" error saying GitHub rate limited the plugin.

#### Scenario: Retried

- **GIVEN** GitHub answers `createPr`'s request with a secondary rate limit & `Retry-After: 2`, then succeeds
- **WHEN** `createPr` is called
- **THEN** the request is sent again after 2 seconds & the call returns the pull request

#### Scenario: Wait too long

- **WHEN** GitHub answers with a secondary rate limit & `Retry-After: 600`
- **THEN** the call fails at once with an "HTTP" error saying the plugin was rate limited

### Requirement: An exhausted rate limit fails fast

When GitHub says the token's rate limit is used up, the call SHALL fail at once with an "HTTP" error saying when the
limit resets. Until then, later requests SHALL fail the same way without reaching GitHub.

#### Scenario: Limit used up

- **GIVEN** GitHub answers a request with `403`, `X-RateLimit-Remaining: 0` & a reset 20 minutes away
- **WHEN** that call & then another are made
- **THEN** both fail with an "HTTP" error naming the reset time, & the second never reaches GitHub

### Requirement: The plugin identifies itself

Every request SHALL carry a user agent naming the plugin & its version, eg: `doup-platform-github/1.2.3`.

#### Scenario: User agent

- **GIVEN** a plugin image built as version `1.2.3`
- **WHEN** it sends any request
- **THEN** the request's `User-Agent` is `doup-platform-github/1.2.3`

### Requirement: The token stays in the authorization header

The token SHALL only ever be sent in the `Authorization` header of requests to the configured API URL. It SHALL never be
put in a URL, & never written to a log record, an error or the plugin's standard error. Text from GitHub that holds the
token SHALL have it masked before the plugin reports it.

#### Scenario: Token echoed in an error

- **GIVEN** GitHub answers `500` with a message that holds the token
- **WHEN** the call fails
- **THEN** the error's causes hold GitHub's message with the token masked, & no log record holds the token

### Requirement: Requests are logged

The plugin SHALL log each request it sends to GitHub at debug, through the host, with its method, path, status &
duration, within the call it was made for.

#### Scenario: Debug record

- **WHEN** `listOpenPrs` sends one request that GitHub answers `200`
- **THEN** the host receives a debug `host.log` record with `GET`, the request's path, `200` & a duration, carrying the
  call's trace context
