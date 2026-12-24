# Tasks

## 1. The repo config's dependency rules

- [x] 1.1 In `projects/doup_config/src/schemas/repo.schema.json`, add an optional `dependency_rules` array of rules
      (`additionalProperties: false`), each with a required `group` (pattern `^[a-z][a-z0-9-]*$`) & an optional `match`
      (`additionalProperties: false`) of `ecosystems`, `names` (non-empty strings) & `kinds` (enum `next`, `latest`),
      each a list with `minItems: 1`, all described. Verify with schema tests for the spec's "Dependency rules" & "Group
      names are safe in branch names" scenarios: an unknown kind fails at `/dependency_rules/0/match/kinds/0`, `names:
      []` at `/dependency_rules/0/match/names`, a rule without `group` at `/dependency_rules/0`, `group_name` at
      `/dependency_rules/0/group_name`, `Golang_X` at `/dependency_rules/0/group`.
- [x] 1.2 In `projects/doup_config/src/repo.go`, add `DependencyRules []DependencyRule` to `DoupRepoConfigFile` with the
      `DependencyRule` & `DependencyMatch` types (design: "`dependency_rules` in the repo config"), export
      `ImplicitEcosystemName` (`"doup"`), & check in `hydrate` that every `match.ecosystems` name is an ecosystem
      plugin's name or `ImplicitEcosystemName`, failing with an `UnknownRuleEcosystemError` naming the rule index & the
      name. Re-export the new types, constant & error from `lib.go`. Verify with unit tests for the spec's "Rules name
      ecosystems of the config" scenarios (unknown, named by id, `doup`), the env override
      `DOUP_REPO_DEPENDENCY_RULES__0__GROUP=all`, & a round trip: a config without rules saves without
      `dependency_rules`, & one with rules keeps them in order.
- [x] 1.3 Make core's `doupEcosystemName` use `doupconfig.ImplicitEcosystemName`, document `dependency_rules` in
      `projects/doup_config/README.md` beside the other repo config settings, & verify `pixi run -- task lint` passes.

- [x] 1.4 In `projects/doup_core/src/remove.go`, fail removing an ecosystem any rule's `match.ecosystems` names, with a
      `RuleNamesEcosystemError` naming the ecosystem & each rule's index, before anything is written, re-exported from
      `projects/doup_core/lib.go`. Verify with unit tests in `remove_test.go` for core/remove's "Named by a rule" & "Not
      named by any rule" scenarios.

## 2. A group's branch

- [x] 2.1 Add `GroupBranch{Group string; Latest bool}` to `projects/doup_git/src/update_branch.go` (covering
      git/update-branches' "Group branch", "Long group name" & "No clash with a plugin named group"), rendering
      `doup/group/<kind>/<group>-<hash>` with the NUL-prefixed hash of the design, & re-export it from `lib.go`. Verify
      with unit tests: names are stable, `next` & `latest` differ only by kind, & a `GroupBranch` never equals the
      `UpdateBranch` of plugin `group` & dependency of the same name. Document it in `projects/doup_git/README.md`.

## 3. Matching rules & planning grouped updates

- [x] 3.1 Add `projects/doup_core/src/rules.go` with the rule matcher (whole-name `*`/`?` globs, last match wins) &
      `groupOf(rules, plugin, dep, kind)`, & carry the merged config's rules into `RepoState.Rules` from `observe`.
      Verify with unit tests in `rules_test.go` for every scenario of core/grouping's "A rule matches updates by
      ecosystem, name & kind", "Name patterns are whole-name globs" & "The last matching rule wins".
- [x] 3.2 Extend `PlannedUpdate` with `Group` & `Members` (design: "A grouped update is a `PlannedUpdate` with
      members"), with `IsGroup()`, `Plugins()` & a grouped `describe()`, & add `planUpdates(deps, rules)`, which forms
      grouped updates (members in dependency order, groups by name then kind) with their `GroupBranch`, their
      `group-<hash>` version & their `Other`. Verify with unit tests for core/grouping's "A group has an update per
      kind", "A grouped update's updates are in dependency order", "A group's branches are named for the group" & "A
      grouped update's version covers every update in it" scenarios.
- [x] 3.3 Build `observe`'s closed pull request candidates from the dependencies & the merged config's rules, with
      `planUpdates`' grouping step, so every grouped & ungrouped update's branch is listed. Verify with a unit test in
      `observe_test.go` for core/update's "Closed grouped pull request" scenario.

## 4. Reconciling grouped updates

- [x] 4.1 In `reconcile.go`, decide grouped updates first with the existing switch (foreign, declined, rebuild, create),
      using a new `groupFingerprint` (design: "A group's fingerprint combines its plugins") for the rebuild check, add
      the `UpdateGroupChanged` reason, give `CreateReason`, `UpdateReason` & `SkipReason` a `Group bool` with the
      design's group wording, & reword `ChangeEcosystem` & `ChangeEcosystemWith`'s sentences to fit groups. Verify with
      a `fingerprint_test.go` test of `groupFingerprint` (stable for the same plugins, changed by one plugin's image or
      `with`), unit tests in `reconcile_test.go` for core/reconciliation's "Grouped updates are reconciled like a
      dependency's" (including "A decline doesn't carry into a group") & "A grouped pull request is rebuilt when its
      updates change" scenarios, the "Next update grouped" scenario & core/pull-requests' "One of a group's plugins
      changed", & `reason` tests rendering the grouped `CreateReason`, `UpdatePairChanged` & `SkipClosed`, & that the
      ungrouped `ChangeEcosystem` sentence is unchanged.
- [x] 4.2 Order grouped updates before dependency updates within each kind for the limits, & count a grouped update
      once. Verify with unit tests in `limits_test.go` for "Groups first" & "New group".
- [x] 4.3 Add `CloseGrouped`, `CloseGroupEmpty` & `CloseGroupGone`, picked as the design says, teach `known` about every
      configured group's branches, & re-export the new reasons (& `UpdateGroupChanged`) from
      `projects/doup_core/lib.go`. Verify with unit tests for the spec's "Moved into a group", "Group with nothing to
      update" & "Group no longer made" scenarios, & that each reason renders as its spec says.
- [x] 4.4 Protect group branches for failed lookups & skipped plugins, & a dependency's own pull request whose update
      moved into a held back group, with the `SkipHeldBack` reason (design: "Failed lookups & skipped plugins hold a
      group back"), re-exported from `projects/doup_core/lib.go`. Verify with unit tests for "Lookup of a group's
      dependency failed", "doup's ecosystem skipped", "Plugin the rule can't match", "Moved into a held back group",
      "Reason" & "Skipped plugin's reason".
- [x] 4.5 Link a group's `next` & `latest` grouped updates, & a lone update to the group its other kind is in, in
      `reconcile`'s `linkPairs` through a `pairBranch` helper (design: "A lone update whose other kind is grouped links
      to the group"). Verify with unit tests for core/pull-requests' "A group's pull requests link to each other"
      scenarios ("Group's pair", "Group's other merged", "Lone update's group recreated") & "Latest alone, next
      grouped", as reconciled actions.
- [x] 4.6 Document grouping (rules, branches, versions, reasons, & that declines don't carry across a change of
      grouping) in `projects/doup_core/README.md`, & verify `pixi run -- task lint` passes for doup_core.

## 5. Building grouped pull requests

- [x] 5.1 In `content.go`, give a grouped body the design's grouped footer (core/pull-requests' "Grouped footer"), add a
      `Title(u)` function (re-exported from `lib.go`, whose `CommitMessage` doc comment stops calling it the title),
      used by `contentOf` instead of `CommitMessage`, so a grouped title is one line while its commit message lists its
      updates; give a grouped update a grouped body (design: "The grouped body") with the per-member notes budget.
      Verify with unit tests in `content_test.go` for "Grouped title", "A grouped commit lists its updates", "Grouped
      body", "Grouped notes" (body at most 60,000 bytes, every member's newest note in full), "A member's notes couldn't
      be fetched", "A member without notes", "Group too large" & "Many members with many notes", & that a body still
      escapes members' names safely.
- [x] 5.2 In `execute.go`, don't attempt a `CloseGrouped` close (or its branch's deletion) whose group failed to build
      this run, verified by core/grouping's "Members' own pull requests stay open"; apply a group member by member in
      one worktree, one container per plugin run, reporting `StepStart` per container & `StepApply` per member, failing
      on the first member error with its name; make `releaseNotesOf`/`fetch` walk members; & use `pairBranch` &
      `groupFingerprint` in `execute`'s `linkPairs` & `contentOf`. Verify with integration tests in
      `projects/doup_core/tests` (fake plugins) for core/grouping's "Applied in one commit", "Two ecosystems", "One
      update already applied" & "Apply fails", core/update's "Grouped update applied", core/progress's "Grouped update",
      core/pull-requests' "Next grouped, latest alone" (notes fetched once) "Latest alone, next grouped" (the lone pull
      request's body links to the grouped one once both exist), & "Group's pair" (both grouped pull requests created in
      one run, then each updated to link to the other), & core/update's "A grouped dependency's lookup fails".

## 6. Rebasing a grouped pull request

- [x] 6.1 In `repo.go`'s `lookup`, keep every dependency a rule (from the merged config) would put in the target's
      group, either kind, via `onTargetBranch`; in `rebase.go`, use `pairBranch` in `narrowToTarget`, fail a held back
      target with `PullRequestUndecidedError` & reword its message to fit both cases. Verify with tests in
      `rebase_test.go` & `tests/rebase_test.go` for core/rebase's "Grouped pull request", "Group held back by a skipped
      plugin", "Group held back by a failed lookup", "Moved into a group" & "Moved into a held back group" scenarios
      (keeping, for a dependency branch, the members of the groups its updates are in), & that the existing rebase tests
      still pass.

## 7. The CLI

- [ ] 7.1 In `projects/doup_cli/cmd/progress_live.go`, label a grouped update's row `group <name> <kind>`. Verify with a
      unit test in `progress_live_test.go` for cli/progress's "Grouped update" scenario.

## 8. Integration checks

- [ ] 8.1 Run `pixi run -- task lint`, `pixi run -- task test:unit` & `pixi run -- task test:integration`, & check
      `CGO_ENABLED=0 go build ./...` in doup_config, doup_git, doup_core & doup_cli; fix whatever fails.
- [ ] 8.2 Run `pixi run -- task tidy` & confirm no module's `go.mod`/`go.sum` changes are left uncommitted.

## Workflow follow-up

- Verify, sync the specs & archive the change, then open the pull request.
