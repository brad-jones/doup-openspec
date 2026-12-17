# Design

## Context

See [proposal.md](proposal.md) for why, & the [self-update/releases](specs/self-update/releases/spec.md),
[self-update/install](specs/self-update/install/spec.md), [core/upgrade](specs/core/upgrade/spec.md) &
[cli/self-update](specs/cli/self-update/spec.md) specs for what. Two ADRs record the lasting decisions, & this design
doesn't restate them:

- [ADR-0038](../../../docs/decisions/0038-verify-self-updates-against-their-build-provenance-natively-with-sigstore-go.md):
  how an archive's provenance is verified (sigstore-go, the policy, the trusted root with no local cache).
- [ADR-0039](../../../docs/decisions/0039-self-update-replaces-doup-in-place-then-hands-over-to-the-new-doup-with-continue.md):
  how doup replaces itself, & the `--continue` hand over every release must accept.

What already exists:

| Piece                                               | What it gives self-update                                                                                                                                                 |
| --------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Releases (`release/artifacts`)                      | `v<version>` tags, `doup-<os>-<arch>.tar.gz` / `.zip` holding `doup[.exe]`, `LICENSE` & `README.md` at the root, a `sha256` digest per asset & a SLSA attestation of each |
| [`doup_core`](../../../projects/doup_core/)         | `loadRepoConfigFile`, `planLock` (with `UpgradeAll`) & `(*lockPlan).write`, `anyRelease`, `NoConfigError`, `PluginLockError`, `ConfigWrittenError`, `startSpan`           |
| [`doup_config`](../../../projects/doup_config/)     | `DoupRepoConfigFile.Plugins()`, `Reference()`, `Range.HighestMatchingTag`, `LoadLock` & `Find`, & `Save`, which patches YAML in place & keeps comments                    |
| [`doup_registry`](../../../projects/doup_registry/) | `ListTags`, with the docker config's credentials                                                                                                                          |
| [`doup_cli`](../../../projects/doup_cli/)           | `main.version` (set by `-ldflags`, `0.0.0-dev` otherwise), the `run*` seams its unit tests fake, `writeReportLine`, `writeLockEntries`, `writeMasked`, `secrets`          |

A spike, since deleted, verified the real `v0.1.2` `doup-linux-amd64.tar.gz` anonymously with sigstore-go `v1.4.2` built
with `CGO_ENABLED=0`, & showed that `GET /repos/brad-jones/doup-openspec/attestations/sha256:<hex>` is readable without
a token & returns the Sigstore bundle inline, with a `bundle_url` alongside.

## Goals / Non-Goals

**Goals:**

- Every `self-update/*`, `core/upgrade` & `cli/self-update` scenario is unit tested without the network: GitHub's API &
  downloads served by `httptest`, provenance checked against committed fixtures, the registry faked as `doup_core`'s
  lock tests do, & the CLI's seams faked as its other commands' tests do.
- The real thing is tested end to end over the network: the latest release found, downloaded & verified, a built
  executable installed over a copy, & `doup self-update` run as a subprocess.
- `doup lock`, `doup add` & `doup remove` behave exactly as their specs say. Their tests pass unchanged.
- Everything builds with `CGO_ENABLED=0` for all six platforms.

**Non-Goals:**

- Progress events from `doup_core` for upgrading. Like `Add`, `PlanUpgrade` emits none; the CLI writes its own lines.
- A `doup lock --dry-run`, or exposing upgrading as a command of its own.
- A TUI prompt library. Questions are plain lines (D9).
- Resuming a download, or a download progress bar.

## Decisions

### D1. A `doup_selfupdate` library module

`projects/doup_selfupdate` is a library (`lib.go` re-exporting `src/`, plus `tests/`), registered in `go.work` with its
`tests` module. It has no doup dependencies, & is the only module that imports sigstore-go, so `doup_core` & every
plugin stay free of it. `doup_cli` imports it. Its public API, all in `package doupselfupdate`:

