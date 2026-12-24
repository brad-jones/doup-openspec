---
status: accepted
date: 2026-12-24
decision-makers: Brad Jones
tags:
  - config
  - core
---

# Match dependencies with ordered rules, the last match winning, with whole-name globs

## Context and Problem Statement

The repo config gets `dependency_rules`, doup's start on an equivalent of Renovate's `packageRules`
([#22](https://github.com/brad-jones/doup-openspec/issues/22)). A rule picks updates & says something about them: for
now, which group they are in, & later more, eg: turning them off, as the issue's comments ask. How does a rule pick
updates, & what happens when several rules pick the same one?

## Decision Drivers

- The same matching should serve every effect a rule gets, now & later.
- People coming from Renovate should find it familiar.
- Matching must be deterministic & cheap, as it runs in doup's pure reconciliation for every update.
- Dependency names contain `/` (`golang.org/x/net`, `@types/node`), & patterns like `golang.org/x/*` must just work.
- A pattern should never be invalid at run time.

## Considered Options

- Ordered rules, every rule's effects applied in order so the last matching rule wins; `*` & `?` whole-name globs
- Ordered rules, the first matching rule wins
- Regular expressions for names
- Globs with `path.Match` semantics, where `*` stops at `/`

## Decision Outcome

We chose "ordered rules, the last matching rule wins; `*` & `?` whole-name globs", because it is how Renovate's
`packageRules` behave, so a broad rule followed by narrower exceptions reads as people expect, & the globs cover the
names doup sees without a way to write an invalid pattern.

A rule has an optional `match`, whose criteria (`ecosystems`, `names`, `kinds`) must all match, each criterion matching
when any of its items does, & a criterion left out matching everything. Each effect a rule sets (today only `group`) is
taken from the last rule that matches & sets it. A name pattern matches the whole name, case-sensitively: `*` matches
any run of characters, `/` included, `?` any one character, & everything else only itself.

We rejected "first match wins", because it reads the other way round to Renovate, & because with several effects each
rule would have to repeat every effect of a broader one to override just one.

We rejected regular expressions, for now, because they are easy to get subtly wrong (anchoring, escaping `.`), can be
invalid, & globs cover every example in the issue. They can be added later, eg: as `/…/` patterns like Renovate's,
without changing what a glob means.

We rejected `path.Match` semantics, because its `*` stops at `/`, so `github.com/aws/aws-sdk-go-v2/*` wouldn't match
`github.com/aws/aws-sdk-go-v2/service/s3`, & its `[...]` classes & escapes can make a pattern invalid.

### Consequences

- Good, because adding an effect (eg: `enabled`) needs no new matching, only a new field resolved the same way.
- Good, because a pattern is always valid, so a rule never fails at run time.
- Bad, because there is no negation yet: to keep one dependency out of a broad group, a later rule must put it in
  another group. Excluding names is a follow-up.
- Bad, because `*` can't be limited to one path segment.

### Confirmation

The change `group-dependency-updates` implements it in `projects/doup_core/src/rules.go`, with unit tests for each
scenario of the `core/grouping` capability's matching requirements.

## More Information

Accepted as part of the OpenSpec change `group-dependency-updates`. Grouping itself is
[ADR-0064](0064-group-updates-in-the-host-applying-a-group-one-dependency-at-a-time.md). The config's shape follows
[ADR-0016](0016-describe-config-files-with-json-schema.md).
