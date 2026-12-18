# doup_selfupdate

Finds doup's latest release on GitHub, downloads its archive for the running platform, verifies the archive's digest &
build provenance, unpacks the `doup` executable from it & installs it over the running one. It's everything `doup
self-update` needs to update doup itself; upgrading the plugins after is `doup_core`'s `PlanUpgrade`.

It's a host-side leaf library: it imports no other doup module, & is the only module that imports
[sigstore-go](https://github.com/sigstore/sigstore-go), so `doup_core` & every plugin stay free of it. Only
[`doup_cli`](../doup_cli/) imports it.

## Layout

| Path                          | What it holds                                                                                |
| ----------------------------- | -------------------------------------------------------------------------------------------- |
| `lib.go`                      | The public API, re-exported from `src`.                                                      |
| `src/release.go`              | `Options`, `New`, `Client`, `Release`, `Asset`, `Latest` & `Download`.                       |
| `src/provenance.go`           | `Verifier`, the sigstore-go verifier & `Verify`.                                             |
| `src/unpack.go`               | `Unpack`.                                                                                    |
| `src/install*.go`             | `Executable`, `CheckWritable`, `Install`, `CleanUp` & `IsDevelopment`, with Windows' rename. |
| `src/managed.go`              | `ManagedBy`.                                                                                 |
| `src/errors.go`               | The errors.                                                                                  |
| `src/testdata/`               | A real attestation & trusted root, so provenance is verified offline (see its README).       |
| `tests/e2e/install_test.go`   | Installing over a copy of a built fake doup. Needs no network.                               |
| `tests/e2e/network_test.go`   | The latest release found, downloaded & verified for real.                                    |
| `tests/e2e/testdata/fakedoup` | The fake doup the install tests build, which prints `doup version <v>` for `--version`.      |

## Usage

This is how `doup self-update` uses it:

```go
import doupselfupdate "github.com/brad-jones/doup-openspec/projects/doup_selfupdate"

client := doupselfupdate.New(doupselfupdate.Options{Token: os.Getenv("GITHUB_TOKEN"), UserAgent: "doup/0.1.2"})

exe, err := doupselfupdate.Executable()  // resolved through any symlink, before anything is replaced
doupselfupdate.CleanUp(exe)               // deletes .doup-old-* files left beside it on Windows

release, err := client.Latest(ctx)
if doupselfupdate.IsDevelopment(version) || !release.Version.GreaterThan(current) || release.Asset == nil {
	// a development build, up to date, or no archive for the platform: nothing to install
}
if manager := doupselfupdate.ManagedBy(exe); manager != "" {
	// warn that the manager won't know doup was updated
}
err = doupselfupdate.CheckWritable(exe)   // before downloading anything
archive, err := client.Download(ctx, release.Asset, func(read int64) { /* progress */ })
err = client.Verify(ctx, archive)         // never skipped
executable, err := doupselfupdate.Unpack(release.Asset, archive)
err = doupselfupdate.Install(ctx, exe, executable, release.Version.String())
```

| `Options`    | Default                                             | What it is                                                 |
| ------------ | --------------------------------------------------- | ---------------------------------------------------------- |
| `Repo`       | `brad-jones/doup-openspec`                          | The repo doup is released from.                            |
| `APIURL`     | `https://api.github.com`                            | GitHub's REST API. Tests point it at an `httptest` server. |
| `Token`      | none                                                | Sent to `APIURL` only, never with a download.              |
| `UserAgent`  | `doup`                                              | Sent with every request, eg: `doup/0.1.2`.                 |
| `HTTPClient` | `http.DefaultTransport`'s clone, 30s header timeout | Every request, the TUF repository's included.              |
| `Verifier`   | the sigstore-go verifier below                      | Verifies one bundle against an archive's digest.           |
| `GOOS`       | `runtime.GOOS`                                      | The platform whose archive `Latest` picks.                 |
| `GOARCH`     | `runtime.GOARCH`                                    |                                                            |

`New` reaches nothing. Every call takes a context, & a done context fails it with the context's error.

### Finding & downloading a release

