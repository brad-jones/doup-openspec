---
status: accepted
date: 2026-12-14
decision-makers: Brad Jones
tags:
  - tech-stack
  - git
---

# Drive git through the git CLI

## Context and Problem Statement

doup clones every repo it updates, inspects its branches, commits updates in worktrees, pushes them & deletes branches
it no longer needs. Being a Go program ([ADR-0001](0001-build-the-host-in-go.md)), it can do that in process with a Go
git library, or by running the `git` executable. The Rust version put both behind a `GitBackend` trait (`GitCli` & the
in-process `Grit`), held to the same contract tests. How should this version run git?

## Decision Drivers

- doup must inspect a branch's own commits cheaply, whatever state the clone is in. That relies on `--shallow-exclude`
  fetches & partial clones (`--filter=blob:none`).
- Each update is made in a clean linked worktree, so the clone's own working tree is never touched.
- Pushes & deletions must be leased (`--force-with-lease`), so doup never overwrites someone else's work.
- doup builds with `CGO_ENABLED=0` & cross-compiles for every platform.
- Fewer code paths to test & maintain.

## Considered Options

- Run the `git` executable
- [go-git](https://github.com/go-git/go-git), in process
- Both, behind a strategy, as the Rust version did

## Decision Outcome

Chosen option: "Run the `git` executable", because it is the only option that does everything doup needs. That is the
same reason doup-go's `doup_git` made this choice.

- `git` **2.31 or newer** must be on `PATH` (for `GIT_CONFIG_COUNT`). Without it, every operation fails with a
  git-not-installed error.
- git's exit code is 128 for nearly everything, so failures are classified by reading its stderr. `LC_ALL=C` keeps that
  in English.
- git is isolated from anything on the machine that would change what doup does or block it: it never prompts, & no
  hooks run. Commits are made as doup's own identity & are never signed.
- There is no backend abstraction: `doup_git` exposes functions & methods that run `git`.

### Consequences

- Good, because doup gets git's full, battle-tested feature set & its exact on-disk & wire behavior.
- Good, because the build stays CGO free, as git runs as a separate process.
- Bad, because doup needs `git` installed, & a recent enough one. It must be in any image that runs doup.
- Bad, because classifying failures from stderr text is brittle across git versions. Integration tests against real
  remotes catch regressions.
- Neutral, because each operation pays for starting a process. That is negligible next to network round trips.

### Confirmation

The `doup_git` integration tests run against `file://` & local smart HTTP remotes with the real `git`. `CGO_ENABLED=0 go
build ./...` passes in `projects/doup_git`.

## Pros and Cons of the Options

### Run the `git` executable

- Good, because it supports shallow-exclude fetches, partial clones, linked worktrees & leased pushes.
- Bad, because it is an external runtime dependency.

### go-git, in process

Checked against its `main` & `v6.0.0-beta.2` (Dec 2026).

- Good, because it is pure Go, with no runtime dependency.
- Bad, because its client has no `--shallow-exclude` (deepen-not is only implemented server side), which branch status
  is built on.
- Bad, because it can fetch with `--filter=blob:none` but can't then check out a partial clone, as it can't fetch the
  missing blobs.
- Bad, because linked worktrees are only in v6's experimental `x/plumbing/worktree`.

### Both, behind a strategy

- Good, because a pure Go backend could drop the runtime dependency where it suffices.
- Bad, because go-git can't meet the contract, so the second backend would be partial at best, & twice the code would
  need testing.

## More Information

Recorded while planning the `add-doup-git` OpenSpec change. The rationale & go-git findings come from doup-go's
[`doup_git` README](https://github.com/brad-jones/doup-go/tree/master/projects/doup_git). Accepted once the change was
implemented & verified: `projects/doup_git` runs the `git` executable for every operation, its integration tests pass
against real git over `file://` & local smart HTTP remotes, & it builds with `CGO_ENABLED=0` for every target platform.
Revisit it if go-git gains client side shallow-exclude, partial clone checkout & stable worktrees.

Unlike containers ([ADR-0004](0004-container-runtime-behind-a-strategy.md)), git gets no strategy: no second backend can
do the job.
