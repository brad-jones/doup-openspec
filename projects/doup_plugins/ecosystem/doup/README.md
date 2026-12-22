# doup_ecosystem_doup

The official doup ecosystem plugin keeps the plugin pins of a repo's doup config & lock file up to date. It serves the
[ecosystem interface](../../../doup_plugin/ecosystem.openrpc.yaml) over stdin/stdout, takes no flags & no settings,
exits successfully on EOF & reports a serving failure on stderr with exit code 1.

Doup adds it to every repo by itself, as `doup:<version>`, doup's own version (see the `doup_core` README), so there is
nothing to configure. To pin it or give it network rules, list it:

```yaml
ecosystems:
  - use: doup@^0.1
```

## What it updates

Only the repo config (`doup.json`, `doup.yaml` or `doup.yml`, the first that exists at the root of the workspace, read
as written) & the `doup.lock` beside it. Each plugin that is an OCI image with a version range (`go@^0.1`) or an exact
stable tag (`go:0.1.4`) is a dependency, named by its image (`ghcr.io/brad-jones/doup-openspec/ecosystem-go`). Plugins
that use `latest`, a digest, a pre-release tag or a script aren't. The GitHub Action & workflow files aren't either: a
GitHub Actions ecosystem plugin will own those.

| Offered    | What it is                                                                                                      |
| ---------- | --------------------------------------------------------------------------------------------------------------- |
| **next**   | The newest release the declared range allows (an exact tag allows a caret range on it), to refresh `doup.lock`. |
| **latest** | The newest release, when the declarations don't allow it. Raises a range to `^<latest>` & an exact tag to it.   |

Only stable releases are candidates (`1.2.3`, not `v1.2.3`, `latest` or `1.2.3-rc.1`). A range that has no lock file is
never refreshed, as there is nothing to change. When only a latest is offered, `next` is the current version, which the
host reads as none. A range whose lock file lacks its entry is only offered a `next` above the current version: a repair
of that same version looks like no update to the host, so `doup lock` does it.

An update replaces the pin's text in the repo config (comments, order & formatting stay), writes the registry's digest
of the new tag to the lock file & removes the entries of the references it replaced. It leaves every other entry alone,
including those of plugins the config doesn't list, like doup's own. It never creates a lock file, never commits & never
runs a tool. Every digest is resolved before any file is written.

## Release notes

The plugin has none of its own. `fetchReleaseNotes` lists the versions in between without bodies, & `resolveSources`
points the [`github` notes plugin](../../notes/github/README.md), which the plugin's image declares as
`dev.doup.notes.github`, at the repository in the `org.opencontainers.image.source` label of the newest version's image,
with the tag prefixes `<image name>` & none. Images without such a label, or whose repository isn't on github.com, have
no notes. The notes plugin runs with the repo's shared `with`, so a `github_token` given once is used for its requests.

## Network

The plugin reads image tags, digests & labels from the registries of the images, anonymously, through the proxy like any
plugin. Allow those registries (`ghcr.io` for the official plugins). Registries that need credentials aren't supported.

## Development

The executable ships only inside Linux containers. `pixi run -- task plugins:compile:plugin PLUGIN=ecosystem/doup`
cross-compiles static Linux amd64 and arm64 binaries into `bin/`. `pixi run -- task plugins:build:image
PLUGIN=ecosystem/doup` builds the local `ghcr.io/brad-jones/doup-openspec/ecosystem-doup:0.0.0-dev` image for the host
architecture, after the local `notes-github` image, whose ID it declares as its notes plugin. The release builds it
after publishing `notes-github` & declares that image's digest instead.

The unit tests in `cmd/` serve an in-memory registry on loopback. The `tests/e2e/` tests (`task test:e2e`, never cached)
build this plugin's binary & drive it over the interface against the same kind of registry.
