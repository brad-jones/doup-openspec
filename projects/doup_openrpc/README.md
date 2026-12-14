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

| Path                                   | Holds                                                                                                           |
| -------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| [SPEC.md](./SPEC.md)                   | The standard.                                                                                                   |
| [spec.schema.json](./spec.schema.json) | The meta-schema, a JSON Schema draft 2020-12 schema every valid document passes.                                |
| [examples/](./examples/)               | Example documents.                                                                                              |
| [testdata/](./testdata/)               | Fixtures: `valid/` & `invalid/` documents, & `unchecked/` ones that break a rule the meta-schema doesn't check. |
| [scripts/check.ts](./scripts/check.ts) | The check run by `task test:doup_openrpc`, see [Validating a document](#validating-a-document).                 |
| [LICENSE](./LICENSE)                   | The Apache-2.0 license of SPEC.md & spec.schema.json, see [Licensing](#licensing).                              |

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
documents map onto JSON, with no duplicate keys.

Elsewhere, validate a document against [spec.schema.json](./spec.schema.json) with any JSON Schema draft 2020-12
validator, after parsing it from YAML or JSON. Passing it is necessary, but not enough. A validator alone won't catch:

- references that don't resolve;
- YAML that doesn't map onto JSON, eg: an unquoted `true:` key, which a YAML parser must reject;
- duplicate keys in an object, which most JSON parsers silently drop;
- duplicate method names, param names or error codes, & optional params before required ones;
- example params that aren't one of the method's params;
- rules broken by an object given as a reference, eg: a notification's example pairing with a result.

SPEC.md lists them all in [Rules the Meta-Schema Doesn't Check](./SPEC.md#rules-the-meta-schema-doesnt-check).

## What comes next

- A Go library in this project, that parses documents, normalises `methods` to `exports` & checks every rule, including
  those the meta-schema doesn't
  ([ADR-0008](../../docs/decisions/0008-generate-plugin-bindings-with-our-own-generator.md)). It will reuse `testdata/`.
- `doup_bindgen`, which generates bindings for both sides of an interface from a document.
- The real documents for the proxy, ecosystem & platform plugin interfaces, written with the proxy & plugins.

## Licensing

[SPEC.md](./SPEC.md) & [spec.schema.json](./spec.schema.json) are derived from the
[OpenRPC Specification 1.4.1](https://github.com/open-rpc/spec), so like it they are licensed under the Apache License
2.0, see [LICENSE](./LICENSE). Everything else here, including the examples, fixtures & script, is MIT licensed, like
the rest of the repo.
