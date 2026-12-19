## Context

Today `doup_core` asks an update's ecosystem for its release notes once per dependency (`releaseNotes.fetch` in
`execute.go`), & renders them into the pull request body (`content.go`). The host only knows a dependency's current &
target versions, never the versions in between, so only the ecosystem can say which versions lack notes. Plugins are OCI
images run by digest ([ADR-0002](../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md),
[ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)), each role described by an
extended OpenRPC document in `doup_plugin`
([ADR-0024](../../../docs/decisions/0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md)), each
plugin in its own sandbox & proxy session
([ADR-0005](../../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md),
[ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md)), configured by env vars
([ADR-0025](../../../docs/decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)). The host
checks every answer against its role's document (`calls.go`, `host.go`'s `loadMethods`). The issue's owner settled the
shape in a comment on issue #32: a new notes role, declared as a dependency of an ecosystem, called by the host only for
versions the ecosystem has no notes for, through an optional ecosystem method that ties an opaque source to a notes
plugin, with the ecosystem's secrets & `with`.

## Goals / Non-Goals

**Goals:** the notes role, its document & SDK; the ecosystem contract to hand off missing notes; the host loading notes
plugins from an ecosystem's image; the core filling notes in & rendering what is still missing; tests at each layer.

**Non-Goals:** any real notes plugin, or the Go ecosystem using one (follow-up change; here it only returns a null body
where it returned `No release notes published`, as the interface now asks); exercising the notes interface's own
scenarios (rate limit, unusable source) & real `resolveSources` scenarios against a real plugin, which the follow-up
change's plugins do (here they are covered by the fixture & fakes); building or releasing notes images; letting the repo
config add, replace or configure notes plugins; caching notes across runs.

## Decisions

### D1: Notes plugins fill in missing notes, through the host

