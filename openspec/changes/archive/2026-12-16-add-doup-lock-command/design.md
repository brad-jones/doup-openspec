# Design

## Context

See [proposal.md](proposal.md) for why. Everything below the CLI already exists:

| Piece                                               | What it gives `doup lock`                                                                                                                           |
| --------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`doup_core`](../../../projects/doup_core/)         | `Lock(ctx, LockOptions{StartDir, Upgrade, UpgradeAll, Logger})` → `*LockReport{Path, Plugins, Removed, Written}`, & its errors (`NoConfigError`, …) |
| [`doup_registry`](../../../projects/doup_registry/) | Used by `Lock` when `LockOptions.Registry` is nil: docker config credentials, anonymous fallback, retries, no secrets in errors, logs or spans      |
| [`doup_cli`](../../../projects/doup_cli/)           | The root command: logging, redaction, telemetry & the root span (`cli/logging`), fang's error handler, & a context cancelled on the first Ctrl+C    |

`core/lock` & `config/lock-file` define what locking does. `cli/lock` only adds the command's surface: its flags, report
& exit status.

The registry side was checked while planning: ghcr.io serves `platform-github` & `ecosystem-go` anonymously, with the
tags `0.1.0`, `0.1.1` & `latest` (plus `sha256-…` attestation tags, which a range ignores as they aren't versions), &
each tag resolves to an OCI image index.

Constraints from the ADRs:

- The command is a cobra command on the fang root
  ([ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md)), & stays thin: every decision about
  locking is `doup_core`'s.
- `use` syntax, short names & what is locked are
  [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)'s.
- Registry credentials come only from the docker config
  ([ADR-0029](../../../docs/decisions/0029-talk-to-oci-registries-with-go-containerregistry.md)).

## Goals / Non-Goals

**Goals:**

- Every `cli/lock` scenario that doesn't need a real registry is unit tested in `cmd/`, with `doupcore.Lock` swapped for
  a fake, as `update` does.
- The binary is tested end to end against the real official images, with nothing but the network: no Docker & no token.
- This repo's `doup.lock` is produced by `doup lock` itself.

**Non-Goals:**

- Progress lines. `Lock` emits no events. It is a few registry calls, & `-v`/`-vv` show the registry's logs.
- Loading the bot config. Locking is about a repo config, & its credentials are the docker config's, so nothing in the
  bot config applies.
- Any change to `doup_core`, `doup_config` or `doup_registry`. If implementing shows one is needed, it's a bug in this
  design, to be raised rather than worked around.

## Decisions

### D1. `cmd/lock.go`, a thin command with a swappable `runLock`

`cmd/lock.go` holds `lockCommand()` & `lock()`, & is registered with `root.AddCommand` beside `update`. Like `runUpdate`
& `runLocal`, the app gets a `runLock func(context.Context, doupcore.LockOptions) (*doupcore.LockReport, error)` field,
defaulting to `doupcore.Lock`. The unit tests swap it through the existing `runDoup` helper. `fakes` gains a `lock` func
& `run` a `lock *doupcore.LockOptions`, so a test can capture the options passed & return a canned report or error.

`lock()` builds `doupcore.LockOptions{StartDir: flags.dir, Upgrade: names, UpgradeAll: flags.upgrade && len(names) == 0,
Logger: a.logger}`, calls `runLock`, writes the report & returns any error unchanged, so fang's handler shows it
(masked, whole chain) & the exit status is non-zero. `Registry` is left nil, so core builds the client with the docker
config's credentials.

_Alternative:_ calling `doupcore.Lock` directly & testing only end to end. Rejected, as the usage errors, the report &
the option mapping are cheap to cover as unit tests & slow, network-bound ones would test the same things.

### D2. Flags & arguments: `doup lock [NAME...] [--upgrade] [--dir DIR]`

- `NAME...` are positional, so `doup lock --upgrade go github` reads naturally.
- `--upgrade` is a bool. With no names it upgrades every plugin, as `npm update` & `cargo update` do.
- `--dir` is a string, empty by default (so core starts from the current dir). It is a flag rather than a positional,
  because the positionals are names. The Rust version also used `--dir`.
- `Args` rejects names without `--upgrade` with a usage error (`plugin names are only accepted with --upgrade`), before
  `RunE` runs, so nothing is resolved.
- Unknown names are core's `UnknownPluginError`, raised before any registry is reached. The CLI doesn't check them
  itself, so there is one source of truth for plugin names (an `id`, or else the reference's name).

_Alternatives:_ a repeatable `--upgrade NAME` plus `--upgrade-all` (wordier to type), or `[DIR]` positional with an
optional-value `--upgrade[=a,b]` (cobra then needs the `=`, which is easy to get wrong). Both were weighed while
exploring, & positional names were chosen.

### D3. The report

The report is written by `writeLockReport` (in `cmd/lock.go`), only when locking succeeds, through the same
`colorprofile.Writer` & secrets mask as `update`'s report, & reusing its status styles & padded columns:

```text
  kept      github  ghcr.io/brad-jones/doup-openspec/platform-github:0.1.1@sha256:5b10f7f7…acb7
  added     go      ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.1.1@sha256:9122a7bd…b1ec
  removed           ghcr.io/brad-jones/doup-openspec/ecosystem-bun@^0.1
wrote /repo/doup.lock
```

- One line per `LockReport.Plugins` entry, in report (config) order, with `Status.String()`, the plugin's name & its
  `<image>:<tag>@<digest>`. The digest is shown in full: it's what `doup update` runs, & it can be copied into a `docker
  pull`. (It is shortened above only to fit this page.)
- One line per `LockReport.Removed` entry, which core already formats as `<image>@<range>` or `<image>:<tag>`.
- The last line is `wrote <path>` when `Written`, `<path> is up to date` when not, or `no plugins to lock` when there
  are no plugins & no removed entries & nothing was written.
- `kept` is plain, `added` & `upgraded` use `styleDone` & `removed` uses `styleFaint`, so colour only adds emphasis, &
  the words alone carry the meaning on a non-TTY.

### D4. Errors, logs & cancellation need nothing new

- Core's errors already name the plugin, image & range, & wrap the registry's errors, which hold no credential
  (`registry/auth`). fang's handler, already installed on the root command, masks & prints them on stderr.
- Logs, including the registry's warnings about broken credential helpers, go through `a.logger`, so `-v`, `-q`,
  `--log-format`, `DOUP_LOG` & telemetry export apply unchanged (`cli/logging`).
- The root command's context is cancelled on the first interrupt (`notifyContext` in `cmd/main.go`). Core stops its
  registry calls on cancellation & only writes the lock once every plugin is resolved, so a cancelled lock leaves the
  file as it was.

### D5. End-to-end tests in a new `projects/doup_cli/tests` module

`add-doup-cli` went without a `tests` module because `doup update` needs Docker, GitHub & a token. `doup lock` needs
only the network, so it gets one, following the repo's layout for executables: its own `go.mod`
(`.../projects/doup_cli/tests`), `package tests`, & registered in `go.work`. `task test:integration` then picks it up,
as its path ends in `/tests`.

- **Building the binary.** `TestMain` runs `go build -o <tmp>/doup ./cmd` with its working directory set to the
  `doup_cli` module, which works with & without the workspace. It doesn't import `doup_cli` (a `main` package can't be),
  so the module's own requirements are only what the tests import.
- **Isolation.** Each test gets a temp dir with a `.git` entry (where the config search stops) & its `doup.yaml`, &
  `DOCKER_CONFIG` pointing at an empty temp dir. That way the official images are reached anonymously, whatever the
  developer's or runner's own credentials are.
- **Network.** Like `doup_registry/tests`, the tests are skipped by `go test -short` & otherwise reach ghcr.io. They run
  on every CI leg that runs the integration tests, as they need no Docker.
- **Assertions that don't break on a release.**
  - Tags are checked against `^0\.1\.\d+$`, never as exact versions, & digests against `^sha256:[0-9a-f]{64}$`.
  - Locked digests are checked against the `doup.lock` that was written, & against stdout.
  - The upgrade case seeds a lock pinning `go@^0.1` to tag `0.1.0` with a made-up digest, & `github@^0.1` to another
    made-up one. Then `--upgrade go` must replace the first with a real digest & keep the second byte for byte, which
    also shows the kept plugin's registry wasn't reached.
- **Cases:**
  - a first lock;
  - a re-run that reports up to date & leaves the file's bytes & modification time unchanged;
  - `--dir` from another directory;
  - `--upgrade go`;
  - no repo config;
  - `go@^9` with no matching tag;
  - an image on ghcr.io that doesn't exist.

  Each failure case also checks that the lock is unchanged & the exit status non-zero. Usage errors, the option mapping
  & the report's layout are left to the unit tests.

### D6. Dogfooding: ranges in `doup.yaml` & a committed `doup.lock`

- [`doup.yaml`](../../../doup.yaml) switches `use: github` → `github@^0.1` & `use: go` → `go@^0.1`. Every artifact
  shares one version
  ([ADR-0033](../../../docs/decisions/0033-release-every-artifact-under-one-version-published-by-merging-a-release-pr.md)),
  & a caret on `0.x` stops below `0.2`, where the plugin interface may change, so this repo only moves to a new minor
  version on purpose (`doup lock --upgrade` after editing the range).
- `doup.lock` is written by the freshly built `doup lock` at the repo root & committed. It isn't hand-edited.
- `task run:update` is unchanged. Its `DOUP_REPO_*__USE` overrides name `github:0.0.0-dev` & `go:0.0.0-dev`, which have
  no lock entry (& the lock ignores env overrides anyway), so it still runs the local images through `--allow-unlocked`.
  A `-- --dry-run` run confirms the committed lock doesn't get in its way.

## Risks / Trade-offs

- [ghcr.io is down or rate limits CI] → The registry client retries transient failures with backoff. A sustained outage
  fails the end-to-end tests, as it fails `doup_registry`'s network tests today, & a rerun is the fix.
- [A future release changes the tags the tests see, eg: `0.2.0`] → `^0.1` keeps matching `0.1.x` only, & the assertions
  never name an exact version. If `0.1.x` tags are ever deleted from ghcr.io, the tests must move to a range that
  exists.
- [dprint or lefthook reformats `doup.lock`] → dprint's TOML plugin should only match `.toml` files (& `Cargo.lock`), so
  it shouldn't touch it. A task checks `dprint check` passes with the lock as `doup lock` wrote it, & adds `doup.lock`
  to dprint's `excludes` if not, so the formatter never fights doup's byte-stable output.
- [The committed lock goes stale as releases come out] → Accepted for now. Refreshing it is a manual `doup lock
  --upgrade` until an automated way is added (out of scope, see the proposal).

## Migration Plan

None. Rolling back is reverting the change: the command, the `tests` module & its `go.work` entry, the `doup.yaml`
ranges & the committed `doup.lock`.
