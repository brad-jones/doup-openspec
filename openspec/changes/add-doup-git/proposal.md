# Proposal

## Why

After config, the next thing doup needs is git. For each repo in the bot config, doup must:

- clone it;
- find out which of its own update branches already exist & whether a person has touched them;
- check out a clean branch for each update & commit what the plugins changed;
- push it without overwriting anyone else's work;
- delete branches it no longer needs.

The plugin host, the `update` command & the platform plugins all build on that, so git is the second stage to build.

The [origin story](../../../docs/origin-story.md) names `doupgit` as one of the doup-go modules to port almost as is.
[doup-go's `doup_git`](https://github.com/brad-jones/doup-go/tree/master/projects/doup_git) is a tested port of the Rust
crate. It has no WASI-specific parts & imports no other doup module, so nearly all of it carries over.

## What Changes

- A new Go library module, `projects/doup_git`, that does every git operation doup needs. The rest of doup never runs
  git itself. It ports doup-go's `doup_git` & keeps its behavior & public API. The operations are:
  - **Repositories**: clone a remote (optionally shallow) into an empty dir, & discover a repo already checked out (its
    root & `origin`). Remote URLs can be compared whatever their transport, & redacted for display.
  - **Authentication**: HTTPS basic auth & SSH private keys, mirroring `doup_config`'s repo auth. Credentials never
    touch disk, never appear in a process's arguments & are redacted from every log & error. git never prompts for
    input.
  - **Branch status**: list `origin`'s branch tips & default branch in one call. For a branch, report the authors of its
    own commits & whether it is behind the default branch. Only those commits are fetched, & a throwaway repo is used so
    many branches can be inspected at once.
  - **Worktrees**: check out a branch in its own temporary worktree, reset to the default branch. Commit every change as
    doup's bot identity, unsigned & with no hooks. Push it with a lease, so a branch someone else changed is never
    overwritten. Then remove the worktree.
  - **Branch deletion**: delete a branch on `origin` with a lease. A branch that changed since doup last looked is kept,
    & `origin`'s default branch is never deleted.
  - **Update branch names**: a stable, always valid branch name for each dependency update,
    `doup/<plugin>/<next|latest>/<dependency>-<hash>`.
  - **Errors**: typed errors for each failure doup acts on, eg: authentication failed, repo not found or stale lease.
    Messages never contain a credential.
- **Plugin names must be unique (changed from the config change)**. That change let a repo config use the same plugin
  more than once without ids, with both plugins sharing a derived name. Update branches would then be told apart by a
  hash of each plugin's `with`. But editing a plugin's `with` (or an env var it references) would then rename all its
  branches & leave the old ones stale. Instead, no two plugins may share a name: repeated plugins must be given distinct
  `id`s, & loading fails otherwise. An update branch is then named from the plugin's name alone.
- Each git operation is traced & logged, as ADR-0011 requires.
- **Out of scope**:
  - Mapping `doup_config`'s repo auth onto `doup_git`'s auth. That happens in the module that runs updates, & the two
    modules never import each other.
  - Opening, updating or closing pull requests. That is the platform plugins' job.
  - Deciding which branches to update, delete or leave alone. That is the `update` command's job.

## Capabilities

### New Capabilities

- `git/repositories`: cloning a remote & discovering a local checkout, checking clone options up front, comparing &
  redacting remote URLs, & git never prompting or picking up a user's own git config that would change what doup does.
- `git/auth`: HTTPS & SSH credentials, how they reach git without touching disk or process arguments, which remotes they
  are sent to, & redaction.
- `git/branch-status`: listing `origin`'s branch tips & default branch, & reporting a branch's own authors & whether it
  is behind, including the isolated, concurrent form.
- `git/worktrees`: checking a branch out in a temporary worktree, committing as the bot identity, pushing with a lease &
  cleaning up.
- `git/branch-deletion`: deleting a remote branch with a lease, & never deleting the default branch.
- `git/update-branches`: how a dependency update's branch is named, & the prefix that marks every branch doup owns.

### Modified Capabilities

- `config/repo-config`: the plugin ids requirement now requires every plugin's name to be unique. The "same plugin may
  be used more than once" requirement now requires an `id` on each repeated plugin, instead of letting them share a
  derived name.

## Impact

- **New modules**: `projects/doup_git` (library) & `projects/doup_git/tests` (integration tests against local `file://`
  & smart HTTP remotes, plus opt-in GitHub tests). Both are registered in `go.work`, so `task lint`, `task tidy` & `task
  test` pick them up.
- **Changed module**: `projects/doup_config`. Its plugin name check, its error type, its unit tests & its README change.
- **New dependencies**: all pure Go & CGO free. `golang.org/x/crypto/ssh` (& `ssh/agent`), `Microsoft/go-winio` for the
  Windows agent pipe, a shell-quoting library, & the OpenTelemetry trace API.
- **Runtime requirement**: `git` 2.31 or newer on `PATH`. For SSH auth, an OpenSSH client is also needed.
- **ADRs**: drive git through its CLI rather than an in-process library, & keep git credentials off disk & out of
  process arguments. See design.md.
