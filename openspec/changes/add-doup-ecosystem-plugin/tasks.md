## 1. Supporting modules

- [ ] 1.1 `doup_registry`: `Client.Labels(ctx, repository, tag)` (image config labels; an index's first image),
      re-exported from `lib.go`, with unit tests against the module's fake registry & its README
- [ ] 1.2 `doup_config`: `DoupLockFile.Remove(ref)`, with unit tests & its README

## 2. The implicit ecosystem in the host

- [ ] 2.1 `doup_core`: the function that adds `doup:<version>` to a plugin list (release builds only, not when an
      ecosystem is named `doup` by its `use` or its `id`), used by `planLock`, `PlanUpgrade` & `loadPlugins`; `Version`
      on `LockOptions` & `UpgradeOptions`; `literalWith` for plugins the file doesn't list
- [ ] 2.2 `doup_cli`: pass doup's version to locking, upgrading (`doup lock`, `doup upgrade`, `doup self-update`) & any
      other caller of them
- [ ] 2.3 Unit tests for every scenario of `core/doup-ecosystem` (including a kept entry reaching no registry, the
      config left unwritten by an upgrade, & a skipped plugin that can't be loaded), & update the READMEs of `doup_core`
      & `doup_cli`
- [ ] 2.4 A `doup_core` test with a fake loader whose implicit `doup` ecosystem offers an update & whose notes plugin
      has the notes: the run opens a pull request showing them (`core/doup-ecosystem` "A pull request",
      `ecosystem-doup/versions` "Notes filled in by the host"); the plugin & the host meet only at the interface, which
      `host/plugins` & `plugin-interface/ecosystem` already test

## 3. The plugin

- [ ] 3.1 Create the module `projects/doup_ecosystem_doup` (executable only) with `go.work` registration, its
      dependencies (`doup_plugin`, `doup_config`, `doup_registry`, testify) & `replace` lines as the other plugins have
- [ ] 3.2 `config.go`: read the repo config & lock from `/workspace` as written, & the `InvalidWorkspace` errors
- [ ] 3.3 `discovery.go`: dependencies & occurrences, current versions
- [ ] 3.4 `versions.go`: candidates from the registry's tags, `next` & `latest`, errors (`NotFound`, `Http`)
- [ ] 3.5 `notes.go`: `fetchReleaseNotes` & `resolveSources` from the source label
- [ ] 3.6 `apply.go`: `use` rewriting, saving the config, locking with digests, removing superseded entries
- [ ] 3.7 `main.go`: serve the ecosystem interface, log through the host, exit 0 when stdin closes
- [ ] 3.8 Unit tests beside the code for every scenario of the three `ecosystem-doup` specs that needs no process

## 4. End to end tests

- [ ] 4.1 `tests/` module registered in `go.work`, & `e2e` package: build the binary, serve a fake registry, & drive the
      ecosystem interface through `NewEcosystemPeer`: discovery, versions, notes sources, updates of a range, a raised
      range & an exact tag, with comments preserved & the lock file as expected

## 5. Build & release

- [ ] 5.1 `Dockerfile`, `build:doup_ecosystem_doup` & `build:doup_ecosystem_doup:image` (labelled with the local notes
      image's ID) wired into `build` & `build:doup_plugins`, & `task run:update`'s documentation
- [ ] 5.2 `scripts/release-artifacts.ts`, `scripts/release.ts` & `scripts/image-build.ts`: the `ecosystem-doup` image,
      its notes dependency & labels (`notes-github` listed before `ecosystem-doup`, as publishing in list order needs),
      with their tests (`release.test.ts`, `release-prepare.test.ts`)
- [ ] 5.3 `.github/workflows/ci-cd.yaml` (image binaries, attestation of `ecosystem-doup`) & `docs/releasing.md`
- [ ] 5.4 README of the module, & a mention of the implicit `doup` ecosystem in `projects/doup_cli/README.md`

## 6. Check

- [ ] 6.1 `task tidy`, `task lint`, unit, integration & e2e tests, & `CGO_ENABLED=0 go build` of each touched module
- [ ] 6.2 Build the images with `task build:doup_plugins`, check the label on `ecosystem-doup`, & run it with stdin
      closed (exit 0)
