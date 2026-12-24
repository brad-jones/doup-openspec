# doup_cli

The `doup` command: doup's CLI, a thin layer over [`doup_core`](../doup_core/), built with cobra & fang
([ADR-0003](../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md)). It parses flags, loads the bot config,
runs the pipeline, renders its progress & report, & maps the result to an exit status. Every decision about repos,
plugins & pull requests is `doup_core`'s.

It is an executable-only project: just [`cmd/`](cmd/), as nothing imports a CLI, & its end-to-end [`tests/`](tests/).

> **The binary is named `doup`, not `doup_cli`.** This is an exception to the repo's rule that an executable is named
> after its project, because `doup` is the command people type. `task cli:build` writes `bin/doup-<os>-<arch>` (`.exe`
> on Windows).

It has eight commands: `doup init`, `doup update`, `doup rebase`, `doup lock`, `doup add`, `doup remove`, `doup cache` &
`doup self-update`.

## `doup init`

```sh
doup init [--dir DIR]
```

A guided onboarding that sets up the repo checked out at, or above, the current dir (or `DIR`) to have its dependencies
updated by doup, through `doup_core`'s `DiscoverInit` & `Init`. It takes no arguments, & fails with the "not a repo"
error outside a working tree. Its questions are asked with [huh](https://github.com/charmbracelet/huh)
([ADR-0040](../../docs/decisions/0040-ask-interactive-questions-with-huh.md)), so it **needs a terminal on both stdin &
stderr**, & otherwise fails before reading or asking anything, saying to write a `doup.yaml` by hand. There's no
non-interactive mode.

| Flag        | What it does                                                                     |
| ----------- | -------------------------------------------------------------------------------- |
| `--dir DIR` | Sets up the repo checked out at, or above, `DIR`, writing its files at its root. |

**The questions**, each suggesting an answer from what it finds in the repo. Every typed answer is checked as it's
given, ignoring leading & trailing spaces, & asked again with the reason until it's valid:

1. When the repo already has a repo config (`doup.json`, `doup.yaml` or `doup.yml`): replace it? Defaults to no, which
   writes nothing & ends successfully, saying `doup add` & `doup remove` change its plugins.
2. Which platform hosts the repo: GitHub, the only one today, preselected when the origin is on `github.com`. It says
   what it detected, or warns it couldn't tell, or that the repo has no origin.
3. For GitHub: the `owner/name` repository pull requests are opened in, defaulting to the origin's path. For an origin
   on another host, the REST API URL of the GitHub Enterprise Server, suggesting `https://<host>/api/v3`. Without an
   origin, or with a local path one, whether the repo is on github.com (default yes), & if not, the API URL.
4. Whether to run doup on a schedule with GitHub Actions (default yes). When `.github/workflows/doup.yaml` or `doup.yml`
   exists, whether to replace it (default no, which keeps it & writes no workflow). Then how often: daily (the default),
   weekly (on a day, Monday by default), hourly or a custom 5 field cron expression. Daily & weekly ask for the hour, 0
   to 23, defaulting to 4: doup picks the minute from the repository's name, so repos don't all run at once. Then the
   IANA time zone, defaulting to the machine's (`TZ`, else `/etc/localtime`, else `UTC`; checked with Go's time zone
   database, embedded in doup); `UTC` & `Etc/UTC` write no time zone.
5. Whether doup opens pull requests as a GitHub App, defaulting to yes only when an existing workflow already mints a
   token with `actions/create-github-app-token`, which it says. Then the secret (or `vars.NAME` variable) holding its
   client ID & the secret holding its private key, defaulting to that app's, else `secrets.DOUP_APP_CLIENT_ID` &
   `secrets.DOUP_APP_PRIVATE_KEY`. Declining warns that pull requests opened with the workflow's own token don't run
   their checks.
6. Which ecosystems to keep up to date, at least one, preselecting those whose manifests git sees, eg: `Go (found
   go.work & 2 more)`.
7. A summary of the answers, the files to write & any to remove, & whether to write them (default yes). Declining writes
   nothing & ends successfully.

**The files**: while a spinner shows, every plugin is pinned to a caret range on its highest release (as `doup add`
does) & the config is locked, all before anything is written, so a failure writes nothing. They're pinned to this doup's
release, or the latest doup release for a development build (any version that isn't a release, eg: `0.0.0-dev` or
`0.2.0-rc.1`, found on GitHub's API with `GITHUB_TOKEN`, else `GH_TOKEN`, when set). Then it writes `doup.yaml` (with
comments, a `$schema` & the shared `github_token: ${secret:github_token}`), removes `doup.json` & `doup.yml` at the
root, writes `.github/workflows/doup.yaml` (removing `.github/workflows/doup.yml`) when asked, & `doup.lock`. It lists
the files written (`doup.lock` only when it changed) & removed, & the plugins.

**The dry run**: when the repo has an origin, it offers (default yes) a dry run, the same as `doup update --local
--dry-run`, with its progress & report on stderr. It uses the bot config's `github_token` secret when there is one.
Otherwise it says why a token is needed & where it's sent, then offers in turn `GITHUB_TOKEN`, `GH_TOKEN` & the GitHub
CLI's token (`gh auth token --hostname <host>`), then asks for one to be pasted, hidden; an empty answer skips the dry
run. The token is only ever sent to GitHub's hosts (`api.github.com`, `github.com` & `*.githubusercontent.com`, or the
Enterprise Server's API host) through the proxy, & is masked in every question, message, log & error. The clone uses
your own git setup, as `doup update --local` does. A failing dry run is reported with the hint `doup update --local
--dry-run -v`, & `init` still succeeds.

**Next steps**, numbered: commit the files written; with a GitHub App, set its two references (eg: `gh secret set NAME`,
or `gh variable set NAME`) unless they're the found app's, & give it Contents & Pull requests write & Attestations read;
with the workflow's own token, allow Actions to create pull requests; on an Enterprise Server, set
`GITHUB_DOT_COM_TOKEN` so the action can verify doup's provenance; run the workflow with `gh workflow run doup.yaml` (or
a kept one by its file name); & read more about doup. Without GitHub Actions, it says to run doup somewhere, eg: with
its GitHub Action.

Everything, questions included, is written to stderr. stdout stays empty.

### Init exit statuses

| Status | When                                                                                                                                                |
| ------ | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `0`    | It finished, including when declining to replace a config or to write the files, & whatever came of the dry run.                                    |
| `1`    | No terminal, not a repo, an argument, finding the latest release for a development build, resolving a plugin, an unreadable `doup.lock` or writing. |
| `130`  | Cancelled before the files were written.                                                                                                            |

