## Context

The notes role is in place
([ADR-0047](../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md),
[ADR-0048](../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)): the interface
is `notes.openrpc.yaml` in `doup_plugin` with `ServeNotes` & `NotesLogHandler`, the `notes` role's short name `github`
already expands to `ghcr.io/brad-jones/doup-openspec/notes-github` in `doup_config`, & the host runs a notes plugin with
its ecosystem's `with`, secrets & network, so the plugin is configured by env vars with no workspace. What is missing is
a plugin. The Go ecosystem plugin's (`doup_ecosystem_go`, "the Go plugin" below) `cmd/notes.go` holds the only Go
implementation of the logic (releases, then changelogs, tag prefixes, large changelogs, caps); the Cargo
(`brad-jones/doup`, `release_notes.rs`) & Bun (`brad-jones/doup-bun`, `release-notes.ts`) prototypes hold the others.
See proposal.md - Why.

The three differ in ways a plugin that only served Go would get wrong (the source of ADR-0049's context): Go matches
`<dir>/<version>` & never a bare tag for a submodule, & reads a changelog at a tag; Cargo & npm accept `v1.2.3`,
`name-1.2.3`, `name@1.2.3` & `name/1.2.3`, prefer a name tag to a bare one, parse repository URLs in many forms, read
changelogs at the default branch, & npm adds a package `directory`. The existing interface already allows all of it: a
source is an opaque object per plugin, versions are returned exactly as given, & `resolveSources` returns several
sources, each for some versions.

## Goals / Non-Goals

**Goals:** one `notes-github` plugin (executable project, image, release pipeline) whose source serves Go, Cargo & npm;
the logic of the Go plugin's GitHub notes ported, generalised & bounded; tests of every spec scenario; the interface
documents' examples brought in line.

**Non-Goals:** the Go (or Cargo or Bun) ecosystem declaring or using it, & removing the Go plugin's GitHub logic (next
change); a GitLab or other forge plugin; caching across runs; fetching notes from `pkg.go.dev`, registries or any
non-GitHub site; rendering Markdown.

## Decisions

### D1: The source

