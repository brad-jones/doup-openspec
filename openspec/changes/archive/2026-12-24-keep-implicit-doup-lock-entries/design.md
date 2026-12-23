# Design

## Context

See [the proposal](proposal.md). Every command that writes `doup.lock` (`Lock`, `Init`, `Add`, `Remove` & `PlanUpgrade`
in `projects/doup_core`) goes through one function, `planLock`. It locks `pluginsWithDoup(config, version)`, the listed
plugins plus the implicit `doup:<version>` from `implicitDoupEcosystem`, & then prunes every entry none of those plugins
uses (`removedEntries` for the report, `DoupLockFile.Retain` for the file). `implicitDoupEcosystem` returns nil for a
version that isn't a release, as
[ADR-0051](../../../docs/decisions/0051-keep-doups-own-plugin-pins-current-with-an-implicit-doup-ecosystem.md) has a
development build add nothing. So in a development build the implicit plugin's entries are pruned as unused, which is
the bug. `Init` is not affected, as the CLI hands it the latest release when it is a development build.

The implicit plugin's use is an exact tag, so its entries are the official `ecosystem-doup` image's entries without a
requirement. A listed `doup` with a range has entries with a requirement.

## Goals / Non-Goals

**Goals:** one fix in `planLock`, so every command gets it alike, & tests for each command with an existing entry.

**Non-Goals:** no change to what a release locks, to the CLI or its report format, to the `ecosystem-doup` plugin (which
edits `doup.lock` with `Insert` & `Remove`, never pruning), or to the lock file format.

## Decisions

### D1. A development build keeps the entries, untouched & unreported

When the version isn't a release & no listed plugin is named `doup`, `planLock` adds a reference for each entry of the
official `ecosystem-doup` image that has no requirement (`doup:<tag>`) to the references it keeps (`refs`), so both
`removedEntries` & `Retain` keep them. They are not added to the plugins it locks, so they are never resolved (not even
by `UpgradeAll`) & aren't in the report's plugins. An `ecosystem-doup` entry with a requirement is never the implicit
plugin's (its `use` is always an exact tag), so it is still pruned when nothing listed uses it, eg: a hand-written
`^0.1.6` entry like 374463a's.

Alternatives rejected:

- **Lock the latest release, as `doup init` does.** It would reach GitHub on every lock, & pin a version that the build
  doesn't run, so a release would replace it anyway.
- **Report them as kept.** The report lists the plugins this run locked, in config order; a development build runs no
  `doup` plugin, so listing one would say otherwise.
- **Keep only the entry of the latest tag.** A development build can't tell which doup a repo runs, so it has no basis
  to drop one. A release prunes the others when it next locks, as
  [Locking a new doup](../../../openspec/specs/core/doup-ecosystem/spec.md) already says.

### D2. A listed `doup` wins in every build

When the config lists a plugin named `doup`, the implicit plugin is absent in every build, so its entries are pruned as
unused, exactly as a release does today. Keeping them only when nothing is listed means a development build never
disagrees with a release about what the lock holds, other than leaving the release's own entry alone.

"Named `doup`" is checked as `implicitDoupEcosystem` already checks it, over every plugin the config lists, so a
platform with `id: doup` also counts. The specs say "ecosystem", as the existing "A repo's own doup ecosystem wins"
does; reviewing the plan suggested saying "plugin" instead. That wording, & the platform case, predate this change &
matter to no realistic config, so both are left as they are rather than widened here.

### D3. `doup add doup` lists the plugin, & a listed one replaces the implicit one

Adding `doup` is not treated as already present: the implicit plugin isn't in the config, & adding it is how a user
takes it over (eg: to give it `network` rules). The add pins it to a caret range as any plugin is, the listed one then
wins (D2), & its range entry replaces the implicit exact-tag entry. Removing a listed `doup` brings the implicit one
back, locked at doup's version. No code change is needed for either; the change adds the scenarios & tests.

In a development build, `doup add doup` gets no scenario of its own: it produces a listed `doup`, & what a development
build then does is "Listed in a development build" (D2), already specified & tested.

### D4. `lock --upgrade doup` in a development build stays an unknown plugin

A development build has no plugin named `doup` to upgrade, so naming it fails as any unknown name does, unchanged.

### D5. No ADR

This refines how
[ADR-0051](../../../docs/decisions/0051-keep-doups-own-plugin-pins-current-with-an-implicit-doup-ecosystem.md) is built,
inside its decision ("a development build adds nothing" still holds), & matters to no other capability, so it stays
here.

## Risks / Trade-offs

- [A development build never cleans up stale `ecosystem-doup` entries] → the next release run of `doup lock` removes
  every entry but its own version's, as it does today.
- [A third-party plugin under the official `ecosystem-doup` image name] → not possible: the image is doup's own, & any
  listed plugin named `doup` turns D1 off.

## Migration Plan

None. Rolling back is reverting the change; no file format changes.
