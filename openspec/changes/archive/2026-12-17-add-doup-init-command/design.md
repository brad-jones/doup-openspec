# Design

## Context

See [proposal.md](proposal.md) for why, & the [core/init](specs/core/init/spec.md), [cli/init](specs/cli/init/spec.md) &
[git/repositories](specs/git/repositories/spec.md) specs for what. The Rust original is
[`projects/core/src/init`](https://github.com/brad-jones/doup/tree/master/projects/core/src/init) (discovery, catalogs,
schedule, rendering, writing) &
[`projects/cli/src/commands/init`](https://github.com/brad-jones/doup/tree/master/projects/cli/src/commands/init) (the
questions, built on cliclack). Its split, core knows things & the CLI asks questions, is kept.

Most of what `init` needs already exists:

| Piece                                                   | What it gives `init`                                                                                                                      |
| ------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| [`doup_git`](../../../projects/doup_git/)               | `DiscoverLocal` (root & origin, `NotARepoError`, `NoOriginError` carrying the root), `ParseRemoteLocation`, `RedactURL`                   |
| [`doup_config`](../../../projects/doup_config/)         | `LocateFile`, `FromYAML` (schema validation), `ParsePluginRef` (short names), `Range.HighestMatchingTag`, `BotSecret`, `LoadBotOrDefault` |
| [`doup_core`](../../../projects/doup_core/)             | `Add`'s pinning of an unversioned plugin, `planLock` & `lockPlan.write`, `UpdateLocal` with `Options.DryRun` & `Options.Bot`              |
| [`doup_selfupdate`](../../../projects/doup_selfupdate/) | `IsDevelopment` & `Client.Latest`, to find the latest doup release for a development build                                                |
| [`doup_cli`](../../../projects/doup_cli/)               | `a.terminal`, `a.secrets` (masking), `newProgress`, `writeReport`, `loadBot`, `exitError`, & the `run*` seams unit tests swap for fakes   |

Two gaps shape the design:

- `planLock` finds the lock beside `config.LockPath()`, which is empty for a config that isn't loaded from a file.
  `init` must plan the lock of a config before writing it.
- Nothing lists a checkout's files the way git sees them.

Constraints from the ADRs: the command is a thin cobra command
([ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md)) asking its questions with huh
([ADR-0040](../../../docs/decisions/0040-ask-interactive-questions-with-huh.md)); plugins only ever see the token
through the proxy ([ADR-0005](../../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md)); plugin
references & pins are [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)'s; git
is driven through its CLI ([ADR-0019](../../../docs/decisions/0019-drive-git-through-the-git-cli.md)); & the action &
schema are pinned to a release under one version
([ADR-0034](../../../docs/decisions/0034-ship-a-node24-github-action-that-runs-the-doup-release-it-was-built-with.md),
[ADR-0035](../../../docs/decisions/0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)).

## Goals / Non-Goals

**Goals:**

- Every `core/init` scenario is tested in `doup_core` against a fake registry, every `git/repositories` scenario in
  `doup_git`, & every `cli/init` scenario that doesn't need a real terminal in `doup_cli/cmd`, with the questions
  answered by a fake. Tests that run git (`ListFiles`, `DiscoverInit`) go in the `doup_git/tests` & `doup_core/tests`
  modules, through the public API, as `DiscoverLocal`'s already do; `Init`'s unit tests build an `InitDiscovery` by hand
  over a temp dir, & detection is unit tested from a given file list.
- `doup add` & `doup lock` behave exactly as before; their tests pass unchanged.
- The binary is tested end to end for the terminal requirement.

**Non-Goals:**

- Driving huh itself in tests. Its forms are exercised by hand; the logic around them is tested through the fake.
- An accessible (screen reader) mode, progress events from `Init`, or pinning the action or `create-github-app-token` to
  a commit SHA.

## Decisions

### D1. `doup_core` owns discovery, the catalogs, rendering & writing

New files in `doup_core/src/`, re-exported from `lib.go`:

