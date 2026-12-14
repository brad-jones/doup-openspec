# Design

## Context

See proposal.md (Why). The standard's main shape is already decided:

- [ADR-0007](../../../docs/decisions/0007-describe-the-plugin-interface-with-extended-openrpc.md) (rewritten in place by
  this change): an **additive** extended OpenRPC. It has YAML, `imports` & `exports` with `methods` kept as an alias of
  `exports`, `servers` kept, an optional `protocol`, JSON Schema 2020-12 & the `openrpc: "2.0.0-rc1"` version marker.
- [ADR-0009](../../../docs/decisions/0009-use-content-length-framing.md) (touched up in place by this change):
  Content-Length framing, for `stdio`.
- [ADR-0014](../../../docs/decisions/0014-describe-the-protocol-in-a-top-level-object.md) (rewritten in place by this
  change): an optional top-level `protocol` object, with `stdio` & `http` transports, & `framing` only for `stdio`.
- [ADR-0015](../../../docs/decisions/0015-carry-trace-context-in-a-reserved-meta-parameter.md) (corrected in place by
  this change): a reserved `_meta` param, carried only by calls that pass params by name.
- [ADR-0008](../../../docs/decisions/0008-generate-plugin-bindings-with-our-own-generator.md): `doup_openrpc` also gets
  a Go library later, & `doup_bindgen` builds on it.

