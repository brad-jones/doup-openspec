# Tasks

## 1. Plugin interfaces (`doup_plugin`, `doup_config`)

- [x] 1.1 Add `RoleNotes` (`notes`) to doup_config's `PluginRole`: `ParsePluginRef` accepts it, a short name expands to
      `ghcr.io/brad-jones/doup-openspec/notes-<name>` & `PluginRef.Name` strips `notes-` (design D5). Re-export it from
      `lib.go`, cover it in `src/plugin_ref_test.go` (short name with digest, name derivation) & document it in the
      module's README. Verify `pixi run -- go test ./projects/doup_config/...`.
- [x] 1.2 Edit `projects/doup_plugin/ecosystem.openrpc.yaml` per design D3: `ReleaseNote.body` nullable, the optional
      `resolveSources` export with `ReleaseSource`, an example for it & for a note without a body, & the
      `dev.doup.notes.<name>` label in the document's description.
- [x] 1.3 Write `projects/doup_plugin/notes.openrpc.yaml` per design D3 (same protocol, error kinds & codes,
      `host.version` & `host.log`, no `host.run`), with an example. Add it to `generate:doup_plugin`'s `sources:` & its
      `for:` list in `Taskfile.yaml`, & run `pixi run -- task generate:doup_plugin`. Verify `gen/notes` exists & `git
      status` shows only the expected `gen/` changes.
- [x] 1.4 Re-export the notes bindings from `lib.go` & rename the types both the ecosystem & notes documents declare
      (`EcosystemReleaseNote`, `NotesReleaseNote`, `EcosystemFetchReleaseNotesParams`, `NotesFetchReleaseNotesParams`)
      per ADR-0024's rule. Add `ServeNotes` & `NotesLogHandler` to `src/` & `lib.go`. Update every user of the renamed
      types (`doup_host`, `doup_core`, `doup_ecosystem_go`, tests & the README example), & give every implementation of
      the ecosystem exports a `ResolveSources` answering `doupplugin.ErrUnsupported` (`doup_ecosystem_go/cmd/main.go`,
      `doup_host/tests/e2e/fixture/main.go`, `doup_plugin/src/sdk_test.go`, `doup_plugin/tests/example_test.go` &
      `roundtrip_test.go`, & the README example), so that `pixi run -- go build ./...` & `go vet` pass in every module
      of `go.work`. The Go ecosystem returns a null body where it used `missingNotes` (module & Go toolchain notes);
      update its tests that expect `No release notes published` (`tests/e2e/lookup_test.go`) & its README & verify `pixi
      run -- go test ./projects/doup_ecosystem_go/cmd/...` & `pixi run -- go test -count=1
      ./projects/doup_ecosystem_go/tests/e2e/...` (needs Docker).
- [x] 1.5 Extend `doup_plugin/tests` (D7): the three documents declare the same plugin errors, `host.version` &
      `host.log`, & pass params by name; the notes document imports no `host.run`; the new examples match their schemas
      & round trip between generated peers & components; freshness covers `gen/notes`; `src/sdk_test.go` covers
      `ServeNotes` ending on EOF & `NotesLogHandler`. Update the README's interface tables, public API & tests sections.
      Verify `pixi run -- go test ./projects/doup_plugin/...`.

## 2. Image labels (`doup_sandbox`)

- [ ] 2.1 Add `Runtime.ImageLabels(ctx, image)` & the strategy's `imageLabels` per design D4 (Docker: `ImageInspect`'s
      config labels, empty without any), sharing `ensureImage`'s pull & never pulling a local image ID. Cover it in the
      fake strategy unit tests (pull shared, local ID not pulled, missing image is an image pull error) & in `tests/e2e`
      with a labelled image built by the test. Document it in the module's README. Verify `pixi run -- go test
      ./projects/doup_sandbox/...` & the new e2e test with `go test -count=1 -run ImageLabels
      ./projects/doup_sandbox/tests/e2e/...`.

## 3. Notes plugins in the host (`doup_host`)

- [ ] 3.1 Add `roleNotes` (its document in `loadMethods`, served by `container.go` like a platform, without a workspace)
      & `NotesContainer.FetchReleaseNotes`, & `EcosystemContainer.ResolveSources` treating "method not found" as
      unsupported, per design D5. Verify `pixi run -- go test ./projects/doup_host/src/...`.
- [ ] 3.2 Add `Ecosystem.Notes(ctx, name)` per design D5: labels read once from the ecosystem's image, label values
      parsed (local image ID, or a `RoleNotes` reference pinned by digest), `*UnknownNotesPluginError` &
      `*InvalidNotesPluginError`, the `<ecosystem>/<name>` spec with the ecosystem's `with` & network, loaded & started
      once per name for concurrent callers, & closed by `Ecosystem.Close`. Re-export the new types & errors from
      `lib.go`. Unit test the label parsing & errors, closing during an in-flight load leaving nothing loaded, & that a
      failed label read or load is kept for later calls & a cancelled caller doesn't stop a shared load (`src/`, through
      the func field seams of design D5). Verify `pixi run -- go test ./projects/doup_host/src/...`.
- [ ] 3.3 Extend the e2e fixture (`tests/e2e/fixture/main.go` & `helpers_test.go`) with a `notes` role & a labelled
      ecosystem image (`--label dev.doup.notes.fixture=<the notes image's local ID>`), & e2e tests for: a filled-in
      call, the notes container having the ecosystem's env vars & network & no workspace, its name, one container for
      concurrent requests, an unknown name, a labelled ecosystem started & closed without asking for a notes plugin
      creating no extra sandbox or container, & closing the ecosystem removing it. Document notes plugins in the
      module's README. Verify `pixi run -- go test -count=1 ./projects/doup_host/tests/e2e/...` (needs Docker & the
      proxy image, `pixi run -- task build:doup_proxy:image`).

## 4. Filling in notes (`doup_core`)

- [ ] 4.1 Add `Notes` to the core's `Ecosystem` interface, `ResolveSources` to `EcosystemContainer` & a
      `NotesContainer`, adapted from the host in `plugins.go`, & implement them in `tests/fakes_test.go` (& any other
      fake). Verify `pixi run -- go build ./...` in `doup_core` & its tests module.
- [ ] 4.2 Fill in & merge notes in `releaseNotes.fetch` per design D6 (once per dependency, only null-body versions,
      `pluginCalls` slots, first source & first note win, versions not asked ignored, debug for unsupported & warnings
      otherwise), & render a null body as no release notes found in `content.go`. Cover every scenario of the
      `core/pull-requests` delta (including a source left with no versions & a blank ecosystem body) in
      `doup_core/tests` (& `src/content_test.go` for rendering). Update the module's README where it describes release
      notes. Verify `pixi run -- go test ./projects/doup_core/...`.

## 5. Integration

- [ ] 5.1 Run `pixi run -- task tidy`, `pixi run -- task lint` & `pixi run -- task test`, & fix what they find. Verify
      `CGO_ENABLED=0 go build ./...` in every module touched & `pixi run -- dprint check`.
