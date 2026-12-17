# Tasks

## 1. `doup_selfupdate`: the module

- [x] 1.1 Create the library module `projects/doup_selfupdate` (`go.mod` as
      `github.com/brad-jones/doup-openspec/projects/doup_selfupdate`, `lib.go` in `package doupselfupdate`, `src/` in
      `package src`) & its `tests` module (`.../doup_selfupdate/tests`, with a `replace` of `..`), following the repo's
      Go module layout, & register both with `pixi run -- go work use`. Add `github.com/sigstore/sigstore-go` (latest,
      `v1.4.2` or newer), `github.com/Masterminds/semver/v3` & `github.com/klauspost/compress` with `go get` in
      `projects/doup_selfupdate`, then run `pixi run -- task tidy`. Verify `go.work` lists both modules & `cd
      projects/doup_selfupdate && CGO_ENABLED=0 pixi run -- go build ./...` succeeds.

## 2. `doup_selfupdate`: finding & downloading a release

- [x] 2.1 Add `src/release.go` (& its re-exports in `lib.go`) with `Options`, `Client`, `New`, `Release`, `Asset`,
      `Latest`, `Download` & the typed errors, per design D1 & D2: the latest release from
      `{APIURL}/repos/{Repo}/releases/latest`, its version from its tag, the `doup-<os>-<arch>.tar.gz` / `.zip` asset,
      the token sent only to `APIURL`, `UserAgent` on every request, `403` & `429` as a rate limit error saying to set
      `GITHUB_TOKEN`, & `Download` streaming with progress & checking a `sha256` digest. Verify unit tests in
      `src/release_test.go`, against an `httptest` server, for every scenario of the `self-update/releases` requirements
      "The latest release is doup's latest GitHub release", "GitHub is used anonymously unless a token is set"
      (asserting the `Authorization` header is on API requests only, & absent from the download even when the token is
      set), "A refused request says to set a token" (`403` & `429`), "The archive for the running platform" (via
      `Options.GOOS`/`GOARCH`) & "The archive matches GitHub's digest" (a match, a mismatch naming both digests, an
      upper case hex digest, no digest & an `md5:` digest), plus a `Download` whose context is cancelled mid stream
      returning the context's error. Verify `pixi run -- go test ./projects/doup_selfupdate/...` passes.

## 3. `doup_selfupdate`: verifying provenance

- [x] 3.1 Commit fixtures under `projects/doup_selfupdate/src/testdata/`: the Sigstore bundle of `v0.1.2`'s
      `doup-linux-amd64.tar.gz` (from `GET
      https://api.github.com/repos/brad-jones/doup-openspec/attestations/sha256:a63a08dcbe5676304e1cd8e1c46da8013b7aa2aa893c3d7caa9d916099105c35`)
      & the public-good `trusted_root.json` sigstore-go fetches through TUF at the time (eg: written out by a throwaway
      program calling `root.GetTrustedRoot`). Note in `src/testdata/README.md` where each came from & how to refresh
      them. Verify the bundle's subject digest is that archive's `sha256`.
- [x] 3.2 Add `src/provenance.go` with the `Verifier` interface, the sigstore-go verifier & `(*Client).Verify`, per
      design D3: hash the archive, fetch its attestations from `APIURL` (with the token), fall back to a snappy decoded
      `bundle_url` (without the token) for a null `bundle`, & try each bundle until one passes. Make the trusted root &
      the certificate identity fields the tests can set, & build the default verifier's TUF options with
      `DisableLocalCache: true`. Verify unit tests in `src/provenance_test.go`: the fixture bundle verifies offline
      against the fixture trusted root & the archive's digest; it fails for another digest, for a SAN regexp of another
      repo & for a required predicate type other than SLSA v1; `Verify` fails as a provenance error for a `404`, for an
      empty list & when every bundle fails, & as a rate limit error for `403` & `429`; a null `bundle` is read from its
      `bundle_url` with no `Authorization` header; the default verifier is only built on the first `Verify`, & `Verify`
      returns the context's error promptly when its context is cancelled while the trusted root is still being built
      (with a build swapped for one that blocks); & `pixi run -- go test ./projects/doup_selfupdate/...` passes.

