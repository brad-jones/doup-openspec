# git/auth Specification

## Purpose

Defines how doup authenticates git against a repo's remote with HTTPS or SSH credentials, & how it keeps those
credentials off disk, out of process listings & out of logs & errors.

## Requirements

### Requirement: Auth suits the remote's transport

A clone MAY be given HTTPS auth (a user & password or token) or SSH auth (a private key). HTTPS auth SHALL only be used
with an `http(s)://` URL & SSH auth only with an SSH URL (scp-like included). A mismatch SHALL fail before git runs.
Without auth, the user's existing git & SSH setup SHALL be used.

#### Scenario: HTTPS auth for an SSH URL

- **WHEN** `git@github.com:a/b.git` is cloned with HTTPS auth
- **THEN** the clone fails with an auth-mismatch error, without running git

#### Scenario: No auth

- **WHEN** a remote is cloned without auth
- **THEN** git uses the user's own credential helpers & SSH config

### Requirement: The clone's auth is reused

Every later operation that reaches `origin` (fetching, listing branches, pushing & deleting) SHALL use the auth the repo
was cloned with. The auth SHALL be kept in memory only & never written into the clone (eg: its config or remote URL).

#### Scenario: Push with the clone's auth

- **WHEN** a repo cloned with HTTPS auth pushes a branch
- **THEN** the push authenticates with the same credentials

#### Scenario: Nothing written to the clone

- **WHEN** a repo has been cloned with HTTPS or SSH auth
- **THEN** no file in the clone contains the password, token or private key

### Requirement: HTTPS credentials are sent only to the remote

HTTPS credentials SHALL be sent as basic auth, only to the scheme, host & port of the remote's own URL. They SHALL be
handed to git through its environment, never in its arguments, & never written to disk.

#### Scenario: Credentials not in arguments

- **WHEN** git runs with HTTPS auth
- **THEN** no argument of the git process contains the password or token

#### Scenario: Scoped to the remote's origin

- **WHEN** a repo with the URL `https://git.example.com:8443/a/b.git` is given HTTPS auth
- **THEN** git is configured to send the credentials only for `https://git.example.com:8443/`, & for no other scheme,
  host or port

### Requirement: SSH keys never touch disk

An SSH private key SHALL be an unencrypted OpenSSH-format Ed25519, ECDSA or RSA key. It SHALL be served to SSH by an
agent inside doup's own process, never written to disk. Only this key SHALL be offered to the server. The agent SHALL
refuse every request except listing & signing with this key, & SHALL refuse SHA-1 RSA signatures.

#### Scenario: Encrypted key

- **WHEN** SSH auth is given a passphrase protected key
- **THEN** the operation fails with an encrypted-key error, without running git

#### Scenario: Not an OpenSSH key

- **WHEN** SSH auth is given a PEM (`BEGIN RSA PRIVATE KEY`) key or text that is not a key
- **THEN** the operation fails with an invalid-key error that doesn't contain the key

#### Scenario: Only this key is offered

- **WHEN** the user's SSH agent or config holds other keys & doup reaches `origin` with SSH auth
- **THEN** only the configured key is offered to the server

#### Scenario: Nothing secret left behind

- **WHEN** a git command using SSH auth ends, or doup is killed while it runs
- **THEN** no copy of the private key exists on disk

### Requirement: SSH is isolated from the user's connections

With SSH auth, SSH SHALL NOT reuse or leave behind a multiplexed connection, & SHALL run non-interactively. An unknown
host key SHALL be accepted & remembered on first use, & a changed host key SHALL fail.

#### Scenario: Multiplexing configured

- **WHEN** the user's SSH config enables connection sharing for the remote's host
- **THEN** doup's SSH neither uses an existing shared connection nor leaves one running

#### Scenario: No SSH client

- **WHEN** SSH auth is used & no OpenSSH client can be found
- **THEN** the operation fails with an SSH-not-found error

### Requirement: Credentials are redacted

Auth, repos & worktrees SHALL redact credentials whenever they are formatted or logged. No error message SHALL contain a
password, token or private key.

#### Scenario: Logging auth

- **WHEN** HTTPS or SSH auth is logged or formatted
- **THEN** the output shows the user (for HTTPS) but not the password, token or key

#### Scenario: Authentication failed

- **WHEN** `origin` rejects the credentials
- **THEN** the operation fails with an authentication-failed error that names the redacted URL & not the credentials