A failure shows its whole chain of causes on stderr. **Cancelling**: Ctrl+C or Esc at a question, or Ctrl+C (an
interrupt or termination signal) while resolving, before the files are written stops every registry request & ends
`init` saying `Cancelled`, once resolving has stopped, writing nothing, with status `130`. Once writing has started a
signal doesn't stop it: every file is written. After that, cancelling the dry run's questions, or a signal during the
dry run, only skips (or stops) the dry run with a warning, & `init` still shows the next steps & exits with `0`. A
second Ctrl+C ends doup straight away.

## `doup update`

```sh
doup update [--local [DIR]] [--dry-run] [--allow-unlocked]
```

Updates the dependencies of every repo of the bot config (`doupbot.{json,yaml,yml}` & `DOUP_BOT_*` env vars, see
[`doup_config`](../doup_config/)), opening, updating & closing pull requests.

| Flag               | What it does                                                                                                                                          |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--dry-run`        | Works out every action without carrying any out: nothing is pushed & no pull request is touched. Actions are reported as planned or skipped.          |
| `--local [DIR]`    | Updates only the repo checked out at, or above, `DIR` (the current dir by default), see [Local mode](#local-mode).                                    |
| `--allow-unlocked` | Runs a plugin whose `use` has an exact tag missing from `doup.lock` as the image the container runtime already has under that tag. It's never pulled. |

`DIR` is a positional argument, only accepted with `--local`, so both `--local ../app` & `--local` work. Without
`--local`, the bot config must have at least one repo.

Both modes keep the proxy's response cache in `<cache dir>/proxy`, `<cache dir>` being `DOUP_CACHE_DIR` or the OS
default, see [`doup cache`](#doup-cache). Without either, `doup update` fails before anything runs, saying to set
`DOUP_CACHE_DIR`.

### Local mode

`doup update --local` is for trying out a `doup.yaml` change before committing it:

- The repo's `doup.yaml` & `doup.lock` are read from the checkout as they are, uncommitted changes included, & may
  reference any env var.
- Its dependencies are updated in a fresh clone of its `origin`'s default branch, so unpushed commits & stray files
  never end up in an update, & the checkout is never changed.
- A bot config is optional. When it has a repo that is the same repo as `origin` (by host & path, whatever the
  transport), that repo's auth & `DOUP_REPO_<index>_*` overrides are used, eg: to push to an SSH checkout's repo over
  HTTPS with a token.
- Without `--dry-run`, pull requests really are opened, so the platform plugin needs credentials.

Not being in a git working tree, a repo without an `origin` & a repo config that can't be loaded all fail before
anything runs, without a report.

### Unlocked local images

Plugins only run what `doup.lock` pinned. To try out a plugin image built locally, give its `use` an exact tag (eg:
`go:0.0.0-dev`) & pass `--allow-unlocked`: the plugin runs the image the runtime has under that tag, pinned to its local
image ID. A range, or a tag the runtime doesn't have, still fails the repo as not locked.

### Progress

While it runs, `doup update` shows its progress on **stderr**, from the events `doup_core` reports
([ADR-0030](../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md),
[ADR-0042](../../docs/decisions/0042-report-slow-work-as-generic-task-events.md)), **live** or **plain**
([ADR-0043](../../docs/decisions/0043-draw-progress-live-in-a-terminal-and-as-log-records-elsewhere.md)), as the global
`--progress` flag says:

| `--progress`     | Progress                                                                                       |
| ---------------- | ---------------------------------------------------------------------------------------------- |
| `auto` (default) | Live when stderr is a terminal that can redraw (not `TERM=dumb`) & logs are human, else plain. |
| `tty`            | Live, even into a file.                                                                        |
| `plain`          | Plain, even on a terminal.                                                                     |

**Live**, only results become permanent lines: the run's start, each update available, each branch that couldn't be
compared, each pull finished, each action planned (dry runs only) & finished, each repo finished & the run's end. Below
them, a region is redrawn in place as the run goes, & cleared before the report. For a run of up to 5 repos it has a row
per pull in progress, with a bar per part downloading (a bouncing bar when the part's size is unknown), a row per repo
in progress (its stage, its lookup count, branches inspected or, in execute, its actions done, failed & queued, & how
long it's taken), & a summary line. Below a repo in execute, each action being carried out has a row with its step & how
long it's been carried out, & while its plugin runs a tool or logs, a row below with the tool's command & the latest
line it wrote
([ADR-0044](../../docs/decisions/0044-stream-tool-output-to-the-hosts-logs-and-to-progress-as-an-actions-latest-line.md)).
Actions waiting their turn (`concurrency.apply_updates`) are only counted. Every line of every tool is logged at debug,
so `-vv` shows them all, above the region. For 6 repos or more it is a single line summing the run up, actions included.
Rows are cut to the terminal's width & the region to its height. Log records (eg: with `-v`) are written whole above the
region. After a first Ctrl+C, the region says the run is stopping until it's cleaned up.

```text
doup 0.0.0-dev: updating 2 repos
◆ ghcr.io/acme/go:1 pulled 38.0 MiB in 1.9s
▲ https://github.com/acme/app.git go golang.org/x/sync 0.7.0 -> 0.8.0
◆ https://github.com/acme/app.git done: create PR: go golang.org/x/sync 0.7.0 -> 0.8.0 (next) https://github.com/acme/app/pull/12
⠋ github.com/acme/api  lookup    ▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌▌░░░░░░░░ 23/40  1 update  3.8s
⠋ github.com/acme/web  execute   4/15 actions, 1 failed · 9 queued  9.1s
    ⠴ golang.org/x/text v0.45.0  apply    2.0s
      ╰ go mod tidy go: downloading golang.org/x/mod v0.31.0
    ⠹ golang.org/x/sys v0.51.0   push     1.0s
