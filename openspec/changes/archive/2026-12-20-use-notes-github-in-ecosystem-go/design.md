## Context

The notes role is in place
([ADR-0047](../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md),
[ADR-0048](../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)) & so is the
official plugin for it, `notes-github`, whose source
([ADR-0049](../../../docs/decisions/0049-describe-a-github-notes-source-by-repository-directory-tag-prefixes-and-ref.md))
was shaped from the Go plugin's own GitHub code, which this change deletes. Today `cmd/notes.go` of `doup_ecosystem_go`
(the Go plugin) lists the module's published versions, then for each one reads GitHub for a release, then a changelog at
the tag, using a repository found from the module path or the module source's `.info` origin & a tag of
`<dir>/<version>`. The host already calls `resolveSources` for versions an ecosystem returned without a body, which the
Go plugin answers `Unsupported`.

## Goals / Non-Goals

**Goals:** the Go plugin has no GitHub code; its sources hold exactly what its GitHub code used (repository, directory
as tag prefix, a pseudo-version's commit as ref); its image declares & is built with the notes plugin; every official
build path (local, smoke test, release) produces a labelled image.

**Non-Goals:** other ecosystems, other forges, changes to `notes-github` or the interfaces, notes for the `go` &
`toolchain` dependencies (they keep Go's own release history).

## Decisions

### D1: `fetchReleaseNotes` keeps listing, `resolveSources` finds the source

`fetchReleaseNotes` keeps its version listing & the module-path chain across majors, & returns `{version, pkg.go.dev
URL, null body}` for every module version, per ADR-0047 ("the ecosystem says which versions it has no notes for, with a
null body"). It no longer needs the module's origin, so it only asks the module source for each path's version list
(`@v/list`, or `@latest` for an untagged module) & never GitHub. `resolveSources` is new: for each requested version it
finds the module path that version belongs to (the first path in the major chain whose `module.Check` accepts it), reads
that path's origin as the old code did (GitHub module path, `golang.org/x` → `golang/<name>`, else the module source's
`.info`), & builds a source. Versions with the same source are grouped, keeping the order they were given in. A module
off GitHub contributes no source.

A failed origin lookup fails the whole call rather than skipping that version: it is a failure of the module source,
which the Go plugin reports as `Http` as it does everywhere else, & the host already turns any `resolveSources` failure
into a logged warning & a pull request without notes (ADR-0047), so a partial answer would only hide a flaky source.

Rejected: returning `Unsupported` for non GitHub modules (a source-less answer is the documented way to say "I don't
know").

### D2: The source's members

`repository` is `owner/name`, not a URL, as the old code queried the configured GitHub for it & `notes-github` reads
that shorthand against the configured GitHub too, so GitHub Enterprise Server behaves as it did. `directory` is the
module's directory in the repository (omitted for the root), & `tagPrefixes` is `[directory]` or `[""]`, which
`notes-github` matches as `<directory>/<version>` or the bare version, as the old `path.Join(dir, version)` did. `ref`
is a pseudo-version's commit, & such a version is a source of its own. `+incompatible` is left on the version as given:
`notes-github` ignores build metadata.

### D3: The GitHub settings leave the Go plugin

`GITHUB_API_URL` & `GITHUB_TOKEN` were only used for notes, so the Go plugin stops reading, validating & redacting them,
which also drops go-github from its module. A repo config is unchanged: the notes plugin runs with its ecosystem's
`with`, so `github_token: ${secret:github_token}` reaches it, & the invalid-config check moves to it. The cost: a bad
token no longer fails the Go plugin's other calls, only notes, which never fail a pull request. Shared settings it
doesn't recognise are ignored, as the config spec already says.

### D4: Declaring the dependency

The Go plugin's `Dockerfile` takes the label's value as a build argument (`NOTES_GITHUB`) & writes `LABEL
dev.doup.notes.github`, as ADR-0048 decided (`github@sha256:<digest>`, or a local image ID). No default: a build without
it must fail rather than ship an image that names no notes plugin.

- **Local** (`task build:doup_ecosystem_go:image`): depends on `build:doup_notes_github:image` & passes `docker image
  inspect --format {{.Id}}` of its `:<VERSION>` image (`VERSION`, `0.0.0-dev` by default, is the Taskfile variable both
  image tasks already tag with). An image ID is a content digest which is never pulled, so the local run uses the local
  image, as the plugins' integration tests do.
- **Release**: `scripts/release-artifacts.ts` gives each image a list of the images it depends on (build argument, short
  name, image), & the list is ordered so `notes-github` precedes `ecosystem-go`. `publishImages` pushes in that order,
  keeps each digest, & hands `pushImage` the build arguments `{ NOTES_GITHUB: "github@sha256:<digest>" }`. The short
  name `github` expands to the official `notes-github` image, the one just pushed. `smokeImages` builds with a
  placeholder digest, since it only checks the image starts & the dependency isn't pushed until publishing. The build
  argument is the one input the Dockerfile has, so all three paths pass the same thing. CI needs nothing beyond that:
  the workflow only uploads binaries & attests the digests `release:images` prints, & `notes-github` is already among
  them.

Rejected: resolving the label at runtime or from a tag (ADR-0048 already rejected both); a `--label` flag with no
Dockerfile argument (a hand built image would silently lack it, which the required argument catches).

### D5: Tests

The Go plugin's end to end tests (`tests/e2e`, which drive the built binary against a fake module source) replace the
GitHub fakes: `fetchReleaseNotes` is checked to return null bodies & make no GitHub request, `resolveSources` for each
scenario, & `TestImage` also reads the label of the built image. The GitHub behavior has its tests in
`doup_notes_github`, unchanged. `doup_host`'s notes tests already cover the host side.

## Risks / Trade-offs

- A module on GitHub whose notes plugin fails to start (a bad label, a missing image) loses its notes silently apart
  from a log line, as ADR-0047 decided. Mitigated by the image test reading the label & the release's order.
- The release now has an ordering between images; a future ecosystem declaring the same plugin reuses it.
- `repository` as `owner/name` ties a Go module hosted on github.com to the configured GitHub, as before. A GHES with no
  github.com access fails on public modules exactly as it did.

## Migration Plan

Revert the change: the Go plugin reads GitHub itself again, & the image label is ignored by the host.