- `init.go`: `DiscoverInit(ctx, dir) (*InitDiscovery, error)` & `Init(ctx, InitOptions) (*InitReport, error)`.
  - `InitDiscovery`: `Root`, `Origin` (redacted, "" when none), `Location *RemoteLocation` (from `ParseRemoteLocation`),
    `Platform *PlatformInfo` (detected), `Ecosystems []DetectedEcosystem`, `ExistingConfig` (from `LocateFile` at the
    root, "" when none). Every path in `InitDiscovery` & `InitReport` other than `Root` is relative to `Root`, with `/`,
    eg: `doup.json` or `.github/workflows/doup.yaml`.
  - `InitOptions`: `Discovery`, `Plan InitPlan`, `Version` (a doup release, eg `0.2.0`), `Registry`, `Logger`. A
    `Version` that isn't a released semver version (it doesn't parse strictly, or has a pre-release, eg `0.0.0-dev`) is
    rejected before anything else, with `doup_config`'s semver parsing, as `doup_core` doesn't import `doup_selfupdate`.
    `doup_core` exports this check as `IsRelease(version)`, so the CLI uses the same one (D9).
  - `InitPlan`: `Platform InitPlatform` & `Ecosystems []string` (short names).
  - `InitReport`: `ConfigPath`, `Removed []string` (configs & a `doup.yml` workflow), `Plugins []string` (`use`s,
    platform first), `CIFiles []string`, `Lock *LockReport`.
- `init_catalog.go`: `Platforms []PlatformInfo{Name, Label, Hosts}` (just `github`) & `Ecosystems []EcosystemInfo{Name,
  Label, Manifests}` (just `go`, `go.mod` & `go.work`), & detection. A new official plugin is a new entry.
- `init_github.go`: `GitHubSettings{Repository, APIURL string; Actions *GitHubActions}`, `GitHubActions{Schedule;
  TimeZone string; App *GitHubApp}` (nil `App` is the workflow's own token), `GitHubApp{ClientID, PrivateKey
  ActionsRef}`, `ActionsRef{Vars bool; Name string}` & `ParseActionsRef`, `FindGitHubApp(root)` (parsing workflows with
  `go.yaml.in/yaml/v4`, already in `doup_core`'s module graph & made a direct requirement), `DefaultAPIURL(host)`,
  `ValidateRepository`, `ValidateAPIURL`, `ValidateTimeZone`, & the workflow's rendering.
- `init_schedule.go`: `Schedule{Kind; Hour int; Day time.Weekday; Cron string}` (`time.Weekday` already numbers Sunday
  `0`, as cron does), `Cron(minute)`, `ValidateCron` & `SpreadMinute(repository)`.

`InitPlatform` is an interface with the exported methods `Info() PlatformInfo` & `LocalSecret() LocalSecret{Name,
Hosts}`, which the CLI calls, & unexported ones (its shared & own `with` entries & its CI files for a version), so only
`doup_core` can implement it; `GitHubSettings` does. This mirrors Rust's `Platform` enum: a second platform is a new
implementation & catalog entry, & the CLI switches on the concrete type for its questions.

_Alternative: put the catalog & rendering in the CLI._ It would make them untestable without the CLI, & a future
non-interactive caller (or the GitHub Action) couldn't reuse them.

### D2. `doup_git` lists files with `git ls-files`

`ListFiles(ctx, root) ([]string, error)` runs `git ls-files -z --cached --others --exclude-standard` in `root`, keeps
the paths that `os.Lstat` says are regular files (dropping deleted tracked files, symlinks & submodule gitlinks),
de-duplicates (a file with merge conflicts is listed once per stage), converts them to `/` & sorts them. A directory
outside a working tree fails with `NotARepoError`, as `DiscoverLocal` does. It uses the package's existing `run` &
`invocation`, so it is unattended & traced like every other git call.

Ecosystem detection matches each listed file's base name against each catalog entry's manifests, then sorts each
ecosystem's manifests by depth then path.

_Alternative: walk the tree with `filepath.WalkDir` & parse `.gitignore` ourselves, or with a gitignore library._
Reimplementing git's ignore rules (nested files, negation, `info/exclude`, `core.excludesFile`) is where bugs hide, &
ADR-0019 already says git's own behavior comes from git.

### D3. Pinning is shared with `Add`

`Add`'s loop that lists an unversioned image's tags & picks `anyRelease.HighestMatchingTag` moves into one helper,
`pinUnversioned(ctx, registry, entries)`, used by both. `Init` parses `github` as `RolePlatform` & each ecosystem as
`RoleEcosystem` with `ParsePluginRef` (so short names expand as everywhere else), pins them, & writes `name@^tag`, or
just `name` when there is no release tag. A registry failure is a `PluginLockError` naming the plugin, as in `Add`.

### D4. The config is rendered as text, then validated

The repo config is written with a `strings.Builder` in the exact layout the spec shows, so its comments, key order &
blank lines are ours. Each value goes through `yamlScalar`, which writes a value as is when YAML reads it back as the
same string (letters, digits & `_ . / @ : $ { } + - ^`, starting with a letter or `$`, not ending in `:`, not a YAML 1.1
boolean or null) & else as a JSON string, which YAML reads the same. The text is then parsed with
`doupconfig.FromYAML[DoupRepoConfigFile]`; failing is a bug, reported as such.

The `$schema` is
`https://raw.githubusercontent.com/brad-jones/doup-openspec/v<version>/projects/doup_config/src/schemas/repo.schema.json`,
which every release tag holds.

