---
status: accepted
date: 2026-12-14
decision-makers: Brad Jones
tags:
  - plugins
  - interface
  - sdk
---

# Map JSON Schema to native types with our own mapper, falling back to raw JSON

## Context and Problem Statement

`doup_bindgen` ([ADR-0008](0008-generate-plugin-bindings-with-our-own-generator.md)) turns the schemas of an extended
OpenRPC document, JSON Schema draft 2020-12, into native types, so each side of an interface works with typed values
rather than raw JSON. JSON Schema describes values, not types, & much of it has no natural native type in Go, TypeScript
or Python, eg: `if`/`then`, `not` or untagged unions. How should schemas become types, & what happens to a schema that
has no natural type?

## Decision Drivers

- The mapping must carry over to the TypeScript & Python targets.
- A document's schemas use `$ref`s into `#/components/schemas`, inside an OpenRPC document, not standalone schema files.
- An unusual schema should never stop bindings being generated.
- The mapping should be documented & predictable.

## Considered Options

- Our own target-neutral mapper over a documented subset, falling back to raw JSON
- [omissis/go-jsonschema](https://github.com/omissis/go-jsonschema)
- [quicktype](https://quicktype.io/)
- Our own mapper, failing on unsupported schemas

## Decision Outcome

Chosen option: "Our own target-neutral mapper over a documented subset, falling back to raw JSON".

- The generator builds a target-neutral model of the types: scalar, list, map, record, string enum, tagged union, null,
  any, raw JSON, nullable & named. Each target's emitter turns it into native types.
- The supported subset is the one listed in the `bindings/types` spec: scalar types; nullable types, through a type list
  with `null` or an `anyOf`/`oneOf` with `{ type: null }`; arrays; objects with `properties`, as records; objects
  without, as maps; string enums & consts; `$ref`s to schema components; `allOf` of exactly one schema; `true`/`{}` as
  any JSON value; `type: null`, `const: null` & `enum: [null]` as null; & tagged unions, a `oneOf`/`anyOf` of objects
  told apart by a required string `const` property. Validation keywords, eg: `pattern` or `minimum`, don't change types.
- A schema outside the subset becomes a raw JSON value, eg: Go's `json.RawMessage`, & the generator warns, naming the
  schema's JSON pointer. It never fails generation.
- The subset may grow, eg: with tagged unions, without a new ADR. The `bindings/types` spec says what it is.

### Consequences

- Good, because the TypeScript & Python targets reuse the model & only add an emitter.
- Good, because generation never fails on an unusual schema, & the warning says where to look.
- Bad, because we own the mapper & its edge cases, eg: recursive & inline types.
- Bad, because a value behind the raw JSON fallback is left for the author to decode by hand.

### Confirmation

`projects/doup_bindgen` has unit tests for each row of the mapping, & its end to end tests round trip values through the
types generated from a fixture that uses every row & a fallback.

## Pros and Cons of the Options

### Our own target-neutral mapper over a documented subset, falling back to raw JSON

- Good, because it reads `$ref`s within the document as the loader resolves them.
- Good, because one model serves every target.
- Bad, because it is more code to write & test.

### omissis/go-jsonschema

- Good, because it is an established Go generator.
- Bad, because it expects standalone schema files with `#/$defs/...` refs, has no `oneOf`/`anyOf` & generates validation
  code.
- Bad, because it is Go only, so TypeScript & Python would need another approach anyway.

### quicktype

- Good, because it supports many languages, from one tool.
- Bad, because it is a Node tool, so a Go generator would have to run a Node toolchain.

### Our own mapper, failing on unsupported schemas

- Good, because no value is ever left undecoded.
- Bad, because one unusual schema would block generating bindings for the whole document.

## More Information

Recorded while planning the `add-doup-bindgen` OpenSpec change (designs D6 & D7). The runtime the generated types are
used with is [ADR-0021](0021-generated-bindings-import-a-per-language-runtime-library.md).

Tagged unions were added to the subset by the `add-doup-proxy` OpenSpec change (design D12), as the proxy's secrets (a
value or an OIDC credential, itself one of five providers) need them. The same change added null-only schemas, as some
of the proxy's requests, eg: `sessions.close`, have a result that is always `null`.
