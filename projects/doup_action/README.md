# doup_action

doup's GitHub Action. It downloads the doup release it was built with, verifies the download's build provenance, & runs
it against the repository the workflow runs in. See
[ADR-0034](../../docs/decisions/0034-ship-a-node24-github-action-that-runs-the-doup-release-it-was-built-with.md).

## Usage

Use the action by a release's tag, or better, pinned to the commit SHA that tag points to, with the version in a
comment:

```yaml
name: Update Dependencies

on:
  workflow_dispatch:
  schedule:
    - cron: 0 4 * * *

jobs:
  update:
    runs-on: ubuntu-latest
    permissions:
      attestations: read
      contents: write
      pull-requests: write
    steps:
      - name: 🚀 Update Dependencies with Doup
        uses: brad-jones/doup-openspec@<sha> # v0.2.0
```

No checkout step is needed. doup clones the repository itself, & reads its `doup.yaml` & `doup.lock` from the clone.

The token needs these permissions on the repository:

| Permission      | Access | Why                                                                                  |
| --------------- | ------ | ------------------------------------------------------------------------------------ |
| `contents`      | write  | doup clones the repository, & pushes & deletes its branches.                         |
| `pull-requests` | write  | doup opens, updates, comments on & closes its pull requests.                         |
| `attestations`  | read   | The action verifies the downloaded doup's provenance, see [Provenance](#provenance). |

Pull requests opened with the workflow's own `GITHUB_TOKEN` don't trigger other workflows. To run your checks on doup's
pull requests, give the action a GitHub App's token (or a PAT) instead. Give the App all three permissions above, &
scope its token to them:

```yaml
steps:
  - name: 🔑 Authenticate as a GitHub App
    uses: actions/create-github-app-token@<sha> # v3
    id: app-token
    with:
      client-id: ${{ secrets.APP_CLIENT_ID }}
      private-key: ${{ secrets.APP_PRIVATE_KEY }}
      permission-attestations: read
      permission-contents: write
      permission-pull-requests: write

  - name: 🚀 Update Dependencies with Doup
    uses: brad-jones/doup-openspec@<sha> # v0.2.0
    with:
      token: ${{ steps.app-token.outputs.token }}
```

If you'd rather not give the App `attestations: read`, leave it off the App & its token, & verify the download with the
workflow's own token instead, by granting the job `attestations: read` & setting `GH_TOKEN`:

```yaml
jobs:
  update:
    runs-on: ubuntu-latest
    permissions:
      attestations: read
    steps:
      - name: 🔑 Authenticate as a GitHub App
        uses: actions/create-github-app-token@<sha> # v3
        id: app-token
        with:
          client-id: ${{ secrets.APP_CLIENT_ID }}
          private-key: ${{ secrets.APP_PRIVATE_KEY }}
          permission-contents: write
          permission-pull-requests: write

      - name: 🚀 Update Dependencies with Doup
        uses: brad-jones/doup-openspec@<sha> # v0.2.0
        with:
          token: ${{ steps.app-token.outputs.token }}
        env:
          GH_TOKEN: ${{ github.token }}
```

### Rebasing one pull request