## 4. `doup_selfupdate`: unpacking & installing

- [x] 4.1 Add `src/unpack.go` with `Unpack`, per design D4. Verify unit tests in `src/unpack_test.go` that build a
      `.tar.gz` & a `.zip` in memory: `doup` (or `doup.exe` for a `windows` asset) at the root is returned, one in a
      subdir isn't found, an archive with only `LICENSE` & `README.md` fails naming the archive & saying it holds no
      `doup`, & bytes that aren't an archive fail naming it.
- [x] 4.2 Add `src/install.go`, `src/install_other.go` & `src/install_windows.go` (by build tag) with `Executable`,
      `CheckWritable`, `Install`, `CleanUp` & `IsDevelopment`, per design D5 & ADR-0039. Verify a unit test in
      `src/install_test.go` that `IsDevelopment` is true for `0.0.0-dev` & `foo`, & false for `0.1.2`; that `pixi run --
      go test ./projects/doup_selfupdate/...` passes; & that `GOOS=windows CGO_ENABLED=0 pixi run -- go vet
      ./projects/doup_selfupdate/...` & `GOOS=darwin CGO_ENABLED=0 pixi run -- go vet ./projects/doup_selfupdate/...`
      succeed. Installing over files is tested in 5.1, so it runs on Windows in CI.
- [x] 4.3 Add `src/managed.go` with `ManagedBy`, per design D6. Verify a table test in `src/managed_test.go` covering
      every manager in D6 (eg: `/home/me/go/bin/doup` is `go install`, `/opt/homebrew/bin/doup` Homebrew,
      `C:\Users\me\scoop\apps\doup\current\doup.exe` Scoop) & unmanaged paths (`/home/me/.local/bin/doup`,
      `/usr/local/bin/doup`).
- [x] 4.4 Write `projects/doup_selfupdate/README.md`: what the module is for, its public API & how the CLI uses it, the
      verification policy (linking ADR-0038), how installing works on each OS (linking ADR-0039), the fixtures in
      `src/testdata/`, & that its `tests/` install over files & reach GitHub & Sigstore over the network. Verify `pixi
      run -- dprint check projects/doup_selfupdate/README.md` passes.

## 5. `doup_selfupdate`: integration tests

