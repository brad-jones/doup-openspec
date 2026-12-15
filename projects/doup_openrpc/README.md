# doup_openrpc

The extended OpenRPC standard that describes the JSON-RPC interfaces between doup's host, its plugins & its proxy.

doup's host drives two kinds of JSON-RPC peer: plugins, which run as OCI containers
([ADR-0002](../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md)), & the proxy through which they
reach secrets ([ADR-0005](../../docs/decisions/0005-plugins-access-secrets-only-through-a-proxy.md)). Both call back
into the host, so their interfaces go both ways. They need a formal, machine-readable description, to document them & to
generate bindings from. [OpenRPC](https://spec.open-rpc.org/) fits JSON-RPC best, but can only describe the methods a
server provides, not the ones it calls on its client (see
[open-rpc/spec#398](https://github.com/open-rpc/spec/issues/398)). So this standard extends OpenRPC 1.4.1
([ADR-0007](../../docs/decisions/0007-describe-the-plugin-interface-with-extended-openrpc.md)) to describe both
directions, & the protocol the two sides speak ([ADR-0009](../../docs/decisions/0009-use-content-length-framing.md),
[ADR-0014](../../docs/decisions/0014-describe-the-protocol-in-a-top-level-object.md),
[ADR-0015](../../docs/decisions/0015-carry-trace-context-in-a-reserved-meta-parameter.md)).

The standard itself is [SPEC.md](./SPEC.md).

## Status

Release candidate: documents declare `openrpc: "2.0.0-rc1"`. Until the standard is final, any change to it moves it to
the next release candidate (`2.0.0-rc2`, ...). It may later be proposed upstream as a new OpenRPC version, or published
as an alternative standard under a new name.

## Differences from OpenRPC 1.4.1

The standard is **additive**: it only adds to & narrows down OpenRPC 1.4.1, & removes nothing from it. In brief:

- **Version marker**: `openrpc: "2.0.0-rc1"`, & no other value.
- **YAML**: documents may be YAML 1.2 (preferred) or JSON.
- **Imports & exports**: `exports` lists the methods the described component provides, & `imports` the methods its peer
  provides & it calls. `methods` is kept as an alias of `exports`.
- **Protocol**: an optional `protocol` object declares the transport (`stdio` or `http`), framing (`content-length`,
  with `stdio` only) & serialization (`json`), each defined on the wire. Without it, as in OpenRPC 1.4.1, the protocol
  is unspecified. `servers` is kept, & required with `http`, which can't carry imports.
- **`_meta`**: a param name reserved in every method, for protocol metadata such as W3C trace context.
- **JSON Schema 2020-12**, instead of draft-07, for Schema Objects & the meta-schema.
- **Narrowed rules**: `rpc.` method names, notifications without errors, component key names & a few more.

Every change is listed in SPEC.md's [Changes from OpenRPC 1.4.1](./SPEC.md#changes-from-openrpc-141).

## Layout

| Path                                         | Holds                                                                                                                   |
| -------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| [SPEC.md](./SPEC.md)                         | The standard.                                                                                                           |
| [spec.schema.json](./spec.schema.json)       | The meta-schema, a JSON Schema draft 2020-12 schema every valid document passes.                                        |
| [examples/](./examples/)                     | Example documents.                                                                                                      |
| [testdata/](./testdata/)                     | Fixtures: `valid/` & `invalid/` documents, & `unchecked/` ones that break a rule the meta-schema doesn't check.         |
| [scripts/check.ts](./scripts/check.ts)       | The check run by `task test:doup_openrpc`, see [Validating a document](#validating-a-document).                         |
| [go.mod](./go.mod) & [lib.go](./lib.go)      | The Go library that loads documents & checks every rule, see [Loading a document from Go](#loading-a-document-from-go). |
| [src/](./src/)                               | The Go library's implementation & unit tests.                                                                           |
| [gen/](./gen/)                               | Generated code: `gen/metaschema/` embeds a copy of the meta-schema in the Go library.                                   |
| [scripts/generate.ts](./scripts/generate.ts) | Regenerates `gen/`, run by `task generate:doup_openrpc` whenever `spec.schema.json` changes.                            |
| [LICENSE](./LICENSE)                         | The Apache-2.0 license of SPEC.md & spec.schema.json, see [Licensing](#licensing).                                      |

## Writing a document

Name a document `openrpc.yaml`, or `<name>.openrpc.yaml` when a directory holds several. JSON documents (`openrpc.json`)
are fine too. Point your editor at the meta-schema with a comment on the first line of a YAML document, or a `$schema`
field in a JSON one, to get validation & hover docs as you type:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_openrpc/spec.schema.json
openrpc: "2.0.0-rc1"
info:
  title: Minimal
  version: 1.0.0
exports: []
```

That is the smallest valid document. It leaves its `protocol` unspecified, as an OpenRPC 1.4.1 document does. doup's own
documents always declare one, eg: `transport: stdio`, `framing: content-length` & `serialization: json`. For more, see
the examples:

- [minimal.openrpc.yaml](./examples/minimal.openrpc.yaml): the document above.
- [plugin.openrpc.yaml](./examples/plugin.openrpc.yaml): a plugin that imports `host.version` & the `host.log`
  notification from the host, & exports `discoverDeps` & `rpc.discover`.
- [petstore.openrpc.json](./examples/petstore.openrpc.json): a classic petstore, in JSON, that also sends its client a
  `client.petAdopted` notification.

## Validating a document

In this repo, `pixi run -- task test:doup_openrpc` (also run by `task test`) checks that the meta-schema compiles, that
every example, fixture & complete document embedded in SPEC.md or this README behaves as expected, & that YAML & JSON
documents map onto JSON, with no duplicate keys. The Go library's tests (`task test:unit`) then check that every
`invalid/` & `unchecked/` fixture fails to load, with a problem at or under the JSON pointer on its first line (`#
expect: <pointer>`).

Elsewhere, validate a document against [spec.schema.json](./spec.schema.json) with any JSON Schema draft 2020-12
validator, after parsing it from YAML or JSON. Passing it is necessary, but not enough. A validator alone won't catch:

- references that don't resolve;
- YAML that doesn't map onto JSON, eg: an unquoted `true:` key, which a YAML parser must reject;
- duplicate keys in an object, which most JSON parsers silently drop;
- duplicate method names, param names or error codes, & optional params before required ones;
- example params that aren't one of the method's params;
- rules broken by an object given as a reference, eg: a notification's example pairing with a result.

SPEC.md lists them all in [Rules the Meta-Schema Doesn't Check](./SPEC.md#rules-the-meta-schema-doesnt-check). From Go,
use this project's library, which checks every rule.

### Loading a document from Go

`Load` reads a `.yaml`, `.yml` or `.json` document & checks it against every rule of the standard: the meta-schema, &
every rule in [Rules the Meta-Schema Doesn't Check](./SPEC.md#rules-the-meta-schema-doesnt-check). It never reads
another file or fetches anything. A reference resolves only within the document, to the meta-schema by its `$id`, or to
the JSON Schema draft 2020-12 meta-schema.

```go
import doupopenrpc "github.com/brad-jones/doup-openspec/projects/doup_openrpc"

doc, err := doupopenrpc.Load("plugin.openrpc.yaml") // or Parse(data, doupopenrpc.YAML, name)
var invalid *doupopenrpc.InvalidDocumentError
if errors.As(err, &invalid) {
	for _, p := range invalid.Problems {
		fmt.Printf("%d:%d: %s: %s\n", p.Line, p.Column, p.Pointer, p.Message)
	}
}
```

A document that breaks any rule fails with an `*InvalidDocumentError` listing every problem, not only the first, sorted
by position. Each `Problem` has the JSON pointer of the value it concerns, its line & column in the file (a missing
member gets its parent's) & a message naming the rule it breaks.

A loaded `*Document` is a normalized, typed view of the interface:

- `doc.Exports()` & `doc.Imports()` are its methods, whether exports are written as `exports` or `methods`. Imports are
  empty when the document has none.
- References are replaced by what they refer to, & defaults are applied: a method's `ParamStructure` is `Either` & a
  param's `Required` is false unless written otherwise.
- `doc.Protocol` is nil when the document has no `protocol`.
- `doc.Components.Schemas` & `doc.Components.Errors` are ordered maps of the schema & error components.
- Each `*Method`, `*ContentDescriptor` & `*ErrorObject` keeps the JSON pointer it was read from, which is the Reference
  Object's location when it is given by reference. A `*Schema` keeps the raw JSON Schema, with `Resolve()` to follow its
  `$ref` within the document & `Child(...)` to reach its subschemas.
- `doc.JSON()` is the document as compact JSON, with its members in the order written. It is what a component's
  `rpc.discover` returns.

### Checking values against a method's schemas

A loaded `*Method` checks JSON values against its schemas, eg: a peer's answer before decoding it into a Go type. Each
returns every problem found, or nil when the value passes:

- `m.CheckResult(value)` checks a result against the method's result schema. A result declared `type: "null"` accepts
  only null. A notification has no result, so any value gets one problem saying so.
- `m.CheckParam(name, value)` checks one param's value against its schema. An unknown param gets one problem.
- `m.CheckParams(params)` checks a call's params as a whole: an object when passed by name (where `_meta` is ignored),
  an array when passed by position, or nil for none. It reports required params that are missing, other params that
  aren't the method's & params passed in a way the method's `paramStructure` doesn't allow. Each param's problems are at
  pointers into `params`, eg: `/level`.

```go
var answer any
dec := json.NewDecoder(bytes.NewReader(raw))
dec.UseNumber()
_ = dec.Decode(&answer)
for _, p := range m.CheckResult(answer) { // or m.CheckResult(json.RawMessage(raw))
	fmt.Println(p) // eg: `(value): "next" is required` or `/0/registry: got number, want null or string`
}
```

A value is a decoded JSON value, made of `map[string]any`, `[]any`, `string`, `bool`, nil & numbers, which may be
`json.Number` (as decoded with `UseNumber`), `float64` or any other Go int or float type. A `json.RawMessage` is decoded
first. Any other Go type, eg: a struct, is a problem. Schemas are validated as JSON Schema draft 2020-12, with their
`$ref`s resolved within the document, eg: `#/components/schemas/Dependency`, & are compiled once, on first use. Checking
is safe for concurrent use.

Each `Problem`'s `Pointer` is the JSON pointer of where it is in the value (empty for the value itself), & its `Line` &
`Column` are 0. A missing required member is reported at the object that lacks it, naming the member, eg: `"next" is
required` at the value's root. Where no branch of a `oneOf` or `anyOf` matches, branches that only fail because the
value is of another type are left out, so a nullable object's problems are those of the object, not "want null".

## What comes next

- **Done**: the Go library in this project, which loads documents, normalises `methods` to `exports`, checks every rule
  & checks values against a method's schemas, see [Loading a document from Go](#loading-a-document-from-go).
- [`doup_bindgen`](../doup_bindgen/), which generates bindings for both sides of an interface from a document, using
  this library ([ADR-0008](../../docs/decisions/0008-generate-plugin-bindings-with-our-own-generator.md)).
- The real documents for the proxy, ecosystem & platform plugin interfaces, written with the proxy & plugins.

## Licensing

[SPEC.md](./SPEC.md) & [spec.schema.json](./spec.schema.json) are derived from the
[OpenRPC Specification 1.4.1](https://github.com/open-rpc/spec), so like it they are licensed under the Apache License
2.0, see [LICENSE](./LICENSE). So is `gen/metaschema/spec.schema.json`, a byte for byte copy of spec.schema.json.
Everything else here, including the Go code, examples, fixtures & scripts, is MIT licensed, like the rest of the repo.
