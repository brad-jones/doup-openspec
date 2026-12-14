# Tasks

## 1. Scaffold the project & its check task

- [x] 1.1 Create `projects/doup_openrpc/` with `examples/`, `testdata/valid/`, `testdata/invalid/`,
      `testdata/unchecked/` & `scripts/`. Add `LICENSE` as upstream's Apache-2.0 text, verbatim from open-rpc/spec
      v1.4.1's `LICENSE.md` (D7). Add a stub `README.md` holding only the title & a one-line summary. Verify the tree
      matches design D1 & that there is no `go.mod` (`go work edit -json` doesn't list the project).
- [x] 1.2 Add `ajv` & `yaml` as dev dependencies (`pixi run -- bun add -d ajv yaml`). Verify `package.json` & `bun.lock`
      list both, & `pixi run -- task init:bun` succeeds.
- [x] 1.3 Add a `test:doup_openrpc` task to `Taskfile.yaml`. It runs `bun projects/doup_openrpc/scripts/check.ts`, with
      `projects/doup_openrpc/**/*` as `sources`. Call it from `test:unit`. Verify `pixi run -- task --list` shows it.

## 2. The check script (D6)

- [x] 2.1 Write `projects/doup_openrpc/scripts/check.ts`, an executable (`chmod +x`, `#!/usr/bin/env bun`) Crust script
      with `help()` & `schema()`. Its work goes in an exported `checkDoupOpenrpc()` function. It:
  - compiles `spec.schema.json` with Ajv 2020 in strict mode, with `validateFormats: false`;
  - parses `.yaml`/`.yml` with `yaml` (YAML 1.2) & rejects any mapping key that isn't a string scalar, reporting its
    JSON pointer;
  - validates `examples/*` & `testdata/valid/*` (must pass);
  - validates `testdata/invalid/*`, which are YAML only so they can carry a comment. Each must fail with an error (from
    Ajv or the key check) at or under the pointer in its first line, `# expect: <pointer>`;
  - validates `testdata/unchecked/*` (must pass);
  - validates every fenced `yaml`/`json` block in `SPEC.md` & `README.md` whose first key is `openrpc`.

  It prints one line per file & throws an `Error` listing every failure. Start `spec.schema.json` as a placeholder that
  accepts any object. Verify `pixi run -- task test:doup_openrpc` passes with empty fixture dirs. Then verify a
  throwaway invalid fixture with a wrong `# expect:` pointer fails the check, & delete it.

## 3. Documents (`interface-description/document`)

- [x] 3.1 Port open-rpc/spec v1.4.1's `spec/1.4/schema.json` into `spec.schema.json` as draft 2020-12 (D3):
  - `$schema` & `$id` as in D3, with `definitions` renamed to `$defs`;
  - root: requires `openrpc` (`const: "2.0.0-rc1"`), `info` & exactly one of `exports` or `methods`. It allows
    `protocol`, `imports`, `servers`, `externalDocs`, `components`, `$schema` (a string) & `^x-` fields, with
    `additionalProperties: false`. For now, `protocol`, `imports`, `exports` & `methods` are placeholders, filled in by
    groups 4 & 5;
  - `serverObject` & every `servers` field (root, Method Object, Link Object's `server`) kept as upstream has them (D8);
  - Info, Contact, License, Server, External Documentation, Tag, Error, Link, Example, Example Pairing, Content
    Descriptor, Reference & Components keep upstream's fields, required fields & `^x-` support;
  - Schema Objects are the 2020-12 meta-schema, plus `$schema`, when present, being the 2020-12 URI;
  - component keys match `^[A-Za-z0-9._-]+$`;
  - RE2-safe patterns only, & no reliance on `format`;
  - each `description` is short & links to its SPEC.md section.

  Verify `pixi run -- task test:doup_openrpc` compiles it in strict mode.
- [x] 3.2 Add fixtures for every scenario in `specs/interface-description/document/spec.md`:
  - `testdata/valid/`:
    - the minimal document, with only `openrpc`, `info` & `exports: []`, & no `protocol`;
    - a root `$schema`;
    - a root `x-internal`;
    - `servers` at the root & in a method, & a link with a `server`;
    - an upstream-shaped document using `methods` & `servers`, with no `protocol`;
    - a `prefixItems` schema;
    - a component named `Dependency.v1_2-beta`;
    - a result schema with a `$ref` to `#/components/schemas/...`.
  - `testdata/invalid/`, each with its `# expect:` pointer:
    - an `openrpc` of `1.4.1`;
    - a missing `openrpc`;
    - an unknown root field;
    - an `info` without `title`;
    - an error without `code`;
    - a `{ type: 5 }` schema;
    - a draft-07 `$schema` in a Schema Object;
    - a component named `My Schema`;
    - an unquoted `true:` YAML key.
  - `testdata/unchecked/`: a dangling `#/components/errors/Missing` reference.

  Verify `pixi run -- task test:doup_openrpc` passes. Verify that mutating each invalid fixture's `# expect:` line makes
  it fail.
- [x] 3.3 Write `SPEC.md` from the rendered 1.4.1 spec (spec-template.md + schema.json descriptions, as published at
      <https://spec.open-rpc.org/>), keeping upstream's section order & anchors (D2):
  - the derivation & Apache-2.0 notice;
  - Introduction, rewritten for a bidirectional interface between a component & its peer;
  - Definitions, including Runtime Expressions & Server Variables;
  - Versions, with the `2.0.0-rc1` marker, per ADR-0007;
  - Format: JSON or YAML 1.2, YAML preferred, the JSON-mappable YAML rule, & `openrpc.yaml` or `<name>.openrpc.yaml`;
  - Rich Text Formatting;
  - the OpenRPC Object & every kept object, including the Server Object;
  - the Schema Object, as JSON Schema 2020-12, & how references resolve against the document;
  - the Components Object, with the new key pattern;
  - Specification Extensions;
  - Meta JSON Schema, naming `spec.schema.json` & its `$id`.

  Start the **Changes from OpenRPC 1.4.1** section with the additive principle (D8): add & narrow, never remove. Start
  it & **Rules the Meta-Schema Doesn't Check** with this group's items:
  - changes: YAML, the version marker, 2020-12, the component key fix;
  - unchecked: reference resolution, JSON-mappable YAML (checked by the parser).

  Leave Imports & Exports & Protocol as headed stubs. Verify `pixi run -- dprint check projects/doup_openrpc` & `pixi
  run -- task test:doup_openrpc` pass.

## 4. Methods (`interface-description/methods`)

- [x] 4.1 In `spec.schema.json`:
  - `imports` (optional) becomes an array of `$defs/importMethod`, & `exports` & `methods` arrays of
    `$defs/exportMethod` (each or Reference Objects). Each wraps `methodObject` with its `rpc.` name rules;
  - `rpc.discover`, as an export, takes no params & has a `result`;
  - `paramStructure` keeps `by-name`, `by-position` & `either`, with `default: either`;
  - a method without `result` has no `errors` entries, & its inline example pairings have no `result`;
  - a content descriptor's `name` is not `_meta`;
  - add `$defs/meta`: an object with optional string `traceparent` & `tracestate`, & other members allowed.

  Verify `pixi run -- task test:doup_openrpc` compiles it.
- [x] 4.2 Add fixtures for every scenario in `specs/interface-description/methods/spec.md`:
  - `testdata/valid/`:
    - `exports: []` with no `imports`;
    - `ping` in both `imports` & `exports`;
    - `rpc.discover` exported, once in `exports` & once in `methods`;
    - a `host.log` notification import;
    - a method without `paramStructure`;
    - a `by-position` method.
  - `testdata/invalid/`:
    - neither `exports` nor `methods`;
    - both `exports` & `methods`;
    - an exported `rpc.ping`;
    - an imported `rpc.discover`;
    - `rpc.discover` with params;
    - a notification with an error;
    - an inline notification example with a `result`;
    - `paramStructure: by-index` (not an OpenRPC value);
    - a param named `_meta`;
    - a `_meta` content descriptor component.
  - `testdata/unchecked/`:
    - two exports named `discoverDeps`, once in `exports` & once in `methods`;
    - an example param `path` on a method with no params;
    - a notification whose example, given by reference, has a `result`.

  Verify `pixi run -- task test:doup_openrpc` passes.
- [x] 4.3 Fill in SPEC.md's sections:
  - **Imports & Exports**: the component & its peer, the direction of each list, `methods` as an alias of `exports`
    (never both), `imports` optional, unique names per direction, the same name allowed in both;
  - the Method Object: `servers` kept, all three `paramStructure` values (default `either`), notifications;
  - **Reserved `_meta` Param**: reserved name, carried only by calls that pass params by name, `traceparent` &
    `tracestate` per W3C Trace Context, unknown members ignored, never rejected, linking `$defs/meta`;
  - the Example Pairing Object: example param names match the method's, & no result for notifications;
  - **Service Discovery Method**: an export, no params, returns the document, & the result schema `$ref`s the
    meta-schema's `$id`.

  Add their bullets to **Changes from OpenRPC 1.4.1**. Add the unique names, example param names & referenced examples
  to **Rules the Meta-Schema Doesn't Check**. Verify `dprint check` & `task test:doup_openrpc` pass, the latter also
  validating any complete documents now embedded in SPEC.md.

## 5. Protocol (`interface-description/protocol`)

- [x] 5.1 In `spec.schema.json`, define `$defs/protocolObject` & point the root's optional `protocol` at it (D3):
  - required `transport` (`enum: [stdio, http]`) & `serialization` (`enum: [json]`);
  - `framing` (`enum: [content-length]`), required when `transport` is `stdio` & forbidden when it is `http`;
  - `^x-` fields allowed;
  - `additionalProperties: false`;
  - on the root, when `protocol.transport` is `http`: `servers` required with `minItems: 1`, & `imports` with `maxItems:
    0`.

  Add fixtures:
  - `testdata/valid/`: a protocol `x-` field, `transport: stdio` with a root `servers` URL, a root `servers` with no
    `protocol`, & `transport: http` with a root `servers` URL;
  - `testdata/invalid/`: a missing `framing` with `stdio`, `framing: newline`, `serialization: msgpack`, an unknown
    transport, an unknown protocol field, & with `http`: a `framing`, no `servers`, an empty `servers` & an import.

  Delete the "missing `protocol`" invalid fixture, as a document without one is now valid.

  Verify `pixi run -- task test:doup_openrpc` passes.
- [x] 5.2 Fill in SPEC.md's **Protocol Object** section. Say `protocol` is optional, & that without it a document's
      protocol is unspecified, as in OpenRPC 1.4.1. Define on the wire:
  - `stdio`: who starts the process, stdin & stdout carry only framed messages, stderr is free & not part of the
    protocol, & when the connection ends (pending calls fail);
  - `content-length`: ASCII header fields with `\r\n`, an empty line, then the content; `Content-Length` in bytes &
    written exactly as `Content-Length: <n>`; other fields ignored; broken framing ends the connection;
  - `http`: a server reached over HTTP or HTTPS at a root `servers` URL (at least one is required), no `framing`, no
    imports; each request & notification POSTed with `Content-Type: application/json` to one of the method's `servers`
    or the root's; status 200 & the response as the body for a request, 204 & an empty body for a notification;
  - `json`: one UTF-8 JSON-RPC 2.0 object per message (the framed content with `stdio`, the HTTP body with `http`), &
    batches forbidden, treated as an invalid request;
  - how `servers` relates to `protocol`: it locates transports that reach a server by URL, is required with `http`,
    ignored with `stdio`, & allowed without `protocol`;
  - how new values are added without breaking documents.

  Include an annotated byte-level example with non-ASCII content, & a complete `http` document so the check validates
  it. Make `protocol` optional in the OpenRPC Object table. Add the `protocol` bullet to **Changes from OpenRPC 1.4.1**,
  & the `http` rules to the README's differences. Verify `dprint check` & `task test:doup_openrpc` pass.
- [x] 5.3 Use the `adr` skill to rewrite
      [ADR-0014](../../../docs/decisions/0014-describe-the-protocol-in-a-top-level-object.md) in place: `protocol` is
      optional (a document without one is as in OpenRPC 1.4.1), `transport` adds `http`, `framing` is required only with
      `stdio`, & `http` requires a root `servers` entry & no imports. Touch up
      [ADR-0007](../../../docs/decisions/0007-describe-the-plugin-interface-with-extended-openrpc.md) to say `protocol`
      is optional, & [ADR-0009](../../../docs/decisions/0009-use-content-length-framing.md) to say its framing applies
      to `stdio`, as HTTP frames its own messages. Verify `dprint check` passes.

## 6. Examples & README

- [x] 6.1 Add `examples/minimal.openrpc.yaml`, the smallest valid document, with no `protocol`. Add
      `examples/plugin.openrpc.yaml`, adapted from the origin story's draft, with:
  - a `yaml-language-server` `$schema` comment;
  - a `host.version` import & a `host.log` notification import (level, message, attributes);
  - a `discoverDeps` export, with schemas, errors & tags as components;
  - an `rpc.discover` export;
  - examples for each method.

  Add `examples/petstore.openrpc.json`, a classic petstore written in JSON. It has:
  - `listPets` (with an optional `limit`), `getPet` & `createPet` exports;
  - a `client.petAdopted` notification import, which the store sends its client;
  - `Pet` & `Pets` schemas & a `PetNotFound` error as components;
  - examples for each method.

  Verify `pixi run -- task test:doup_openrpc` passes.
- [x] 6.2 Write `projects/doup_openrpc/README.md`:
  - what the standard is & why it exists, linking ADR-0002, ADR-0005, ADR-0007, ADR-0009, ADR-0014 & ADR-0015, &
    open-rpc/spec#398;
  - its status (release candidate `2.0.0-rc1`);
  - a short list of the differences from OpenRPC 1.4.1, stating the additive principle (including an optional `protocol`
    with `stdio` or `http`) & linking SPEC.md's Changes section;
  - the layout;
  - how to write a document (file names, the editor `$schema` hint, the examples);
  - how to validate one (`task test:doup_openrpc` for this repo, any 2020-12 validator for others, & the rules a
    validator alone won't catch);
  - what comes next (the Go library & `doup_bindgen`, & the real proxy & plugin documents);
  - licensing (D7).

  Embed the minimal document so the check validates it. Verify `dprint check` & `task test:doup_openrpc` pass.

## 7. Integration checks

- [x] 7.1 Walk every requirement in the three `specs/interface-description/*/spec.md` files. Verify each is covered by a
      fixture or example & described in SPEC.md, & that every meta-schema rule appears in **Changes from OpenRPC 1.4.1**
      & every unchecked rule in **Rules the Meta-Schema Doesn't Check**.
- [x] 7.2 Verify `pixi run -- task lint` & `pixi run -- task test` pass, & `pixi run -- openspec validate
      add-doup-openrpc --strict` reports the change valid.

## Workflow follow-up

- Archive the change, syncing its specs into `openspec/specs/interface-description/`.
- Fast follow: the bindgen change adds the Go library to `projects/doup_openrpc` (reusing `testdata/`, including
  `unchecked/`) & `projects/doup_bindgen`.
