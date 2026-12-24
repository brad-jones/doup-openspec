---
status: accepted
date: 2026-12-24
decision-makers: Brad Jones
tags:
  - ci
  - release
  - ai
---

# Use the release notes as the release's CHANGELOG.md entry

## Context and Problem Statement

[ADR-0066](0066-draft-release-notes-with-communique-on-opencode-in-the-release-pr.md) had one communique run draft two
texts: the notes of the GitHub release (`release_body`) & a shorter `CHANGELOG.md` entry (`changelog`), held to the Keep
a Changelog categories. In `v0.1.9`, the first release drafted that way, the entry lost the summary, the examples & what
each change means to users, so `CHANGELOG.md` told less than the release page. What should `CHANGELOG.md` hold?

## Considered Options

- The release notes themselves, under the version's heading
- communique's shorter `changelog` entry, as ADR-0066 decided

## Decision Outcome

We chose "The release notes themselves, under the version's heading", because a reader of `CHANGELOG.md` should get what
a reader of the release page gets, & there is then only one text to review.

The entry is the drafted `release_body`, its `Full Changelog` link included, with its headings moved one level down so
they sit under the version's `##` heading. It may hold whatever the notes may: a summary, highlights, `Breaking Changes`
& `New Contributors` besides the Keep a Changelog categories. communique's `changelog` field is ignored.

The release PR's description is where the notes are edited. When it is, a workflow of its own rewrites the entry from it
& commits that to the release branch, through GitHub's API, checking out only the default branch. The entry keeps its
heading, so its date stays.

### Consequences

- Good, because `CHANGELOG.md` & the GitHub release say the same thing.
- Good, because the prompt no longer describes two texts & the checks on the draft are fewer.
- Bad, because `CHANGELOG.md` grows faster & has sections Keep a Changelog doesn't name.
- Good, because a hand edit of the description reaches both, so it is made once.
- Bad, because the entry can no longer be edited in the file alone: the next edit of the description overwrites it.
- Bad, because the sync takes a minute or so, so a release PR merged before its commit lands keeps the older entry.
- Bad, because the sync's commit, like any push, turns the release PR's auto-merge off.

### Confirmation

`scripts/release-notes.ts`, `scripts/release-prepare.ts`, `scripts/release-changelog.ts` & their tests implement it,
with `.github/workflows/release-changelog.yaml`: the tests compare the entry with the notes the GitHub release gets.

## More Information

Refines one detail of [ADR-0066](0066-draft-release-notes-with-communique-on-opencode-in-the-release-pr.md), the content
of the `CHANGELOG.md` entry. The rest of ADR-0066 stands.
