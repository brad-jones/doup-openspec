---
status: accepted
date: 2026-12-22
decision-makers: Brad Jones
tags:
  - plugins
  - build
  - taskfile
---

# Group official plugins under `projects/doup_plugins` & build them all from a `plugin.yaml` manifest

## Context and Problem Statement

Each official plugin had two hand written root Taskfile tasks (`build:<plugin>` & `build:<plugin>:image`), & its name
was repeated in the top level `build` task, an all plugins task, `scripts/release-artifacts.ts` & the CI workflow's
artifact upload list. With six plugins that was ~500 of the Taskfile's 811 lines, & doup could end up with hundreds of
plugins. Where do plugins live, & how are they built & released without every new plugin editing shared files?

## Decision Drivers

- Adding a plugin must not mean editing a Taskfile, the CI workflow or the release script.
- The root Taskfile must stay readable as the repo grows.
- Release & local builds must agree on the list of plugins & their order (a plugin's image is built after its
  dependencies, [ADR-0048](0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)).

## Considered Options

- Keep per-plugin tasks, moving them into one included Taskfile per plugin.
- One manifest per plugin, found by glob, with parametrized tasks serving every plugin.

## Decision Outcome

We chose "one manifest per plugin, found by glob". Plugins live at `projects/doup_plugins/<kind>/<name>/` (eg:
`ecosystem/go`, `notes/github`, `platform/github`), each still a Go module of its own with its binary & image names
unchanged. `projects/doup_plugin`, the interfaces & SDK, stays where it is. A `plugin.yaml` beside the plugin's
`Dockerfile` names its image & binary & lists its `dependencies` (other plugins) & any extra `sources` it is built from.

- `projects/doup_plugins/Taskfile.yaml` has the only plugin tasks: `compile:plugin` & `build:image` take the plugin as
  `PLUGIN=<kind>/<name>` & read its manifest with `jaq`, & `compile` & `build` run them for every `plugin.yaml` found
  (from the root of the repo they are `plugins:compile`, `plugins:build` & so on, `build` meaning the final artifact,
  the image). They use `method: timestamp`, as Task keeps one checksum per task name, which every plugin would share &
  so rebuild together.
- `scripts/plugins.ts` reads the same manifests for the release: `scripts/release-artifacts.ts` builds its list of
  images from them (the proxy, which isn't a plugin, stays declared by hand), ordered after their dependencies, & the CI
  workflow uploads `projects/doup_plugins/*/*/bin/*-linux-*`.
- The rest of the root Taskfile is split into `taskfiles/<topic>.yaml` & a `Taskfile.yaml` per project, each included
  under a namespace (`task action:build` from the root, `task build` inside `projects/doup_action`). A project's
  Taskfile also works on its own: its tasks run in its own directory, & it includes the Taskfiles it depends on as
  internal includes aliased with a leading colon (`:openrpc`), so the same `:openrpc:generate` name finds the task
  whether the project or the root Taskfile is the one Task started with, & nothing runs twice.
- Plugins all take their version from `-X main.buildVersion`, as the Go ecosystem plugin can't use `version`.

We rejected "one included Taskfile per plugin", because the root Taskfile would still need a line per plugin & the tasks
would still be a copy of each other.

### Consequences

- Good, because a new plugin is a directory (`go work use` for its modules): nothing else lists the plugins.
- Good, because the root Taskfile no longer grows with the number of plugins.
- Bad, because a plugin's tasks are less discoverable in `task --list`, which shows the parametrized tasks once.
- Bad, because the Go module layout has a directory (`doup_plugins`) that holds projects rather than being one.

### Confirmation

`scripts/plugins.test.ts` checks every plugin's manifest is valid, its files exist & its dependencies are plugins built
before it. `task plugins:compile` is up to date on a second run & rebuilds only the plugin whose sources changed.

## More Information

Relates to [ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md) &
[ADR-0024](0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md).
