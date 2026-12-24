# Design

## Context

See proposal.md for why, & the delta specs for the behavior. What exists today:

- A repo's update runs in stages (`projects/doup_core/src/repo.go`): clone, config, plugins, discover, look up, observe,
  **reconcile**, execute. `reconcile` (`reconcile.go`) is pure: it decides every action from a `RepoState` alone, & is
  unit tested without any plugin.
- An update is a `PlannedUpdate` (`action.go`): one dependency, one kind, one target version, one branch. Its branch is
  a `doupgit.UpdateBranch` (`projects/doup_git/src/update_branch.go`), `doup/<plugin>/<kind>/<dependency>-<hash>`, the
  hash being of the plugin, name & registry.
- doup keeps no state between runs. A pull request carries its `version` & `fingerprint` (in hidden markers, for
  GitHub), a declined version is a pull request closed at that version, & what built a pull request is its fingerprint
  (`fingerprint.go`), whose `ecosystem` & `ecosystem-with` parts are of one ecosystem plugin.
- `execute.go` builds an update in one worktree (`applyUpdate`), starting a writable container of its ecosystem
  (`applyIn`) & calling `applyUpdates` once, then commits, pushes & creates or updates the pull request, whose body
  (`content.go`) describes one dependency. `linkPairs` (in both `reconcile.go` & `execute.go`) links a dependency's
  `next` & `latest` pull requests through `Other`/`OtherPR` & the fingerprint's `pair` part.
- `doup rebase` (`rebase.go`) looks up only the dependencies with an update on the target's branch (`onBranch`), &
  narrows the reconciled actions to that branch (`narrowToTarget`).
- The repo config (`projects/doup_config/src/repo.go`, `schemas/repo.schema.json`) has no notion of rules.

This change records
[ADR-0064](../../../docs/decisions/0064-group-updates-in-the-host-applying-a-group-one-dependency-at-a-time.md) &
[ADR-0065](../../../docs/decisions/0065-match-dependencies-with-ordered-rules-the-last-match-winning.md). It relies on
[ADR-0016](../../../docs/decisions/0016-describe-config-files-with-json-schema.md) for the config's shape &
[ADR-0051](../../../docs/decisions/0051-keep-doups-own-plugin-pins-current-with-an-implicit-doup-ecosystem.md) for the
implicit `doup` ecosystem a rule may name.

## Goals / Non-Goals

**Goals:**

- Grouping stays in pure, unit tested code: matching rules & forming groups happen in `reconcile`'s input, from the
  `RepoState`, with no I/O.
- A grouped update goes through the same decisions as a dependency's update (foreign, declined, rebuild, create, limits,
  pairing), so nothing is special-cased twice.
- No change to any plugin interface, binding or plugin.
- Rules can take more effects later (eg: `enabled: false`) without a new mechanism.

**Non-Goals:**

- Turning updates off, matching by registry & excluding names: follow-ups (see proposal).
- Plugins applying several updates in one call (see ADR-0064).
- Grouping across repos, or a dashboard of groups.

## Decisions

### `dependency_rules` in the repo config, a `match` & a `group` per rule

`DoupRepoConfigFile` gets `DependencyRules []DependencyRule` (`json:"dependency_rules,omitempty"`), each rule `Match
*DependencyMatch` (`json:"match,omitzero"`) & `Group string`, & `DependencyMatch` has `Ecosystems`, `Names` & `Kinds
[]string` (`omitempty`). The schema gives each `additionalProperties: false`, `minItems: 1` on each list, an enum for
`kinds`, `minLength: 1` on names, & `group` the pattern `^[a-z][a-z0-9-]*$` & `required`. Env overrides need nothing
new: `DOUP_REPO_DEPENDENCY_RULES__0__GROUP=all` already builds a list item.

`hydrate` checks each rule's `ecosystems` against the config's ecosystem plugin names (`Plugin names`), plus the name of
doup's implicit ecosystem, exported from doup_config as `ImplicitEcosystemName` (`"doup"`) so core's `doupEcosystemName`
uses the same constant rather than a second literal. An unknown name is an `UnknownRuleEcosystemError` naming the rule's
index & the name. It is checked in both views, as plugin names (`checkPluginNames`) are, since names can't use
`${env:...}`.

Why a `match` object, rather than Renovate's flat `matchPackageNames` beside the effect: it keeps what a rule picks
apart from what it does, so a reader (& a later `enabled`) can't confuse the two. Why `dependency_rules` rather than
`package_rules`: doup calls them dependencies everywhere else, in config, specs & bodies. Why `group` is required for
now: it is a rule's only effect, so a rule without it does nothing & is most likely a mistake. When a second effect is
added, the schema relaxes it to "at least one effect".

