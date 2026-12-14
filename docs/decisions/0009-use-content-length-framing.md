---
status: accepted
date: 2026-12-14
decision-makers: Brad Jones
tags:
  - plugins
  - interface
---

# Use Content-Length framing for JSON-RPC messages

## Context and Problem Statement

JSON-RPC messages between the host & plugins are sent over stdio
([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)), so they need framing to mark where one message ends
& the next begins. Every JSON-RPC library we generate bindings for
([ADR-0008](0008-generate-plugin-bindings-with-our-own-generator.md)) must support the same framing. Which framing
should we use?

## Decision Drivers

- Must be supported by the JSON-RPC library chosen for every officially supported language.
- Should be well known & proven.

## Considered Options

- Content-Length headers (as used by LSP)
- Newline delimited messages

## Decision Outcome

Chosen option: "Content-Length headers", because both chosen libraries support it natively & it is the framing LSP has
proven. The Python library must support it too, or leave framing to the generated bindings.

It is declared as `framing: content-length` in a document's `protocol` object, with `transport: stdio`
([ADR-0014](0014-describe-the-protocol-in-a-top-level-object.md)). With `transport: http`, HTTP delimits each message
itself, so there is no framing.

### Consequences

- Good, because it is the framing LSP uses, so it is well known & proven.
- Good, because message bodies may contain newlines.
- Bad, because it rules out Python libraries that only frame by newline, such as riga/jsonrpyc.

### Confirmation

The bindings' tests exchange messages with each other across languages over stdio.

## More Information

Accepted after checking each library's source:

| Library                    | Content-Length                   | Newline delimited                 |
| -------------------------- | -------------------------------- | --------------------------------- |
| Go: sourcegraph/jsonrpc2   | Yes, `VSCodeObjectCodec`         | Yes, the plain object stream      |
| TypeScript: vscode-jsonrpc | Yes, its default reader & writer | No, it would need a custom reader |
| Python: riga/jsonrpyc      | No                               | Yes, & only newline               |