- [x] 5.1 Add `projects/doup_selfupdate/tests/install_test.go`, which needs no network & isn't skipped with `-short`,
      using a tiny fake doup built once in `TestMain` from `tests/testdata/fakedoup` with `go build -ldflags "-X
      main.version=<v>"` (it prints `doup version <v>` for `--version`), per the `self-update/install` requirements:
      installing over a copy replaces it & keeps its mode ("Replaced"); a symlink to the copy keeps linking to the
      replaced file ("Linked into the PATH", skipped where symlinks can't be made); a fake reporting another version
      fails as a broken executable naming what it reported, leaving the old file unchanged & no `.doup-new-` file behind
      ("Wrong version"); a cancelled context leaves the old file unchanged & nothing beside it; `CheckWritable` fails
      naming the executable for a read-only dir ("Installed by root", skipped on Windows & as root); & `CleanUp` deletes
      `.doup-old-*` files beside it & nothing else ("Windows leftover"). Verify `pixi run -- go test
      ./projects/doup_selfupdate/tests/...` passes, & `-short` still runs these tests.
- [x] 5.2 Add `projects/doup_selfupdate/tests/network_test.go`, skipped with `-short` like `doup_registry`'s, sending
      `GITHUB_TOKEN` when set: `Latest` on the real repo returns a version & a `doup-linux-amd64.tar.gz` asset (with
      `GOOS=linux`, `GOARCH=amd64`), which `Download` fetches & `Verify` verifies with the default verifier, & `Unpack`
      yields a `doup`; while verifying, `HOME`, `XDG_CACHE_HOME`, `XDG_CONFIG_HOME`, `LOCALAPPDATA`, `APPDATA` &
      `DOUP_CACHE_DIR` point at empty temp dirs, which are still empty afterwards ("Nothing written"); & the same
      archive with one byte flipped fails `Verify` as a provenance error ("Tampered archive"). Verify `pixi run -- go
      test ./projects/doup_selfupdate/tests/...` passes with the network & skips these with `-short`.

## 6. `doup_core`: `PlanUpgrade`

- [x] 6.1 Add `src/upgrade.go` with `UpgradeOptions`, `UpgradedPlugin`, `UpgradeReport`, `UpgradePlan`, `PlanUpgrade`,
      `Report` & `Apply`, & re-export them from `lib.go`, per design D7, reusing `loadRepoConfigFile`, `planLock`,
      `anyRelease`, `lockConcurrency` & `ConfigWrittenError`. Verify unit tests in `src/upgrade_test.go`, against the
      fake registry `lock_test.go` & `add_test.go` use (adapting official short names to images on it), planning &
      applying for every scenario of `core/upgrade`: "From a subdirectory", "No config", "Env override ignored",
      "Upgrade within range", "Platform upgraded too", "Pinned digest" (no request reaches the registry), "Newer minor
      before 1.0", "Pre-release ignored", "Only a newer release" (a `NoMatchingTagError` naming `0.2.0` & `--latest`),
      "Range raised" (& its status is upgraded, from `0.1.3`), "Full image reference", "Range that matched nothing
      raised", "Exact tag kept", "Registry fails" (neither file changed), "Comments kept", "Nothing to change" (neither
      file written), "Dry run with latest" (planned, not applied), "Applying a plan" (a tag added to the fake registry
      after planning isn't used, & `Apply` makes no request) & "Report". Add the `Newest` field to `NoMatchingTagError`
      (design D7). Verify `pixi run -- go test ./projects/doup_core/...` passes with every existing test unchanged,
      `Lock`'s no-match message included.
- [x] 6.2 Document `PlanUpgrade` in `projects/doup_core/README.md`, beside `Lock` & `Add`: what it re-resolves,
      `Latest`, planning then applying, & that `Lock` still never changes the config. Verify `pixi run -- dprint check
      projects/doup_core/README.md` passes.

## 7. `doup_cli`: `doup self-update`

- [x] 7.1 Add the `app` seams of design D8 (`stdin`, `terminal`, a self-updater interface over `doup_selfupdate`,
      `executable`, `probe`, `handOver`, `planUpgrade` with an `upgradePlan` interface) with their real defaults in
      `newApp`/`main`, keep the arguments `execute` is given on `app`, & support an exit status error in `execute` that
      `handleError` doesn't print (design D10). Add `cmd/prompt.go` with `ask`, per design D9, & `cmd/handover.go` (the
      probe), `cmd/handover_unix.go` & `cmd/handover_windows.go`, per design D10, flushing the root span & telemetry
      before `exec`. Verify unit tests in `cmd/prompt_test.go` for "Answers" (`y`, `YES`, `n`, `No`, empty for each
      default, an unknown answer asking again, & EOF as no) & a cancelled context returning straight away; a unit test
      that the probe fails for an executable that exits non-zero (a fake built as in 5.1, or the test binary re-run with
      an env var that makes it exit `1`); & that `CGO_ENABLED=0 GOOS=windows pixi run -- go vet ./projects/doup_cli/...`
      succeeds.
