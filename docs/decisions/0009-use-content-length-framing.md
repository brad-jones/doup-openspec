---
status: proposed
date: 2026-12-13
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

Proposed option: "Content-Length headers", as this is believed to be the framing all the candidate libraries support.

This stays `proposed` until each library chosen in ADR-0008 is confirmed to support it.

### Consequences

- Good, because it is the framing LSP uses, so it is well known & proven.
- Good, because message bodies may contain newlines.

### Confirmation

Confirm that sourcegraph/jsonrpc2, vscode-jsonrpc & the chosen Python library all support Content-Length framing.