```go
type Options struct {
	Repo       string        // default "brad-jones/doup-openspec"
	APIURL     string        // default "https://api.github.com"
	Token      string        // sent only to APIURL
	UserAgent  string        // eg "doup/0.2.0", sent with every request
	HTTPClient *http.Client  // default: a clone of http.DefaultTransport (so HTTPS_PROXY works) with a 30 second response header timeout
	Verifier   Verifier      // default: the sigstore-go verifier (D3)
	GOOS, GOARCH string      // default: runtime's
}
type Release struct { Version *semver.Version; URL string; Asset *Asset } // Asset nil when none for the platform
type Asset struct { Name, URL string; Size int64; Digest string }        // Digest eg "sha256:<hex>", may be empty
type Verifier interface { Verify(ctx context.Context, bundle []byte, sha256 []byte) error } // one bundle, against an archive's digest

func New(opts Options) *Client
func (c *Client) Latest(ctx context.Context) (*Release, error)
func (c *Client) Download(ctx context.Context, a *Asset, progress func(read int64)) ([]byte, error) // checks Digest
func (c *Client) Verify(ctx context.Context, archive []byte) error
func Unpack(a *Asset, archive []byte) ([]byte, error)
func Executable() (string, error)                    // os.Executable, resolved through symlinks
func CheckWritable(exe string) error
func Install(ctx context.Context, exe string, executable []byte, version string) error
func CleanUp(exe string)                             // deletes .doup-old-* beside exe, best effort
func ManagedBy(exe string) string                    // "" when unmanaged
func IsDevelopment(version string) bool              // "0.0.0-dev", or a version that isn't semver
```

Versions are compared with `github.com/Masterminds/semver/v3`, already in the workspace through `doup_config`. Errors
are typed (`RateLimitError`, `CorruptError`, `ProvenanceError`, `NotWritableError`, `BrokenExecutableError`, …) so the
CLI words them as the specs say, & every one names what it's about.

Alternatives: putting this in `doup_core` would pull sigstore-go into the module every plugin's tests build against.
Putting it in `doup_cli/cmd` would leave it untestable through a public API & against `tests/`.

### D2. GitHub's REST API through `net/http`

`Latest` is `GET {APIURL}/repos/{Repo}/releases/latest` with `Accept: application/vnd.github+json` &
`X-GitHub-Api-Version: 2022-11-28`, plus `Authorization: Bearer <token>` when a token is set. `403` & `429` become a
`RateLimitError`; any other non-2xx fails naming the URL & status. The asset is the one named
`doup-{GOOS}-{GOARCH}.tar.gz` (`.zip` when `GOOS` is `windows`), taking `browser_download_url`, `size` & `digest`.

`Download` gets the asset's URL with no `Authorization` header (GitHub redirects it to its blob storage), streams it,
calling `progress` as bytes arrive, then checks the `sha256` digest when there is one. `Verify` fetches attestations
from `APIURL` (with the token), as D3 says. Every request carries `UserAgent`, which the CLI sets to `doup/<version>`, &
the request's context, so an interrupt stops it.

The CLI takes the token from `GITHUB_TOKEN`, else `GH_TOKEN`, & adds it to its `secrets` so it's masked in every log &
error.

Alternative: go-github ([ADR-0026](../../../docs/decisions/0026-talk-to-github-through-its-rest-api-with-go-github.md))
is the platform plugin's client. Two GETs don't justify adding it to the host.

### D3. The sigstore-go verifier

`Verify` hashes the archive, gets `{APIURL}/repos/{Repo}/attestations/sha256:<hex>`, & hands every attestation's bundle
to the `Verifier` until one passes. `403` & `429` are a `RateLimitError`, as for releases. No attestation (GitHub
answers `404` or an empty list) is a `ProvenanceError`, as is every bundle failing, the last failure wrapped. An
attestation whose `bundle` is null is read from its `bundle_url` instead, without a token, & snappy decoded
(`github.com/klauspost/compress/snappy`, already in the workspace), as `gh` does.