_Alternative: build a `DoupRepoConfigFile` & call `ToYAML`._ It can't write comments or put `$schema` first.

### D5. The lock is planned before anything is written

`planLock` takes the lock's path as a parameter instead of reading `config.LockPath()`. Its four callers, `Lock`, `Add`,
`Remove` & `PlanUpgrade`, pass `config.LockPath()`, so they don't change; `Init` passes `<root>/doup.lock`, & plans
against any `doup.lock` already there, so entries the new config still uses are kept. Before planning, `Init` loads
`<root>/doup.lock` with `doupconfig.LoadLock` itself, & wraps any error in an `UnreadableLockError` naming the file &
saying to remove it, rather than silently replacing it, as it may hold pins the user wants to see first. `planLock` then
reads the same, readable, file.

`Init` then does, in order, stopping at the first failure:

1. Check the plan (a platform, at least one ecosystem, each in the catalog, de-duplicated) & the version.
2. Pin every plugin (D3), render & validate the config (D4), render the CI files, & plan the lock (D5). Nothing is
   written yet, so any failure leaves the repo untouched.
3. Check `ctx` once: if it is done, return its error, having written nothing. From here on `ctx` isn't checked again, so
   writing is never stopped half way by a cancellation.
4. Write `doup.yaml`, remove each of `doup.json` & `doup.yml` present at the root, write each CI file (creating
   `.github/workflows`, & removing `.github/workflows/doup.yml`), then `lockPlan.write()`.

A failure in step 4 after `doup.yaml` is written is an `InitWriteError` listing every file already written & removed,
the file that failed, & the cause; when it is the lock that failed, its message also says `doup lock` retries.

### D6. The workflow is rendered as text, pinned by tag

The workflow is rendered with a `strings.Builder`, exactly as the spec shows, from this repo's own
`.github/workflows/update.yaml` & the permissions `projects/doup_action/README.md` documents for each kind of token. The
action is `brad-jones/doup-openspec@v<version>` & the app step `actions/create-github-app-token@v3`, both by tag, as a
release tag is a valid action ref (release/artifacts) & `init` can't look up commit SHAs offline. The `timezone` line is
left out when `TimeZone` is "".

### D7. Each repo's minute is a hash of its repository

`SpreadMinute` is the first two bytes of the SHA-256 of `owner/name`, big-endian, modulo 60, as in Rust doup. It is
stable across runs & machines, & spreads evenly.

### D8. Time zones are checked with Go's time zone database

`ValidateTimeZone` accepts a name `time.LoadLocation` loads, other than "" & `Local`. The CLI imports `time/tzdata` so
the check is the same on every OS, Windows & scratch containers included (about 450 KB). The machine's time zone, the
default answer, comes from a `machineTimeZone func() string` seam on `app`, whose default is `localTimeZone(getenv,
readlink)`, unit tested with fakes. It is `TZ` (without a leading `:`) when it is valid, else the name after `zoneinfo/`
in the target of the `/etc/localtime` symlink when valid, else `UTC`. Windows falls back to `UTC`. The CLI turns `UTC` &
`Etc/UTC` into "".

_Alternative: check only the shape, as Rust doup did._ It accepts names like `Mars/Base` that GitHub then rejects.

### D9. The CLI asks through a small `prompter` interface