1/3 repos done · 9.2s
```

**Plain**, eg: in CI, each event is a record in the log format, timestamped, as human log records are there too, so
stderr is one stream of records. With `--log-format json`, each is a JSON object with an `event` attribute naming the
event (eg: `update_available`), so it can be told from a log record. Durations are `took_ms` & sizes `bytes`. Failures
are `ERROR` records, & a branch that couldn't be compared or a tool that didn't exit with code 0 a `WARN`. An action
gets a record when it starts being carried out, & a tool its plugin runs gets a `WARN` `tool finished` record only when
it didn't exit with code 0, with its image, command, `dir` (the working dir it ran in, inside its container), exit code
(when it has one) & `took_ms`.

```text
2026-12-18T14:19:40.781+11:00 INFO  run started version=0.0.0-dev repos=1 dry_run=false local=true
2026-12-18T14:19:40.782+11:00 INFO  stage repo=https://github.com/acme/app.git stage=clone
2026-12-18T14:19:41.684+11:00 INFO  pull started image=ghcr.io/acme/go:1
2026-12-18T14:19:43.546+11:00 INFO  pull finished image=ghcr.io/acme/go:1 bytes=39845888 took_ms=1862
2026-12-18T14:19:43.998+11:00 INFO  update available repo=https://github.com/acme/app.git plugin=go dependency=golang.org/x/sync current=0.7.0 next=0.8.0
2026-12-18T14:19:48.311+11:00 INFO  action finished repo=https://github.com/acme/app.git action="create PR: ..." outcome=done url=https://github.com/acme/app/pull/12
2026-12-18T14:19:49.113+11:00 INFO  repo finished repo=https://github.com/acme/app.git took_ms=8332 outcome="1 done"
2026-12-18T14:19:49.164+11:00 INFO  run finished repos=1 not_successful=0 took_ms=8383
```

Plain progress has no record for a branch starting to be inspected, for a task's updates or parts, for a repo's own
tasks (looking up versions, which has its stage's record), or for an action's steps, a tool starting or its output lines
(logged at debug), or a tool that exits with code 0 (its end is logged at debug, with its dir). A pull gets a record
when it starts & one when it finishes, with only a safe reason when it fails: never the runtime's raw diagnostic.

Either way, every repo is named by its origin, its password redacted, & progress is silenced, along with logs, by `-q`,
`-qq` & `DOUP_LOG=error|off`. Progress records follow those rules, not the log level, so they show by default though
they're `INFO`. `doup init`'s dry run shows its progress the same way.

### Previewing the progress

To work on how progress looks without a real run, a build with the `preview` build tag has a hidden `doup
preview-progress [scenario]` command, which plays a scripted, mocked scenario of the events a run reports through the
real renderer, to stderr, then writes a mocked report to stdout. It needs no Docker, network, config or token, & changes
no file. A release build doesn't have it.

```sh
task run:preview-progress                            # the default scenario, typical
task run:preview-progress -- many-repos --speed 4    # twice as fast would be 2; 0 plays it instantly
task run:preview-progress -- --progress plain        # the records CI gets, rather than the live region
task run:preview-progress -- many-repos 2>&1 | cat   # the same, as stderr isn't a terminal
task run:preview-progress -- --list                  # the scenarios
```

The scenarios are `typical`, `many-repos` (8 repos, so the live region is a single line), `pulls`, `long-lookup`,
`failed-pull`, `failed-repo`, `nothing-to-do`, `unknown-total`, `execute` (14 updates applied 2 at a time, their tools
writing output, one failing) & `interrupted` (interrupted part way, as a first Ctrl+C would, so the live region says the
run is stopping) (`--list` says what each shows). They are fixed data in
[`cmd/preview_scenarios.go`](cmd/preview_scenarios.go), the same every time they're played, & a test checks each is a
valid stream of events. `--progress`, `--log-format`, `-q` & the terminal & colour detection apply as they do to `doup
update`. `task test:unit` & `task lint` also run the CLI with the tag, besides without it.

### Report

Once the run ends, the report goes to **stdout**: each repo's actions with their outcome, reason & pull request URL or
error, its dependency errors & its own error. Errors show their whole chain of causes.

```text
https://github.com/acme/one.git
  done          create PR: go golang.org/x/sync 0.7.0 -> 0.8.0 (next)
                No pull request proposes this update yet.
                https://github.com/acme/one/pull/12
  failed        close PR #7: doup/go/old
                The dependency this pull request updates is no longer used, so this pull request isn't needed any more.
                failed to close the pull request (close PR #7: doup/go/old): 403 forbidden
                resource not accessible
  not attempted delete branch: doup/go/old
                Its pull request, #0, is being closed.

https://github.com/acme/two.git
  error         failed to clone the repo: repository not found

2 repos, 2 not successful
```

A repo with nothing to do says `nothing to do`, & a dry run's summary ends with `(dry run)`.

### Exit statuses

| Status | When                                                                                                                             |
| ------ | -------------------------------------------------------------------------------------------------------------------------------- |
| `0`    | Every repo succeeded: no repo error, no dependency error & no failed action.                                                     |
| `1`    | Any repo wasn't successful (after the report is written), the bot config or local checkout couldn't be loaded, or a usage error. |

### Cancelling

The first Ctrl+C (`SIGINT`) or `SIGTERM` cancels the run: repos stop at their next stage, every container, clone &
worktree is removed, & the report of what happened is written before exiting `1`. A second Ctrl+C exits straight away,
without waiting for that cleanup.

## `doup rebase`

```sh
doup rebase [--dry-run] PR_URL
```

Brings the one doup pull request at `PR_URL` up to date with its default branch, as `doup update` would, without
touching any other pull request or branch, through `doup_core`'s `Rebase` (see
[its README](../doup_core/README.md#rebasing-one-pull-request)). It's for a merge queue to fix a doup pull request that
a merge ahead of it left conflicting, without waiting for the next scheduled `doup update`. In a workflow, run it
through the [GitHub Action](../doup_action/README.md) with `args: rebase <PR_URL>`.

| Flag        | What it does                                                                                             |
| ----------- | -------------------------------------------------------------------------------------------------------- |
| `--dry-run` | Works out what would be done to the pull request without doing it: nothing is pushed & it isn't touched. |

- **The repo** is the bot config's repo (which must have at least one) whose origin is on `PR_URL`'s host, at a path
  `PR_URL`'s path starts with, eg: `https://github.com/acme/app.git` or `git@github.com:acme/app.git` for
  `https://github.com/acme/app/pull/42`. Paths are compared case-sensitively, & an SSH host alias never matches.
- **The pull request** is the repo's open doup pull request whose URL, as its platform gives it, is `PR_URL`, ignoring a
  trailing `/`, the query & the fragment.
- It's **rebuilt** on the latest default branch when `doup update` would rebuild it (eg: behind, a newer version, or
  doup changed), **skipped** when it is up to date (nothing is pushed) or someone else pushed to it, & **closed** with
  its branch deleted when it is no longer wanted. A rebase never opens a pull request.

