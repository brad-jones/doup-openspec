## 1. Interface documents

- [x] 1.1 Change the examples of `notes.openrpc.yaml` & `ecosystem.openrpc.yaml` (`fetchReleaseNotes`, `resolveSources`,
      & `ReleaseSource`'s description) to a source `notes-github` accepts (`repository`, `tagPrefixes`), & run `task
      generate:doup_plugin`
- [x] 1.2 Run the `doup_plugin` & dependent tests, & check `git diff` of `gen/` is only the examples

## 2. The plugin

- [x] 2.1 Create the module `projects/doup_notes_github` (executable only) with `go.work` registration, & add its
      dependencies (`doup_plugin`, go-github, testify) with `replace` lines as the other plugins have
- [x] 2.2 `config.go`: `github_api_url`, `github_server_url` (derived when unset) & `github_token`, with `InvalidConfig`
      naming settings without values, & redaction of the token from errors
- [x] 2.3 `source.go`: parse & validate the source (repository forms, directory, tagPrefixes, ref) & the versions, with
      `InvalidInput` before any request
- [x] 2.4 `tags.go`: version normalisation & the tag rule with prefix order
- [x] 2.5 `releases.go`: list releases with paging & caps, pick the winner per version, drafts & blank bodies, 404 as
      absent, other failures as `Http` & `InvalidResponse`
- [x] 2.6 `changelog.go`: read changelogs raw & bounded (a request built with the client's `NewRequest` & the raw media
      type, as go-github's contents helpers don't send it), find sections, anchors & links, large-file truncation
- [x] 2.7 `main.go`: serve the notes interface, log through the host, merge releases & changelogs in the order of the
      versions given; exit 0 when stdin closes
- [x] 2.8 Unit tests beside the code for every scenario of the four `notes-github` specs that need no process, including
      repeated & differently spelled versions, an unknown `ref` & a `CHANGELOG.md` that is a directory

## 3. End to end tests

- [x] 3.1 `tests/` module, registered in `go.work` as `./projects/doup_notes_github/tests`, & `e2e` package: build the
      binary, serve a fake GitHub, & drive the notes interface through `NewNotesPeer`, covering releases, monorepo tags,
      Cargo & npm tag forms, changelog fallbacks, large changelog, absent versus failed, invalid config & the idle exit

## 4. Build & release

- [ ] 4.1 `Dockerfile`, `build:doup_notes_github` & `build:doup_notes_github:image` tasks, wired into `build` &
      `build:doup_plugins` (`smoke-images` & the release need no change beyond the image list in 4.2)
- [ ] 4.2 `scripts/release-artifacts.ts` image list, `scripts/release.test.ts` (asserting the `notes-github` `<version>`
      & `latest` tags) & `scripts/release-prepare.test.ts`, `.github/workflows/ci-cd.yaml` (image binaries artifact &
      the attestation of `notes-github`, from the step output `notes_github_digest`), `docs/releasing.md`
- [ ] 4.3 README of the module, documenting settings, source, behavior & how an ecosystem uses it

## 5. Check

- [ ] 5.1 `task tidy`, `task lint`, unit & e2e tests, & `CGO_ENABLED=0 go build` of the module
- [ ] 5.2 Build the image with `task build:doup_notes_github:image`, run it with stdin closed (exit 0), & check
      `release.test.ts` covers its `<version>` & `latest` tags & that `release.ts`'s `smoke-images` iterates the image
      list, so it builds & starts `notes-github`
