## Why

Release notes are only an ecosystem plugin's job (`fetchReleaseNotes`), yet most of the work isn't about the ecosystem:
resolve the dependency to a source repository, then read that forge's releases, tags & changelogs. Every ecosystem built
across the doup versions re-implements it (cargo, bun/npm & now Go, with tag prefixes, large changelogs & rate limits),
each needs its own forge access, & release note quality depends on each ecosystem's author (issue #32). A new kind of
plugin, a **notes** plugin, should own reading release notes from a source, so an ecosystem only says where its
dependencies come from.

## What Changes

- Add a third plugin role, **notes**, described by its own interface document in `doup_plugin`, with Go bindings & SDK
  support (`ServeNotes`, `NotesLogHandler`). A notes plugin exports `fetchReleaseNotes(source, versions)`, which returns
  the notes it finds for those versions of an opaque source, & imports `host.version` & `host.log`. Its container has no
  workspace.
- An ecosystem plugin declares the notes plugins it depends on in its image, as labels `dev.doup.notes.<name>` whose
  value is an image pinned by digest (or a local image ID). The ecosystem's own digest so pins its notes plugins, & the
  lock file is unchanged.
- An ecosystem's `fetchReleaseNotes` may return a note with a null body: the version was published, but the ecosystem
  has no notes for it.
- A new optional ecosystem method, `resolveSources(dependency, versions)`, says where the notes of those versions can be
  found: a list of sources, each naming one of the ecosystem's notes plugins, holding data opaque to the host, &
  covering some of the versions.
- The host fills in the gaps: after an ecosystem's `fetchReleaseNotes`, only for the versions it returned without a
  body, it calls `resolveSources` once, then each source's notes plugin once with that source & its versions, & merges
  the answers into the pull request's notes. The ecosystem never calls a notes plugin itself.
- A notes plugin runs with the same `with`, secrets & network as the ecosystem that depends on it, in a sandbox of its
  own, named `<ecosystem>/<notes>`. It is loaded & started only when first needed, & closed with its ecosystem.
- A version left without notes is still listed in the pull request, saying no release notes were found & linking to the
  ecosystem's URL. Nothing about notes plugins (an unsupported `resolveSources`, a bad label, a notes plugin that fails)
  ever fails a pull request; each is logged as a warning.
- The sandbox runtime can report an image's labels.
- Record the decisions in two ADRs: notes plugins fill in missing release notes through the host, & plugins declare
  their dependencies as image labels pinned by digest.

Out of scope, as a follow-up change: an official GitHub notes plugin (porting the Go ecosystem's GitHub release,
changelog & tag prefix logic), having the Go ecosystem declare it & implement `resolveSources`, & building & releasing
notes plugin images. Also out of scope: overriding or adding notes plugins from the repo config.

## Assumptions

Made without a human in the loop (openspec-factory), for review:

- The role keeps the name the issue's owner suggested, **notes**.
- `resolveSources` takes the versions lacking notes & returns many sources, rather than one source per dependency, as a
  Go module's repository can differ between versions (eg: across major module paths).
- A label's value must be pinned by digest (or a local image ID), rather than a tag or range resolved by `doup lock`, so
  that locking stays one entry per repo config plugin.
- The notes an ecosystem returns with a body always win: a notes plugin is only asked for the versions it left empty.
- A null body is a SHALL for a version without notes, not a MAY, so the Go ecosystem changes its `No release notes
  published` body to null here rather than in the follow-up (a plan review question, answered on autopilot).

## Capabilities

### New Capabilities

- `plugin-interface/notes`: the notes plugin interface: fetching the release notes of some versions of a source.

### Modified Capabilities

- `plugin-interface/shared`: there are three plugin roles, each described by its document.
- `plugin-interface/ecosystem`: notes may have a null body; the optional `resolveSources`; declaring notes plugins as
  image labels.
- `host/plugins`: loading an ecosystem's notes plugins from its image's labels, with the ecosystem's config, secrets &
  network; a notes container has no workspace.
- `core/pull-requests`: release notes are filled in by notes plugins; versions left without notes; notes plugin failures
  never fail a pull request.
- `sandbox/runtime`: a runtime reports an image's labels.
- `ecosystem-go/release-notes`: the Go plugin returns a null body for a version without notes, as the ecosystem
  interface now asks.
- `config/plugin-references`: short names expand for the notes role too (`notes-<name>`), so a label may say
  `github@sha256:…`.

## Impact

- `projects/doup_plugin`: new `notes.openrpc.yaml`, `gen/notes`, `lib.go` re-exports (the types both the ecosystem &
  notes documents declare, eg: `ReleaseNote`, now carry their role), `ServeNotes` & `NotesLogHandler`, README & tests.
- `projects/doup_config`: a notes plugin role for reference parsing & naming.
- `projects/doup_sandbox`: `Runtime.ImageLabels` & the Docker strategy's image inspection.
- `projects/doup_host`: a notes role, `Ecosystem.Notes`, `NotesContainer`, `ResolveSources`, label parsing, its e2e
  fixture & tests.
- `projects/doup_core`: release notes fill-in & merge, the body for versions without notes, fakes & tests.
- `projects/doup_ecosystem_go`: renamed SDK types, a null body where it had no notes (rather than `No release notes
  published`), & a `resolveSources` answering "unsupported"; otherwise the notes it returns don't change.
- `docs/decisions/`: two new ADRs & the index.
