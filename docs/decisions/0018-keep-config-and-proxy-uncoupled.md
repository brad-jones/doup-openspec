---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - architecture
  - config
  - proxy
---

# Keep doup_config & doup_proxy uncoupled, sharing only leaf modules

## Context and Problem Statement

The bot config defines things the proxy ([ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md),
[ADR-0006](0006-share-one-proxy-across-plugins.md)) acts on: secrets (a value or an OIDC credential, plus the hosts it
may go to), network allow & deny rules, & cache settings. In
[doup-go](https://github.com/brad-jones/doup-go/tree/master/projects/doup_config), `doup_config` imported `doup_proxy`
for these types. Changing the proxy then rippled into config, & every module that used config pulled in the proxy's
dependencies. Some logic, though, is genuinely the same in both, eg: the network rule grammar, which config needs to
validate a rule & the proxy needs to enforce it. How should the two modules share these concepts?

## Decision Drivers

- Each module should change, build & be tested on its own.
- The proxy is a separate executable shipped as an OCI image, & must not depend on config file loading.
- Config's types should describe what is in the file, not how the proxy behaves at runtime.
- Logic that must behave identically in both should exist only once, so it can't drift.

## Considered Options

- `doup_config` imports `doup_proxy`'s types, as in doup-go
- A shared module of config & proxy types that both import
- `doup_proxy` imports `doup_config`'s types
- Each module owns its types & the module where they meet maps between them, with identical logic in leaf modules

## Decision Outcome

Chosen option: "Each module owns its types & the module where they meet maps between them, with identical logic in leaf
modules", because neither module depends on the other, & logic that must agree still exists only once.

- `doup_config` defines only the shape of config data & enough logic to check it is valid. It exposes no other doup
  module's types, eg: network rules are the strings as written.
- `doup_proxy` defines its own types for sessions, secrets & cache options.
- The module that runs plugins & the proxy (eg: `doup_host` or `doup_core`) maps config types onto proxy types.
- Logic that would be identical in both lives in a **leaf module** that either may import. A leaf module holds one
  concept, contains no config or proxy types, & imports no other doup module. The first is `doup_netrule`, the network
  rule grammar: parsing now, matching once the proxy is built.

### Consequences

- Good, because config & proxy change & are tested independently, & config's dependency graph stays small.
- Good, because each module's types fit its own job: config's mirror the file, the proxy's its runtime.
- Good, because the rule grammar exists once, so config can never accept a rule the proxy rejects.
- Bad, because the mapping module needs boilerplate to convert between the two.
- Neutral, because each new leaf module must be justified as one concept whose logic is shared, not as a home for shared
  types.

### Confirmation

`go list -deps ./...` in `projects/doup_config` lists no `projects/` module other than leaf modules (today only
`doup_netrule`). The same will hold for `doup_proxy` once it is built. `doup_netrule` uses the standard library only.

## Pros and Cons of the Options

### `doup_config` imports `doup_proxy`'s types

- Good, because there is one definition of each type & one rule grammar.
- Bad, because config is coupled to the proxy's runtime types & dependencies.

### A shared module of config & proxy types that both import

- Good, because there is one definition of each type.
- Bad, because both modules are coupled to it, & it tends to grow into a catch-all.

### `doup_proxy` imports `doup_config`'s types

- Bad, because the proxy executable would depend on config file loading.

## More Information

Recorded while planning the `add-doup-config` OpenSpec change, see its design.md (D3 & D9). Amended before it was first
committed to allow leaf modules such as `doup_netrule`, rather than duplicating the rule grammar in both modules.
