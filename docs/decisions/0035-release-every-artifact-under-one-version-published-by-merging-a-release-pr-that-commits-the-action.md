---
status: accepted
date: 2026-12-16
decision-makers: Brad Jones
tags:
  - architecture
  - ci
  - release
---

# Release every artifact under one version, set at build time & published by merging a release PR that also commits the GitHub Action

## Context and Problem Statement

[ADR-0033](0033-release-every-artifact-under-one-version-published-by-merging-a-release-pr.md) decided that every
artifact of a release shares one version, derived from conventional commits & set at build time. It also decided that a
release PR, whose only change is `CHANGELOG.md`, publishes the artifacts built for it when merged.

doup now also ships a GitHub Action
([ADR-0034](0034-ship-a-node24-github-action-that-runs-the-doup-release-it-was-built-with.md)). GitHub runs an action
from the repo at the ref a workflow names, with no build or install step. So the built bundle must be committed at every
release's tag, & it isn't published anywhere else. This contradicts the release PR committing only the changelog.

How does the release process get a built, versioned action into each release's tag, while keeping ADR-0033's guarantees?

## Decision Drivers

- ADR-0033's drivers still hold: it must be obvious which plugins & proxy go with which `doup`. What's published must be
  what CI built & tested. A release is a reviewable, editable step. Versions follow from the commits, & there are as few
  places as possible for a version to drift.
- The action at a release's tag must run without a build step, & run that release's doup.
- Building the action locally must never change a file tracked by git.
- The Rust version's release process already did this & worked.

## Considered Options

- The release PR also commits the bundle built for it, as the Rust version did
- Commit the bundle on master with every change, & lint that it's up to date
- Publish the action from a separate branch or repository

## Decision Outcome

We chose "The release PR also commits the bundle built for it, as the Rust version did". Everything ADR-0033 decided
still stands, except what the release PR commits & what the release checks:

- **One version.** Every archive & image of a release has its version, & so does the action's bundle. The git tag is
  that version with a `v` prefix. Image tags have no prefix, so version ranges in plugin references
  ([ADR-0017](0017-reference-plugins-by-image-with-ranges-after-at.md)) can match them.
- **From the commits.** `convco version --bump` gives the next version, with the types configured in `.convco`. A
  breaking change bumps the major, or the minor while the major is `0`. A `feat` bumps the minor, & every other type the
  patch, so any change gets released. The release PR's own `release: v<version>` commit bumps nothing & is left out of
  the changelog. With no tags, the first release is `0.1.0`. Going to `1.0.0` is a deliberate breaking commit that also
  sets `treatMajorZeroAsStable: true` in `.convco`.
- **Set at build time.** CI builds every push to master with the next version, passing `VERSION` to the Taskfile build
  tasks. The binaries get it through `-ldflags`, & the action's bundle has it baked in by its bundler. No source file in
  the repo holds the version. Local builds default to `0.0.0-dev`.
- **The action.** Its source `action.yml` lives in `projects/doup_action/`, & holds no version. `task action:build`
  writes the bundle to the git ignored `projects/doup_action/bin/`, so local builds never change a tracked file. The
  `build` job uploads it as a run artifact, like the archives & images. The root `action.yml`, which `uses:
  owner/repo@ref` reads, runs the bundle from `projects/doup_action/dist/index.js`. Both are git ignored, so neither can
  be committed by accident.
- **The release PR.** `release-prepare` keeps one pull request, on the `release/next` branch, proposing the newest
  passing commit on master. It commits the regenerated `CHANGELOG.md`, & the action: `action.yml` copied from its source
  to the root, & the bundle from that commit's run at `projects/doup_action/dist/index.js`, both force-added. So the
  root `action.yml` & the bundle only ever change together. Its description holds the editable release notes, a table of
  the artifacts, & a hidden marker naming the workflow run that built them.
- **Publishing.** When the release PR is merged, CI downloads that run's artifacts & checks they report the PR's
  version. It also checks the merged commit holds the action: the root `action.yml`, the same as its source, & the
  bundle, built with that version. Then it publishes the artifacts: images first, then the tag & GitHub release. Nothing
  is rebuilt.

We rejected "Commit the bundle on master with every change", because generated code would change in every PR that
touches the action. A lint would have to catch a stale bundle, & the bundle couldn't hold the version, as master has no
version.

We rejected "Publish the action from a separate branch or repository", because the action's tag would then not be the
release's tag. Users would pin the action & doup's source to different commits, & keeping both in step is one more thing
that can drift.

### Consequences

- Good, because a `doup` version names exactly one proxy image, one set of official plugins & one action bundle.
- Good, because what is published is what was tested, & the version checks stop a mismatched release before anything is
  published.
- Good, because the action at any release's tag, or the commit it points to, runs with no build step.
- Bad, because the release PR's diff now also holds the action's generated bundle, so it's less easy to review than a
  changelog alone.
- Bad, because once a release PR is merged, master's root holds that release's action until the next release. `@master`
  runs the last release's action, which isn't supported but isn't prevented. Its `action.yml` & bundle always match, as
  they only ever change together.
- Bad, because a change to any module releases every artifact, including ones that didn't change.
- Bad, because a release depends on the artifacts of an earlier run. If they expire before the release PR is merged, the
  release fails, & a new push to master (or rerunning the workflow) must refresh the PR first.
- Neutral, because the tag points at the release PR's merge commit. Its only changes from the built commit are
  `CHANGELOG.md` & the action (the root `action.yml` & the bundle).

### Confirmation

`.github/workflows/ci-cd.yaml` & the `scripts/release*.ts` scripts are the implementation. The release job's version
checks, of the artifacts & of the action's bundle in the merged commit, & the image smoke test that the Linux test legs
& the release job run, are the fitness functions.

## More Information

Supersedes [ADR-0033](0033-release-every-artifact-under-one-version-published-by-merging-a-release-pr.md).

How the release PR's notes & `CHANGELOG.md` entry are written is refined by
[ADR-0066](0066-draft-release-notes-with-communique-on-opencode-in-the-release-pr.md): they are drafted for users, & the
release's entry is inserted into `CHANGELOG.md` rather than the whole file being regenerated.

- The Rust version's [`release-prepare.ts`](https://github.com/brad-jones/doup/blob/master/scripts/release-prepare.ts)
  copied the action's `action.yml` to the root & force-added its bundle to its release PR in the same way. It's prior
  art, not a compatibility target.
- Decided while planning the `add-github-action` OpenSpec change.
