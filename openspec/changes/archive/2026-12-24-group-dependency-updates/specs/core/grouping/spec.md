# Spec Delta

## Purpose

Defines how a repo config's dependency rules match updates & put them in groups, & what a group's updates become: one
update per group & kind, with its own branch, version & fingerprint, built from every update in it.

## ADDED Requirements

### Requirement: A rule matches updates by ecosystem, name & kind

A rule SHALL match an update when every criterion its `match` gives matches: `ecosystems` when it lists the name of the
update's ecosystem plugin, `names` when one of its patterns matches the dependency's name, & `kinds` when it lists the
update's kind, `next` or `latest`. A criterion left out SHALL match every update, so a rule without `match` matches them
all.

#### Scenario: Every criterion must match

- **GIVEN** a rule matching `ecosystems: [go]` & `names: ["golang.org/x/*"]`
- **WHEN** it is checked against `go`'s `golang.org/x/net`, `go`'s `github.com/spf13/cobra` & `cargo`'s
  `golang.org/x/fake`
- **THEN** it matches only `golang.org/x/net`

#### Scenario: Kind

- **GIVEN** a rule matching `kinds: [next]`
- **WHEN** `serde` has a `next` & a `latest` update
- **THEN** it matches only the `next` update

#### Scenario: No match

- **GIVEN** a rule with a `group` & no `match`
- **WHEN** a repo has updates from two ecosystems
- **THEN** it matches every one of them

### Requirement: Name patterns are whole-name globs

A pattern SHALL match a dependency's whole name, case-sensitively. In it, `*` SHALL match any run of characters,
including none & including `/`, `?` SHALL match any one character, & every other character SHALL match only itself.

#### Scenario: Star across slashes

- **WHEN** the pattern `github.com/aws/aws-sdk-go-v2/*` is checked against `github.com/aws/aws-sdk-go-v2/service/s3`
- **THEN** it matches

#### Scenario: Whole name

- **WHEN** the pattern `@types/node` is checked against `@types/node-fetch`
- **THEN** it doesn't match

#### Scenario: Case-sensitive

- **WHEN** the pattern `Serde` is checked against `serde`
- **THEN** it doesn't match

#### Scenario: Single character

- **WHEN** the pattern `v?` is checked against `v1` & `v10`
- **THEN** it matches `v1` only

### Requirement: The last matching rule wins

An update SHALL take the `group` of the last of the repo config's `dependency_rules` that matches it. An update no rule
matches SHALL be in no group, & SHALL be proposed on its own as before.

#### Scenario: Later rule overrides

- **GIVEN** a first rule putting every `@types/*` update in group `types`, & a second putting `@types/node` in group
  `node`
- **WHEN** `@types/node` & `@types/react` have updates
- **THEN** `@types/node`'s update is in `node`, & `@types/react`'s in `types`

#### Scenario: Unmatched

- **GIVEN** a rule grouping `golang.org/x/*`
- **WHEN** `github.com/spf13/cobra` has an update
- **THEN** it is proposed on its own, on its own branch

### Requirement: A group has an update per kind

All the updates of one kind that are in the same group SHALL be proposed together, as one grouped update of that kind:
up to one `next` & one `latest` grouped update per group. A grouped update SHALL hold at least one update, & SHALL never
mix kinds.

#### Scenario: Next & latest

- **GIVEN** a group `golang-x` holding the `next` updates of `golang.org/x/net` & `golang.org/x/text`, & the `latest`
  update of `golang.org/x/net`
- **WHEN** the repo is reconciled
- **THEN** there is one `next` grouped update holding both `next` updates, & one `latest` grouped update holding the
  `latest` one

#### Scenario: Group of one

- **GIVEN** a group holding a single update
- **WHEN** the repo is reconciled
- **THEN** it is still proposed as the group's grouped update, on the group's branch

#### Scenario: Across ecosystems

