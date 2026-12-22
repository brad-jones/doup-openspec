---
status: accepted
date: 2026-12-20
decision-makers: Brad Jones
tags:
  - plugins
  - javascript
  - architecture
---

# One JavaScript ecosystem plugin with an adapter per package manager

## Context and Problem Statement

doup needs to update JavaScript dependencies for repos using Bun, npm, pnpm or Yarn (issue #38). The earlier bun plugin
only knew Bun. These tools share `package.json`, dependency sections, version ranges & registries, & differ in their
lock file & the command that refreshes it. Should there be one plugin per tool or one for all, & how are lock files kept
correct?

## Decision Drivers

- Avoid duplicating the logic the tools share.
- A repo using any of the tools should work from a single `use`.
- A lock file must be written by the tool that owns it, never approximated.
- Plugins run tools through `host.run`
  ([ADR-0025](0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)).

## Considered Options

- One plugin per package manager
- One plugin, with each tool's lock file reading & refresh behind an adapter
- One plugin that resolves dependencies itself & writes lock files

## Decision Outcome

Chosen option: "One plugin, with each tool's lock file reading & refresh behind an adapter", published as the
`ecosystem-javascript` image, short name `javascript`. A project's tool is read from its lock file (`packageManager`
settles conflicts). Manifests are edited in place by the plugin; each lock file is then refreshed by the project's real
package manager, run with `host.run` in a lock-file-only mode where it has one, scripts disabled.

We rejected "One plugin per package manager", because nearly everything but the lock file would be duplicated.

We rejected "One plugin that resolves dependencies itself", because replicating four resolvers & lock formats would
never match what the tools write.

### Consequences

- Good, because lock files are exactly what the tool writes, & new tools or tool versions are an adapter change.
- Good, because release notes come from a notes plugin
  ([ADR-0047](0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)), so the plugin has no forge code.
- Bad, because updates need container images of the tools & network access to them, & Yarn Classic has no lock-file-only
  mode, so it installs & its new `node_modules` are removed.
- Bad, because a pnpm or Yarn Berry version that isn't pinned in `packageManager` is whatever Corepack provides.

## More Information

Accepted as part of the OpenSpec change `add-ecosystem-javascript` (issue #38), produced unattended by
`openspec-factory`. It takes effect when that change is merged. No `bun`/`npm`/`pnpm`/`yarn` aliases for the short name
were decided on the owner's behalf, for review.
