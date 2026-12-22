## 1. Module

- [x] 1.1 Create `projects/doup_ecosystem_cargo` (executable only) with `go.mod`, `go.work` registration & its
      dependencies (`doup_plugin`, `doup_jsonrpc`, go-toml v2, testify, `github.com/distribution/reference` (image
      references), & the x509roots fallback import the Go plugin has) with `replace` lines like the Go plugin
- [x] 1.2 `requirement.go`: parse & match Cargo requirements (caret, tilde, exact, comparators, wildcards, prerelease
      rule) & `bump` keeping operator, precision & shape
- [x] 1.3 `manifest.go`: walk a manifest with go-toml's unstable parser into path & byte-range leaves; read dependency
      declarations of every table & form; replace a requirement's raw range in place
- [x] 1.4 `config.go`: settings (`cargo_image`, `crates_io_index`, `crates_io_api`, `cargo_registries_<n>_index|token`),
      `InvalidConfig` naming env vars, token redaction
- [x] 1.5 `registry.go`: Cargo config reading (closest `.cargo/config.toml`/`config`, `registries`, `source`
      replacement), index URL normalisation & paths, sparse-only
- [x] 1.6 `discovery.go`: walk, workspace roots & lock paths, lock reading, grouping, ordering, skips & warnings
- [x] 1.7 `versions.go`: sparse index fetch (auth only to its registry, no cross-origin redirects with a token),
      eligibility, `next` & `latest`
- [x] 1.8 `notes.go`: `fetchReleaseNotes` entries & `resolveSources` from the crates.io API
- [x] 1.9 `apply.go`: revalidation, manifest edits, the Cargo wrapper script & commands through `host.run`, lock
      verification
- [x] 1.10 `main.go`: serve the ecosystem interface, log through the host, exit 0 when stdin closes
- [x] 1.11 Unit tests beside the code (name spellings, CRLF, two tables & redirects included) for every scenario of the
      five `ecosystem-cargo` specs that needs no process

## 2. End to end tests

- [x] 2.1 `tests/` module registered in `go.work`, `e2e` package building the binary against a fake sparse index &
      crates.io API, with a recording `host.run`: discovery, versions, notes & sources, apply (manifest & lock paths),
      invalid config, stale occurrences & the image's `dev.doup.notes.github` label
- [x] 2.2 (Cargo's environment: `CARGO_HOME`, the CA, `rust-toolchain` pinning & the registry variables are asserted on
      the recorded `host.run` requests in 2.1) A docker test running the plugin's real Cargo request (`rust:1-slim`) on
      a fixture workspace, skipped without Docker like the Go plugin's tests

## 3. Build & release

- [x] 3.0 `projects/doup_core/src/init_catalog.go`: add the `cargo` ecosystem (`Cargo.toml`) & a unit test of its
      detection
- [x] 3.1 `Dockerfile`, `build:doup_ecosystem_cargo` & `build:doup_ecosystem_cargo:image` tasks (the image labelled with
      the local `notes-github` image ID), wired into `build` & `build:doup_plugins`
- [x] 3.2 `scripts/release-artifacts.ts` (image list, notes map, `notes-github` before `ecosystem-cargo`),
      `scripts/image-build.ts` & `scripts/release.ts` (extra labels from pushed digests), their tests, the CI/CD
      workflow (image binaries artifact, attestation) & `docs/releasing.md`
- [x] 3.2b Make the new `ecosystem-cargo` package public on its first push (as `docs/releasing.md` describes for a new
      image) & note it there
- [x] 3.3 README of the module: settings, registries & tokens, behavior, limits, how it uses `notes-github` & the hosts
      a repo's proxy rules must allow (`index.crates.io`, `crates.io`, `static.crates.io`, a registry's own)
- [x] 3.4 Update the docs that list official ecosystems (root `README.md`, `projects/doup_core/README.md`,
      `docs/releasing.md`), wherever Go is listed

## 4. Check

- [x] 4.1 `task tidy`, `task lint`, unit & e2e tests, `CGO_ENABLED=0 go build` of the module, `task test` for the
      scripts
- [x] 4.2 Build the image with `task build:doup_ecosystem_cargo:image`, run it with stdin closed (exit 0) & check its
      `dev.doup.notes.github` label