Recorded in [ADR-0047](../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md): a
third plugin role; the ecosystem keeps `fetchReleaseNotes` & marks versions without notes with a null body; the host
then calls the optional `resolveSources` with only those versions, & each source's notes plugin once; the ecosystem's
notes with a body always win; the ecosystem never calls a notes plugin. Alternatives it rejects: a `fetchReleaseNotes`
on the platform interface (the issue's first idea, rejected by its owner), the ecosystem calling notes plugins through
the host, the host or notes plugin enumerating versions, & one source per dependency.

### D2: Dependencies are image labels pinned by digest

Recorded in [ADR-0048](../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md):
`dev.doup.notes.<name>=<image>@<digest>` (or a local image ID, for plugins built & tried locally), read from the
ecosystem's image by the host. The ecosystem's digest so pins its notes plugins: `doup.lock` & the pull request
fingerprint need no change, as a different notes plugin means a different ecosystem digest.

### D3: The documents

- **`notes.openrpc.yaml`** (new, in `doup_plugin`), same `protocol`, error kinds & codes, `host.version` & `host.log` as
  the others, & no `host.run`. It exports `fetchReleaseNotes` with params `source` (a free-form `object`, mapped to
  `map[string]any`, ADR-0022) & `versions` (`string[]`, `minItems: 1`), returning `ReleaseNote[]` with `version`, `url`
  & `body` all required strings. A blank body isn't rejected by the schema (which would fail the whole call), but the
  host treats it as no note for that version (D6).
- **`ecosystem.openrpc.yaml`**: `ReleaseNote.body` becomes `[string, "null"]` (Go `*string`). A new optional export
  `resolveSources` takes `dependency` & `versions` (`string[]`, `minItems: 1`) & returns `ReleaseSource[]`, each with
  `notes` (`pattern: ^[a-z][a-z0-9-]*$`), `source` (free-form `object`) & `versions` (`string[]`, `minItems: 1`). The
  image label is documented in the document's description, as config env vars are.
- **`lib.go`** follows ADR-0024's rule: `ReleaseNote` & `FetchReleaseNotesParams` are now declared by two documents, so
  they become `EcosystemReleaseNote`, `NotesReleaseNote`, `EcosystemFetchReleaseNotesParams` &
  `NotesFetchReleaseNotesParams`. `ReleaseSource` & `ResolveSourcesParams` keep their names. New entry points:
  `NotesExports`, `NotesImports`, `NotesExportsClient`, `NewNotesComponent`, `NewNotesPeer`, `NotesDocumentJSON`,
  `ServeNotes` & `NotesLogHandler`, & the `NotesPluginErrorData` & `NotesHostLog…` types & levels. `task
  generate:doup_plugin` regenerates `gen/notes` (its `sources:` gain the new document).

### D4: The runtime reads labels

`doup_sandbox`'s `Runtime.ImageLabels(ctx, image) (map[string]string, error)` ensures the image like a container start
(so pulls are shared & local IDs never pulled) & then asks the strategy. The strategy interface gains `imageLabels(ctx,
image)`, which Docker answers from `ImageInspect`'s config labels (an empty map without any). Reading labels from the
registry with `doup_registry` instead was rejected: it needs registry credentials a second way, & can't see local
images.

### D5: The host loads notes plugins lazily, per ecosystem

- `host.go` gains `roleNotes`, whose document `loadMethods` loads, & `container.go` serves it like a platform: no
  workspace, a notes peer whose imports are `host.version` & `host.log`.
- `Ecosystem.Notes(ctx, name) (*NotesContainer, error)`: the first call reads the ecosystem image's labels once (via
  `Runtime.ImageLabels` on `spec.Image`) & keeps them. Each name is loaded & started once, guarded per name so
  concurrent callers share one load. The label read & each load run detached from their callers' contexts
  (`context.WithoutCancel`, bounded by the ecosystem being closed), like the runtime's shared pulls: a caller whose
  context ends stops waiting & gets its context's error, while the work carries on for the others. Its result, a
  container or a failure, is kept for the ecosystem's lifetime (one repo's run) & returned to every later call. Plan
  review round 1 asked for failures to be retried; round 3 pointed out that `fetch` runs once per dependency, so an
  image that can't be pulled would be pulled again for every dependency with gaps, while a crashed container isn't
  restarted either. Keeping the failure is consistent with crashes & costs no further pull, & the next run retries
  anyway. The kept error is still logged once per dependency it leaves without notes, as that says which dependencies
  lost notes. For unit tests, `Ecosystem` reads labels & loads a notes plugin through two unexported func fields
  (defaulting to `Runtime.ImageLabels` & `h.load` + start), which `src/` tests replace, as `pluginNetwork.runSandbox` is
  replaced today. The notes plugin's `PluginSpec` is `{Name: "<ecosystem>/<name>", Image, Digest, With: eco.With,
  Network: eco.Network}`, loaded with `h.load(ctx, spec, roleNotes)` so it gets its own sandbox & session, then started
  without a workspace. `Ecosystem.Close` closes its notes plugins first, & a `Notes` call once `Close` has started fails
  with `ErrClosed` & leaves nothing loaded. `Close` cancels the context of loads still in flight, waits for them, &
  closes any notes plugin one of them produced anyway. A notes container that crashes is not restarted: later calls to
  it in the run fail with its "crashed" error, which only leaves those versions without notes, as with the read-only
  ecosystem container.
- A label value is valid when it is a local image ID (`doupsandbox.IsLocalImageID`) or parses with doup_config's
  `ParsePluginRef` in a new `RoleNotes` as an image with a digest; the image run is `<repository>@<digest>`. The new
  role makes a short name expand to `ghcr.io/brad-jones/doup-openspec/notes-<name>`, & `PluginRef.Name` strip `notes-`
  like the other roles. Ranges & tags without a digest are rejected rather than locked (ADR-0048). A local image ID runs
  as is, never pulled, even without the unlocked local images opt-in: that opt-in is about running a mutable tag
  unlocked, & an ID is a content digest the locked ecosystem image itself pins. Errors are
  `*UnknownNotesPluginError{Ecosystem, Name}` & `*InvalidNotesPluginError{Ecosystem, Label, Value, Reason}`.
- `EcosystemContainer.ResolveSources(ctx, dep, versions)` & `NotesContainer.FetchReleaseNotes(ctx, source, versions)`
  are plain calls, checked against the documents as every call is. `ResolveSources` maps "method not found" to
  unsupported like `InspectBranches` does.

### D6: The core fills in, merges & renders

- `doup_core`'s `Ecosystem` interface gains `Notes(ctx, name) (NotesContainer, error)`, & `EcosystemContainer` gains
  `ResolveSources`. `NotesContainer` has `FetchReleaseNotes`. `hostLoader` adapts the host's types. The test fakes
  implement them.
- `releaseNotes.fetch`, still once per dependency, after the ecosystem's notes: collects the versions whose body is null
  or blank in the order given; if any, calls `ResolveSources` (in a `pluginCalls` slot); keeps each source's versions
  that were asked for & not yet covered, & skips a source left with none (its plugin is neither loaded nor called);
  then, concurrently, per source: `Notes(name)` & `FetchReleaseNotes` (in a `pluginCalls` slot); keeps the first note
  per covered version whose body isn't blank; & replaces the matching empty notes' URL & body. An unsupported
  `ResolveSources` is logged at debug; every other failure (resolve, unknown or invalid notes plugin, load, start, call)
  is logged as a warning naming the plugin & the dependency, & only affects the versions concerned. Each call takes its
  own `pluginCalls` slot only after the previous one is released, never nested in the ecosystem's fetch slot, so
  `plugin_calls: 1` can't deadlock.
- `content.go`'s note section renders a null or blank body as `_No release notes were found for this version._`, still
  headed by its version & linking to its URL, & sized by the existing 60,000 byte budget like any other note.

### D7: Tests

- `doup_plugin/tests`: the three documents share error kinds, codes, `host.version` & `host.log`, & pass params by name;
  the notes document imports no `host.run`; examples match schemas & round trip over `net.Pipe` for the new methods;
  bindings freshness covers `gen/notes`.
- `doup_sandbox`: the fake strategy unit test for `ImageLabels` (pull shared, local IDs not pulled), & a Docker test
  building a labelled image (where the package's Docker tests live).
- `doup_host`: unit tests for label parsing & errors; the e2e fixture gains a `notes` role & a second ecosystem image
  built with `--label dev.doup.notes.fixture=<the notes fixture's local image ID>`, testing a filled-in call, config &
  network shared with the ecosystem, the `<ecosystem>/<name>` name, a single container for concurrent requests, an
  unknown name, & closing.