The default `Verifier` builds a sigstore-go `verify.Verifier` from the public-good trusted root (`tuf.DefaultOptions()`
with `DisableLocalCache: true`, then `root.GetTrustedRoot`), requiring one SCT, one transparency log entry & one
observer timestamp. It's built lazily, on the first `Verify`, & kept for later calls. `root.GetTrustedRoot` takes no
context, so the build runs on a goroutine & `Verify` returns `ctx.Err()` as soon as the context is done; an abandoned
build finishes or times out in the background, its result discarded. Its TUF fetcher is go-tuf's default, given
`UserAgent` (it goes through `HTTPS_PROXY` like the rest). Each bundle is verified with a policy of the archive's digest
& a certificate identity of issuer `https://token.actions.githubusercontent.com` & SAN regexp
`^https://github\.com/brad-jones/doup-openspec/`, & its statement's predicate type must be
`https://slsa.dev/provenance/v1`. Both the trusted root & the identity are fields of the verifier, so tests construct
one from fixtures.

Unit tests commit a real bundle (the `v0.1.2` `doup-linux-amd64.tar.gz` one) & a `trusted_root.json` under
`src/testdata/`, & check offline that it verifies against that archive's digest, & fails for another digest, for a SAN
of another repo & for another predicate type. Only `tests/` reaches Sigstore's TUF CDN, & checks there that verifying
writes nothing under a temp `HOME` & temp user cache & config dirs.

### D4. Unpacking in memory

`Unpack` reads `.tar.gz` with `compress/gzip` & `archive/tar`, & `.zip` with `archive/zip` over a `bytes.Reader`, &
returns the regular file named `doup` (`doup.exe` for `windows`) at the archive's root. Archives are about 18 MB & the
executable about 35 MB (more with sigstore-go), well within memory, & nothing is written until `Install`.

### D5. Installing

As ADR-0039 says. Concretely, `Install`:

1. writes the executable to `os.CreateTemp(dir, ".doup-new-*")` (with `.exe` on Windows), closes it, & chmods it to the
   old executable's mode (`0o755` if that can't be read);
2. runs it with `--version` under a 30 second timeout, & requires exit status `0` & a trimmed stdout of exactly `doup
   version <version>`, which is what fang prints;
3. renames it over `exe` (on Windows: renames `exe` to `.doup-old-<random>.exe`, renames the new one to `exe`, & renames
   the old one back if that fails);
4. removes the temp file on any failure, so nothing is left beside `exe`.

`CheckWritable` creates & removes a temp file in `exe`'s dir. `Executable` is `os.Executable` then
`filepath.EvalSymlinks`, resolved before anything is replaced (on Linux, `/proc/self/exe` later reads `(deleted)`).
Windows specifics live in `install_windows.go`, the rest in `install_other.go`, by build tag.

Context cancellation is checked before the rename. A rename isn't interruptible, so on Linux & macOS an interrupt either
lands before it (old doup kept) or after (new doup in place), never between. On Windows the first Ctrl+C only cancels
the context, which isn't checked between the two renames, but a second Ctrl+C (which `main` leaves to Go's default,
ending the process) or a forced kill in that moment leaves the old executable under its `.doup-old-` name & nothing at
`exe`. That window is two renames wide, & `self-update/install` names it.

### D6. Recognising package managers

