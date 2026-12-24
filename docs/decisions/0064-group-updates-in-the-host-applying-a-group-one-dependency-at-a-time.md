---
status: accepted
date: 2026-12-24
decision-makers: Brad Jones
tags:
  - architecture
  - core
  - plugins
  - interface
---

# Group updates in the host, applying a group one dependency at a time

## Context and Problem Statement

A repo config can put related dependency updates in a group, so they are proposed in one pull request
([#22](https://github.com/brad-jones/doup-openspec/issues/22), like Renovate's `groupName`). A group can hold updates
from several ecosystems, eg: a monorepo's Go modules & JS packages. Who works out which updates are in a group, & how is
a group's pull request built, given the ecosystem interface's `applyUpdates` takes one dependency & one target version?

## Decision Drivers

- The issue's owner prefers the host to group, to keep plugins simple.
- A group can span ecosystems, so no single plugin sees all of it.
- Every plugin, official or third party, should get grouping without any work of its own.
- Plugins are containers ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)) described by an OpenRPC
  interface ([ADR-0007](0007-describe-the-plugin-interface-with-extended-openrpc.md)): changing a method means changing
  the document, the bindings & every plugin.

## Considered Options

- The host groups, & applies a group by calling `applyUpdates` once per update, in one worktree
- The host groups, & a new `applyUpdates` variant takes several dependencies of one plugin at once
- Plugins group, reporting groups from `discoverDeps` or `lookupVersions`

## Decision Outcome

We chose "The host groups, & applies a group by calling `applyUpdates` once per update, in one worktree", because it
needs no change to the ecosystem interface or any plugin, works across ecosystems, & keeps grouping (matching rules,
branches, versions, pull requests) in one place, the host's pure reconciliation.

The host matches the repo config's rules against each update, forms a grouped update per group & kind, & builds it in
one worktree: for each ecosystem plugin with updates in the group, in dependency order, it starts a writable container &
calls `applyUpdates` once per update, then commits once & pushes. The ecosystem interface stays one dependency per call,
& plugins never learn of groups.

We rejected "a new `applyUpdates` variant taking several dependencies", for now, because it changes the interface &
every plugin for an efficiency gain (eg: one lock refresh rather than one per update) that isn't yet needed. It remains
the way forward if applying one by one proves slow or wrong for an ecosystem, & would be added beside `applyUpdates`,
the host using it when a plugin implements it.

We rejected "plugins group", because a plugin only sees its own ecosystem, so it couldn't group across ecosystems, every
plugin would need the same matching logic, & groups would change the plugin interface.

### Consequences

- Good, because grouping works for every plugin, including third party & script plugins, with no change to them.
- Good, because the plugin interface, the bindings & their generator are untouched.
- Bad, because an update applied early in a group can move a dependency applied later (eg: Go's MVS raising a shared
  module), so the later apply may have nothing to do, or conflict. An apply with nothing to do doesn't fail a group; one
  that fails fails the whole group, naming the update.
- Bad, because a group of many updates of one ecosystem runs that ecosystem's tools once per update, which is slower
  than one batched call would be.

### Confirmation

The change `group-dependency-updates` implements it: `projects/doup_core` groups updates in reconciliation & applies a
group member by member in `execute.go`, & no plugin interface document (`projects/doup_plugin/*.openrpc.yaml`) changes.

## More Information

Accepted as part of the OpenSpec change `group-dependency-updates`, which added `dependency_rules` to the repo config.
How rules match updates is [ADR-0065](0065-match-dependencies-with-ordered-rules-the-last-match-winning.md).
