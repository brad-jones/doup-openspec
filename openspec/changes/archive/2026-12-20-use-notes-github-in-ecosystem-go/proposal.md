# Proposal

## Why

The notes role
([ADR-0047](../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)) & the
official GitHub notes plugin, `notes-github` (`doup_notes_github`), now exist, but the Go ecosystem plugin
(`doup_ecosystem_go`, "the Go plugin" below) still carries its own copy of the same logic: it reads GitHub releases &
changelogs itself, with its own GitHub client, token handling & tests. ADR-0047 named moving it onto the notes plugin as
the follow-up. Doing so deletes that copy, so GitHub reading lives in one place, & lets one `notes-github` serve every
ecosystem.

## What Changes

- The Go plugin stops reading GitHub. `fetchReleaseNotes` still lists every published version from the current one
  through the target & still gives Go's own release history its notes, but a module version comes back with its
  `pkg.go.dev` link & a null body, which is how an ecosystem says "I have no notes for this".
- The Go plugin implements `resolveSources(dependency, versions)`: for the versions it left without notes it returns
  sources naming `github`, one per repository, directory & tag prefix a version lives under (so a module whose major
  versions moved repository gets several), & a pseudo-version's commit as `ref`. Modules that are not on GitHub, & the
  `go` & `toolchain` dependencies, get no source.
- The Go plugin's image declares its notes plugin: `dev.doup.notes.github`, an image pinned by digest
  ([ADR-0048](../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)). The local
  image build labels it with the local `notes-github` image's ID, & the release builds & pushes `notes-github` first &
  labels `ecosystem-go` with the digest it got.
- The Go plugin no longer reads `github_api_url` or `github_token`. A repo config still gives them to the Go plugin, &
  `notes-github` receives them as the ecosystem's `with`, so nothing changes for a user.
- Out of scope: a Cargo or Bun ecosystem, a plugin for another forge, & changing the notes interface or `notes-github`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ecosystem-go/release-notes`: module notes come from `notes-github` through `resolveSources`, not from the Go plugin.
- `ecosystem-go/config`: the GitHub settings are the notes plugin's, not the Go plugin's.
- `release/artifacts`: an image that declares a dependency is labelled with the digest of the dependency's image of the
  same release.

## Impact

- `projects/doup_ecosystem_go`: `cmd/notes.go` loses the GitHub client, releases & changelog code; `cmd/source.go` loses
  the GitHub token handling; `cmd/config.go` loses two settings; a new `cmd/sources.go` implements `resolveSources`;
  unit & end to end tests, README, Dockerfile & `go.mod` (go-github is dropped).
- `Taskfile.yaml` (the local image build), `scripts/release-artifacts.ts`, `scripts/image-build.ts` &
  `scripts/release.ts` (build order & the label) & their tests, `docs/releasing.md`.
- `doup_notes_github`'s README, which names the Go plugin as the next adopter. Its code, `doup_plugin` & `doup_host` are
  unchanged.
