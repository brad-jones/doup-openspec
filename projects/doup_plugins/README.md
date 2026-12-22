# doup_plugins

doup's official plugins, one directory each. This directory isn't a Go module itself: every plugin is a project of its
own (`go.mod`, `cmd/`, `tests/`, `README.md`) as [the module layout](../../.apm/instructions/go-modules.instructions.md)
describes, grouped by the kind of plugin it is:

```text
projects/doup_plugins/
├── Taskfile.yaml          # the tasks that build every plugin, see below
├── ecosystem/{cargo,doup,go,javascript}/
├── notes/github/
└── platform/github/
```

`doup_plugin` (singular) is not in here: it is the interface & SDK all of these are built with.

## Adding a plugin

Add `projects/doup_plugins/<kind>/<name>/` with the usual module files, a `Dockerfile` & a `plugin.yaml`, then register
its module (& its `tests` module) with `go work use`. Nothing else lists the plugins: the Taskfiles, the CI workflow &
the release script all find them by globbing for `plugin.yaml`.

```yaml
name: ecosystem-go # the image's name, ghcr.io/brad-jones/doup-openspec/<name>
binary: doup_ecosystem_go # the executable, & the prefix of its files in bin/
description: doup's official Go ecosystem plugin.
dependencies: # optional, the plugins whose images this one declares as labels, see ADR-0048
  - plugin: notes/github # the directory below projects/doup_plugins
    arg: NOTES_GITHUB # the Dockerfile ARG that takes the dependency's image reference
    label: dev.doup.notes.github # the label the Dockerfile declares it with
    short: github # how a release names it: github@sha256:...
sources: # optional, projects/ whose Go code it is built from besides doup_plugin & doup_jsonrpc
  - doup_config
```

The binary is built with `-X main.buildVersion=<VERSION>`, so `cmd/` declares `var buildVersion = "0.0.0-dev"`. The
image is `FROM scratch` & its build context is the plugin's `bin/`, which holds only `<binary>-linux-{amd64,arm64}`, so
no `Dockerfile.dockerignore` is needed.

## Tasks

`compile:plugin` & `build:image` take the plugin's directory below this one as `PLUGIN`, & read its `plugin.yaml` with
`jaq`. `compile` & `build` run them for every plugin: a plugin is compiled into its binaries & built into its final
artifact, its OCI image. From the root of the repo the tasks are `plugins:<task>`, & in this directory just `<task>`:

```sh
pixi run -- task plugins:compile:plugin PLUGIN=ecosystem/go  # bin/doup_ecosystem_go-linux-{amd64,arm64}
pixi run -- task plugins:build:image PLUGIN=ecosystem/go     # ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.0.0-dev
pixi run -- task plugins:compile                             # every plugin's binaries, also run by `task build`
pixi run -- task plugins:build                               # every plugin's image, also run by `task test:e2e`
cd projects/doup_plugins && pixi run -- task build           # the same as plugins:build, from here
```

`VERSION` (eg: `VERSION=1.2.3 task plugins:compile`) sets the version & the image's tag. The compile tasks are skipped
when nothing they are built from changed, comparing modification times, as Task keeps one checksum per task name & would
share it between all the plugins. A plugin's image is built after the images of its `dependencies`, & declares them by
their local image IDs, as a release declares the digests it pushed them as
([`scripts/plugins.ts`](../../scripts/plugins.ts)).

[`scripts/release-artifacts.ts`](../../scripts/release-artifacts.ts) builds the list of images a release publishes from
the same manifests.
