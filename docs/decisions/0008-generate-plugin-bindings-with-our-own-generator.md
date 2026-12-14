---
status: accepted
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

Chosen option: "Generate bindings with our own Go generator", in a new executable project, `projects/doup_bindgen`. It
reads the extended OpenRPC specs & generates bindings that wrap an established JSON-RPC library in each language:

1. **Go**, first, wrapping [sourcegraph/jsonrpc2](https://github.com/sourcegraph/jsonrpc2).
2. **TypeScript**, wrapping [vscode-jsonrpc](https://www.npmjs.com/package/vscode-jsonrpc).
3. **Python**, last, wrapping [pygls](https://github.com/openlawlibrary/pygls)' generic JSON-RPC layer (`JsonRPCServer`
   & `JsonRPCProtocol`). pygls is best known for building language servers, but LSP is bidirectional JSON-RPC with
   Content-Length framing ([ADR-0009](0009-use-content-length-framing.md)), which is exactly what plugins need, & that
   layer is protocol agnostic. The generated bindings supply their own message types (or converter), as pygls' default
   one turns untyped params into namedtuples, which renames `_meta`
   ([ADR-0015](0015-carry-trace-context-in-a-reserved-meta-parameter.md)).

`doup_bindgen` is kept apart from `projects/doup_openrpc`, which holds the extended standard
([ADR-0007](0007-describe-the-plugin-interface-with-extended-openrpc.md)) & a Go library that parses & validates
documents. `doup_bindgen` uses that library, so the standard can be versioned & reused (eg: by the host) without the
generator.

### Consequences

- Good, because bindings are regenerated from the spec, so they can't drift from it.
- Good, because each language uses a proven JSON-RPC library rather than our own.
- Bad, because we own & maintain a code generator.
- Neutral, because pygls brings `lsprotocol` (LSP's types) along, which plugins don't use.

## More Information

Accepted once the Python library & the project name were settled. `doup_bindgen` was preferred over the origin story's
`doup_openrpc_binder` as "bindgen" is the established term for such tools & doesn't tie the name to OpenRPC, in case the
extended standard is renamed. `doup_rpcgen` was avoided as `rpcgen` is the long standing Sun RPC tool.

pygls was chosen after surveying the Python JSON-RPC libraries on PyPI (2026-12-13):

| Library                                    | Why not                                                                    |
| ------------------------------------------ | -------------------------------------------------------------------------- |
| riga/jsonrpyc                              | Only frames messages by newline                                            |
| python-lsp-jsonrpc                         | The right shape, but no release since 2023                                 |
| jsonrpcpeer                                | The right shape, but first released in 2026, with 5 releases               |
| pyjsonrpc2, json-rpc, jsonrpcserver/client | Do no I/O; the bindings would have to build bidirectional stdio themselves |
| mburkard/openrpc                           | Server side only, so a plugin couldn't call the host                       |

pygls (first released 2018, 49 releases, last in 2026-12, Apache-2.0) was then verified with a throwaway proof of
concept (not kept): a Go host using sourcegraph/jsonrpc2's Content-Length codec ran a Python script plugin, declaring
pygls inline, in the `astral-sh/uv` image ([ADR-0010](0010-script-plugins-declare-dependencies-inline.md)). Two
concurrent host calls each called back into the host & sent `host.log` notifications; each call's `_meta.traceparent`
came back on its own logs, & non-ASCII text & newlines survived the framing.

Generated bindings import a hand-written runtime library per language
([ADR-0021](0021-generated-bindings-import-a-per-language-runtime-library.md)), & schemas become native types through
our own mapper ([ADR-0022](0022-map-json-schema-to-native-types-with-our-own-mapper.md)).