Rejected: putting groups on each ecosystem plugin (`ecosystems[].groups`), as Dependabot does. It can't group across
ecosystems (eg: a monorepo's Go & JS sides), & ties grouping to plugin config, which plugins (not doup) validate.

### Rules match in order, the last match winning, with whole-name globs

See ADR-0065. Matching is a pure function in core (`rules.go`), `groupOf(rules, plugin, dep, kind) string`, empty for no
group. A pattern is matched as written, with no compile step: `*` is any run of characters, `?` any one character,
everything else literal, matched against the whole name, case-sensitively. It is implemented directly (a small
backtracking matcher), not with `path.Match` (whose `*` stops at `/` & which has `[...]` classes & escapes that could
make a pattern invalid) nor with a regular expression.

### A grouped update is a `PlannedUpdate` with members

`PlannedUpdate` gets `Group string` & `Members []PlannedUpdate`. A grouped update has `Group` set, its `Kind`, its
`Branch`, its `To` (the group's version, below) & its `Other` (the other kind's group version, empty when the group has
no update of that kind), & leaves `Plugin` & `Dependency` empty; each member is an ordinary single update (with its own
`Plugin`, `Dependency`, `Kind`, `To`), whose `Branch`, `Other` & `OtherPR` are left empty as they never stand alone.
Helpers on `PlannedUpdate` (`IsGroup()`, `Plugins()`, `describe()`, the commit message & body) branch on `Group`.

Why one type rather than an interface with two implementations: every action, report, event & progress row holds a
`*PlannedUpdate` today, & reconciliation's decisions (foreign, declined, rebuild, limits, pairing) only use the branch,
version, kind & fingerprint, which both have. A separate type would duplicate each of those paths.

`updatesOf` stays per dependency. A new `planUpdates(deps, rules)` (the dependencies & the merged config's
`[]doupconfig.DependencyRule`, so both `reconcile`, from a `RepoState`, & `observe`, before there is one, can call it)
runs every dependency's `updatesOf`, looks each update's group up with `groupOf`, & returns the ungrouped updates (in
dependency order) & the grouped ones (members in dependency order, groups by name & kind). `reconcile` then walks the
grouped updates first, then the rest, with the same switch it uses today. Deciding groups first puts them first in the
report & in `deferCreates`' order, which sorts creates by kind only (stable), so groups come before dependencies within
a kind, as the spec asks.

### A group's branch: `doup/group/<kind>/<name>-<hash>`

`doupgit.GroupBranch{Group string; Latest bool}` renders `doup/group/<kind>/<group>-<hash>`, the hash a short SHA-256 of
a NUL, `group`, a NUL & the group name. An `UpdateBranch` hash starts with the plugin's name, which is never empty &
never starts with NUL, so the two hashes can't be equal even when a plugin is named `group` & has a dependency named as
a group. The readable `group` segment is for people; the issue's owner asked for the group's name to be the branch's
last segment before the hash. Rejected: `doup/<plugin>/...` for single-plugin groups only (a group's plugins can change
as its members do, which would move its branch), & a `_group` segment no plugin name can take (ugly, & the hash already
keeps them apart).

The group segment goes through `branchSegment`, as a dependency's does, so it is cut to 100 bytes like any other
segment; the hash is of the whole name, so two long names that share their first 100 bytes still get distinct branches.
The schema adds no `maxLength`, as nothing else bounds a group's name. The hash is 4 bytes like an `UpdateBranch`'s:
distinct groups clashing is unlikely, not impossible, exactly as for dependencies today; what is guaranteed is that a
group's hash input can never be a dependency's.

The `known` & `skipped` maps in `reconcile` see group branches through the configured group names: every group named by
a rule has both kinds' branches computed, so a pull request on one of them is closed with a group's reason.

### A group's version: `group-<hash>` of its members

The grouped update's `To` is `group-` & the first 16 hex chars of a SHA-256 over each member's plugin, name, registry &
target version, NUL separated, members in dependency order. It is what the platform records as the pull request's
version, so the existing rules work unchanged: a different version rebuilds an open pull request, & a pull request
closed at this version declines it. It has no whitespace, as the platform interface requires.

Why the exact set, rather than declining each member's version: the platform records one version per pull request, &
recording every member's would need a new marker & a new way to decide what's left of a group when part of it is
declined. Declining the exact set is what a maintainer closing the pull request sees, & re-proposing once anything in it
changes matches how a dependency's declined version works today. A future `enabled: false` rule is the way to turn one
dependency off (see proposal's Follow-ups).

The rebuild reason for a group whose version changed is a new `UpdateGroupChanged` ("the updates it groups changed"),
not `UpdateNewVersion`, whose sentence names versions that mean nothing for a group. The declined reason reuses
`SkipClosed` with wording that fits both ("proposed these updates" for a group). The other reasons & texts a group
reuses get group wording too, rather than printing an opaque `group-<hash>` or speaking of "the dependency":

- `CreateReason` with earlier closed pull requests: "Pull request #N, which proposed an earlier set of these updates,
  was closed without being merged, but the updates have changed since, so doup proposes them."
- `UpdatePairChanged`: "The group's other pull request changed, …".
- The body's footer: "Close it to decline this set of updates: doup proposes the group again only once an update in it
  changes."

So `CreateReason`, `UpdateReason` & `SkipReason` each get a `Group bool` (set by `reconcile` for a grouped update),
rather than a reason type per case. The new reasons carry what they name: `CloseReason.Group string` for `CloseGrouped`
(the group the update moved into), & `SkipReason.HeldBackDependency` & `HeldBackPlugin string` for `SkipHeldBack` (one
of them set).

Declines are per branch, so they don't carry across a change of grouping: a version declined on a dependency's own
branch is proposed again once a rule moves it into a group, & a declined group's updates come back one by one once its
rule is removed. The proposal records it as an assumption, & doup_core's README says so.

### A group's fingerprint combines its plugins

`Fingerprint` keeps its rendered shape (`host=…,platform=…,platform-with=…,ecosystem=…,ecosystem-with=…[,pair=…]`), so
`ChangesSince` & `PairOf` are unchanged. For a grouped update, `groupFingerprint(fingerprints, plugins)` takes the
platform & host parts from any member's fingerprint (they are the repo's), & sets `ecosystem` to a short hash of each
member plugin's name & short digest, & `ecosystem-with` to one of each name & `with` hash, plugins sorted by name. A
change to any plugin's image or `with` then shows as `ChangeEcosystem` or `ChangeEcosystemWith`. An ungrouped pull
request's sentences are unchanged ("the ecosystem plugin changed"); with `UpdateReason.Group` set they read "an
ecosystem plugin changed" / "an ecosystem plugin's config changed".

Rejected: one `ecosystem.<name>=` part per plugin. It is more precise in the rebuild reason, but grows with the group &
needs `ChangesSince` to learn a variable set of parts.

### Applying a group: one worktree, one container per plugin, members in order

See ADR-0064. `applyUpdate` is unchanged up to `applyIn`, which, for a group, walks the members in dependency order,
which groups them by plugin; for each run of one plugin's members it starts one writable container of that plugin on the
worktree (reporting `StepStart`), calls `applyUpdates` for each member (reporting `StepApply`), & closes the container
before the next plugin's. The first error stops it & fails the action as `OpApply`, wrapped so it names the member
(`applying <name> to <version>`). Then the commit (`CommitMessage`, now multi-line for a group), push & pull request go
on as today, so `ErrNothingChanged` still fails a group that changed nothing at all.

Why a container per plugin, not per member: starting a container is the slow part, & a plugin's members are applied one
after the other anyway. Why not one container per plugin running in parallel: they'd write to the same worktree & lock
files at once.

### The grouped body

A grouped body is built by its own `groupBody` & `groupHead` (`content_group.go`), which `contentOf` calls for a grouped
update, reusing `prBody`'s pieces (`fitNotes`, `cell`, `code`, the bisection that cuts tables) & its size logic:

- The head: a summary ("This updates N dependencies of the `golang-x` group, …"), the `latest` warning, the pair note
  (pointing at the group's other grouped pull request), the rebuild note, an "Updates" table (dependency, ecosystem
  plugin, registry, current, updated to), & "Where it's used" as one table with a leading Dependency column. Cutting
  down occurrences by bisection works unchanged over the flattened list.
- Release notes: a `### <name>` heading per member (with its plugin, & registry when set, added when two members share a
  name), each member's notes rendered by `fitNotes` within its budget. Budgets are handed out smallest need first (a
  member's need is what its notes take in full), each member getting at most an equal share of what is left, so a member
  needing less passes room on whatever its place, while sections still render in dependency order. A member's budget is
  net of its heading & `omittedReserve`, so the "_N older releases left out._" line always fits.
- The head-fits check of a grouped body reserves, beyond `minNotesRoom`, a heading & `omittedReserve` for every member
  it lists, so a group of many members with short names can't overrun the limit through per-member overheads.
- Too large a group: when the head still doesn't fit once every occurrence is cut, the Updates table is cut the same
  way, by bisection over its rows, keeping the first members in dependency order & ending with "_N more updates in this
  group._", & the release notes section only has sections for the members listed. This keeps the existing guarantee that
  a body is at most `MaxBodyLen`, whatever the group's size.

Release notes are still fetched per dependency (`releaseNotesOf` keys by plugin, name & registry): it now walks each
action's members too, keeping the newest target per dependency, so a dependency whose `next` update is grouped & whose
`latest` isn't is fetched once, up to the latest. `prBody` takes each member's notes & notes error (a slice of
`memberNotes{notes, err}` alongside the members), so a member whose notes couldn't be fetched says so in its own
section, & one without notes says none were found, while the others' notes are shown.

The title is `chore(doup): update group <group>`, with ` (latest)` for a `latest` grouped update, & the commit message
adds a blank line & a line per member. A new `Title(u)` gives the title, & `contentOf` uses it rather than
`CommitMessage`, so a grouped title is never multi-line. Rejected: listing members in the title (long, & changes as the
group does).

### Failed lookups & skipped plugins hold a group back

`reconcile`'s `protected` set gets, for each failed dependency & each kind, the branch of the group `groupOf` gives it.
For each skipped plugin, it gets the branches of every group named by a rule whose `ecosystems` is empty or lists the
plugin, for the kinds that rule's `kinds` allows (both when it gives none). A grouped update on a protected branch is
skipped with a new `SkipHeldBack` reason, naming the dependency or plugin, instead of being created or rebuilt, & a
protected branch's pull request isn't closed nor the branch deleted. In a rebase, `narrowToTarget` treats a held back
skip on the target like no action at all: unless a dependency error explains it, the repo fails with
`PullRequestUndecidedError`, whose message becomes "doup can't tell whether <url> is still wanted, as a plugin it
depends on couldn't be loaded, so it's left alone", which reads right for both cases.

A dependency's own open pull request whose update moved into a held back group is protected too: `closeKind` would
otherwise close it as `CloseGrouped`, pointing at a pull request that isn't created or rebuilt this run, leaving the
update proposed nowhere. It is closed by the first run that builds the group.

The same holds when the group fails to build: `execute` closes pull requests after the updates, so it knows each group's
outcome. A `CloseGrouped` close whose group's create or update for that kind failed this run is reported as not
attempted (`OutcomeNotAttempted`), & so is the deletion of its branch, the way a deletion whose close failed already is.
A later run that builds the group closes it.

The `SkipHeldBack` reason for a skipped plugin adds "run `doup lock` if its image isn't locked", the same hint the
skipped plugin's warning logs, as the only plugin that can be skipped is the implicit `doup` ecosystem, which is skipped
when its image isn't locked, eg: after upgrading doup until `doup lock` runs. Rejected for now: protecting a group only
when its rules could match the skipped plugin's actual dependencies (for `doup`, the config's plugin references). It
would hold back fewer groups, but needs the host to know a skipped plugin's dependencies without the plugin. It is a
follow-up if stalled groups after upgrades prove a nuisance.

