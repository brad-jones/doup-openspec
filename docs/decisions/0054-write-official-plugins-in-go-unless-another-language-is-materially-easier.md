---
status: accepted
date: 2026-12-20
decision-makers: Brad Jones
tags:
  - plugins
  - go
---

# Write official plugins in Go unless another language is materially easier

## Context and Problem Statement

Plugins are OCI containers speaking JSON-RPC ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)), so any
language works. The JavaScript ecosystem plugin raised whether it should be TypeScript to use npm packages, which would
wait for generated TypeScript bindings (issue #36). Which language do official plugins use?

## Considered Options

- Go for every official plugin
- The language of the ecosystem the plugin serves
- Go by default, another language only when it is materially easier

## Decision Outcome

Chosen option: "Go by default, another language only when it is materially easier", because Go gives static, small, CGO
free images, the SDK & generated bindings
([ADR-0024](0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md)) already exist, & one language
keeps the repo's tooling, tests & release simple. "Materially easier" means an ecosystem's own libraries would replace
significant logic that Go can't reasonably match; when that happens, work stops & waits for bindings in that language
rather than hand writing JSON-RPC.

We rejected "Go for every official plugin" as it would forbid a genuinely better fit, & "the language of the ecosystem"
as it would multiply toolchains & images for no gain where Go suffices.

### Consequences

- Good, because the JavaScript plugin is Go: the tools themselves do the resolving
  ([ADR-0053](0053-one-javascript-ecosystem-plugin-with-an-adapter-per-package-manager.md)), so no npm package was
  needed.
- Bad, because ecosystems with rich native libraries may cost more Go code than a native plugin would.

## More Information

Accepted as part of the OpenSpec change `add-ecosystem-javascript` (issue #38), produced unattended by
`openspec-factory`, recording the policy the issue's owner stated. It takes effect when that change is merged.
