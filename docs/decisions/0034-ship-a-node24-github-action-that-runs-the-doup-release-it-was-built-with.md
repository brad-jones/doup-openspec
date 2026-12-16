---
status: accepted
date: 2026-12-16
decision-makers: Brad Jones
tags:
  - architecture
  - ci
  - release
---

# Ship a node24 GitHub Action that runs the doup release it was built with, after verifying its provenance

## Context and Problem Statement

doup is mostly run as a bot in CI ([ADR-0032](0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)), & the
first CI it targets is GitHub Actions. To run it there today, a workflow must download the right release archive,
extract it & set the `DOUP_BOT_*` env vars that point doup at its repo, authenticate git & offer the token to plugins as
a secret. The Rust version shipped a GitHub Action that did all of that.

Each release's artifacts share one version, set at build time, & no file on master holds it
([ADR-0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)).
This repo pins every action it uses to a commit SHA, with the version in a comment, & expects users to do the same.

How is doup's GitHub Action built, & how does it know which doup to run?

## Decision Drivers

- An action pinned to a release's commit SHA must run that release's doup, just as one used by its tag does.
- The action's logic (env defaults, argument splitting, version & platform handling) should be unit tested.
- The Rust version's action works & is prior art worth porting.
- What runs on a user's runner should be provably what doup's CI built.
- `doup update` runs plugins as Linux containers, which only GitHub's Linux runners can run.

## Considered Options

Form of the action:

- A `node24` action, written in TypeScript & bundled with Bun into one file
- A composite action of bash steps
- A Docker container action

Which doup it runs:

- The version baked into the bundle when it's built, overridable by a `version` input
- The version read from the action's ref (`GITHUB_ACTION_REF`) at runtime
- A version file in the repo

## Decision Outcome

We chose "A `node24` action, written in TypeScript & bundled with Bun into one file" & "The version baked into the
bundle when it's built, overridable by a `version` input".

- **Form.** The action's source, `action.yml` included, is in `projects/doup_action`. Release commits also hold a copy
  of its `action.yml` at the repo's root, so it's used as `uses: brad-jones/doup-openspec@<ref>`. Bun bundles it into a
  single `dist/index.js` holding every dependency, as GitHub runs it with no install step. Its logic is unit tested with
  `bun test`, like the repo's scripts.
- **Version.** The build bakes in the version it's given, the same `VERSION` that the binaries get through `-ldflags`.
  The bundle of a release therefore runs that release's doup, whether the action is used by tag or by SHA. A bundle
  built outside a release has the version `0.0.0-dev`, & then needs the `version` input.
- **Provenance.** Before running a doup it downloaded, the action verifies the archive's build provenance attestation
  against doup's repo with `gh attestation verify`, & fails if it doesn't check out.
- **Runners.** Only Linux runners, on x64 & arm64, are supported, as only they can run doup's Linux containers.

We rejected "A composite action of bash steps". It needs nothing bundled, but bash is hard to unit test, &
`github.action_ref` is empty in a composite action's `run` steps
([actions/runner#2473](https://github.com/actions/runner/issues/2473)).

We rejected "A Docker container action". doup mounts host paths into the plugin containers it starts. From inside the
action's own container, those paths would be the container's, not the host's.

We rejected "The version read from the action's ref at runtime", because a SHA pinned action's ref is the SHA, not a
version. Mapping it back to a tag would take an API call that could fail or be rate limited, & a branch has no version
at all.

We rejected "A version file in the repo", as
[ADR-0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)
does for every other artifact.

### Consequences

- Good, because an action pinned by tag or SHA always runs the doup it was released with.
- Good, because the Rust version's TypeScript & its tests port across almost as they are.
- Good, because a tampered or substituted archive is caught before it runs with the workflow's token.
- Bad, because the bundle must be committed for GitHub to run it, which the release process has to take care of.
- Bad, because verifying needs `gh` & a token that can read github.com's attestations. On a GitHub Enterprise Server
  runner, the step must set a github.com `GH_TOKEN`.
- Neutral, because the action can't run on macOS or Windows runners, which can't run doup's containers anyway.

### Confirmation

The action's unit tests cover the version, platform, environment & argument handling. The release job checks the bundle
in the merged release commit was built with the version being released. The first real use is the later `update.yaml`
workflow that keeps this repo up to date.

## More Information

- This ports the Rust version's [action](https://github.com/brad-jones/doup/tree/master/projects/doup_action). It's
  prior art, not a compatibility target. Its `gitBackend` input isn't ported, as doup only drives the git CLI
  ([ADR-0019](0019-drive-git-through-the-git-cli.md)).
- The action's behavior is specified by the `github-action/install` & `github-action/run` specs.
- Decided while planning the `add-github-action` OpenSpec change.
