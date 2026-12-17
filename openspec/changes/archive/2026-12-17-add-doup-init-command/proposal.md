# Proposal

## Why

Setting up a repo for doup today means writing `doup.yaml` by hand (which plugins, which `with` keys, which secrets),
running `doup lock`, & then writing a GitHub Actions workflow that runs doup's action with the right token &
permissions. Every one of those steps has a trap: a wrong `with` key, a token without `attestations: read`, or a
workflow whose pull requests never run their checks. The original Rust doup had `doup init`, a guided onboarding that
asks a few questions, suggests answers from what it finds in the repo, writes every file & offers a dry run. Now that
`add`, `lock`, `update --local`, the GitHub Action & self-update all exist, `init` is the last command of the Rust
version left to port, & it can be built entirely from parts that already exist.

Rust's `init` can't be ported as is. It pinned plugins to exact wkg versions, wrote Rust doup's `with` keys
(`repository`, `api_url`), pointed at the `brad-jones/doup` action & schema, & walked the repo with the `ignore` crate.
This port uses this repo's plugin references
([ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)), the GitHub plugin's real
settings, this repo's action & its documented token permissions, & git itself to list a checkout's files
([ADR-0019](../../../docs/decisions/0019-drive-git-through-the-git-cli.md)).

## What Changes

- **`doup init [--dir DIR]`.** An interactive, guided onboarding for the repo checked out at, or above, `DIR` (the
  current dir by default). It needs a terminal on both stdin & stderr, & otherwise fails saying to write `doup.yaml` by
  hand. It:
  - Finds the repo's working tree, its `origin` (which may be missing), the platform its `origin`'s host belongs to, the
    ecosystems whose manifests it holds, & any existing repo config.
  - Asks to replace an existing repo config (default no; declining writes nothing & exits successfully).
  - Asks which platform hosts the repo (GitHub, the only one today, preselected when detected) & then GitHub's own
    questions: the `owner/name` repository (defaulting to the `origin`'s path), the API URL of a GitHub Enterprise
    Server when the `origin` isn't on github.com, & whether to run doup on a schedule with GitHub Actions. If so: how
    often (daily, weekly, hourly or a custom cron), at what hour & day, in which IANA time zone (defaulting to the
    machine's), & whether doup should open pull requests as a GitHub App (suggesting the app an existing workflow
    already mints tokens for) or with the workflow's own token. An existing workflow file is only replaced if the user
    agrees.
  - Asks which ecosystems to keep up to date, at least one, preselecting those detected.
  - Shows a summary of what will be written & asks to confirm.
  - Resolves every plugin to a caret range on its highest release, as `doup add` does, & locks them. Everything is
    resolved & validated before any file is written, so a failure writes nothing. It then writes `doup.yaml` (with
    comments, a `$schema` & the shared `github_token` secret reference), removes an existing config of another name (eg:
    `doup.json`), writes `.github/workflows/doup.yaml` when asked, & writes `doup.lock`.
  - Offers a dry run, the same as `doup update --local --dry-run`, when the repo has an `origin`. It needs a GitHub
    token, taken from the bot config when it has one, else (as the user agrees) from `GITHUB_TOKEN`, `GH_TOKEN`, the
    GitHub CLI, or pasted, & only ever sent to GitHub's hosts through the proxy.
  - Ends with the next steps: commit the files, set the app's secrets or allow Actions to open pull requests, & run the
    workflow.
  - Cancelling a question (Ctrl+C or Esc) before the files are written writes nothing & exits with a non-zero status.
    Once they are written, cancelling only skips the dry run, & `init` still shows the next steps & exits with `0`.
- **The workflow it writes** runs doup's own GitHub Action, pinned to the running doup's release (or, for a development
  build, the latest release), on the chosen schedule. Its minute past the hour is derived from the repository's name, so
  repos set up by `init` don't all run at the top of the hour. It grants exactly the permissions the action's README
  documents for the chosen kind of token.
- **Out of scope**:
  - Any non-interactive mode or flags for the answers (eg: `--yes`, `--platform`). Without a terminal, a `doup.yaml` is
    written by hand.
  - Platforms other than GitHub & ecosystems other than Go, until their official plugins exist. Adding one later is a
    new catalog entry.
  - Script plugins, a bot config (`doupbot.yaml`), & CI systems other than GitHub Actions.
  - Pinning the action to a commit SHA, as this repo's own workflow does.

## Capabilities

### New Capabilities

- `core/init`: setting up a repo for doup. Covers discovering the repo (its root, origin, platform, ecosystems &
  existing config), the catalogs of official platforms & ecosystems, the repo config & GitHub Actions workflow written
  for a set of answers, the schedule & its spread minute, pinning & locking the plugins, & writing nothing unless
  everything resolves.
- `cli/init`: the `doup init` command. Covers its terminal requirement, the questions it asks & their defaults & checks,
  the summary & confirmation, the optional dry run & its token, the next steps, cancelling & exit statuses.

### Modified Capabilities

- `git/repositories`: adds listing a checkout's files the way git sees them, tracked & untracked but not ignored, so
  `init` detects ecosystems without reading ignored directories.

`core/add`, `core/lock` & `core/local-mode` already define the pinning, locking & dry run `init` reuses, & need no
delta.

## Impact

- **`projects/doup_git`**: a new `ListFiles`, re-exported from `lib.go`.
- **`projects/doup_core`**:
  - New `DiscoverInit` & `Init` (with their options, plan, discovery & report types), the official platform & ecosystem
    catalogs, the schedule, & rendering the repo config & workflow, re-exported from `lib.go`.
  - `Add`'s pinning of an unversioned plugin is shared with `Init`. `doup add`'s behavior doesn't change.
- **`projects/doup_cli`**:
  - A new `cmd/init.go` (& its GitHub questions), with unit tests, registered on the root command. The binary embeds
    Go's time zone database so time zones are checked the same on every OS.
  - Its README documents `doup init`.
  - Its `tests/` module gets an end to end test of the terminal requirement.
- **Dependencies**: `charm.land/huh/v2` in `doup_cli`, for the interactive questions. It is pure Go, so the build stays
  CGO free. `doup_core` makes `go.yaml.in/yaml/v4`, already in its module graph, a direct requirement, to read existing
  workflows.
- **ADRs**: a new ADR-0040, "Ask interactive questions with huh". The change relies on
  [ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md),
  [ADR-0005](../../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md),
  [ADR-0016](../../../docs/decisions/0016-describe-config-files-with-json-schema.md),
  [ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md),
  [ADR-0019](../../../docs/decisions/0019-drive-git-through-the-git-cli.md),
  [ADR-0034](../../../docs/decisions/0034-ship-a-node24-github-action-that-runs-the-doup-release-it-was-built-with.md) &
  [ADR-0035](../../../docs/decisions/0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md).
