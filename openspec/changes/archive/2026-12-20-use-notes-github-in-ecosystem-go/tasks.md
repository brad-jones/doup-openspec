## 1. Go plugin

- [x] 1.1 `cmd/sources.go`: `resolveSources` (module path per version, origin, grouping, pseudo-version refs, none for
      `go` & `toolchain` or off GitHub) & drop the `Unsupported` stub from `main.go`
- [x] 1.2 `cmd/notes.go`: module entries are the `pkg.go.dev` link with a null body; delete the GitHub client, releases,
      changelog & section code, keeping `truncate` for Go's release history & the origin lookup `resolveSources` uses
- [x] 1.3 `cmd/config.go` & `cmd/source.go`: remove `GITHUB_API_URL` & `GITHUB_TOKEN`, the redaction & the config fields
      they filled; update `config_test.go`
- [x] 1.4 Run `task tidy` so go-github leaves every affected `go.mod` & `go.sum`

## 2. Tests

- [x] 2.1 `tests/e2e`: replace `TestModuleNotes` & `TestNoteErrors` with tests of null bodies without GitHub requests &
      of every `resolveSources` scenario (including `+incompatible`, pseudo-versions & a version of no path); fix
      `TestInvalidConfig` for the removed settings
- [x] 2.2 `tests/e2e/image_test.go`: check the image's `dev.doup.notes.github` label

## 3. Image & release

- [x] 3.1 `Dockerfile`: required `NOTES_GITHUB` argument written to the `dev.doup.notes.github` label
- [x] 3.2 `Taskfile.yaml`: `build:doup_ecosystem_go:image` depends on `build:doup_notes_github:image` & passes its image
      ID
- [x] 3.3 `scripts/release-artifacts.ts`: give each image its dependencies (build argument, short name, image) & order
      `notes-github` before `ecosystem-go`
- [x] 3.4 `scripts/image-build.ts` & `scripts/release.ts`: `pushImage` takes build arguments, `publishImages` labels
      each image from the digests pushed so far, `smokeImages` passes a placeholder `NOTES_GITHUB`
- [x] 3.5 Tests of the release scripts that read back the label values (equal to the pushed `notes-github` digest) & the
      order; check that `.github/workflows/ci-cd.yaml` needs no change

## 4. Docs & verification

- [x] 4.1 READMEs of `doup_ecosystem_go` & `doup_notes_github`, `docs/releasing.md`, & the Purpose of the main
      `ecosystem-go/config` spec, edited directly now (a delta can't change a Purpose, & sync leaves it alone)
- [x] 4.2 Run `task lint`, `task test:unit`, `task test:integration` & the Go plugin's `task test:e2e`