Recorded in
[ADR-0049](../../../docs/decisions/0049-describe-a-github-notes-source-by-repository-directory-tag-prefixes-and-ref.md):
`repository`, `directory`, ordered `tagPrefixes` & `ref`, & the one tag rule `<prefix><sep>[v]<version>`. Checked
against each ecosystem's prototype: Cargo `["crate", ""]` with `repository` from crates.io; npm `["@scope/pkg", "pkg",
""]` with `repository` & `directory` from `package.json`; Go `[dir]` or `[""]`, one source per repository of a module
whose major versions move, & `ref` a pseudo-version's commit. No change to the interface documents' types was needed: a
source is already an `object`, a version already a string, & the plural `resolveSources` already lets a Go module return
one source per repository.

### D2: One project, one module

`projects/doup_notes_github` is an executable only (no `lib.go` or `src/`: nothing imports it), laid out as
`doup_platform_github` & `doup_ecosystem_go` are: `cmd/*.go` as `package main` split by concern (`main.go`, `config.go`,
`source.go`, `tags.go`, `releases.go`, `changelog.go`), unit tests beside them, a `Dockerfile` copying the one static
binary into `FROM scratch` as an unprivileged user, a README, & a `tests` module whose `e2e` package builds the binary &
drives it over the notes interface against a local fake GitHub. It is registered in `go.work` (with `tests`) & built by
`build:doup_notes_github` for `linux-amd64` & `linux-arm64`, the image's platforms, like the other plugins.

### D3: How GitHub is read

Through go-github, as [ADR-0026](../../../docs/decisions/0026-talk-to-github-through-its-rest-api-with-go-github.md)
decided, with the Go plugin's client set-up: the API base from `github_api_url`, the token only on requests to it,
redirects, for releases & changelogs alike, followed only within the API's own origin, so that a renamed repository's
301 works but a redirect to another origin, which must not carry the token, fails with `Http`. Releases come from
`ListReleases` (newest first, 100 per page); a changelog from the contents API requested with the raw media type
(`application/vnd.github.raw+json`), always, rather than the Go plugin's inline JSON first & raw only above 1 MB, so
there is one code path & it serves any size the API serves. The body read is capped at 16 MiB. Requests go one at a
time: a source needs a few, & this keeps rate-limit use low & the plugin simple. The server URL for links is
`github_server_url`, else derived from the API URL (`api.<host>` or `<origin>/api/v3`), else `https://github.com`; a
`ghe.com` data residency host needs `github_server_url` only if its API host doesn't follow the `api.` rule.

### D4: Matching & sections are ported, & generalised once

- Versions are normalised to `major.minor.patch[-pre]` (no `v`, no build metadata) by a strict regular expression, not
  `golang.org/x/mod/semver`, which accepts `v1.2` & would let a heading word like `1.2` match. The same normalisation is
  applied to tag remainders & heading words, so one comparison serves all three.
- The tag rule is Cargo's, npm's & Go's together: a prefix is compared as lowercase with `_` read as `-`; the separator
  set is the union of what Cargo & npm accept (`@`, `-`, `_`, `/`) plus `/` for Go's directories, which cannot clash,
  since a prefix is always followed by exactly one separator.
- A heading's version is its first word that normalises to a version, after dropping ``name@`` & surrounding
  ```[]()*\``, which covers Keep a Changelog, changesets (```## 1.2.3``), conventional-changelog (``## [1.2.3](url)
  (date)``, with the link target dropped as the Go plugin does for the anchor) & ``## pkg@1.2.3`.
- Section end, fenced code skipping & anchor slugs are the Go plugin's & Cargo's, which agree. Only ATX headings (`##
  Title`) start sections, as in all three prototypes: a setext heading (`Title` over `=====`) doesn't, & a changelog
  written only with them yields no note.
- Truncation is the Go plugin's: 16 KiB, cut at a line break, with a link. It applies to releases & changelogs (Cargo &
  npm had no cap), as an unbounded body would exceed what a pull request body can hold.

### D5: Bounded work

Releases are read until every version has one or 1000 releases (10 pages) have been, as npm's prototype bounded paging
(5 pages) & Go's didn't. Changelogs: at most two files, 16 MiB each, only while a version lacks a note. A version found
in neither is left out. This costs a missed old release in a very large repository, which falls back to its changelog, &
the tie between releases of different prefixes is only broken among those read, so a better matching release on a page
never reached doesn't win.

### D6: The Go plugin's behaviors that are deliberately not ported

The Go plugin returns an entry for every version with a `pkg.go.dev` URL when nothing is found. A notes plugin leaves
such a version out, as the notes spec says: the ecosystem knows its own fallback URL & the host lists the version as
without notes. It also reads a changelog at each version's tag; see ADR-0049 for why the default branch is used, &
`ref`.

## Risks / Trade-offs

- [A changelog read at the default branch may lack an old section] → only the changelog fallback is affected, releases
  are preferred, & a source may carry `ref`. Recorded in ADR-0049.
- [An ecosystem gives a source this plugin rejects] → `InvalidInput` names the member, & the host logs it & lists the
  version as without notes
  ([ADR-0047](../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)), so a wrong
  source never fails a pull request.
- [One plugin serving three ecosystems' conventions is more lenient than Go's, which required a heading's first word to
  be the version] → the first version-like word of a heading is used instead, which only differs for a heading naming
  two versions, where the first is the heading's own.
- [The release pipeline runs the plugin's image in `smoke-images` with stdin closed] → the plugin exits 0 on a closed
  stdin like every other plugin, as the SDK serves it.
- [A new package is private on first push] → the manual step in `docs/releasing.md` already covers it; it's listed
  there.

## Migration Plan

Roll back by reverting the change: the image is only published by the next release, & nothing yet depends on it.