The upstream source is [open-rpc/spec](https://github.com/open-rpc/spec) v1.4.1 (Apache-2.0). Its
`spec/1.4/spec-template.md` holds the prose. Its `spec/1.4/schema.json` is a draft-07 meta-schema, built on
`meta.json-schema.tools`, that also holds every object's field descriptions. Upstream's build merges the two into the
spec published at <https://spec.open-rpc.org/>.

[doup-bun](https://github.com/brad-jones/doup-bun) wrote OpenRPC 1.2.4 documents for its proxy & plugins
(`projects/doup-proxy/openrpc.json` & others). It put host methods in `methods` & told them apart with tags. Upstream
issue open-rpc/spec#398 asks for the same thing, server-initiated methods, & is still open.

The Go library that will validate documents will use `santhosh-tekuri/jsonschema/v6`, which `doup_config` already uses.
Under draft 2020-12 it does not assert `format` by default, & it uses Go's RE2 regexp engine, which has no lookarounds.

## Goals / Non-Goals

**Goals:**

- One standalone SPEC.md that a plugin author or tool builder can read without the upstream spec at hand.
- A meta-schema that editors can use (via `$schema` or a `yaml-language-server` comment), & that behaves the same in a
  JS validator now & in the Go library later.
- Every rule is either checked by the meta-schema or listed in SPEC.md as not checked. Each side is covered by test
  fixtures.

**Non-Goals:**

- Generating SPEC.md from the meta-schema, as upstream does.
- Converting OpenRPC 1.x documents. doup-bun's documents are prior art to port by hand, see the no backwards
  compatibility rule.
- Checking the rules the meta-schema doesn't cover. The Go library will do that.

## Decisions

### D1. Project layout

```text
projects/doup_openrpc/
├── README.md          # what & why, status, differences in brief, how to validate, what comes next
├── SPEC.md            # the standard (Apache-2.0, derived from OpenRPC 1.4.1)
├── spec.schema.json   # the meta-schema (Apache-2.0, derived from OpenRPC 1.4.1's schema.json)
├── LICENSE            # Apache-2.0 text, covering SPEC.md & spec.schema.json
├── examples/          # valid, illustrative documents, referenced from README.md & SPEC.md
│   ├── minimal.openrpc.yaml
│   ├── petstore.openrpc.json  # a classic petstore, in JSON, calling back into its client
│   └── plugin.openrpc.yaml
├── testdata/
│   ├── valid/         # pass the meta-schema; edge cases too dull to be examples
│   ├── invalid/       # fail the meta-schema, each at an expected location
│   └── unchecked/     # pass the meta-schema but break a rule it doesn't check
└── scripts/
    └── check.ts       # the check, see D6
```

There is no `go.mod` yet. The project isn't registered in `go.work`, so the Go tasks skip it. The Go library joins in
the bindgen change, as `lib.go` + `src/`, & reuses `testdata/`.

Alternative: create the Go module now with only a test file, to validate with the Go validator. Rejected. A module with
no library goes against the module layout rules, & would settle part of the library's design early.

### D2. SPEC.md is a hand-written fork of the rendered 1.4.1 spec

SPEC.md starts as the rendered 1.4.1 spec: the template's prose plus each object's field tables. It keeps upstream's
section order & anchors where it can, so it can be diffed against upstream by eye. On top of that it:

- adds a notice under the title. The notice says SPEC.md is derived from OpenRPC 1.4.1, links upstream, keeps the
  Apache-2.0 line & says the file was changed (Apache-2.0 §4(b));
- rewrites the Introduction, Versions (see ADR-0007), Format (JSON & YAML, see D4), Service Discovery Method, Meta JSON
  Schema & Schema Object sections;
- adds an **Imports & Exports** section that defines a document's component & its peer, the direction of each list, &
  `methods` as an alias of `exports`;
- adds a **Protocol Object** section, which says what a document without `protocol` means, defines `stdio`, `http`,
  `content-length` & `json` on the wire (see D5), & says `servers` applies only to transports that reach a server by
  URL, & is required with `http`;
- adds a **Reserved `_meta` Param** section, & a reusable `$defs/meta` in the meta-schema that bindings can use for its
  shape;
- keeps every other section, including Server Objects, Server Variables & Runtime Expressions, removing nothing (see
  D8);
- ends with **Changes from OpenRPC 1.4.1**, one bullet per change, each linking to its section, & **Rules the
  Meta-Schema Doesn't Check**.

SPEC.md names no implementation libraries. Those belong to ADRs & the bindings.

Alternatives:

- A short delta document on top of upstream. Rejected: readers would need two documents & to merge them in their head.
- Reusing upstream's generator. Rejected: it is upstream's TypeScript build, & for a document this size, duplicating
  descriptions by hand is cheaper than owning a build.

### D3. The meta-schema is draft 2020-12, ported from upstream's schema.json

- `$schema: https://json-schema.org/draft/2020-12/schema`. The `$id` follows `doup_config`'s raw GitHub pattern:
  `https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_openrpc/spec.schema.json`.
- `definitions` becomes `$defs`. Every object keeps upstream's fields, required fields & `x-` pattern properties,
  including `serverObject` & every `servers` field, with the following changes.
- **Root**: requires `openrpc`, `info` & exactly one of `exports` or `methods` (`oneOf` on `required`). `protocol` &
  `imports` are optional.
- **Schema Objects** are `{ $ref: "https://json-schema.org/draft/2020-12/schema" }`, plus a rule that any `$schema` in
  them is the 2020-12 URI. Both validators ship that meta-schema, so no network access is needed.
- **Methods**: `$defs/importMethod` & `$defs/exportMethod` wrap `$defs/methodObject` with their name rules. `exports` &
  `methods` both use `exportMethod`. An import name may not start with `rpc.`. An export name may not start with `rpc.`
  unless it is `rpc.discover`, which then takes no params & has a result.
- **Notifications**: if a method has no `result`, its `errors` must be empty, & its inline example pairings must have no
  `result`. Upstream's `examplePairingObject` has no `x-` extensions, & that is kept.
- **Params**: `paramStructure` keeps upstream's `by-name`, `by-position` & `either`, defaulting to `either`.
- **`_meta`**: a content descriptor's `name` must not be `_meta`. This covers params & components alike.
- **Component keys**: `^[A-Za-z0-9._-]+$`. Upstream's pattern, `[0-z]+`, is unanchored, so it matched nearly any key.
- **`protocol`**: `transport` (`enum: [stdio, http]`) & `serialization` (`enum: [json]`) are required. `framing` (`enum:
  [content-length]`) is required with `stdio` & forbidden with `http`, using `if`/`then` on `transport`. Each is an
  `enum` so more values can be added later. `x-` fields are allowed.
- **`http`**: an `if`/`then` on the root says that when `protocol.transport` is `http`, `servers` is required with
  `minItems: 1`, & `imports` has `maxItems: 0`. A document with `servers` & no `protocol` passes.
- **Portable**:
  - Patterns use only syntax that both ECMA-262 & RE2 accept, so no lookarounds. Exclusions use `not`.
  - `format` stays an annotation & is never relied on to reject a document, as 2020-12 validators don't assert it by
    default.
- **Descriptions**: each field's `description` is one or two sentences, ending with a link to its SPEC.md section, so
  editors show useful hover text without copying all of SPEC.md.

Alternative: keep upstream's draft-07 & `meta.json-schema.tools`. Rejected: ADR-0007 requires 2020-12, & a draft-07
meta-schema can't use the 2020-12 meta-schema to validate Schema Objects.

### D4. YAML is read as JSON

A YAML document is valid only if it maps onto JSON (see `interface-description/document`). The meta-schema can't check
this, as it only sees the parsed value, so SPEC.md lists it as a parser rule. The check script (D6) enforces it by
walking the parsed YAML tree & rejecting any mapping key that isn't a string scalar. SPEC.md recommends naming a
document `openrpc.yaml`, or `<name>.openrpc.yaml` when a directory holds several. Upstream's `openrpc.json` stays
allowed.

### D5. The wire formats follow LSP's base protocol & plain JSON-RPC over HTTP, pinned to what every binding can read

A document without `protocol` says nothing about the wire, as in OpenRPC 1.4.1, so the standard keeps upstream's
meaning: tools rely on `servers`, if any, & their own conventions. doup's own documents always declare a `protocol`.

The `content-length` framing, used with `stdio`, is LSP's base protocol: ASCII header fields ending in `\r\n`, then an
empty line, then the content. Senders write exactly `Content-Length: <n>`, because sourcegraph/jsonrpc2's reader only
recognises that exact form (it ignores every other field). Receivers ignore other fields, eg: `Content-Type`.

With `http`, HTTP delimits each message, so there is no `framing`. The peer POSTs each request or notification, as the
body, with `Content-Type: application/json`, to the URL of one of the method's `servers`, or the root's if it has none.
The component answers a request with status 200 & the response as the body, & a notification with 204 & an empty body.
Plain HTTP only lets the peer call the component, so an `http` document imports nothing.

With either transport, JSON-RPC batches are forbidden. Concurrent requests do what batches do, & no binding then has to
implement them.

Alternatives:

- **A missing `protocol` defaults to `stdio`.** Rejected: an OpenRPC 1.4.1 document with `servers` would then claim to
  be spoken over stdio, against its upstream meaning.
- **`framing: none`, or reusing `content-length`, with `http`.** Rejected: HTTP already frames each message, so a value
  would only restate it. `content-length` would also blur the HTTP header with the stdio framing.
- **Imports over HTTP**, eg: the peer also serving a URL, or server-sent events. Deferred until something needs it.

### D6. A Bun check script, run by `task test`

`projects/doup_openrpc/scripts/check.ts` is a Crust script, following the repo's script rules. It uses Ajv's draft
2020-12 build in strict mode, with `validateFormats: false` (D3), & the `yaml` package (YAML 1.2). It:

1. compiles `spec.schema.json`, so any error in the schema itself fails the check;
2. validates every file in `examples/` & `testdata/valid/`, which must all pass;
3. validates every file in `testdata/invalid/`. Each must fail, & at the location its first line declares (`# expect:
   <JSON pointer>`), so a fixture can't pass by failing for the wrong reason. A second line, `# keyword: <keyword>`, can
   also pin the failing JSON Schema keyword. It is required with an empty pointer, which matches every problem;
4. validates every file in `testdata/unchecked/`, which must pass. That records where the meta-schema stops;
5. validates every complete document embedded in SPEC.md & README.md. That is every fenced `yaml` or `json` block whose
   first key is `openrpc`, so the documentation can't drift from the schema.

YAML & JSON are equally valid by construction, as both are parsed into the same JSON values before validation. The
examples cover both formats (the petstore is JSON, the others YAML), so no YAML & JSON copy of the same document is
kept.

A new `test:doup_openrpc` task runs it, with the project's files as `sources`, & `test:unit` calls that task. `ajv` &
`yaml` are added to `package.json` as dev dependencies.

Alternatives:

- `check-jsonschema` from pixi. Rejected: steps 3 to 5 would still need a script, & it adds Python.
- A Go test. Rejected, see D1.

Running a different validator now than the Go library will use later is a plus: the same `testdata/` then shows the
meta-schema behaves the same in both.

### D7. Licensing

SPEC.md & spec.schema.json are derived from Apache-2.0 files, so `projects/doup_openrpc/LICENSE` holds the Apache-2.0
text. The README says those two files are Apache-2.0 & everything else in the repo, including the examples & script, is
MIT. Upstream has no NOTICE file, so there is none to carry over.

### D8. Additive: add & narrow, never remove

Per ADR-0007, every change to OpenRPC 1.4.1 either adds something (`imports`, `exports`, an optional `protocol`, YAML)
or narrows an existing rule (the version marker, Schema Objects as 2020-12, `rpc.`, `_meta`, errors on notifications,
component keys). Nothing is removed. `methods` & `servers` keep their upstream meaning. `methods` is the same list as
`exports`, & `servers` locates URL-based transports, so it is required with `http` & ignored with `stdio`. As `protocol`
is optional, an OpenRPC 1.4.1 document only needs its `openrpc` changed. That way the fork can be diffed against, &
proposed back to, upstream.

The two alternatives were rejected:

- **Remove `methods` & `servers`**, as first drafted. Rejected: it makes the fork harder to merge upstream, & `servers`
  is still needed for HTTP based JSON-RPC.
- **Allow both `methods` & `exports`, merged.** Rejected: one list under two names is simpler to read & to generate
  from.

## Risks / Trade-offs

- [SPEC.md & spec.schema.json drift apart] → Every rule in the specs gets a fixture in `testdata/` (or an example), &
  the check validates the documents embedded in SPEC.md & README.md. Reviewers compare the Changes section with the
  schema.
- [The rules the meta-schema doesn't check go unenforced until the Go library exists] → SPEC.md lists them, &
  `testdata/unchecked/` pins each one, ready for the library's tests. Nothing consumes documents before then.
- [Ajv & santhosh-tekuri/jsonschema disagree on some schema] → D3 keeps patterns RE2-safe & doesn't rely on `format`.
  The Go library runs the same `testdata/` when it arrives.
- [A future upstream OpenRPC 2.0 is confused with this standard] → ADR-0007 uses a pre-release marker & leaves renaming
  open.
- [Attribution done wrong] → D7: the notice in SPEC.md, the LICENSE file & the README note.
- [Bindings must handle `methods` & `exports`, & all three param structures] → The Go library normalises `methods` to
  `exports` once, so generators see one list. Positional & `either` methods get no `_meta`, which ADR-0015 accepts.
  doup's own interfaces always use `by-name`.
- [A document without `protocol` doesn't say how to reach the component] → That is what OpenRPC 1.4.1 says too. doup's
  own documents always declare one, & the bindings generator can require it.
- [`http` can't carry imports] → The meta-schema forbids imports with `http`, so no document promises callbacks that
  can't happen. Bidirectional HTTP can be added when something needs it.
- [Narrowing rules make some valid OpenRPC 1.4.1 documents invalid, eg: a notification with errors or a key with a
  space] → They narrow only what upstream left meaningless or buggy, & each is listed in SPEC.md's Changes section.

## Migration Plan

Nothing to migrate. To roll back, delete `projects/doup_openrpc`, the `test:doup_openrpc` task & its call in
`test:unit`, & the new `package.json` dev dependencies, & revert this change's edits to ADR-0007, ADR-0009, ADR-0014 &
ADR-0015.

## Open Questions

- Should SPEC.md one day be generated from the meta-schema's descriptions, as upstream's is? That can be decided if the
  duplicated descriptions start to drift. It changes no rule.
