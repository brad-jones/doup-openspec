# Proposal

## Why

A development build of doup (eg: `go run ./projects/doup_cli/cmd`, version `0.0.0-dev`) adds no implicit `doup`
ecosystem, so `doup lock`, `doup lock --upgrade`, `doup add`, `doup remove` & `doup self-update` see that plugin's
`ecosystem-doup` entry in `doup.lock` as unused & remove it. Every later run of a released doup then warns that `doup`
isn't locked & skips it, so doup stops keeping its own pins current
([#103](https://github.com/brad-jones/doup-openspec/issues/103)). It has been hand repaired twice already (374463a,
2d113df).

## What Changes

- A build that isn't a release leaves the implicit `doup` ecosystem's entries in `doup.lock` as they are, whenever it
  locks, upgrades, adds or removes. It still adds nothing: it doesn't lock an entry of its own, doesn't re-resolve the
  kept ones (not even with `--upgrade`), & reports them neither as locked plugins nor as removed.
- This only applies while no ecosystem the repo config lists is named `doup`. A listed `doup` wins, in every build, &
  the implicit plugin's entries are then unused like any other.
- The behavior a release already has is written down for each command, & tested (with an existing entry wherever the
  command keeps one): `doup init` locks the implicit plugin, `doup add` & `doup remove` keep its entry, `doup add doup`
  lists it so the listed one wins, & `doup lock --upgrade` re-resolves it at doup's own version rather than removing it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `core/doup-ecosystem`: a development build keeps the implicit ecosystem's exact-tag lock entries (a new requirement);
  "It is locked like any other plugin" & "A repo's own doup ecosystem wins" gain a scenario for each command that locks
  (set up, add, remove, lock, lock with an upgrade), with their text unchanged.
- `core/lock`: unused entries are removed, except the implicit `doup` ecosystem's in a build that isn't a release.
- `core/upgrade`: upgrading removes unused entries as locking defines, so it gets the same exception.

## Impact

- `projects/doup_core/src/lock.go` & `doup_ecosystem.go`: `planLock`, which `Lock`, `Init`, `Add`, `Remove` &
  `PlanUpgrade` all share, retains those entries in a build that isn't a release.
- Unit tests in `projects/doup_core/src/` for each command, with a pre-existing `ecosystem-doup` entry.
- No change to the CLI, the config & lock formats, the `ecosystem-doup` plugin or any dependency.
- Relies on
  [ADR-0051](../../../docs/decisions/0051-keep-doups-own-plugin-pins-current-with-an-implicit-doup-ecosystem.md) without
  changing it: "a development build adds nothing" still holds.

## Assumptions

Made unattended by `openspec-factory`, for review:

- The issue's reproduction (an `ecosystem-doup` entry reported `removed`, with no `doup` line beside it) comes from a
  doup that adds no implicit plugin: a development build, or a release before 0.1.6, which predates the implicit
  ecosystem. A release from 0.1.6 on always reports the implicit plugin as kept, added or upgraded. Upgrading doup fixes
  the old release case; this change fixes the development build, which `go run`, `task run:*` & the CLI Taskfile's
  default `VERSION` all are, & adds the scenarios & tests the issue asks for.
- `doup add doup` lists the `doup` ecosystem in the config, as adding any other plugin does, rather than reporting the
  implicit one as present: asking to add it is how a user takes it over to configure it.
- A development build can't `doup lock --upgrade doup`: it has no plugin named `doup`, so that fails as for any unknown
  name, as it does today.
