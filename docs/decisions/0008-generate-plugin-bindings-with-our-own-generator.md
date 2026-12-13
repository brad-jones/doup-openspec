---
status: proposed
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - plugins
  - interface
  - sdk
---

# Generate plugin bindings with our own generator

## Context and Problem Statement

The plugin interface is described with an extended OpenRPC
([ADR-0007](0007-describe-the-plugin-interface-with-extended-openrpc.md)), which existing OpenRPC tooling can't read.
Plugin authors should not have to deal with low level JSON-RPC details; they should just implement, say, an abstract
base class. How do we provide bindings for the languages we officially support?

## Decision Drivers

- Plugins must be easy to write in each officially supported language.
- Bindings must not go stale as the interface changes.
- Every language's JSON-RPC library must support the same message framing (see
  [ADR-0009](0009-use-content-length-framing.md)).

## Considered Options

- Hand write an SDK per language
- Generate bindings with our own Go generator, wrapping an established JSON-RPC library per language

## Decision Outcome

Proposed option: "Generate bindings with our own Go generator", in a new project (perhaps `doup_openrpc_binder`). It
reads the extended OpenRPC specs & generates bindings that wrap an established JSON-RPC library in each language:

1. **Go**, first, wrapping [sourcegraph/jsonrpc2](https://github.com/sourcegraph/jsonrpc2).
2. **TypeScript**, wrapping [vscode-jsonrpc](https://www.npmjs.com/package/vscode-jsonrpc).
3. **Python**, last; the library is still to be chosen. It must support Content-Length framing
   ([ADR-0009](0009-use-content-length-framing.md)) or leave framing to the bindings, which rules out
   [riga/jsonrpyc](https://github.com/riga/jsonrpyc) (newline only). Candidates include
   [mburkard/openrpc](https://gitlab.com/mburkard/openrpc).

This stays `proposed` until the project name & Python library are settled.

### Consequences

- Good, because bindings are regenerated from the spec, so they can't drift from it.
- Good, because each language uses a proven JSON-RPC library rather than our own.
- Bad, because we own & maintain a code generator.
