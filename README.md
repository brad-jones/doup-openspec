# doup (built with OpenSpec)

see: <https://openspec.dev/>

Contents coming soon...

## Installing

On Linux & macOS:

```sh
curl -fsSL https://github.com/brad-jones/doup-openspec/releases/latest/download/install.sh | sh
```

On Windows, in PowerShell:

```powershell
irm https://github.com/brad-jones/doup-openspec/releases/latest/download/install.ps1 | iex
```

The scripts download the `doup` archive of your platform from the GitHub release, check it against the release's
`checksums.txt`, & install `doup`. They also verify its build provenance when the [GitHub CLI](https://cli.github.com/)
is installed & logged in. Without it only the checksum is verified, & as that comes from the same release, only
provenance proves the archive was built by this repo's CI. You can also run `gh attestation verify` on the script
yourself.

| Variable              | Effect                                                                                     |
| --------------------- | ------------------------------------------------------------------------------------------ |
| `DOUP_VERSION`        | Install this release (eg: `0.1.4` or `v0.1.4`) instead of the latest.                      |
| `DOUP_INSTALL_DIR`    | Install here instead of `~/.local/bin` (`%LOCALAPPDATA%\Programs\doup` on Windows).        |
| `DOUP_NO_MODIFY_PATH` | Windows only: leave the user's `PATH` alone. `install.sh` never edits your shell profiles. |

To install a version with the scripts of that version, use `.../releases/download/v<version>/install.sh`. Once
installed, `doup self-update` keeps doup current.

## Script plugins

Besides plugins published as images, a repo can keep a plugin of its own as one TypeScript file, run by doup in a Bun
container with the SDK supplied: `use: ./.doup/ecosystems/tools.ts`, or `doup add ./.doup/ecosystems/tools.ts`. See
[writing a script plugin](projects/doup_plugin_ts/README.md).

## Running doup against this repo

doup keeps this repo's own Go dependencies up to date, configured by [`doup.yaml`](doup.yaml). To run a freshly built
`doup`, its plugins & proxy against it:

```sh
task run:update -- --dry-run   # plan only: nothing is pushed & no pull request changes
task run:update                # really opens, updates & closes pull requests on brad-jones/doup-openspec
```

It needs a Docker daemon, & a GitHub token in `GITHUB_TOKEN`, else from `gh auth token -u brad-jones`. See
[projects/doup_cli](projects/doup_cli/README.md#running-it-against-this-repo).

After each release, `task run:bump` moves the doup this repo's update workflow runs to that release: it pins the
workflow's action to the release's commit & re-locks the plugins in [`doup.lock`](doup.lock). See
[docs/releasing.md](docs/releasing.md).

## GitHub Action

doup can run in GitHub Actions, updating the workflow's own repository:

```yaml
- uses: brad-jones/doup-openspec@<sha> # v<version>
```

See [projects/doup_action](projects/doup_action/README.md).

## Releasing

Merging the release pull request publishes a release, see [docs/releasing.md](docs/releasing.md). Every other pull
request merges through the merge queue, see [docs/merge-queue.md](docs/merge-queue.md).