`args: rebase <PR_URL>` runs [`doup rebase`](../doup_cli/README.md#doup-rebase): it brings that one doup pull request of
the workflow's repository up to date with its default branch, & touches no other pull request or branch. It's for a
workflow that reacts to one pull request, eg: a merge queue that finds a doup pull request conflicting after a merge
ahead of it, rather than waiting for the next scheduled update. It needs the same token & permissions:

```yaml
- name: 🔁 Rebase the doup pull request
  uses: brad-jones/doup-openspec@<sha> # v0.2.0
  with:
    token: ${{ steps.app-token.outputs.token }}
    args: rebase ${{ github.event.pull_request.html_url }}
```

Share a `concurrency` group with the scheduled update's workflow, so the two don't race on the same branch.

## Inputs

| Input     | Default               | Description                                                                                                                                               |
| --------- | --------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `token`   | `${{ github.token }}` | The token doup clones & pushes with, & that plugins are offered as the `github_token` secret. It also verifies the download. It's masked in the log.      |
| `args`    | `update`              | The arguments doup is run with, eg: `update --dry-run` or `lock`. Split as a shell would, honouring quotes & backslash escapes, but no shell is run.      |
| `version` | _(the action's own)_  | The doup version to run, with or without a `v` prefix. By default it's the version of the release the action is part of, eg: `@v0.2.0` runs doup `0.2.0`. |

The step fails when doup exits with a non-zero status, eg: when any repo, dependency or action failed. doup's progress &
report are in the step's log. Once the action has run, later steps of the job can run the same `doup`, as it's on the
`PATH`.

## The environment doup runs with

The action runs doup with the step's environment, plus these defaults. Every default yields to a var you set yourself,
eg: in the step's `env:`.

| Var(s)                                       | Value                                                                                            | Unless                                                    |
| -------------------------------------------- | ------------------------------------------------------------------------------------------------ | --------------------------------------------------------- |
| `GITHUB_TOKEN`                               | the `token` input                                                                                | `token` is empty                                          |
| `DOUP_BOT_AUTH__HTTPS__USER`                 | `x-access-token`                                                                                 | already set                                               |
| `DOUP_BOT_AUTH__HTTPS__PASS`                 | `${env:GITHUB_TOKEN}`                                                                            | already set                                               |
| `DOUP_BOT_SECRETS__GITHUB_TOKEN__VALUE`      | `${env:GITHUB_TOKEN}`                                                                            | any `DOUP_BOT_SECRETS__GITHUB_TOKEN*` var is set          |
| `DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__<n>` | `api.github.com`, `github.com` & `*.githubusercontent.com`, or a GitHub Enterprise Server's host | same                                                      |
| `DOUP_BOT_REPOS__0__ORIGIN`                  | the workflow's repository, eg: `https://github.com/acme/app.git`                                 | a `doupbot.{json,yaml,yml}` file or `DOUP_BOT_REPOS*` var |

So out of the box doup updates the workflow's repository, cloning & pushing it as `x-access-token` with the token. The
shared HTTPS auth applies to every HTTPS repo without its own `auth`, so a bot config file's repos get it too. A repo
config can hand the token to its platform plugin as `${secret:github_token}`, eg:

```yaml
platform:
  use: github@^0.2
  with:
    github_repository: acme/app
    github_token: ${secret:github_token}
```

The plugin only ever sees a placeholder, which doup's proxy swaps for the token in requests to the secret's hosts. See
the bot config's `secrets` & `auth` in the [config specs](../../openspec/specs/config/bot-config/spec.md).

## Runners

Only Linux runners, on x64 & arm64, are supported. doup runs its plugins as Linux containers, which GitHub's macOS
runners (no Docker) & Windows runners (Windows containers only) can't run. On any other runner the step fails before
downloading anything.

## Provenance

Before running a doup it downloaded, the action runs `gh attestation verify` on the archive, against
`brad-jones/doup-openspec`, & fails the step if the archive's provenance doesn't check out. A failed archive is never
extracted or cached. A doup already in the runner's tool cache is run without downloading or verifying it again.

`gh` is on every GitHub-hosted runner, & needs a token valid on github.com, with `attestations: read`. That's the
`token` input, unless the step sets `GH_TOKEN`. On a GitHub Enterprise Server runner, whose token isn't valid on
github.com, set `GH_TOKEN` to a github.com token, eg:

```yaml
- uses: brad-jones/doup-openspec@<sha> # v0.2.0
  env:
    GH_TOKEN: ${{ secrets.GITHUB_DOT_COM_TOKEN }}
```

## Versions & refs

The action is only committed by release pull requests: `action.yml`, copied from this project to the repo's root, where
`uses:` reads it, & the bundle, `projects/doup_action/dist/index.js`, with the release's version baked in. Edit
`projects/doup_action/action.yml`, never the root copy. Its `main` is relative to the root, so `uses:
./projects/doup_action` doesn't work. So the action works when used by a release's tag or the SHA that tag points to.
Using it by a branch (eg: `@master`) isn't supported. See
[ADR-0035](../../docs/decisions/0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)
& [docs/releasing.md](../../docs/releasing.md).

## Layout

```text
action.yml          # the source, copied to the repo's root by release PRs, runs projects/doup_action/dist/index.js
src/index.ts        # the bundle's entrypoint
src/main.ts         # inputs -> version -> install -> env -> run doup -> step outcome
src/version.ts      # which doup version to run
src/platform.ts     # which release archive suits the runner
src/install.ts      # download, verify provenance, extract & tool cache
src/env.ts          # the env doup runs with, & splitting args
scripts/build.ts    # bundles the action into one file
```

## Building & testing

```sh
task action:build                       # bundles into projects/doup_action/bin/index.js, as version 0.0.0-dev
VERSION=1.2.3 task action:build         # bakes in version 1.2.3
task test:unit                          # includes bun test ./projects/doup_action/
```

Local builds go to the git ignored `bin/`, never to `dist/`. A `0.0.0-dev` build needs the `version` input to run.

To try a bundle as GitHub would run it, against a released doup (needs Docker & a token):

```sh
INPUT_TOKEN="$(gh auth token)" INPUT_ARGS="update --dry-run" INPUT_VERSION=0.1.1 \
GITHUB_REPOSITORY=brad-jones/doup-openspec GITHUB_SERVER_URL=https://github.com \
RUNNER_TOOL_CACHE="$(mktemp -d)" RUNNER_TEMP="$(mktemp -d)" \
node projects/doup_action/bin/index.js
```