Its progress, report, quiet & log flags, redaction & cancelling are `doup update`'s.

### Rebase exit statuses

| Status | When                                                                                                                                                                                                                                           |
| ------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `0`    | The pull request was found, & every action on it was done or skipped, with no dependency error.                                                                                                                                                |
| `1`    | `PR_URL` isn't a URL, no repo of the bot config has it, it isn't an open doup pull request, its dependency's versions couldn't be looked up, an action failed, the bot config couldn't be loaded, or a usage error (not exactly one `PR_URL`). |

## `doup lock`

```sh
doup lock [NAME...] [--upgrade] [--dir DIR]
```

Pins the image plugins of the repo config (`doup.{json,yaml,yml}`) found at, or above, the current dir to a tag & digest
in the `doup.lock` beside it, which should be committed. `doup update` only ever runs what `doup.lock` pins (see
[Unlocked local images](#unlocked-local-images) for the one exception). The repo config is read as written, ignoring
`DOUP_REPO_*` env overrides, as the lock is for the file, & it is never changed.

| Flag        | What it does                                                                                                       |
| ----------- | ------------------------------------------------------------------------------------------------------------------ |
| `--upgrade` | Resolves every plugin again, even those already locked. With `NAME`s, only those plugins.                          |
| `--dir DIR` | Looks for the repo config in `DIR` & its parents, up to the repo's root, instead of starting from the current dir. |

A plugin's `NAME` is its `id`, or else its reference's name, eg: `go` for `use: go@^0.1`. Names are only accepted with
`--upgrade`, & a name the repo config doesn't have fails before anything is resolved.

Without `--upgrade`, each image plugin is:

- **kept** as locked, without reaching its registry, when it already has an entry, even when a newer version is out;
- **added** when it has no entry: a range (`go@^0.1`) is resolved to its highest matching tag, & an exact tag (`go`, ie:
  `latest`, or `go:0.1.1`) to the digest it points at now.

With `--upgrade`, plugins are resolved as though they had no entry, & reported as **upgraded** when their tag or digest
changed. Entries no plugin uses any more (eg: after editing a range) are **removed**. Plugins pinned to a digest
(`image@sha256:…`) & script plugins aren't locked.

A release of doup also locks the ecosystem plugin `doup:<version>` (`ecosystem-doup`, at doup's own version) that it
adds to every repo to keep these pins up to date, though it isn't in the repo config. A repo that lists an ecosystem
named `doup` pins it itself. A development build adds nothing. After upgrading doup, run `doup lock` to lock it: until
then `doup update` skips it with a warning.

Registry credentials come from the docker config, as `docker login` writes them (`$DOCKER_CONFIG/config.json`, else
`~/.docker/config.json`), exactly as images are pulled. Registries without credentials are used anonymously, which is
enough for the official plugins on ghcr.io.

### Lock report

Once every plugin is locked, the report goes to **stdout**: a line per plugin in config order, then a line per removed
entry. Each line is a mark, what happened, the plugin's `use` & its pin, `<image>:<tag>@<digest>` with the digest cut to
12 hex digits (`doup.lock` holds it in full). Eg: `doup lock --upgrade cargo`:

```text
○ Kept github@^0.1 (ghcr.io/brad-jones/doup-openspec/platform-github:0.1.1@sha256:5b10f7f79f13)
✔ Added go@^0.1 (ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.1.1@sha256:9122a7bd9c35)
✔ Upgraded cargo@^0.1 (ghcr.io/brad-jones/doup-openspec/ecosystem-cargo:0.1.4@sha256:2c1f0a7e9b44)
✔ Removed bun@^0.1 (ghcr.io/brad-jones/doup-openspec/ecosystem-bun:0.1.3@sha256:77ab03d1c5e2)
```

`✔` marks a change & `○` an entry kept as it was. A plugin whose `id` isn't the name its `use` gives is followed by `as
<id>`, eg: `○ Kept go@^0.1 as go-frontend (…)`. A removed entry is named as a `use` would name its image: an official
plugin's short name, any other image's repository. With no image plugins to lock & nothing removed, the report is `No
plugins to lock`.

The report never names the lock file, nor says whether it was written: it is only written when it changed. With `-vv`, a
debug log on stderr says `wrote doup.lock` with its path.

### Lock exit statuses

| Status | When                                                                                                                         |
| ------ | ---------------------------------------------------------------------------------------------------------------------------- |
| `0`    | Every plugin was locked, whether or not the lock changed.                                                                    |
| `1`    | No repo config, an unknown name, no tag in a range, a registry failure, Ctrl+C or a usage error. The lock is left as it was. |

A failure writes no report. Its error names the plugin & shows its whole chain of causes on stderr, eg: a registry that
refuses anonymous access says the image may not exist or may not be public, & that `docker login` gives credentials.

## `doup add`

```sh
doup add PLUGIN... [--dir DIR] [--dry-run]
```

Adds ecosystem plugins to the repo config (`doup.{json,yaml,yml}`) found at, or above, the current dir, like `cargo
add`, then locks the whole edited config into the `doup.lock` beside it, as [`doup lock`](#doup-lock) does. The config
is read as written, ignoring `DOUP_REPO_*` env overrides, & a YAML config keeps its comments & formatting.

| Flag        | What it does                                                                                                       |
| ----------- | ------------------------------------------------------------------------------------------------------------------ |
| `--dir DIR` | Looks for the repo config in `DIR` & its parents, up to the repo's root, instead of starting from the current dir. |
| `--dry-run` | Resolves everything & reports what would be added & locked, without writing either file.                           |

Each `PLUGIN` is written as a plugin's `use` is: a short name for an official ecosystem plugin (eg: `go`), an image,
optionally with a tag, digest or range, or a TypeScript script plugin (`./` or `../`, eg: `./.doup/ecosystems/apm.ts`).
New plugins are added after the existing ecosystems, in the order given:

- A plugin given **without a tag, range or digest** is pinned to a caret range on its image's highest released version,
  eg: `go` is added as `go@^0.1.7`, so `doup lock --upgrade` can move it within that range. Pre-releases & tags that
  aren't versions are ignored. An image without any version tag is added as given, ie: `latest`.
- A plugin given **with** a tag, range or digest (eg: `go@^0.2` or `ghcr.io/acme/doup-foo:1.0.0`) is added as given.
- A **script** (`.ts`, `.mts`, `.js` or `.mjs`) is read from the repo config's dir, as a `use` is & as
  [`doup remove`](#doup-remove) reads one, not from the current dir or `DIR`: so `doup add ./tools/apm.ts --dir
  ../app/tools` adds `../app/tools/apm.ts`. It must exist & be inside the repository (after following symlinks). It is
  added as the path given, cleaned of `.` & `..` parts & with `/` separators (`./.doup/../.doup/apm.ts` is written
  `./.doup/apm.ts`), & is never locked or looked up in a registry.
- A plugin is **present**, & left alone whatever its version, when an ecosystem (or an earlier `PLUGIN`) has the same
  name, the same image or the same script file, eg: `doup add go` over `id: go-frontend` & `use: go@^0.1`. To add a
  second instance on purpose, add it by hand with an `id`.
- A script's **name must be its own**: a script named like an ecosystem with another script file or an image (eg:
  `./tools/go.ts` over `go@^0.1`), or like another `PLUGIN` that isn't the same script file, & an image named like a
  script ecosystem, are rejected, saying to add it by hand with an `id`. This is checked before a plugin is present.
- **Rejected**, before any registry is reached: Python script plugins (not supported yet), the official platform
  plugins, & a plugin whose name is the platform's.

Every new plugin, & the lock of the whole edited config, is resolved before anything is written: plugins already locked
are kept, any without an entry (added or not) are resolved, & unused entries are removed. Only then is the config
written, then the lock. So a failure, eg: a range with no matching tag or a registry that refuses access, for any plugin
leaves both files as they were. When every plugin is present, nothing is resolved or written. Registry credentials come
from the docker config, as for `doup lock`.

### Add report

Once adding succeeds, the report goes to **stdout**: a line per plugin in the order given, with the `use` written & its
pin in the lock (in the [lock report](#lock-report)'s form), then a line, as `doup lock` writes it, for any other change
to the lock, eg: an entry added for a plugin that wasn't locked yet, or an unused entry removed:

```text
✔ Added go@^0.1.7 (ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.1.7@sha256:9122a7bd9c35)
✔ Added ghcr.io/acme/foo (ghcr.io/acme/foo:latest@sha256:77ab03d1c5e2), no version tags, using latest
○ Skipped npm@^2.0, already present
✔ Added github@^0.1 (ghcr.io/brad-jones/doup-openspec/platform-github:0.1.1@sha256:5b10f7f79f13)
```

A present plugin shows the existing `use`, & a plugin pinned to a digest, or a script, has no pin, as it isn't locked.
Entries kept as they were get no line. With `--dry-run` each change's line says `● Would add` (or `● Would remove`) &
the report ends with `Dry run: nothing written`. The report never names the files written; with `-vv`, a debug log on
stderr says `wrote doup.yaml` & `wrote doup.lock` with their paths.

### Add exit statuses

| Status | When                                                                                                                                                               |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `0`    | Every plugin was added or present & the edited config was locked, whether or not anything was written.                                                             |
| `1`    | No repo config, an invalid or rejected plugin, no tag in a range, a registry failure, Ctrl+C or a usage error (eg: no `PLUGIN`). Both files are left as they were. |

A failure writes no report. Its error names the plugin & shows its whole chain of causes on stderr.

## `doup remove`

```sh
doup remove PLUGIN... [--dir DIR] [--dry-run]
```

Removes ecosystem plugins from the repo config (`doup.{json,yaml,yml}`) found at, or above, the current dir, like `cargo
remove`, then locks the whole edited config into the `doup.lock` beside it, as [`doup lock`](#doup-lock) does. The
config is read as written, ignoring `DOUP_REPO_*` env overrides, & a YAML config keeps its comments & formatting: every
other ecosystem keeps its own comments, & the removed ones' comments go with them.

| Flag        | What it does                                                                                                       |
| ----------- | ------------------------------------------------------------------------------------------------------------------ |
| `--dir DIR` | Looks for the repo config in `DIR` & its parents, up to the repo's root, instead of starting from the current dir. |
| `--dry-run` | Checks & resolves everything & reports what would be removed & locked, without writing either file.                |

Each `PLUGIN` is matched against the config's ecosystems:

- By **name** first: an ecosystem's `id`, or the name derived from its `use`, eg: `go`, `acme-doup-npm` or `apm` (for
  `./.doup/ecosystems/apm.ts`).
- Otherwise as a plugin reference **without a version**, read as a `use` is: by image, whatever the ecosystem's version
  or `id` (eg: `ghcr.io/brad-jones/doup-openspec/ecosystem-go`, or `go` over `id: go-frontend` & `use: go@^0.1`), or by
  script path. A script path is read from the config's dir, as a `use` is, not from the current dir or `DIR`, & is
  compared once cleaned, so `./.doup/../.doup/ecosystems/apm.ts` matches `./.doup/ecosystems/apm.ts`.
- A `PLUGIN` that matches no ecosystem is reported as **not present** & skipped. It isn't an error.
- **Rejected**, before any registry is reached: a `PLUGIN` with a tag, range or digest (eg: `go@^0.1`, as plugins are
  removed by name alone), the platform (by name, image or script path) & the official platform plugins, & an image more
  than one ecosystem uses, eg: two instances with different `id`s. That error names each instance, so one can be removed
  by its name.
- Removing **every ecosystem** is rejected, as a repo config needs at least one.
- The config must load, as for `doup lock`. So a script plugin whose file was already deleted can't be removed: the
  error names the missing script. Remove the plugin before its script, or edit the config by hand.

Every `PLUGIN` is checked, & the lock of the whole edited config resolved, before anything is written: plugins already
locked are kept, any without an entry are resolved, & the removed plugins' entries are pruned. Only then is the config
written, then the lock. So a failure, eg: another plugin with no tag in its range, leaves both files as they were. When
every other plugin is already locked, no registry is reached, & when no `PLUGIN` is present, nothing is resolved or
written. Registry credentials come from the docker config, as for `doup lock`, & are only needed when another plugin
isn't locked yet.

### Remove report

Once removing succeeds, the report goes to **stdout**: a line per plugin in the order given, removed with its name in
the config, or not present as it was asked for, then a line, as [`doup lock`](#lock-report) writes it, for any other
change to the lock, eg: an entry added for a plugin that wasn't locked yet, or another unused entry removed:

```text
✔ Removed bun
○ Skipped npm, not present
✔ Removed javascript@^0.1 (ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.1.6@sha256:3e8d41b07a2c)
```

A removed plugin's own lock entry gets no line of its own, & entries kept as they were get none. With `--dry-run` each
change's line says `● Would remove` (or `● Would add`) & the report ends with `Dry run: nothing written`. The report
never names the files written; with `-vv`, a debug log on stderr says `wrote doup.yaml` & `wrote doup.lock` with their
paths.

### Remove exit statuses

| Status | When                                                                                                                                                                                                               |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `0`    | Every plugin was removed or not present & the edited config was locked, whether or not anything was written.                                                                                                       |
| `1`    | No repo config, a config that doesn't load, an invalid or rejected plugin, the last ecosystem, no tag in a range, a registry failure, Ctrl+C or a usage error (eg: no `PLUGIN`). Both files are left as they were. |

A failure writes no report. Its error names the plugin (or, for the last ecosystem, the config) & shows its whole chain
of causes on stderr. Should only the lock's write fail, after the config was written, the error says so & that `doup
lock` retries.

## `doup cache`

```sh
doup cache info
doup cache clear [CACHE...]
```

Shows & clears the caches doup keeps between runs, in **doup's cache dir**: `DOUP_CACHE_DIR` when it is set & not empty
(a relative path is read from the current dir), else the `doup` dir in the OS's per-user cache dir, eg: `~/.cache/doup`
on Linux (`$XDG_CACHE_HOME/doup` when that is set). `doup update` uses the same dir. doup has one cache, **`proxy`**:
the responses the proxy cached for plugins, in `<cache dir>/proxy`. `doup cache` on its own shows its help.

- `doup cache info` writes a line per cache to **stdout**: its name, how many responses it holds, their total size & its
  dir. A size under 1024 bytes is written as `<n> B`, a larger one to one decimal in the largest of `KiB`, `MiB`, `GiB`
  or `TiB` it is at least one of. A cache whose dir doesn't exist yet holds `0 responses` of `0 B`, & nothing is
  created, changed or removed. It takes no arguments.

  ```text
  proxy  12 responses  3.4 MiB  /home/u/.cache/doup/proxy
  ```

- `doup cache clear` empties each `CACHE`, or every cache when none is given, & writes `cleared the <name> cache` to
  **stdout** for each. A `CACHE` that is no cache is a usage error (`"plugins" is no cache, the caches are: proxy`) &
  nothing is cleared. A cache whose dir doesn't exist is already empty, & nothing is created.

Neither needs a container runtime or a config, & both are safe while `doup update` runs: its proxy misses what was
cleared, then caches it again. Plugin & tool images aren't doup's caches: they are kept by the container runtime & are
removed with it, eg: `docker image prune`
([ADR-0037](../../docs/decisions/0037-keep-doups-own-caches-under-one-cache-dir-and-leave-images-to-the-container-runtime.md)).

### Cache exit statuses

| Status | When                                                                                                                                                        |
| ------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `0`    | Every cache was read, or every cache asked for was cleared.                                                                                                 |
| `1`    | A cache that can't be read or cleared, no cache dir (`DOUP_CACHE_DIR` unset & no OS cache dir), Ctrl+C or a usage error (eg: an unknown cache or argument). |

A failure writes nothing to stdout. Its error names the cache & why, eg: `failed to clear the proxy cache: failed to
remove …: permission denied`, & a cache that failed to clear may hold the files it hadn't reached yet: running it again
removes them.

## `doup self-update`

```sh
doup self-update [--yes] [--latest] [--dir DIR]
```

Updates doup to its latest release, then upgrades the plugins of the repo config found at, or above, the current dir (or
`DIR`). The plugins are upgraded whether or not doup was updated. It takes no arguments.

| Flag          | What it does                                                                                      |
| ------------- | ------------------------------------------------------------------------------------------------- |
| `--yes`, `-y` | Answers yes to every question, so nothing is asked. Needed when stdin or stderr isn't a terminal. |
| `--latest`    | Raises each plugin range that doesn't reach its image's newest release to a caret range on it.    |
| `--dir DIR`   | Looks for the repo config in `DIR` & its parents, up to the repo's root.                          |

**Updating doup**, through [`doup_selfupdate`](../doup_selfupdate/):

- The latest release is the one GitHub marks as the latest of `brad-jones/doup-openspec`, never a draft or pre-release.
  GitHub's API is used anonymously, or with `GITHUB_TOKEN` (else `GH_TOKEN`) when set, to lift its rate limit (60
  requests an hour per IP anonymously; a self-update makes two or three). The token is only ever sent to GitHub's API, &
  is masked in every log, report & error.
- Only a release newer than this doup is installed. A development build (`0.0.0-dev`, or a version that isn't semver) is
  never replaced, & a release with no archive for this platform is reported, with its page's URL, & skipped.
- doup first checks it can write to its executable's dir (through a symlink, the file linked to), before downloading
  anything, failing with the release page to download it from by hand when it can't. An executable that looks installed
  by a package manager (`go install`, Homebrew, Nix, Scoop, mise, aqua or pixi) is warned about, as that manager won't
  know it changed.
- **Verifying**: the archive must match GitHub's `sha256` digest of it, & its build provenance is always verified with
  sigstore-go: an attestation from GitHub of that exact archive, a SLSA provenance signed for a GitHub Actions workflow
  of doup's repo & recorded in Sigstore's public transparency log
  ([ADR-0038](../../docs/decisions/0038-verify-self-updates-against-their-build-provenance-natively-with-sigstore-go.md)).
  Anything that fails is never unpacked or run, & there's no way to skip it. Nothing is kept between runs.
- **Replacing**: the new executable is written beside the old, run with `--version` to prove it's the release's version,
  & only then swapped in atomically (on Windows the old one is moved aside to a `.doup-old-` file, which the next
  self-update deletes), so a failure or Ctrl+C at any point leaves the old doup working
  ([ADR-0039](../../docs/decisions/0039-self-update-replaces-doup-in-place-then-hands-over-to-the-new-doup-with-continue.md)).
- **Handing over**: once replaced, the new doup is run with the same arguments plus a hidden `--continue`, which skips
  updating doup & only upgrades the plugins, so they're upgraded with the new release's logic. On Linux & macOS it
  replaces this process (`exec`); on Windows it runs as a child with the same streams, & its exit status is doup's.
  First, doup checks the new doup accepts that, by running it with the same arguments plus `--continue --help`. When it
  can't be started or exits non-zero, doup fails saying it was updated but the plugins weren't upgraded, & to run `doup
  self-update` again. Every release from this one on accepts `--continue`.

**Upgrading the plugins**, through `doup_core`'s `PlanUpgrade`: every image plugin of the repo config, the platform's
included, is re-resolved as `doup lock --upgrade` does, the config read as written (env overrides ignored). A range that
doesn't reach its image's newest release is reported, & with `--latest` raised to a caret range on it in `doup.yaml`
(eg: `go@^0.1` becomes `go@^0.2.0`), its old entry removed from `doup.lock`. Without `--latest`, a range that matches no
tag fails, naming the newer release & `--latest`. Pinned digests, exact tags & scripts are left as they are. No repo
config is nothing to upgrade, which isn't an error.

**Questions**: unless `--yes` is given, doup asks on stderr & reads the answer from stdin, before replacing itself
(`Update doup 0.1.2 to 0.2.0 at <path>? [Y/n]`, defaulting to no for a package managed install) & before writing
`doup.yaml` or `doup.lock`, after showing what would change (the plugins as the report shows them, & `would write
<path>`). A yes writes exactly what was shown, as the upgrade is planned once & then applied. When nothing would be
written, it doesn't ask. `y` or `yes` is yes & `n` or `no` is no, in any case, an empty answer is the default, any other
asks again, & the end of stdin is no. Without `--yes`, & without a terminal on both stdin & stderr, it fails with a
usage error naming `--yes` before contacting anything. Questions, & the package manager warning before the update
question, are shown whatever the log level.

**Progress** lines on stderr say when it checks for a newer doup, downloads an archive (naming it & its size in MB),
verifies it & checks the plugins, hidden with `-q` like every progress line.

### Self-update report

stdout has a line about doup, unless under `--continue`: `updated` (from its old to its new version at its path), `up to
date`, `kept` (when the answer was no), `dev build` or `no archive`. Then a row per locked plugin, `kept`, `added` or
`upgraded`, with its name & its image, tag & full digest, with the tag it was upgraded from, a `use … → …` line under a
raised range, & a `… is outside …, --latest upgrades to it` line under a newer release outside its range, then the
removed entries, & last `wrote <path>` or `<path> is up to date` for `doup.yaml` & `doup.lock`. Declining to write them
says `left the plugins as they were`, & no repo config says `no repo config at or above <dir>, so no plugins to
upgrade`.

```text
  updated     doup 0.1.2 → 0.2.0 at /home/me/.local/bin/doup
  upgraded    go  ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.2.0@sha256:… (from 0.1.3)
                  use go@^0.1 → go@^0.2.0
  removed         ghcr.io/brad-jones/doup-openspec/ecosystem-go@^0.1
wrote /repo/doup.yaml
wrote /repo/doup.lock
```

The first line is written by the doup that updated itself, the rest by the new doup it handed over to.

### Self-update exit statuses

| Status | When                                                                                                                                                                                                                                               |
| ------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `0`    | It finished, whatever was updated, kept or declined, including with no repo config.                                                                                                                                                                |
| `1`    | Finding the release (eg: GitHub's rate limit, saying to set `GITHUB_TOKEN`), a dir that isn't writable, a corrupt or unverifiable archive, a new executable that doesn't work, a failed hand over, upgrading the plugins, Ctrl+C or a usage error. |
| other  | After a hand over on Windows, the new doup's exit status.                                                                                                                                                                                          |

A failure shows its whole chain of causes on stderr. Ctrl+C stops every request, & leaves doup as it was unless it was
already replaced, & `doup.yaml` & `doup.lock` as they were.

## Logging

Per [ADR-0031](../../docs/decisions/0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md), every
command logs to **stderr**, & stdout only ever holds the command's own output, so `doup update > report.txt` captures
only the report.

| Flags  | Level           | Progress |
| ------ | --------------- | -------- |
| `-vvv` | `trace` & above | shown    |
| `-vv`  | `debug` & above | shown    |
| `-v`   | `info` & above  | shown    |
| _none_ | `warn` & above  | shown    |
| `-q`   | `error` only    | hidden   |
| `-qq`  | nothing         | hidden   |

- `-v` & `-q` can't be given together, unless `DOUP_LOG` is set.
- `DOUP_LOG=trace|debug|info|warn|error|off` (any case) overrides the flags, whatever they are. Anything else is a usage
  error.
- `--log-format human` (the default) writes a level, message & attributes per line, styled only when stderr is a
  terminal & `NO_COLOR` is unset, & starting with its time (RFC 3339, to the millisecond) when stderr isn't a terminal
  or progress is plain. `--log-format json` writes one JSON object per record per line, with `time`, `level`, `msg` &
  the attributes. The trace level shows as `TRAC` & `TRACE`.
- The moments progress shows (an update available, an action planned or done) are only logged at `debug`, so `-v` shows
  each once. Failures keep their `warn` & `error` records, so `-q` still shows them as they happen.
- **Masking**: every secret value & credential in the bot config (`secrets.*.value`, & the HTTPS `pass` & inline SSH
  `key` of the shared & each repo's `auth`), by file or env var, is replaced with `<redacted>` in every log record,
  progress line or record, report & error, before it is written or exported. Plugins' secrets are masked by `doup_host`.

## Telemetry

Nothing is exported, & no telemetry connection is made, unless OpenTelemetry's standard env vars configure an OTLP
exporter. A signal (traces or logs) is exported when:

- `OTEL_EXPORTER_OTLP_ENDPOINT`, or the signal's `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` / `..._LOGS_ENDPOINT`, is set; or
- `OTEL_TRACES_EXPORTER` / `OTEL_LOGS_EXPORTER` is `otlp`.

`OTEL_SDK_DISABLED=true` turns both off, & `OTEL_TRACES_EXPORTER=none` / `OTEL_LOGS_EXPORTER=none` turns one off. Any
other exporter is a usage error.

The protocol is the signal's `OTEL_EXPORTER_OTLP_TRACES_PROTOCOL` / `..._LOGS_PROTOCOL`, else
`OTEL_EXPORTER_OTLP_PROTOCOL`, else `http/protobuf`. `grpc` is supported too. `http/json` isn't, & fails as a usage
error. The exporters read every other standard variable (headers, timeouts, certificates, compression) themselves, &
`OTEL_SERVICE_NAME` & `OTEL_RESOURCE_ATTRIBUTES` override the resource (`service.name=doup`, `service.version`).

Each command is one trace, under a root span named after it (eg: `doup update`), with `doup_core`'s, `doup_git`'s &
`doup_host`'s spans beneath. Logs made within a span carry its trace context. Before exiting, doup flushes what it
hasn't exported, waiting at most 5 seconds. An export failure is logged as a warning, never fails the command & never
changes its exit status.

## Layout

| File                                             | Holds                                                                                     |
| ------------------------------------------------ | ----------------------------------------------------------------------------------------- |
| [`cmd/main.go`](cmd/main.go)                     | `version` (set by ldflags), signal handling & the exit status.                            |
| [`cmd/root.go`](cmd/root.go)                     | The root command & its global flags, & setting up & tearing down telemetry.               |
| [`cmd/logging.go`](cmd/logging.go)               | Levels, `DOUP_LOG` & the human & JSON handlers.                                           |
| [`cmd/stderr.go`](cmd/stderr.go)                 | The stderr writer logs & progress share, & the live region it redraws.                    |
| [`cmd/redact.go`](cmd/redact.go)                 | The redacting slog handler & the known secrets.                                           |
| [`cmd/telemetry.go`](cmd/telemetry.go)           | Detecting OTLP config, choosing exporters & the providers.                                |
| [`cmd/update.go`](cmd/update.go)                 | `doup update`: flags, loading the bot config, running, the exit status.                   |
| [`cmd/lock.go`](cmd/lock.go)                     | `doup lock`: flags & names, running, the lock report, & logging the files written.        |
| [`cmd/report_line.go`](cmd/report_line.go)       | The one line per change of the lock, add & remove reports: marks, verbs & short pins.     |
| [`cmd/add.go`](cmd/add.go)                       | `doup add`: flags & plugins, running, the add report.                                     |
| [`cmd/remove.go`](cmd/remove.go)                 | `doup remove`: flags & plugins, running, the remove report.                               |
| [`cmd/cache.go`](cmd/cache.go)                   | `doup cache`: `info` & `clear`, their arguments, sizes & reports.                         |
| [`cmd/self_update.go`](cmd/self_update.go)       | `doup self-update`: flags, updating doup, upgrading the plugins, the report.              |
| [`cmd/prompt.go`](cmd/prompt.go)                 | Asking yes or no questions on stderr, answered on stdin.                                  |
| [`cmd/init.go`](cmd/init.go)                     | `doup init`: the flow, the platform & ecosystems questions, writing & the next steps.     |
| [`cmd/init_github.go`](cmd/init_github.go)       | GitHub's questions, summary rows & next steps, & the machine's time zone.                 |
| [`cmd/init_token.go`](cmd/init_token.go)         | `doup init`'s dry run & its token.                                                        |
| [`cmd/prompter.go`](cmd/prompter.go)             | The `prompter` interface `init` asks through, its huh implementation & spinner.           |
| [`cmd/handover.go`](cmd/handover.go)             | Checking the new doup accepts the hand over, & `handover_{unix,windows}.go` handing over. |
| [`cmd/progress.go`](cmd/progress.go)             | Showing a run's progress, live or plain, from `doup_core`'s events.                       |
| [`cmd/progress_mode.go`](cmd/progress_mode.go)   | `--progress`, & `vt_{other,windows}.go` letting a Windows console redraw.                 |
| [`cmd/progress_plain.go`](cmd/progress_plain.go) | Plain progress: a record per event.                                                       |
| [`cmd/progress_live.go`](cmd/progress_live.go)   | Live progress: its state, permanent lines, frames & ticker.                               |
| [`cmd/report.go`](cmd/report.go)                 | The report.                                                                               |
| [`cmd/preview.go`](cmd/preview.go)               | `doup preview-progress`, with the `preview` build tag only, & its scenarios.              |

## Building & testing

```sh
task cli:build                       # bin/doup-<os>-<arch>, for linux, darwin & windows on amd64 & arm64
VERSION=1.2.3 task cli:build         # doup's version, also the tag of the proxy image it runs (default 0.0.0-dev)
PROXY_DIGEST=sha256:... task cli:build   # run the proxy image pinned by this digest instead, as CI builds releases
task test:unit                      # cmd/: flags, levels, redaction, telemetry, progress & report, with a fake pipeline
task test:e2e                       # tests/e2e/: builds doup & runs `doup lock`, `doup add` & `doup remove` against ghcr.io,
                                    # `doup cache` without a container runtime, `doup self-update` against GitHub &
                                    # `doup init` without a terminal
```

The unit tests need no Docker, git or network: the pipeline, locking, adding, removing, the caches & everything
self-update reaches (GitHub, installing, the hand over, upgrading the plugins & the terminal) are swapped for fakes, &
telemetry is exported to in-process OTLP collectors over HTTP & gRPC. `doup init`'s questions are answered by a scripted
fake `prompter`, & discovering & setting up the repo, the latest release, the machine's time zone & the GitHub CLI are
faked too; its huh forms themselves are only exercised by hand.

The [`tests/e2e/`](tests/e2e/) package builds `doup` & drives it as a subprocess. `doup lock`, `doup add` & `doup
remove` need only the network, not Docker or a token, so they are tested end to end there: against the official plugin
images on ghcr.io, reached anonymously with an empty docker config. Its assertions never name an exact release, so a new
release doesn't break them. `doup cache` is tested there too, in a dir without any config & with no container runtime
reachable. `doup self-update` is tested there too, sending `GITHUB_TOKEN` when it's set: without `--yes` & a terminal,
with the development build in a repo, & replacing an old build of doup in a temp dir with the latest release. `doup
init` is tested there without a terminal, in a temp git repo. They are all end to end tests, so run by `task test:e2e` &
never cached, as the binary is built from source. `doup update` is checked end to end by `task run:update` instead, as
it needs Docker, GitHub & a token.

### Running it against this repo

`task run:update` is the end-to-end check. It builds `doup` & the proxy, `platform-github`, `ecosystem-go`,
`ecosystem-doup` & `notes-github` images, all tagged `0.0.0-dev`, then runs `doup update --local --allow-unlocked`
against this repo, with the repo's [`doup.yaml`](../../doup.yaml) pointed at those local images through env overrides:

```sh
task run:update -- --dry-run   # plan only: nothing is pushed & no pull request changes
task run:update                # really opens, updates & closes pull requests on brad-jones/doup-openspec
task run:update -- -vv         # anything after -- is passed to doup update
```

It needs a Docker daemon, & a GitHub token in `GITHUB_TOKEN`, else from `gh auth token -u brad-jones`.
