# registry/auth Specification

## Purpose

Defines how doup authenticates to an OCI registry when it lists tags or resolves digests: where credentials come from,
when it goes anonymous, how a run reuses its authentication, & how credentials are kept secret.

## Requirements

### Requirement: Credentials come from the docker config

Credentials for a registry SHALL be found the way docker finds them, & the way doup finds them to pull images: in the
docker config (`$DOCKER_CONFIG/config.json`, else `~/.docker/config.json`), from the registry's credential helper, else
the credential store, else its stored `auths` entry. Docker Hub SHALL be found under any of its names.

#### Scenario: Credential helper

- **GIVEN** a docker config whose `credHelpers` maps `ghcr.io` to a helper that has credentials for it
- **WHEN** the tags of a private `ghcr.io` repository are listed
- **THEN** the helper's credentials are used & the tags are listed

#### Scenario: Docker Hub's legacy name

- **GIVEN** a docker config whose `auths` holds credentials under `https://index.docker.io/v1/`
- **WHEN** a tag of a private `docker.io` repository is resolved
- **THEN** those credentials are used

### Requirement: Anonymous without credentials

A registry with no credentials SHALL be used anonymously. When there is no docker config, it SHALL be as if it were
empty. When the docker config can't be read or a credential helper fails, the registry SHALL be used anonymously & a
warning logged naming the registry & why, without any credential.

#### Scenario: Public image, no docker config

- **GIVEN** no docker config
- **WHEN** the tags of a public repository are listed
- **THEN** they are listed anonymously

#### Scenario: Broken credential helper

- **GIVEN** a docker config naming a credential helper that isn't installed
- **WHEN** the tags of a public repository on that registry are listed
- **THEN** a warning naming the registry is logged & the tags are listed anonymously

### Requirement: Credentials stay with their registry

Credentials SHALL only be sent to the registry they are for, & to the token service that registry's authentication
challenge names. doup SHALL only ever ask for access to pull, never to push or delete.

#### Scenario: Token scope

- **WHEN** a registry asks for a bearer token to list a repository's tags
- **THEN** doup asks its token service for `pull` access to that repository only

### Requirement: One client reuses its authentication

A client SHALL reuse its connections & each repository's authentication (eg: its bearer token) across every call it
makes, until the client is discarded, renewing a token the registry no longer accepts. A failed authentication SHALL NOT
be reused: the next call tries again.

#### Scenario: Locking many tags of one image

- **WHEN** one client lists a repository's tags, then resolves three of its tags
- **THEN** the registry's token service is asked for a token once

#### Scenario: Transient authentication failure

- **GIVEN** a token service that fails once, then succeeds
- **WHEN** one client resolves a tag, fails, then resolves it again
- **THEN** the second call authenticates again & succeeds

### Requirement: Calls may run concurrently

A client SHALL be safe to use from many goroutines at once, eg: to lock many plugins in parallel, sharing its reused
authentication.

#### Scenario: Concurrent resolves

- **WHEN** one client resolves ten tags of one repository at once
- **THEN** every call succeeds with its tag's digest

### Requirement: Secrets never leak

No credential, token or credential helper output SHALL appear in an error, a log record or a span.

#### Scenario: Refused credentials

- **GIVEN** a docker config with a wrong password for a registry
- **WHEN** a tag on that registry is resolved & the registry refuses it
- **THEN** the unauthorized error, its cause, the logs & the span hold neither the password nor any token