- [x] 7.2 Add `cmd/self_update.go` with the `self-update` command, its flags (`--yes`/`-y`, `--latest`, `--dir`, hidden
      `--continue`, `cobra.NoArgs`), the flow & report of design D8, & register it on the root command. Take the token
      from `GITHUB_TOKEN`, else `GH_TOKEN`, add it to `secrets`, & set `UserAgent` to `doup/<version>`. Verify unit
      tests in `cmd/self_update_test.go`, with every seam faked, for every scenario of `cli/self-update` that doesn't
      need the network: "Both updated", "Already up to date", "Given directory", "Positional argument", "Outside a
      repo", "Unreadable config", "Past the range", "Asked to update doup", "Asked to write the files" (the plan shown
      is the one applied), "Nothing to write", "Default", "Package managed default", "Keep doup", "Keep the files", "In
      CI" (no seam called), "Handed over" (the exact arguments `execute` was given, `--continue` last), "Continue" (no
      release looked for), "New release without the hand over" (probe fails, no hand over), "New doup can't be run",
      "Updated", "Newer release outside the range", "Range raised", "Quiet", "Verification fails" & "Ctrl+C at a
      question"; plus the `self-update/install` scenarios the CLI decides: "Same release", "Local build", "Version that
      isn't semver", "Installed by root" (nothing downloaded), "Homebrew" (the warning), "Interrupted while downloading"
      (a cancelled download: non-zero exit, `Install` never called) & "Windows leftover" (`CleanUp` called beside the
      executable, & not under `--continue`). Check the token never appears on stdout or stderr. Verify `pixi run -- go
      test ./projects/doup_cli/...` passes with every existing test unchanged.
- [x] 7.3 Document `doup self-update` in `projects/doup_cli/README.md` (usage, flags, the questions, what it verifies,
      the hand over & its check, the report, exit statuses, `GITHUB_TOKEN`/`GH_TOKEN`), update its list of commands so
      only `init` comes later, & mention `doup self-update` where the root `README.md` says how to install doup, if it
      does. Verify `pixi run -- dprint check` passes.
- [x] 7.4 Add end to end tests in `projects/doup_cli/tests/self_update_test.go`, skipped with `-short`, driving the
      built doup as a subprocess & passing `GITHUB_TOKEN` through when set: `doup self-update` without `--yes` fails
      with a usage error naming `--yes` (stdin isn't a terminal); `doup self-update --yes` with the `0.0.0-dev` build in
      a repo using official plugins reports a development build & a plugin report, & exits `0`; & a doup built with
      `-ldflags "-X main.version=0.0.1"` into a temp dir & run with `self-update --yes` outside any repo is replaced, so
      its `--version` reports the latest release's version. In that last test, when the new doup's `self-update
      --continue --help` exits `0`, assert exit status `0`; otherwise (a latest release older than this change) assert a
      non-zero exit & that stderr says doup was updated but the plugins weren't upgraded, & to run `doup self-update`
      again. Verify `pixi run -- go test ./projects/doup_cli/tests/...` passes.

## 8. Integration checks

- [x] 8.1 Run `pixi run -- task build:doup_cli` (all six platforms, `CGO_ENABLED=0`) & compare the size of
      `projects/doup_cli/bin/doup-linux-amd64` with `v0.1.2`'s `doup` (34,985,543 bytes). Note the growth in
      `projects/doup_selfupdate/README.md`, & in ADR-0038's Consequences too if it's outside the 10 to 18 MB estimated
      there. Verify every binary builds.
- [x] 8.2 Set `GITHUB_TOKEN: ${{ github.token }}` on the "🧪 Run Integration Tests" step of
      `.github/workflows/ci-cd.yaml`, so the network tests aren't rate limited on shared runners. Verify `pixi run --
      jactionlint` passes.
- [x] 8.3 Run `pixi run -- task lint` & `pixi run -- task test`, & verify both pass, every module tidy on its own.
- [x] 8.4 Run `pixi run -- openspec validate add-doup-self-update-command --strict` & verify the change is valid.

## Workflow follow-up

- Verify the change with `openspec-verify-change`, then archive it with `openspec-archive-change`, checking ADR-0038 &
  ADR-0039 are current in `docs/decisions/README.md`.
- Commit the result as conventional commits.
