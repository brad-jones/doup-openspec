# Proposal

## Why

doup opens one pull request per dependency update. Related dependencies, eg: every `@types/*` package, a monorepo's
sibling modules or every `golang.org/x/*` module, are usually best upgraded together, & one pull request each is noise
for reviewers & CI, & can leave related packages out of step. Renovate solves this with `packageRules` & `groupName`
([#22](https://github.com/brad-jones/doup-openspec/issues/22)), & doup has no equivalent yet.

## What Changes

- **A repo config can list `dependency_rules`.** Each rule has an optional `match`, which picks updates by their
  ecosystem plugin (`ecosystems`), their dependency's name (`names`, with `*` & `?` wildcards) & their kind (`kinds`:
  `next` or `latest`), & a `group` naming the group the matched updates go in. When several rules match an update, the
  last one wins. This is the start of doup's equivalent of Renovate's `packageRules`: `group` is the only effect a rule
  has for now (see Follow-ups).
- **A group's updates are proposed in one pull request per kind.** Every `next` update a group gets goes into one pull
  request, & every `latest` update into another, so non-breaking & likely breaking updates are never mixed. The two link
  to each other, as a dependency's `next` & `latest` pull requests already do. Each lives on a branch named for the
  group, eg: `doup/group/next/golang-x-<hash>`.
- **A grouped pull request is built in one worktree & one commit.** doup applies each of its updates in turn, with the
  ecosystem plugin that found it, then commits & pushes once. If any of them fails, nothing is pushed.
- **A grouped pull request is kept current & declined like any other.** It is rebuilt when the set of updates in it, or
  any of their versions, changes, when doup or a plugin changes, or when it is behind the default branch. Closing it
  without merging declines that exact set of versions: doup proposes the group again only once something in it changes.
- **Updates no rule groups behave as today**, one pull request each.
- **Its title, commit message & body describe the whole group**: the group's name & kind, a table of every update in it,
  where each dependency is used & each dependency's release notes, within the existing size limit.
- **Limits count a grouped pull request once**, & an update that moves into a group has its own pull request closed,
  saying which group now proposes it.
- **`doup rebase` works on grouped pull requests too.**
- **Two new ADRs**: the host groups updates & applies a group one dependency at a time through the unchanged ecosystem
  interface; & dependency rules match in order, the last match winning, with `*` & `?` name globs.

## Capabilities

### New Capabilities

- `core/grouping`: how dependency rules match updates & put them in groups, & what a group's updates become: one update
  per group & kind, its branch, its version & how it is applied.

### Modified Capabilities

- `config/repo-config`: the new `dependency_rules` & how they are validated.
- `core/reconciliation`: grouped updates are reconciled like a dependency's, the order limits choose them in, the reason
  an update's own pull request is closed when it moves into a group, & how failed lookups protect groups.
- `core/update`: a grouped update is applied member by member in one worktree, & a rule's groups shape which closed pull
  requests are listed.
- `core/pull-requests`: the title, commit message, body & fingerprint of a grouped pull request.
- `core/rebase`: rebasing a grouped pull request looks up every dependency its group could hold.
- `core/remove`: removing an ecosystem a dependency rule names fails, naming the rule.
- `git/update-branches`: a group's branch name.
- `core/progress`: a grouped update reports starting & applying for each of its updates.
- `cli/progress`: a grouped update's row names its group.

## Impact

- `projects/doup_config`: `repo.schema.json` & `DoupRepoConfigFile` gain `dependency_rules`, with a check that every
  ecosystem a rule names is one of the config's (or `doup`), & its README documents them.
- `projects/doup_git`: a `GroupBranch` alongside `UpdateBranch`, naming a group's branches.
- `projects/doup_core`: rule matching & grouping, a grouped `PlannedUpdate`, reconciliation of grouped updates, applying
  a group in one worktree, grouped titles, bodies & fingerprints, new close & skip reasons, & rebase of a grouped pull
  request. Its README documents grouping.
- `projects/doup_core`'s `remove.go`: refuses to remove an ecosystem a rule names.
- `projects/doup_cli`: the live progress row of a grouped update.
- No change to the plugin interfaces, the bindings or any plugin.
- Docs: two new ADRs & the ADR index.

## Assumptions

- **The host groups, the plugins don't.** The issue's owner prefers to keep plugins simple, & the ecosystem interface
  already applies one dependency at a time, so a group is applied by calling `applyUpdates` once per update. Plugins
  aren't told about groups (see the ADR & design).
- **Groups never mix `next` & `latest` updates.** doup's kinds are its equivalent of Renovate's update types (versions
  are opaque to the host, so major/minor/patch can't be told apart). A group is split by kind, & `match.kinds` lets a
  rule group only one kind, eg: group the `next` updates of `@types/*` but leave each `latest` update on its own.
- **A group with one update is still a group.** Its pull request is the group's, so the branch doesn't change as the
  group grows from one update to two & back.
- **Closing a grouped pull request declines its exact set of versions**, not each update in it. Declining one dependency
  out of a group is left to a later effect (see Follow-ups).
- **A group is held back while it can't be built in full.** When the versions of a dependency the rules would put in a
  group couldn't be looked up, or an ecosystem plugin a group's rules could match was skipped, the group's pull request
  is neither created, rebuilt nor closed that run, & its branch is kept, as doup can't tell what the group should hold.
  The members' own pull requests are kept open meanwhile.
- **A rule's `ecosystems` must name ecosystems of the config, or `doup`** (doup's implicit ecosystem), so a typo fails
  loading rather than silently matching nothing.
- **`names` globs match the whole name, case-sensitively, `*` across `/` too**, so `golang.org/x/*` & `@types/*` work as
  people expect. Regular expressions & negation are left out until needed.

- **A member's own pull request stays open until its group's pull request is built.** It isn't closed while the group is
  held back, nor when the group fails to build that run, so the update is always proposed somewhere.
- **Removing an ecosystem a rule names fails**, naming the rule, rather than editing the rule. Dropping the name from
  the rule's `ecosystems` could leave it empty, which would silently widen the rule to every ecosystem.
- **Declines don't carry across a change of grouping.** A version declined on a dependency's own branch is proposed
  again once a rule moves the update into a group (a new branch), & a declined group's updates are proposed again one by
  one once its rule is removed. Declines are per branch, & the maintainer changed what they asked doup for.
- **This change only refs #22, it doesn't close it.** The issue's comments widen it to Renovate's `packageRules` as a
  whole, including turning updates off, which is deferred (see Follow-ups). The pull request references the issue so it
  stays open for the rest.

## Follow-ups

- **Turning updates off with a rule** (Renovate's `enabled: false`), for a dependency, a group of them or a kind, as the
  issue's comments ask. Rules are designed to take more effects, so it adds an effect, not a new mechanism.
- Matching by registry, & excluding names (negation), in `match`.
- Holding back fewer groups while the implicit `doup` ecosystem is skipped, by matching rules against its dependencies
  (the config's plugin references) rather than every group whose rule leaves out `ecosystems`.
- Letting an ecosystem plugin apply several of a group's updates in one call, if applying them one by one proves slow.
