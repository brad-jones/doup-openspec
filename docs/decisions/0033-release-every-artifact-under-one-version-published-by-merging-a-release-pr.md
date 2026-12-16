---
status: superseded by ADR-0035
date: 2026-12-16
decision-makers: Brad Jones
tags:
  - architecture
  - ci
  - release
---

# Release every artifact under one version, set at build time & published by merging a release PR

## Context and Problem Statement

doup is a monorepo of Go modules that ships several artifacts: the `doup` & `doup_bindgen` binaries for six platforms, &
the proxy & official plugin images. These are tightly coupled. Each `doup` runs the proxy image tagged with its own
version (see the `host/proxy` spec), & the official plugins are built from the same `doup_plugin` interfaces
([ADR-0024](0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md)).

The Rust version of doup released through a release-please like flow. Every push to master proposed the next release as
a pull request, & merging it published the artifacts built for that pull request. It kept the version in each crate's
`Cargo.toml` & in the WIT contract, & the release PR bumped them. In Go, a binary's version is set when it's linked
(`-ldflags -X main.version=...`), & no manifest needs to hold it.

How are doup's artifacts versioned, & how does a release happen?

## Decision Drivers

- It must be obvious which plugins & proxy go with which `doup`.
- What is published must be exactly what CI built & tested, never a rebuild.
- A release should be a reviewable, editable step: a person decides when to release & can edit the notes.
- Versions should follow from the commits, which already follow Conventional Commits (`task lint` runs `convco check`).
- There should be as few places as possible for a version to drift out of sync.

## Considered Options

Versioning:

- One version for every artifact, derived from conventional commits & set at build time
- One version for every artifact, stored in files that the release PR bumps, as the Rust version did
- A version per module or artifact

Releasing:

- A release PR whose merge publishes the artifacts built for it
- A release PR whose merge triggers a fresh build that is then published

## Decision Outcome

We chose "One version for every artifact, derived from conventional commits & set at build time" & "A release PR whose
merge publishes the artifacts built for it".

- **One version.** Every archive & image of a release has its version. The git tag is that version with a `v` prefix.
  Image tags have no prefix, so version ranges in plugin references
  ([ADR-0017](0017-reference-plugins-by-image-with-ranges-after-at.md)) can match them.
- **From the commits.** `convco version --bump` gives the next version, with the types configured in `.convco`. A
  breaking change bumps the major, or the minor while the major is `0`. A `feat` bumps the minor, & every other type the
  patch, so any change gets released. The release PR's own `release: v<version>` commit bumps nothing & is left out of
  the changelog. With no tags, the first release is `0.1.0`. Going to `1.0.0` is a deliberate breaking commit that also
  sets `treatMajorZeroAsStable: true` in `.convco`.
- **Set at build time.** CI builds every push to master with the next version, passing `VERSION` to the Taskfile build
  tasks, which pass it to `-ldflags`. No file in the repo holds the version. Local builds default to `0.0.0-dev`.
- **The release PR.** `release-prepare` keeps one pull request, on the `release/next` branch, proposing the newest
  passing commit on master. It commits only the regenerated `CHANGELOG.md`. Its description holds the editable release
  notes, a table of the artifacts, & a hidden marker naming the workflow run that built them.
- **Publishing.** When the release PR is merged, CI downloads that run's artifacts, checks they report the PR's version,
  & publishes them: images first, then the tag & GitHub release. Nothing is rebuilt.

We rejected "Stored in files that the release PR bumps", because Go doesn't need it. It would add a file to keep in sync
& a bump step, & catch nothing that the version check before publishing doesn't.

We rejected "A version per module or artifact", because the artifacts are coupled. A `doup` runs the proxy of its own
version, & with independent versions users would need a compatibility matrix.

We rejected "A fresh build on merge", because the published bytes would not be the ones the test matrix tested.

### Consequences

- Good, because a `doup` version names exactly one proxy image & one set of official plugins.
- Good, because the release PR's diff is just the changelog, so it's easy to review & never conflicts.
- Good, because what is published is what was tested, & the version check stops a mismatched release before anything is
  published.
- Bad, because a change to any module releases every artifact, including ones that didn't change.
- Bad, because a release depends on the artifacts of an earlier run. If they expire before the release PR is merged, the
  release fails, & a new push to master (or rerunning the workflow) must refresh the PR first.
- Neutral, because the tag points at the release PR's merge commit, whose only change from the built commit is
  `CHANGELOG.md`.

### Confirmation

`.github/workflows/ci-cd.yaml` & the `scripts/release*.ts` scripts are the implementation. The release job's version
check, & the image smoke test that the Linux test legs & the release job run, are the fitness functions.

## More Information

This ports the Rust version's
[`ci-cd.yaml`](https://github.com/brad-jones/doup/blob/master/.github/workflows/ci-cd.yaml) & its release scripts. They
are prior art, not a compatibility target.

Accepted on 2026-12-16, once `add-release-pipeline` released `v0.1.1` this way & a released `doup` ran its published
images against this repo. `v0.1.0` was published the same way but its images couldn't start: `actions/download-artifact`
drops the execute bit, & nothing ran the images built from the uploaded binaries, as the integration tests build theirs
from source. So the Dockerfiles now set the mode themselves, & each image is smoke tested from the uploaded binaries
before it can be released. The archives' provenance is attested by the build job, which built them, & the images' by the
release job, which builds them.

Superseded by
[ADR-0035](0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md),
as the release PR now also commits the GitHub Action's bundle.