- `doup_core/tests`: fakes for notes plugins; scenarios of `core/pull-requests` (gap filled, nothing missing,
  unsupported, notes plugin fails, unknown notes plugin, versions not asked for, two sources, rendered without notes,
  filled in once).

## Risks / Trade-offs

- [A notes plugin is given the ecosystem's secrets] → it is the ecosystem author's choice, pinned by digest inside the
  ecosystem image the user locked, so it is trusted exactly as much as the ecosystem. With the proxy on it only sees
  placeholders, in its own sandbox & session, with the ecosystem's network rules; with the proxy off (direct sandboxes,
  ADR-0025) it gets the real values, as the ecosystem does. ADR-0005's "one plugin never sees another's secrets" still
  holds between the repo config's plugins: a notes plugin only ever gets its own ecosystem's.
- [An ecosystem returning a blank, rather than null, body for a version without notes] → the host treats blank as null
  (D6). Verification suggested the Go plugin return null for a GitHub release with an empty body; it already does, as
  `listNotes` skips such releases before they become notes, so the version falls through to the changelogs & then to a
  null body. Nothing changed for it.
- [Updating a notes plugin needs a new ecosystem image] → intended, it keeps the lock & fingerprint unchanged
  (ADR-0048); official images release together (ADR-0035).
- [An opaque source means no shared contract between ecosystems & notes plugins] → the ecosystem picks the notes plugin
  by digest, so it always knows the exact plugin it produces a source for; each notes plugin documents its source.
- [More plugin calls & containers per run] → only for dependencies whose ecosystem left gaps, loaded on first use, &
  bounded by `concurrency.plugin_calls`.
- [A label pointing at a local image ID in a published image] → it is a content digest, so it can only ever run that
  exact image, & fails as a pull error elsewhere, which is only logged.

## Migration Plan

Revert the change. Nothing persisted (lock file, config, fingerprints) changes shape.