- **GIVEN** a rule grouping every update with no `ecosystems`, & `next` updates from `go` & `bun`
- **WHEN** the repo is reconciled
- **THEN** both are in one `next` grouped update

### Requirement: A grouped update's updates are in dependency order

The updates in a grouped update SHALL be ordered by plugin, then dependency name, then registry, wherever it lists or
applies them.

#### Scenario: Order

- **GIVEN** a grouped update holding `go`'s `golang.org/x/text`, `bun`'s `zod` & `go`'s `golang.org/x/net`
- **WHEN** it is applied
- **THEN** `zod` is applied first, then `golang.org/x/net`, then `golang.org/x/text`

### Requirement: A group's branches are named for the group

A grouped update's branch SHALL be its group's branch for its kind (see the git/update-branches capability's "Group
branch name"). A group's branches SHALL not change as its updates change.

#### Scenario: Branch names

- **WHEN** group `golang-x` has a `next` & a `latest` grouped update
- **THEN** they are on `doup/group/next/golang-x-<hash>` & `doup/group/latest/golang-x-<hash>`

#### Scenario: Stable branch

- **GIVEN** an open grouped pull request for group `types` holding 2 updates
- **WHEN** a third `@types/*` dependency gets an update on a later run
- **THEN** the third update joins the same pull request, on the same branch

### Requirement: A grouped update's version covers every update in it

A grouped update's version, recorded on its pull request, SHALL be derived from the plugin, name, registry & version of
every update in it, so that it changes whenever an update joins or leaves the group or any of their versions changes, &
SHALL hold no whitespace.

#### Scenario: New version of a member

- **GIVEN** a grouped update holding `golang.org/x/net` to `v0.30.0` & `golang.org/x/text` to `v0.20.0`
- **WHEN** `golang.org/x/text` later updates to `v0.21.0` instead
- **THEN** the grouped update's version is different

#### Scenario: Same updates

- **WHEN** the same updates, at the same versions, are grouped on two runs
- **THEN** the grouped update has the same version on both

### Requirement: A grouped update is applied update by update

A grouped update SHALL be built in one worktree of its branch: each of its updates SHALL be applied in turn by its own
ecosystem plugin, in a writable container of that plugin started for the group, & whatever changed SHALL then be
committed once & pushed. An update in the group that changes nothing SHALL NOT fail the group, but the group SHALL fail
when nothing changed at all.

#### Scenario: Applied in one commit

- **GIVEN** a grouped update holding `golang.org/x/net` & `golang.org/x/text`
- **WHEN** it is executed
- **THEN** `go` applies each of them in the same worktree, & one commit with both changes is pushed to the group's
  branch

#### Scenario: Two ecosystems

- **GIVEN** a grouped update holding updates from `go` & `bun`
- **WHEN** it is executed
- **THEN** `bun` applies its update & `go` its own, each in a container of its own on the same worktree, & one commit is
  pushed

#### Scenario: One update already applied

- **GIVEN** a grouped update whose first update also moved its second dependency to its target, so the second's apply
  changes nothing
- **WHEN** it is executed
- **THEN** the group's commit is still pushed

### Requirement: A failed update fails its group

When any of a grouped update's updates can't be applied, the grouped update's action SHALL fail, naming that update, the
rest of its updates SHALL NOT be applied, & nothing SHALL be pushed nor any pull request created or updated.

#### Scenario: Apply fails

- **GIVEN** a grouped update of 3 updates whose second fails to apply
- **WHEN** it is executed
- **THEN** its action fails naming the second update, the third isn't applied, & the branch & pull request are left as
  they were

#### Scenario: Members' own pull requests stay open

- **GIVEN** an open pull request on `doup/cargo/next/serde-<hash>`, & a new rule putting `serde`'s `next` update in
  group `rust`, whose grouped update fails to apply
- **WHEN** the repo is updated
- **THEN** `serde`'s own pull request isn't closed & its branch isn't deleted, so the update is still proposed