`Latest` is `GET {APIURL}/repos/{Repo}/releases/latest`, the release GitHub marks as the latest, which is never a draft
or pre-release. Its version is its tag without the `v` (a tag that isn't a version is an `*InvalidVersionError`), &
`Asset` is its `doup-<os>-<arch>.tar.gz` (`.zip` on Windows), or `nil` when it has none. `403` & `429` are a
`*RateLimitError`, which says to set `GITHUB_TOKEN`; any other failing status is a `*ResponseError`.

`Download` streams the archive, calling `progress` with the bytes read so far, & checks it against GitHub's `sha256`
digest when there is one (a `*CorruptError` naming both digests). A digest of another algorithm is an
`*UnsupportedDigestError`.

### Verifying provenance

`Verify` hashes the archive, gets `{APIURL}/repos/{Repo}/attestations/sha256:<hex>` (with the token), & passes when any
attestation's Sigstore bundle verifies. An attestation whose `bundle` is null is read from its `bundle_url` instead,
without the token, & snappy decoded. No attestation (`404` or an empty list), or none verifying, is a
`*ProvenanceError`. There is no way to skip it.

The default verifier is the policy of
[ADR-0038](../../docs/decisions/0038-verify-self-updates-against-their-build-provenance-natively-with-sigstore-go.md):
Sigstore's public-good trusted root, one signed certificate timestamp, one transparency log entry & one observer
timestamp, a certificate issued for `https://token.actions.githubusercontent.com` (`Issuer`) with a SAN matching
`^https://github\.com/brad-jones/doup-openspec/` (`SANRegexp`), a statement of predicate type
`https://slsa.dev/provenance/v1` (`PredicateType`), & a subject of the archive's digest. That's what `gh attestation
verify --repo brad-jones/doup-openspec` checks.

Its trusted root is fetched through Sigstore's TUF repository on the first `Verify` (not by `New`), starting from the
root embedded in sigstore-go, with the local cache turned off, so verifying writes nothing anywhere. Fetching it takes
no context, so it runs on a goroutine & `Verify` returns as soon as its context is done.

### Unpacking

`Unpack` reads the archive in memory & returns the regular file `doup` (`doup.exe` in a Windows archive) at its root. An
archive that can't be read, or holds no such file, is an `*UnpackError` naming it.

### Installing

As
[ADR-0039](../../docs/decisions/0039-self-update-replaces-doup-in-place-then-hands-over-to-the-new-doup-with-continue.md)
says:

- `Executable` is `os.Executable` resolved through symlinks, so a symlink on the `PATH` keeps linking to the file that's
  replaced.
- `CheckWritable` creates & removes a temp file beside the executable, failing with a `*NotWritableError` naming it.
- `Install` writes the new executable to a hidden `.doup-new-*` file beside the old one, gives it the old one's mode
  (`0755` when that can't be read), & runs it with `--version` (30 second timeout), which must exit `0` & print exactly
  `doup version <version>`, or it's a `*BrokenExecutableError` with what it printed. Only then is it swapped in:
  - **Linux & macOS**: renamed over the old executable, atomically.
  - **Windows**: a running executable can be renamed but not deleted, so the old one is renamed to
    `.doup-old-<random>.exe`, the new one renamed into its place, & the old one renamed back if that fails. Only a
    forced kill between the two renames can leave the old one aside.

  On any failure, or a done context before the swap, the temp file is removed & the old executable is left as it was.
- `CleanUp` deletes every `.doup-old-*` file beside the executable, as far as it can. `doup self-update` calls it first.
- `IsDevelopment` is true for `0.0.0-dev` & any version that isn't semver, which `doup self-update` never replaces.

### Package managers

`ManagedBy` returns the manager a path looks installed by, from a fragment of the lower cased, forward slashed path:
`/go/bin/` (`go install`), `/.pixi/` (pixi), `/cellar/`, `/homebrew/` or `/linuxbrew/` (Homebrew), `/nix/store/` (Nix),
`/scoop/` (Scoop), `/mise/installs/` (mise) & `/aquaproj-aqua/` (aqua). It's a heuristic, so `doup self-update` only
warns & defaults its question to no.

## Binary size

sigstore-go & its dependencies are most of this module's weight in `doup`. Measured when it was added, with `task
build:doup_cli` (`CGO_ENABLED=0`, `-trimpath`), `doup-linux-amd64` grew by about 7.0 MB (20%): from 34,985,543 bytes for
`v0.1.2` to 41,946,295, of which 6,845,174 bytes is this module (against the same commit built without it). That's below
the 10 to 18 MB
[ADR-0038](../../docs/decisions/0038-verify-self-updates-against-their-build-provenance-natively-with-sigstore-go.md)
estimated.

## Testing

Unit tests (`src/`) need no network: GitHub is an `httptest` server, & provenance is verified offline against the
committed bundle of `v0.1.2`'s `doup-linux-amd64.tar.gz` & a `trusted_root.json`
([src/testdata/README.md](./src/testdata/README.md) says where they came from & how to refresh them).

`tests/e2e/` installs over real files, building a fake doup from `tests/e2e/testdata/fakedoup`, with no network, so it
also runs on Windows & macOS in CI. It is all end to end (`task test:e2e`, never cached), as it builds & runs a binary
from source. Its network test reaches GitHub & Sigstore's TUF CDN to find, download & verify the latest release for
real, sending `GITHUB_TOKEN` when it's set.