`doup_cli/cmd/init.go` (the command & flow), `init_github.go` (GitHub's questions, summary rows & next steps),
`init_token.go` (the dry run's token) & `prompter.go` (the interface & its huh implementation).

`prompter` has `confirm`, `selectOne`, `selectMany`, `input` (with default, placeholder & a validator), `password`,
`note`, `info`, `warn`, `success`, `errorf` & `spin`. The huh implementation runs each question as its own form with
`RunWithContext`, reading the app's stdin & writing to its stderr, & styles the message lines with lipgloss. Every form
gets a keymap whose `Quit` is bound to both `ctrl+c` & `esc` (huh binds only `ctrl+c` by default), & selects &
multi-selects have filtering turned off, as they hold only a few options & Esc would otherwise clear a filter.
Validators trim spaces & call `doup_core`'s checks. A unit test fake answers from a script & records every question &
message, so the flow is tested without a terminal.

`spin(ctx, title, fn func(ctx) error) (err error, interrupted bool)` doesn't use huh's spinner: that runs bubbletea,
which puts the terminal in raw mode, so Ctrl+C becomes a key press that returns straight away without cancelling or
waiting for its action. Instead `spin` draws its own frames on stderr with a ticker, leaving the terminal as it is, so
Ctrl+C stays a signal that `notifyContext` turns into a done context. It runs `fn` in a goroutine with that context,
always waits for `fn` to return, & returns `fn`'s own error & whether the context was done by then. So "Cancelled" is
never shown while `Init` is still running. The CLI handles the three outcomes:

- not interrupted: `fn`'s error, if any, is a failure as usual;
- interrupted & `Init` failed (a cancellation it saw before writing, D5 step 3, eg: a `PluginLockError` wrapping
  `context.Canceled`): "Cancelled" & exit 130, nothing written;
- interrupted & `Init` succeeded (the signal came once writing had started): the files are written, so they are listed,
  the dry run is skipped with a warning, & the next steps are shown, exiting 0.

`newApp` gains the seams `newPrompter`, `runDiscoverInit`, `runInit`, `latestRelease` & `machineTimeZone`; the existing
`runLocal` serves the dry run.

Flow, as `cli/init` specifies: terminal check (the existing `a.terminal`) → `DiscoverInit` → replace existing config? →
platform → GitHub questions → ecosystems → summary & confirm → spinner: release version (doup's own, or `latestRelease`
for a development build, ie: any version `Init` would reject, a pre-release such as `0.2.0-rc.1` included, rather than
`doupselfupdate.IsDevelopment`'s narrower test, found with `Client.Latest`) then `Init` → files written → dry run → next
steps → "All set!".

### D10. Cancelling is an exit code before writing, & a skipped dry run after

Before `Init` has written anything, `huh.ErrUserAborted`, or a done context (a signal, see `notifyContext`), from any
question or the spinner, makes `init` say "Cancelled" & return `&exitError{code: 130}`, which the root command exits
with without printing anything more. Declining to replace a config or to write the files is not a cancellation: it says
so & returns nil.

Once `Init` has succeeded the files are written, so a cancellation of the dry run's questions, or a done context during
the dry run, only skips (or stops) the dry run with a warning. The next steps are still shown & `init` returns nil. As
`notifyContext` stops listening after the first signal, a second Ctrl+C still ends the process straight away.

### D11. The dry run gets its token as a bot secret

The dry run loads the bot config with `loadBot(true)`. When it has no `github_token` secret, the token flow asks, in
order, to use `GITHUB_TOKEN`, then `GH_TOKEN` (from `a.getenv`), then `gh auth token --hostname <host>` (run with
`exec.CommandContext`, skipped when `gh` is missing or fails; the host is `github.com`, or the origin's host on an
Enterprise Server), then for a pasted, hidden token. The token is added to `a.secrets` before anything else is done with
it, & set as `bot.Secrets["github_token"] = BotSecret{Value, Hosts: platform.LocalSecret().Hosts}`.

`a.runLocal(ctx, root, Options{Bot, Version: version, DryRun: true, Logger, CacheDir, Observer})` then runs, with
`newProgress` on stderr when progress is shown, & its report is written with `writeReport` to stderr. An error, or a
failed repo, is reported with the hint & doesn't fail `init`.

The clone uses the user's own git setup (or the bot config's shared auth), exactly as `doup update --local` does. The
token is not given to git as well, as the action does, because the user already cloned the repo with their own setup, &
a token for GitHub's API needn't be a token for git.

### D12. Everything goes to stderr

huh, the message lines, the summary, the progress & the dry run's report are all written to stderr, which `init` already
requires to be a terminal. Stdout stays empty, as `cli/init` specifies.

## Risks / Trade-offs

- [huh renders over the same stderr that `-v` logs go to, so logs can tear a question] → Questions are only on screen
  while waiting for input, when nothing else runs. Logs from resolving & the dry run appear between questions.
- [The workflow pins the action & `create-github-app-token` by tag, which can be moved] → Documented; the repo's own
  doup run (or Dependabot/Renovate) can pin them to SHAs later. Pinning by SHA would need a network lookup `init`
  doesn't otherwise make.
- [A development build needs the network to find the latest release before writing] → It fails before writing anything,
  naming the cause. Released builds never need it.
- [On GitHub Enterprise Server, `brad-jones/doup-openspec` may not be available to Actions] → Out of scope; the user can
  decline the workflow & run doup however their server allows.
- [Windows defaults the time zone to UTC] → The answer can be typed, & is validated with the embedded database.
- [`time/tzdata` grows the binary by about 450 KB] → Accepted, for a check that behaves the same everywhere.

## Migration Plan

Nothing to migrate. Rolling back is reverting the change: `doup init`, `ListFiles`, the `Init` API & the huh dependency
go away, & `planLock` takes its path from the config again.
