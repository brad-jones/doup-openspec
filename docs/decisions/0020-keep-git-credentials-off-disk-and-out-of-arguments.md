---
status: accepted
date: 2026-12-14
decision-makers: Brad Jones
tags:
  - security
  - git
---

# Keep git credentials off disk & out of process arguments

## Context and Problem Statement

The bot config gives each repo HTTPS credentials (a user & a password or token) or an SSH private key. doup runs the
`git` executable ([ADR-0019](0019-drive-git-through-the-git-cli.md)), which then needs those credentials, often for many
concurrent commands over a long run. A credential written to a file can be left behind by a crash or a `SIGKILL`, & one
passed in arguments is visible to anyone who can list processes. How should doup hand credentials to git?

## Decision Drivers

- Credentials must never be written to disk, not even briefly to a temp file.
- Credentials must not appear in process arguments, logs or error messages.
- Credentials must only be offered to the repo's own remote.
- git must never block waiting for a person to type a credential.

## Considered Options

- Embed the credentials in the remote URL
- Write them to a temp file (a credential store, an askpass script or an SSH key file), deleted afterwards
- Pass HTTPS credentials through git's environment, & serve SSH keys from an agent inside doup's process

## Decision Outcome

Chosen option: "Pass HTTPS credentials through git's environment, & serve SSH keys from an agent inside doup's process",
because it is the only option that never writes a credential to disk or into a process's arguments.

- **HTTPS**: a basic auth `http.<origin>.extraheader` is passed with git's `GIT_CONFIG_COUNT`/`GIT_CONFIG_KEY_*`/
  `GIT_CONFIG_VALUE_*` env vars. It is scoped to the remote's own scheme, host & port.
- **SSH**: the key is held by an ssh-agent served from doup's own process, which only lists & signs with that key &
  refuses SHA-1 RSA signatures. Only the public key & the agent's socket live in an owner-only temp dir, deleted after
  each command. On Windows the agent is an owner-only named pipe, & Windows' own OpenSSH is used, as the MSYS ssh
  bundled with Git for Windows can't reach named pipes.
- ssh is told to offer only this key (`IdentitiesOnly`), never to share connections (`ControlPath=none`) & to run in
  batch mode.
- git never prompts: `GIT_TERMINAL_PROMPT=0`, an empty `GIT_ASKPASS` & `SSH_ASKPASS_REQUIRE=never`.
- The clone keeps its credentials in memory for later operations, never in its config. Every type holding a credential
  redacts it for every `fmt` verb & `slog`, & every URL in an error is redacted.

### Consequences

- Good, because a crash or `SIGKILL` leaves no secret on disk.
- Good, because credentials never show up in `ps`, logs or errors.
- Good, because the user's own keys & agent are never offered to a repo's remote.
- Bad, because doup runs an ssh-agent & needs an OpenSSH client, with a Windows specific path.
- Neutral, because env vars are readable by the same user through `/proc/<pid>/environ`. This is no wider than access to
  doup's own memory.

### Confirmation

Unit tests check that no git argument holds a credential & that formatting & logging redact them. Integration tests
authenticate over local smart HTTP & (when a deploy key is configured) over SSH, & check that no credential is left in
the clone.

## Pros and Cons of the Options

### Embed the credentials in the remote URL

- Good, because it is simple.
- Bad, because the URL is in git's arguments & is saved in the clone's `.git/config`.

### Write them to a temp file, deleted afterwards

- Good, because it is the conventional approach (`credential.helper store`, `GIT_ASKPASS`, `ssh -i <key>`).
- Bad, because a crash or `SIGKILL` leaves the secret on disk.

### Pass HTTPS credentials through git's environment, & serve SSH keys from an in-process agent

- Good, because nothing secret is ever written to disk or arguments.
- Bad, because the agent is more code, with a Windows specific transport.

## More Information

Recorded while planning the `add-doup-git` OpenSpec change. It ports doup-go's `doup_git` design. Accepted once the
change was implemented & verified: its unit tests show no credential reaches git's arguments, logs, spans or errors, &
its integration tests show none is left in a clone. It applies the same principle to git credentials that
[ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md) applies to plugin secrets: they are held by doup, never
handed out in a form that can leak.