Rejected: building the group without the failed member. That would rebuild (& drop the member's change from) an open
pull request every time a registry has a hiccup, & bring it back on the next run.

### Closing a dependency's pull request when its update moves into a group

`closeKind` gets the update's group: when a dependency's update branch has an open pull request & `planUpdates` put that
update in a group, the close reason is a new `CloseGrouped` naming the group. A group branch with no grouped update gets
`CloseGroupEmpty` when a rule still names the group, & `CloseGroupGone` when none does. A `doup/group/` branch that
matches no configured group is taken to be a gone group's.

### A lone update whose other kind is grouped links to the group

With a rule like `kinds: [next]`, a dependency's `next` update is grouped & its `latest` update stays on its own. The
lone update keeps `Other` (its body still says doup also proposes the other version), & `pairBranch(u)` returns the
branch of the group its other kind is in, so both `linkPairs` link it to the group's pull request, record it in `pair`,
& rebuild it when that pull request is created, recreated or gone. The link is one way: a grouped body's pair note is
about the group's other kind, not a member's lone update. `planUpdates` knows each update's group, so it sets a
`pairGroup` on the lone update for `pairBranch` to use. Rejected: clearing `Other` on the lone update, which loses the
"merge that one instead" hint on a `latest` pull request.

A rebase closes a pull request whose update moved into a group, as an update does, but doesn't create the group's pull
request, which the next update run creates (see core/rebase's "Rebasing a pull request whose update moved into a group
closes it"). The window is the same as for a deferred group.

### Removing an ecosystem a rule names fails

`doup remove` (`remove.go`) checks, with the other checks before anything is written, that no rule's `match.ecosystems`
names an ecosystem being removed, failing with a new `RuleNamesEcosystemError` naming the ecosystem & each rule's index.
Without it, remove would save a config that then fails to load, as `save` doesn't re-validate. Rejected: dropping the
name from the rule, which could empty its `ecosystems` & so silently widen it to every ecosystem.

### Rebase of a grouped pull request

`onBranch` becomes `onTargetBranch(rules, d, branch)`: true when one of `d`'s update branches is `branch`, or when
`groupOf` puts either kind of `d`'s update in a group with a branch equal to `branch`'s group (both kinds are kept, so
the pair is reconciled). Pair handling in `narrowToTarget` & both `linkPairs` uses a new `pairBranch(u)` helper (the
other kind's group branch for a group, as `branchOf` gives it for a dependency) instead of calling `branchOf` directly.

The dependency filter runs in `repo.go`'s `lookup`, before `observe` builds the `RepoState`, so `onTargetBranch` takes
its rules from the merged config (the same `[]DependencyRule` `observe` later carries into `RepoState.Rules`), &
`observe`'s closed pull request candidates are likewise built from the dependencies & those rules with `planUpdates`'
grouping step, not from a `RepoState`.

For a dependency's own branch, `onTargetBranch` also keeps every dependency a rule would put in the groups that
dependency's updates are in (either kind), so a rebase can tell whether that group is held back before closing the pull
request as `CloseGrouped`.

### Progress & the CLI

`ActionStarted`, `ActionStep` & `ActionFinished` are unchanged. `Action.Describe()` reads `create PR: group golang-x
(next, 3 updates)` for a group, & the CLI's `actionLabel` uses `group <name> <kind>` when `Update.Group` is set.

### HostRevision is not bumped

Nothing about an ungrouped pull request's title, body or build changes, so open pull requests aren't rebuilt by this
release. Grouped pull requests are new.

## Risks / Trade-offs

- [An earlier member's apply moves a later member, eg: Go's MVS raising `golang.org/x/sys` while updating
  `golang.org/x/net`, so the later apply downgrades or conflicts.] → Members are applied in dependency order, & an apply
  that has nothing left to do is fine. A plugin whose apply fails surfaces as a failed group naming the member, & the
  maintainer can split the group with a rule. A plugin-side batch apply (follow-up) would fix it properly.
- [One flaky member fails the whole group.] → That's deliberate (see the spec's "A failed update fails its group"): a
  partial group would change its version & rebuild every run. The report names the member.
- [Closing a grouped pull request declines the whole set, so one unwanted major blocks the group's others until
  something changes.] → The proposal records it; `kinds: [next]` keeps majors out of groups, & `enabled: false`
  (follow-up) will turn one dependency off.
- [A plugin named `group` would share the readable branch prefix with groups, & a skipped `group` plugin protects group
  branches too.] → The hashes keep the branches apart; over-protecting only holds groups back for a run. A plugin named
  `group` only gets a wrong close reason: an unknown `doup/group/` branch is closed as `CloseGroupGone` unless a
  configured ecosystem is named `group`, in which case the usual `CloseNoLongerUsed` is used.
- [A group's rebuild reason says only that an ecosystem plugin changed, not which.] → Accepted for a simpler, unchanged
  fingerprint format.
- [A dependency's own pull request is closed as its update moves into a group, while the group's new pull request may be
  deferred by `max_new_per_hour`.] → The closed pull request frees its `max_open` slot for the group in the same run, &
  a deferred group is created by a later run. The update is never lost, only delayed, which is what the limits are for.
- [While the implicit `doup` ecosystem is skipped (its image not locked, eg: after upgrading doup), every group whose
  rule leaves out `ecosystems` is held back, often for several runs.] → The held back reason says to run `doup lock`,
  the dependencies' own pull requests are kept open meanwhile, & narrowing the protection is a follow-up.
- [Rules that put many updates in one group make a large body.] → The body's size limit, the cut Updates table & the
  per-member note budget bound it.

## Migration Plan

Rolling back is reverting the change: repo configs with `dependency_rules` would then fail schema validation, & open
grouped pull requests would be closed as their branches have no update (`CloseNoLongerUsed`) on the next run.
