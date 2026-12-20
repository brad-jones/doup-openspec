# Proposal

## Why

The notes role
([ADR-0047](../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)) exists, but
nothing implements it, so no ecosystem can hand its missing release notes off. Every ecosystem built across doup's
versions (Cargo, Bun/npm, Go) reads the same thing: a GitHub repository's releases & `CHANGELOG.md`. An official GitHub
notes plugin, `notes-github`, writes that once. It has to serve all three ecosystems' differing needs (tag conventions,
monorepo directories, changelog placement), not just Go's, as the Go ecosystem is only the first to adopt it.

## What Changes

- A new executable project, `doup_notes_github`, built into the official OCI image `notes-github` (short name `github`
  in the `notes` role) & published for `linux/amd64` & `linux/arm64` by the release pipeline, tagged like every official
  image.
- The plugin implements `fetchReleaseNotes(source, versions)` for sources on GitHub or GitHub Enterprise Server: GitHub
  releases first, then the package's changelog, then the repository's, with version-specific URLs & bounded sizes.
- Its **source** is a small documented object, `repository` + optional `directory`, `tagPrefixes` & `ref`, general
  enough for Go's module sub-directories & tag prefixes, Cargo's crate-named tags & repository-root changelogs, & npm's
  `pkg@1.2.3` tags, `repository.directory` & scoped names
  ([ADR-0049](../../../docs/decisions/0049-describe-a-github-notes-source-by-repository-directory-tag-prefixes-and-ref.md)).
- It accepts the settings an ecosystem already shares for GitHub (`github_token`, `github_api_url`) plus
  `github_server_url`, & never fails a call for a missing release or changelog, only for real failures.
- The notes interface's & `resolveSources`' documented examples now show a source this plugin accepts. No behavior of
  the interfaces changes.
- Out of scope: making the Go ecosystem (or any other) depend on it, & moving its GitHub logic over. That is the next
  change.

## Capabilities

### New Capabilities

- `notes-github/source`: what a source is: which members it has, how a repository is written, how tags & directories map
  to versions, & what an unusable source is.
- `notes-github/releases`: how notes are taken from GitHub releases: matching tags to versions, drafts, empty bodies,
  paging, caps & failures.
- `notes-github/changelogs`: how notes are taken from changelog files when there is no release: where they are looked
  for, how a version's section is found, large files & links to the section.
- `notes-github/config`: the settings, GitHub Enterprise Server & invalid config.

### Modified Capabilities

- `release/artifacts`: `notes-github` joins the official images.

## Impact

- New module `projects/doup_notes_github` (registered in `go.work`, with a `tests` module for its end to end tests),
  `Dockerfile`, README, & `build:doup_notes_github` / `:image` tasks, wired into `build` & `build:doup_plugins`.
- `scripts/release-artifacts.ts` (the image list, so the release builds, smoke tests, attests & tags it), the CI/CD
  workflow (image binaries artifact, attestation), `docs/releasing.md`, & the tests of the release scripts.
- `notes.openrpc.yaml` & `ecosystem.openrpc.yaml` examples, & the bindings generated from them.
- Depends on go-github, as
  [ADR-0026](../../../docs/decisions/0026-talk-to-github-through-its-rest-api-with-go-github.md) decided; no new third
  party module.
