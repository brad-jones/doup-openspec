---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - plugins
  - interface
---

# Describe transport, framing & serialization in a top-level protocol object

## Context and Problem Statement

The plugin interface is described with an extended OpenRPC
([ADR-0007](0007-describe-the-plugin-interface-with-extended-openrpc.md)), from which bindings are generated
([ADR-0008](0008-generate-plugin-bindings-with-our-own-generator.md)). Besides its methods, a JSON-RPC interface depends
on how messages travel: the transport (eg: stdio), how messages are framed on it & how they are serialized. OpenRPC
1.4's `servers` object only describes where a service is, as a URL. Where should the document describe these?

## Decision Drivers

- The bindings generator must know which framing & serialization to generate for.
- A document should fully describe its interface, rather than relying on unwritten conventions.
- Room to add other transports, framings & serializations later without breaking existing documents.

## Considered Options

- A top-level `protocol` object
- An OpenRPC `servers` entry (eg: `url: stdio:`) with `x-` extensions for framing & serialization
- Leave it out of the document, fixed by the doup plugin standard

## Decision Outcome

Chosen option: "A top-level `protocol` object", because the extended OpenRPC already departs from OpenRPC 1.x (`imports`
& `exports`), so a first class field is clearer than overloading `servers` or relying on `x-` extensions.

```yaml
protocol:
  transport: stdio
  framing: content-length
  serialization: json
```

- Each field is an enum of only the values the bindings generator supports. Today that is one value each: `stdio`,
  `content-length` ([ADR-0009](0009-use-content-length-framing.md)) & `json`.
- More values (eg: a `newline` framing or a `msgpack` serialization) are added only when something needs them, & adding
  one does not break existing documents.
- The generator reads `protocol` to choose each language's codec.

### Consequences

- Good, because each document fully describes how to talk to the interface it defines.
- Good, because the generator can reject a document whose protocol it can't generate for.
- Neutral, because with one value per field, `protocol` is the same in every document for now.
- Bad, because it is another departure from OpenRPC 1.x that its tooling won't understand.

## Pros and Cons of the Options

### An OpenRPC `servers` entry with `x-` extensions

- Good, because it stays closer to OpenRPC 1.x.
- Bad, because `servers` describes where a service is (a URL), not how messages are framed or serialized.
- Bad, because `x-` extensions are optional by definition, yet these fields are needed to talk to the interface.

### Leave it out of the document

- Good, because there is nothing to write while there is only one choice.
- Bad, because the document no longer fully describes the interface, & any later choice becomes a breaking change.

## More Information

The origin story also suggested `bson`, `msgpack` & `flatbuffers` serializations. They are left out until needed;
JSON-RPC 2.0 is defined in terms of JSON.