`ManagedBy` lower cases the path, turns `\` into `/`, & returns the first manager whose fragment it contains:

| Fragment                                | Manager      |
| --------------------------------------- | ------------ |
| `/go/bin/`                              | `go install` |
| `/.pixi/`                               | pixi         |
| `/cellar/`, `/homebrew/`, `/linuxbrew/` | Homebrew     |
| `/nix/store/`                           | Nix          |
| `/scoop/`                               | Scoop        |
| `/mise/installs/`                       | mise         |
| `/aquaproj-aqua/`                       | aqua         |

It's a heuristic, so it only ever warns & changes the question's default (`cli/self-update`), never refuses.

### D7. `doup_core.PlanUpgrade` & `(*UpgradePlan).Apply`

```go
type UpgradeOptions struct {
	StartDir string
	Latest   bool
	Registry *doupregistry.Client
	Logger   *slog.Logger
}
type UpgradedPlugin struct {
	Name, Image  string
	FromUse, Use string // Use differs from FromUse only when Latest raised the range
	FromTag      string // "" when it had no lock entry
	Tag, Digest  string
	Status       LockStatus
	NewerRelease string // newest release outside the range, "" when none or once raised
}
type UpgradeReport struct {
	ConfigPath, LockPath       string
	Plugins                    []UpgradedPlugin
	Removed                    []string
	ConfigChanged, LockChanged bool // what Apply writes
	ConfigWritten, LockWritten bool // what Apply wrote
}
type UpgradePlan struct{ /* the edited config, the lock plan & the report */ }
func PlanUpgrade(ctx context.Context, opts UpgradeOptions) (*UpgradePlan, error)
func (p *UpgradePlan) Report() *UpgradeReport
func (p *UpgradePlan) Apply() (*UpgradeReport, error)
```

Under an `upgrade` span, `PlanUpgrade`:

1. loads the config with `loadRepoConfigFile` (so `NoConfigError` as `Lock` gives it) & the lock beside it, & records
   each lockable plugin's `use` & its existing entry's tag (`lock.Find`);
2. lists the tags of every plugin whose `use` has a range, `lockConcurrency` at a time, & works out its newest release
   (`anyRelease.HighestMatchingTag`) & its range's tag (`Range.HighestMatchingTag`). The newest release is newer when it
   exists, isn't in the range, & the range has no tag or it's higher by semver. Without `Latest`, a range with no tag &
   a newest release fails here with a `NoMatchingTagError` whose new `Newest` field names that release, its message
   adding that it exists & `--latest` upgrades to it (`Lock` leaves `Newest` empty, so its message is unchanged);
3. with `Latest`, sets each plugin with a newer release's `Use` to the text before its last `@` plus `@^<newest>`, on
   the in-memory config;
4. calls `planLock(ctx, config, LockOptions{UpgradeAll: true, Registry, Logger})`, which re-resolves every plugin
   against the (possibly edited) config & prunes the old ranges' entries;
5. builds the report from the plan's: `Status` is the plan's, except that a raised plugin (which the plan sees as
   `added`, as its new range had no entry) is `upgraded` when it had an entry before. `ConfigChanged` is whether a range
   was raised, & `LockChanged` the lock plan's `changed`.

`Apply` reaches no registry. It saves the config when `ConfigChanged`, then writes the lock plan (`(*lockPlan).write`),
& returns the report with what it wrote. A lock failure after the config was saved is a `ConfigWrittenError`, as `Add`
gives. So what the CLI shows before asking is exactly what a yes writes. `core/upgrade`'s plan that isn't applied is its
dry run.

Step 2 & step 4 both list a range's tags. That's a second registry request per range, accepted for reusing `planLock`
untouched. Any registry failure is a `PluginLockError` naming the plugin, before anything is written.

Alternatives: adding `Latest` to `LockOptions` would make `Lock` change the config, which `core/lock` says it never
does. A single `Upgrade` with a `DryRun` option, run twice, could write something other than what was shown, if a tag is
published in between.

### D8. The CLI command

`cmd/self_update.go` adds `self-update` with `--yes`/`-y`, `--latest`, `--dir` & a hidden `--continue`, & no positional
arguments (`cobra.NoArgs`). New `app` fields & seams, faked in unit tests:

- `stdin io.Reader`, `terminal func() bool` (stdin & stderr are both terminals, by `github.com/charmbracelet/x/term`,
  already in the module's graph, on `os.Stdin` & `os.Stderr` in `main`);
- `selfUpdater` (an interface over D1's `Client` & the install functions), `executable func() (string, error)`, `probe
  func(ctx context.Context, exe string, args []string) error` & `handOver func(exe string, args []string) error` (D10);
- `planUpgrade func(context.Context, doupcore.UpgradeOptions) (upgradePlan, error)`, where `upgradePlan` is an interface
  of `Report()` & `Apply()`, so tests fake a plan.

`IsDevelopment` decides on the CLI's `version`. The flow, after the terminal check (a usage error, before anything
else):

1. **Unless `--continue`:** `Executable`, then `CleanUp` beside it, then a progress line & `Latest`, & one of: a
   development build, up to date, or no archive for the platform, each a report line on stdout. Otherwise
   `CheckWritable`, a warning naming the manager when `ManagedBy` finds one, the question (default no when managed),
   then progress lines while downloading (naming the archive & its size in MB) & verifying, `Unpack`, `Install`, the
   `updated` report line, & the hand over (D10).
2. **The plugins:** a progress line, then `PlanUpgrade`. When the plan changes nothing, or with `--yes`, it's applied
   straight away & its report is the result. Otherwise the plan's report is shown on stderr, the question is asked, & a
   yes applies it, its report going to stdout. `NoConfigError` is a "no repo config at or above `<dir>`, so no plugins
   to upgrade" line, & success. Any other error fails.

Report lines reuse `writeReportLine`: `updated doup 0.1.2 → 0.2.0 at <path>`, `up to date`, `kept`, `dev build` & `no
archive` for doup; then the plugins in lock report form, with `use go@^0.1 → go@^0.2.0` after a raised one & `0.2.0 is
outside ^0.1, --latest upgrades to it` after a newer release; then the removed entries; then `wrote <path>` or `<path>
is up to date` for each file, or `left the plugins as they were`.

### D9. Plain line questions

`ask(ctx, question, defaultYes)` writes `<question> [Y/n] ` (or `[y/N]`) to stderr & reads a line from `stdin` on a
goroutine, so a cancelled context returns straight away with the context's error. Answers are as `cli/self-update` says;
EOF is no. Questions & the plan before one are written whatever the log level.

Alternative: `charm.land/huh` would look nicer, but adds a TUI dependency for two yes/no questions, & is harder to drive
from tests. `doup init` can revisit this when it needs real forms.

### D10. Handing over

`args` are the arguments `execute` was given (kept on `app`, so tests see their own, not the test binary's `os.Args`),
plus `--continue`. First `probe` runs `exe` with `args` plus `--help`, its output discarded, under a 30 second timeout.
cobra rejects an unknown command or flag before it shows help, so a non-zero exit (or a failure to start) means the new
doup won't accept the hand over. doup then fails, saying it was updated to `<version>` but the plugins weren't upgraded
& to run `doup self-update` again, & doesn't hand over.

Then `handOver` is `handover_unix.go` (`syscall.Exec(exe, [exe, args...], os.Environ())`) & `handover_windows.go`
(`exec.Command` with the process's streams, `signal.Ignore(os.Interrupt)`, then an `exitError{code}` carrying the
child's status, which `execute` returns as the exit status, & which `handleError` doesn't print, as the child already
reported its own error). `exec` never returns on success, so first the command flushes what `teardown` would: it ends
the root span & shuts telemetry down. A failure to start the new doup is wrapped the same way as a failed probe.

## Risks / Trade-offs

- [The binary grows by 10 to 18 MB] → Accepted in ADR-0038. Measured once implemented & noted in
  `projects/doup_selfupdate/README.md` (task 8.1).
- [Sigstore's TUF CDN or GitHub's attestations API is down or changes] → self-update fails closed, with the error, & can
  be retried; the release page link lets a user install by hand. `tests/` catches API changes.
- [GitHub's anonymous rate limit (60 requests an hour)] → each self-update makes two or three API requests. A token is
  used when set, & the error says to set one. CI's integration tests get the workflow's `GITHUB_TOKEN` (task 8.2), as
  four jobs share runner IPs.
- [The first release with `self-update` can't hand over to an older latest release] → never happens in use, as the
  latest is always at least the running version. The probe turns it into a clear error, which the end to end test that
  installs over an old version asserts until a release with `self-update` is out (task 7.4).
- [The `--continue` contract is broken by a later release] → ADR-0039 records it, the probe catches it, & `doup_cli`'s
  unit tests pin the handed over arguments.
- [Windows replacing is only tested in tier 2 CI] → CI's Windows jobs only run integration tests, so every test that
  installs over a file is in `doup_selfupdate/tests/`, needing no network or Docker, & runs on `windows-amd64`
  ([ADR-0032](../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)).
- [`ManagedBy` misses a manager, or flags a path that isn't one] → it only warns & changes a default.
- [The provenance policy accepts any workflow & branch of doup's repo] → it matches `gh attestation verify --repo` & the
  Action, & keeps working if the workflow or branch is renamed. ADR-0038 records why.

## Migration Plan

None needed. Rolling back is reverting the change: no file format, cache or config changes. A doup that already replaced
itself with a release is simply that release.
