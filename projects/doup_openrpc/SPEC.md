# Extended OpenRPC Specification

Version 2.0.0-rc1

> **Notice:** This document is derived from the [OpenRPC Specification 1.4.1](https://spec.open-rpc.org/)
> ([open-rpc/spec](https://github.com/open-rpc/spec) at `v1.4.1`) & has been changed from it. Every change is listed in
> [Changes from OpenRPC 1.4.1](#changes-from-openrpc-141). Like the original, this document is licensed under
> [The Apache License, Version 2.0](https://www.apache.org/licenses/LICENSE-2.0.html), see [LICENSE](./LICENSE).

The key words "MUST", "MUST NOT", "REQUIRED", "SHALL", "SHALL NOT", "SHOULD", "SHOULD NOT", "RECOMMENDED", "NOT
RECOMMENDED", "MAY", and "OPTIONAL" in this document are to be interpreted as described in
[BCP 14](https://tools.ietf.org/html/bcp14) [RFC2119](https://tools.ietf.org/html/rfc2119)
[RFC8174](https://tools.ietf.org/html/rfc8174) when, and only when, they appear in all capitals, as shown here.

In the following description, if a field is not explicitly **REQUIRED** or described with a MUST or SHALL, it can be
considered OPTIONAL.

This document is licensed under [The Apache License, Version 2.0](https://www.apache.org/licenses/LICENSE-2.0.html).

<!-- toc -->

- [Introduction](#introduction)
- [Definitions](#definitions)
- [Versions](#versions)
- [Format](#format)
- [Rich Text Formatting](#rich-text-formatting)
- [Imports & Exports](#imports--exports)
- [Reserved `_meta` Param](#reserved-_meta-param)
- [Service Discovery Method](#service-discovery-method)
- [Examples](#examples)
- [Meta JSON Schema](#meta-json-schema)
- [Schema Object](#schema-object)
- [OpenRPC Object](#openrpc-object)
- [Changes from OpenRPC 1.4.1](#changes-from-openrpc-141)
- [Rules the Meta-Schema Doesn't Check](#rules-the-meta-schema-doesnt-check)

<!-- tocstop -->

# Introduction

The Extended OpenRPC Specification defines a standard, programming language-agnostic interface description for
[JSON-RPC 2.0](https://www.jsonrpc.org/specification) interfaces, which allows both humans and computers to discover and
understand the capabilities of a component without requiring access to source code, additional documentation, or
inspection of network traffic. When properly defined, a consumer can understand and interact with the component with a
minimal amount of implementation logic.

JSON-RPC 2.0 is symmetric: either end of a connection may send requests & notifications to the other. OpenRPC 1.x only
describes the methods a server provides. This specification describes an interface between two parties, the
**component** a document describes & its **peer**, in both directions:

- the methods the component provides & its peer calls, its **exports**;
- the methods the peer provides & the component calls, its **imports**.

A document may also declare the **protocol** the two parties speak: how messages travel, how they are framed & how they
are serialized. One that does fully describes how to talk to a component, with no unwritten conventions.

Use cases for machine-readable interface description documents include, but are not limited to:

- interactive documentation
- code generation for documentation
- bindings for either side of an interface
- automation of test cases.

Documents may either be produced and served statically or be generated dynamically from an application.

This specification does not require rewriting existing JSON-RPC interfaces. It does not require binding any software to
a component — the component being described may not even be owned by the creator of its description. It does, however,
require the capabilities of the component be described in the structure of this specification. It is exclusively for
interfaces which adhere to the JSON-RPC 2.0 specification. It does not mandate a specific development process such as
design-first or code-first.

This specification is **additive** to OpenRPC 1.4.1: it adds to & narrows down OpenRPC 1.4.1, but removes nothing from
it. See [Changes from OpenRPC 1.4.1](#changes-from-openrpc-141).

# Definitions

## OpenRPC Document

A document (or set of documents) that defines or describes an interface. An OpenRPC document uses and conforms to this
specification.

## Patterned Field

A field (key value pair) where the key name is supplied by the user, and the value is defined by the specification for
the patterned field. The Field Pattern is a Regular expression.

## Regular Expression

Regular expressions within this specification and its tooling are RECOMMENDED to be
[Perl Compatible Regular Expressions](https://www.pcre.org/). That being said, tooling implementers SHOULD adhere to
[ECMA-262 6th Edition Regular Expressions](https://www.ecma-international.org/ecma-262/6.0/#sec-regexp-regular-expression-objects).
Every Field Pattern this specification defines uses only syntax that both ECMA-262 &
[RE2](https://github.com/google/re2) accept, so has no lookarounds or backreferences.

## Runtime Expression

Runtime expressions allow the user to define an expression which will evaluate to a string once the desired value(s) are
known. They are used when the desired value of a link or server can only be constructed at run time. This mechanism is
used by [Link Objects](#link-object) and [Server Variables](#server-variable).

The runtime expression makes use of
[JSON Template Language](https://tools.ietf.org/html/draft-jonas-json-template-language-01) syntax.

Runtime expressions preserve the type of the referenced value.

## Server Variable

A Server Variable is a named value substituted into the [`url`](#server-url) of a [Server Object](#server-object), when
the URL can only be constructed at run time. Each is described by a [Server Object Variable](#server-object-variable) in
the Server Object's [`variables`](#server-variables), & is passed into a [Runtime Expression](#runtime-expression) to
produce the server's URL.

## Specification Extensions

While this specification tries to accommodate most use cases, additional data can be added to extend the specification
at certain points.

The extensions properties are implemented as patterned fields that are always prefixed by `"x-"`.

| Field Pattern                     | Type | Description                                                                                                                                                                                                    |
| --------------------------------- | :--: | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="info-extensions"></a>^x- | Any  | Allows extensions to the OpenRPC Schema. The field name MUST begin with `x-`, for example, `x-internal-id`. The value can be `null`, a primitive, an array or an object. Can have any valid JSON format value. |

The extensions may or may not be supported by the available tooling, but those may be extended as well to add requested
support (if tools are internal or open-sourced). Tools that do not understand an extension MUST ignore it.

## Official OpenRPC Tooling

Tooling that is built, maintained and documented alongside this specification. It is meant to be used as a functional
reference implementation of the specification. Users of the specification are encouraged to create versions of the
tooling as their own organization/projects.

# Versions

This specification is versioned using [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html). This version is
`2.0.0-rc1`.

The major version, `2`, marks the break from OpenRPC 1.x. The pre-release tag, `rc1`, says this specification is a
release candidate, not yet final. Any change to the specification before it is final moves it to the next release
candidate (`2.0.0-rc2`, ...).

A document declares the version of the specification it uses in its required [`openrpc`](#openrpc-document-openrpc)
field. For this version, the value MUST be exactly `2.0.0-rc1`. Any other value, including any OpenRPC 1.x version,
makes the document invalid. Tools MUST match a release candidate's version exactly, so the order Semantic Versioning
gives release candidates (`rc10` before `rc2`) doesn't matter.

Once final, the `major.minor` portion of the version (for example `2.0.x`) SHALL designate the feature set. Typically,
`.patch` versions address errors in this document, not the feature set. Tooling which supports `2.0.0` SHOULD be
compatible with all `2.0.x` versions. The patch version SHOULD NOT be considered by tooling, making no distinction
between `2.0.0` and `2.0.1` for example.

Subsequent minor version releases of the specification (incrementing the `minor` version number) SHOULD NOT interfere
with tooling developed to a lower minor version and same major version. Thus a hypothetical `2.1.0` specification SHOULD
be usable with tooling designed for `2.0.0`.

# Format

A document is itself a JSON object, which MUST be written in either [JSON](https://tools.ietf.org/html/rfc8259) or
[YAML 1.2](https://yaml.org/spec/1.2.2/). YAML is RECOMMENDED, as humans read it more easily.

A YAML document MUST represent a JSON value: every mapping key MUST be a string, & every value MUST be a string, number,
boolean, null, sequence or mapping. A YAML document is read as the JSON value it represents, so a YAML document & its
JSON equivalent are equally valid, & describe the same interface. YAML comments, anchors & aliases MAY be used. YAML
features with no JSON equivalent make a document invalid, eg:

- a key that isn't a string, such as an unquoted `true:`, which YAML 1.2 reads as a boolean. Quote it (`"true":`)
  instead;
- a value that isn't a JSON value, such as `.inf` or `.nan`, or one given an unknown tag, such as `!!binary`.

It is RECOMMENDED that a document be named `openrpc.yaml`, or `<name>.openrpc.yaml` when a directory holds several. A
JSON document MAY be named `openrpc.json` or `<name>.openrpc.json`. Tooling that requires a document as input MAY assume
the default document location to be `./openrpc.yaml`, then `./openrpc.json`, where the `./` represents the current
working directory.

All field names in the specification are **case sensitive**.
[CamelCase](https://trac.tools.ietf.org/group/tools/trac/wiki/CamelCase) SHOULD be used for all key names. This includes
all fields that are used as keys in a map, except where explicitly noted that keys are **case insensitive**.

[According to the JSON specification for objects](https://tools.ietf.org/html/rfc8259#section-4), key names SHOULD be
unique. However, to avoid ambiguity, all [patterned fields](#patterned-field) in a document MUST have unique key names
within the containing object.

# Rich Text Formatting

Throughout the specification `description` fields are noted as supporting Github markdown formatting. Where tooling
renders rich text it MUST support, at a minimum, markdown syntax as described by
[GitHub Flavored Markdown](https://github.github.com/gfm/). Tooling MAY choose to ignore some GitHub Flavored Markdown
features to address security concerns.

# Imports & Exports

A document describes one **component**, eg: a plugin, & the interface between it & its **peer**, the other end of its
connection, eg: the host that runs the plugin. Either may call methods on the other, over the same connection:

- [`exports`](#openrpc-document-exports) lists the methods the component provides. Its peer calls them, & the component
  handles them.
- [`imports`](#openrpc-document-imports) lists the methods the peer provides. The component calls them, & its peer
  handles them.

So when a plugin's document has `discoverDeps` in `exports` & `host.version` in `imports`, the host may call
`discoverDeps` on the plugin, & the plugin may call `host.version` on the host. The peer's own document, if it has one,
describes the same interface the other way round.

[`methods`](#openrpc-document-methods) is an alias of `exports`, as OpenRPC 1.x's `methods` lists the methods a server
provides. It means exactly what `exports` means. A document MUST have either `exports` or `methods`, & MUST NOT have
both. `imports` is OPTIONAL, & a document without it imports nothing. Either list MAY be empty. So a document shaped
like an OpenRPC 1.x one only needs `methods`.

Each entry of either list is a [Method Object](#method-object), or a [Reference Object](#reference-object) to one. A
method's name MUST be unique within `imports`, & unique within `exports` (or `methods`). The same name MAY appear in
both, as two methods that each side provides to the other, eg: a `ping` that either side may send.

Method names that start with `rpc.` are reserved for methods this specification defines, as JSON-RPC 2.0 reserves them
for system extensions. The only such method is the [Service Discovery Method](#service-discovery-method),
`rpc.discover`, & only as an export. No import may start with `rpc.`.

A transport can limit what a document imports: with [`transport: http`](#transport-http), the peer can't be called, so
`imports` MUST be absent or empty.

A plugin that exports one method & imports another:

```yaml
openrpc: "2.0.0-rc1"
info:
  title: Example Plugin
  version: 1.0.0
protocol:
  transport: stdio
  framing: content-length
  serialization: json
imports:
  - name: host.version
    summary: Returns the version of the host.
    paramStructure: by-name
    params: []
    result:
      name: version
      schema:
        type: string
exports:
  - name: discoverDeps
    summary: Discovers the dependencies of the current workspace.
    paramStructure: by-name
    params: []
    result:
      name: dependencies
      schema:
        type: array
        items:
          type: string
```

# Reserved `_meta` Param

The param name `_meta` is reserved, in every method, for protocol metadata. No
[Content Descriptor](#content-descriptor-object), whether inline or a component, may be named `_meta`. Methods never
declare it themselves.

Every request & notification that passes its params by name, as a JSON object, MAY carry `params._meta`, an object of
protocol metadata, whatever params its method declares. A call that passes its params by position, as an array, carries
no `_meta`. So only methods whose [`paramStructure`](#method-param-structure) is `by-name` or `either` can carry it, &
`either` methods only when called by name.

| Member      |   Type   | Description                                                                                                           |
| :---------- | :------: | :-------------------------------------------------------------------------------------------------------------------- |
| traceparent | `string` | The call's `traceparent`, as defined by [W3C Trace Context](https://www.w3.org/TR/trace-context/#traceparent-header). |
| tracestate  | `string` | The call's `tracestate`, as defined by [W3C Trace Context](https://www.w3.org/TR/trace-context/#tracestate-header).   |

Other members MAY be defined later. A receiver:

- MUST NOT reject a call for carrying `_meta`, even if its method declares no params. It handles the call as if `_meta`
  were absent, so `{"_meta": {"traceparent": "00-…-01"}}` is accepted as no params at all;
- MUST ignore members of `_meta` it doesn't know;
- MAY use `traceparent` & `tracestate` to associate the work it does for the call, eg: its logs, with the caller's
  trace.

The [meta-schema](#meta-json-schema) describes `_meta`'s shape as `$defs/meta`, so bindings can refer to it as
`https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_openrpc/spec.schema.json#/$defs/meta`.

A request carrying trace context:

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "discoverDeps",
  "params": {
    "_meta": {
      "traceparent": "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
    }
  }
}
```

# Service Discovery Method

A component MAY export the service discovery method, `rpc.discover`, so its peer can discover its interface at run time.
The `rpc.` prefix is a reserved method prefix for JSON-RPC 2.0 specification system extensions. If a component exports
it:

- it MUST be in `exports` (or `methods`). A document that imports `rpc.discover` is invalid;
- it MUST take no params, & MUST have a `result`;
- its result MUST be the component's own document, as a JSON value even if the document is written in YAML. The result
  passes the [meta-schema](#meta-json-schema);
- its result's schema SHOULD be a `$ref` to the meta-schema's `$id`, as below.

```yaml
openrpc: "2.0.0-rc1"
info:
  title: A discoverable component
  version: 1.0.0
protocol:
  transport: stdio
  framing: content-length
  serialization: json
exports:
  - name: rpc.discover
    description: Returns this component's document.
    params: []
    result:
      name: document
      schema:
        $ref: https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_openrpc/spec.schema.json
```

# Examples

Example documents can be found in [`examples/`](./examples/). They are validated against the
[meta-schema](#meta-json-schema), along with every complete document in this specification.

# Meta JSON Schema

A document can be validated with the meta-schema, [`spec.schema.json`](./spec.schema.json), a
[JSON Schema draft 2020-12](https://json-schema.org/draft/2020-12) schema whose `$id` is:

```text
https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_openrpc/spec.schema.json
```

Every valid document passes the meta-schema. It checks every rule that can be checked without resolving references or
comparing entries with each other. A document that passes it can still be invalid:
[Rules the Meta-Schema Doesn't Check](#rules-the-meta-schema-doesnt-check) lists the rules a tool MUST also check.

Editors can use the meta-schema to validate a document as it is written, by setting the document's
[`$schema`](#openrpc-document-$schema) to its `$id`, or in YAML with a comment on the first line:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_openrpc/spec.schema.json
```

The meta-schema behaves the same in every conforming draft 2020-12 validator: its patterns use only syntax that both
ECMA-262 & RE2 accept, & it never relies on the `format` keyword, which draft 2020-12 validators don't assert by
default.

# <span id="jsonschema-object">Schema Object</span>

The Schema Object allows the definition of input and output data types. A Schema Object MUST be a valid
[JSON Schema draft 2020-12](https://json-schema.org/draft/2020-12) schema, & SHALL be interpreted as one, as defined by
[JSON Schema Core](https://json-schema.org/draft/2020-12/json-schema-core) &
[JSON Schema Validation](https://json-schema.org/draft/2020-12/json-schema-validation). It MAY be a boolean schema. A
Schema Object that declares `$schema` MUST declare the draft 2020-12 meta-schema,
`https://json-schema.org/draft/2020-12/schema`.

A `$ref` in a Schema Object that has no `$id` of its own resolves against the document, like a
[Reference Object's](#reference-object). So `{ "$ref": "#/components/schemas/Dependency" }` refers to the `Dependency`
[schema component](#components-schemas) of the same document. A reference that does not resolve makes the document
invalid. A `$ref` in a Schema Object that has an `$id` resolves against that `$id`, as JSON Schema defines.

Alternatively, any time a Schema Object can be used, a [Reference Object](#reference-object) can be used in its place.
This allows referencing definitions instead of defining them inline.

This object MAY be extended with [Specification Extensions](#specification-extensions).

# OpenRPC Object

This is the root object of the [OpenRPC document](#openrpc-document). The contents of this object represent a whole
[OpenRPC document](#openrpc-document). How this object is constructed or stored is outside the scope of this
specification.

A document MUST have either [`exports`](#openrpc-document-exports) or [`methods`](#openrpc-document-methods), but not
both. Any field not listed here, other than a [Specification Extension](#specification-extensions), makes the document
invalid.

| Field Name                                                |                                    Type                                     | Description                                                                                                                                                                                                                                                                                                                                                |
| :-------------------------------------------------------- | :-------------------------------------------------------------------------: | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="openrpc-document-openrpc"></a>openrpc            |                                  `string`                                   | **REQUIRED**. The [version](#versions) of this specification that the document uses. It MUST be `2.0.0-rc1`. This is _not_ related to the interface's [`info.version`](#info-version) string.                                                                                                                                                              |
| <a name="openrpc-document-info"></a>info                  |                         [Info Object](#info-object)                         | **REQUIRED**. Provides metadata about the interface. The metadata MAY be used by the clients if needed, and MAY be presented in editing or documentation generation tools for convenience.                                                                                                                                                                 |
| <a name="openrpc-document-protocol"></a>protocol          |                     [Protocol Object](#protocol-object)                     | How the component & its peer exchange messages. Without it, the protocol is unspecified, as in OpenRPC 1.4.1.                                                                                                                                                                                                                                              |
| <a name="openrpc-document-imports"></a>imports            | \[[Method Object](#method-object) \| [Reference Object](#reference-object)] | The methods the peer provides & the component calls. MUST be absent or empty with [`transport: http`](#transport-http). See [Imports & Exports](#imports--exports).                                                                                                                                                                                        |
| <a name="openrpc-document-exports"></a>exports            | \[[Method Object](#method-object) \| [Reference Object](#reference-object)] | **REQUIRED** unless `methods` is present. The methods the component provides & its peer calls. See [Imports & Exports](#imports--exports).                                                                                                                                                                                                                 |
| <a name="openrpc-document-methods"></a>methods            | \[[Method Object](#method-object) \| [Reference Object](#reference-object)] | **REQUIRED** unless `exports` is present. An alias of `exports`. See [Imports & Exports](#imports--exports).                                                                                                                                                                                                                                               |
| <a name="openrpc-document-external-docs"></a>externalDocs |       [External Documentation Object](#external-documentation-object)       | Additional external documentation.                                                                                                                                                                                                                                                                                                                         |
| <a name="openrpc-document-servers"></a>servers            |                     \[[Server Object](#server-object)]                      | An array of Server Objects, which provide connectivity information to a target server, for [transports](#protocol-object) that reach a server by URL. MUST have at least one entry with [`transport: http`](#transport-http), & is ignored with `stdio`. Otherwise, if not provided, or empty, the default is a Server Object with a `url` of `localhost`. |
| <a name="openrpc-document-components"></a>components      |                          [Components](#components)                          | Holds a set of reusable objects for different aspects of the document. All objects defined within the components object will have no effect on the interface unless they are explicitly referenced from properties outside of it.                                                                                                                          |
| <a name="openrpc-document-$schema"></a>$schema            |                                  `string`                                   | JSON Schema URI (used by some editors), eg: the [meta-schema's](#meta-json-schema) `$id`.                                                                                                                                                                                                                                                                  |

This object MAY be extended with [Specification Extensions](#specification-extensions).

## Protocol Object

Declares how the component & its peer exchange messages: how they travel (the transport), how they are delimited (the
framing) & how they are encoded (the serialization). Both sides MUST speak the protocol the document declares.

`protocol` is OPTIONAL. A document without it is valid, & its protocol is unspecified, as in OpenRPC 1.4.1: tools rely
on [`servers`](#openrpc-document-servers), if any, & their own conventions to reach the component.

| Field Name                                         |   Type   | Description                                                                                                                                                                          |
| :------------------------------------------------- | :------: | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="protocol-transport"></a>transport         | `string` | **REQUIRED**. How messages travel. MUST be [`stdio`](#transport-stdio) or [`http`](#transport-http).                                                                                 |
| <a name="protocol-framing"></a>framing             | `string` | How messages are delimited. **REQUIRED** with `stdio`, where it MUST be [`content-length`](#framing-content-length). MUST be absent with `http`, which delimits each message itself. |
| <a name="protocol-serialization"></a>serialization | `string` | **REQUIRED**. How messages are encoded. MUST be [`json`](#serialization-json).                                                                                                       |

This object MAY be extended with [Specification Extensions](#specification-extensions). Any other field makes the
document invalid.

```yaml
protocol:
  transport: stdio
  framing: content-length
  serialization: json
```

### Transport: `stdio`

- The component runs as a process, started by its peer.
- The peer writes messages to the component's standard input, & the component writes messages to its standard output.
  Requests, notifications & responses in both directions travel over these two streams. eg: when the peer calls an
  export & the component, while handling it, calls an import, both requests & both responses travel over the component's
  standard input & output.
- The component's standard output MUST carry nothing but framed messages. A component that writes anything else to it,
  eg: a plain text line, has broken the protocol.
- The component's standard error is not part of the protocol, & MUST NOT carry messages. The component MAY write
  anything to it, eg: diagnostics, & doing so does not affect the protocol. The peer MAY capture it.
- The connection ends when the component's standard input or standard output is closed, or the component exits. Calls
  still awaiting a response when the connection ends fail, on both sides.

### Framing: `content-length`

The framing of the
[Language Server Protocol's base protocol](https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/#baseProtocol).
Each message is a header part, then an empty line, then the content:

- The header part is one or more header fields. Each is ASCII text, a name, `: ` & a value, ending in `\r\n`. The empty
  line, another `\r\n`, ends the header part.
- The header part MUST contain a `Content-Length` field, whose value is the length of the content in bytes (not
  characters), in decimal.
- A sender MUST write that field exactly as `Content-Length: ` followed by the length, & MAY write other header fields,
  eg: `Content-Type`.
- A receiver MUST ignore header fields other than `Content-Length`, & reads exactly `Content-Length` bytes of content.
  So the content may contain newlines, & is still read whole.
- A receiver that reads a header part without a valid `Content-Length`, or a stream that ends inside a message, MUST
  treat it as a protocol error & end the connection, as it can no longer tell where the next message starts.

A `host.log` notification whose message is `café`. The content is 80 characters, but 81 bytes, as `é` is 2 bytes in
UTF-8:

```text
offset  bytes (hex)                                      text
     0  43 6f 6e 74 65 6e 74 2d 4c 65 6e 67 74 68 3a 20  Content-Length:    the only header field
    16  38 31 0d 0a                                      81\r\n             its value, in bytes, ends in \r\n
    20  0d 0a                                            \r\n               the empty line ends the header part
    22  7b 22 6a 73 6f 6e 72 70 63 22 3a 22 32 2e 30 22  {"jsonrpc":"2.0"   the content starts
   ...  ...                                              ...
    98  c3 a9                                            é                  2 bytes, counted as 2
   100  22 7d 7d                                         "}}                the content ends, after 81 bytes
```

The content in full, without any whitespace:

```text
{"jsonrpc":"2.0","method":"host.log","params":{"level":"info","message":"café"}}
```

### Transport: `http`

The component is a server, reached over HTTP or HTTPS at a URL. There is no `framing`, as each HTTP request & response
delimits one message.

- The document's root [`servers`](#openrpc-document-servers) MUST have at least one entry. A method's own `servers`, if
  any, override the root's for that method, as in OpenRPC 1.4.1.
- The peer sends each request & notification as an HTTP `POST`, with the header `Content-Type: application/json` & the
  message as the body, to the URL of one of the method's `servers`, or of the root `servers` if the method has none.
  [Server Variables](#server-variables) are substituted first.
- The component answers a request with HTTP status `200` & the JSON-RPC response as the body, & a notification with HTTP
  status `204` (No Content) & an empty body.
- Plain HTTP only lets the peer call the component, so the document MUST NOT import any methods: `imports` MUST be
  absent or empty.

A complete document for a component reached over HTTP:

```yaml
openrpc: "2.0.0-rc1"
info:
  title: Calculator
  version: 1.0.0
protocol:
  transport: http
  serialization: json
servers:
  - url: https://calculator.example.com/rpc
exports:
  - name: add
    paramStructure: by-name
    params:
      - name: a
        required: true
        schema:
          type: number
      - name: b
        required: true
        schema:
          type: number
    result:
      name: sum
      schema:
        type: number
```

### Serialization: `json`

- Each message's content MUST be exactly one [JSON-RPC 2.0](https://www.jsonrpc.org/specification) request, notification
  or response object, encoded as UTF-8 [JSON](https://tools.ietf.org/html/rfc8259). A message's content is its framed
  content with `transport: stdio`, & its HTTP body with `transport: http`.
- [Batches](https://www.jsonrpc.org/specification#batch) MUST NOT be sent. A receiver MUST treat content that is a JSON
  array as an invalid request: it handles none of the requests in it, & responds with a single error response, with code
  `-32600` (Invalid Request) & a `null` id, as JSON-RPC 2.0 requires.
- Concurrent requests do what batches would: a sender MAY send several requests without waiting for their responses,
  which MAY arrive in any order, & are matched to their requests by `id`.

### Servers & the Protocol

[`servers`](#openrpc-document-servers) keeps its OpenRPC 1.4.1 meaning: where a server is reached, as a URL. It applies
only to transports that reach a server by URL, & to documents without a `protocol`.

- With `transport: http`, the root `servers` MUST have at least one entry, which locates the component.
- With `transport: stdio`, the peer reaches the component by starting it, so tools MUST ignore every `servers` field, &
  every Link Object's `server`. A document with `transport: stdio` & a `servers` entry is still valid.
- Without `protocol`, a document MAY have `servers`, which locate the component as in OpenRPC 1.4.1.

### Adding Protocol Values

Each field only allows the values this specification defines. A new value, eg: a `newline` framing or a `msgpack`
serialization, is only added together with a definition of its meaning on the wire. Adding a value never makes an
existing document invalid, as the values documents already declare stay allowed.

## Info Object

The object provides metadata about the interface. The metadata MAY be used by the clients if needed, and MAY be
presented in editing or documentation generation tools for convenience.

| Field Name                                         |               Type                | Description                                                                                                                                                        |
| :------------------------------------------------- | :-------------------------------: | :----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="info-title"></a>title                     |             `string`              | **REQUIRED**. The title of the application.                                                                                                                        |
| <a name="info-description"></a>description         |             `string`              | A verbose description of the application. [GitHub Flavored Markdown syntax](https://github.github.com/gfm/) MAY be used for rich text representation.              |
| <a name="info-terms-of-service"></a>termsOfService |             `string`              | A URL to the Terms of Service for the interface. MUST be in the format of a URL.                                                                                   |
| <a name="info-version"></a>version                 |             `string`              | **REQUIRED**. The version of the document (which is distinct from the [specification version](#openrpc-document-openrpc) or the interface implementation version). |
| <a name="info-contact"></a>contact                 | [Contact Object](#contact-object) | Contact information for the exposed interface.                                                                                                                     |
| <a name="info-license"></a>license                 | [License Object](#license-object) | License information for the exposed interface.                                                                                                                     |

This object MAY be extended with [Specification Extensions](#specification-extensions).

### Contact Object

Contact information for the exposed interface.

| Field Name                        |   Type   | Description                                                                                      |
| :-------------------------------- | :------: | :----------------------------------------------------------------------------------------------- |
| <a name="contact-name"></a>name   | `string` | The identifying name of the contact person/organization.                                         |
| <a name="contact-email"></a>email | `string` | The email address of the contact person/organization. MUST be in the format of an email address. |
| <a name="contact-url"></a>url     | `string` | The URL pointing to the contact information. MUST be in the format of a URL.                     |

This object MAY be extended with [Specification Extensions](#specification-extensions).

### License Object

License information for the exposed interface.

| Field Name                      |   Type   | Description                                                                  |
| :------------------------------ | :------: | :--------------------------------------------------------------------------- |
| <a name="license-name"></a>name | `string` | The license name used for the interface.                                     |
| <a name="license-url"></a>url   | `string` | A URL to the license used for the interface. MUST be in the format of a URL. |

This object MAY be extended with [Specification Extensions](#specification-extensions).

## External Documentation Object

Additional external documentation.

| Field Name                                                   |   Type   | Description                                                                                                                                             |
| :----------------------------------------------------------- | :------: | :------------------------------------------------------------------------------------------------------------------------------------------------------ |
| <a name="external-documentation-description"></a>description | `string` | A verbose explanation of the documentation. [GitHub Flavored Markdown syntax](https://github.github.com/gfm/) MAY be used for rich text representation. |
| <a name="external-documentation-url"></a>url                 | `string` | **REQUIRED**. The URL for the target documentation. Value MUST be in the format of a URL.                                                               |

This object MAY be extended with [Specification Extensions](#specification-extensions).

## Server Object

An object representing a Server. It applies only to [transports](#protocol-object) that reach a server by URL.

| Field Name                                   |                               Type                                | Description                                                                                                                                                                                                                                                                                                                     |
| :------------------------------------------- | :---------------------------------------------------------------: | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| <a name="server-url"></a>url                 |                             `string`                              | **REQUIRED**. A URL to the target host. This URL supports Server Variables and MAY be relative, to indicate that the host location is relative to the location where the document is being served. [Server Variables](#server-variables) are passed into the [Runtime Expression](#runtime-expression) to produce a server URL. |
| <a name="server-name"></a>name               |                             `string`                              | An optional string describing the name of the server. [GitHub Flavored Markdown syntax](https://github.github.com/gfm/) MAY be used for rich text representation.                                                                                                                                                               |
| <a name="server-description"></a>description |                             `string`                              | An optional string describing the host designated by the URL. [GitHub Flavored Markdown syntax](https://github.github.com/gfm/) MAY be used for rich text representation.                                                                                                                                                       |
| <a name="server-summary"></a>summary         |                             `string`                              | A short summary of what the server is.                                                                                                                                                                                                                                                                                          |
| <a name="server-variables"></a>variables     | Map\[`string`, [Server Object Variable](#server-object-variable)] | A map between a variable name and its value. The value is passed into the [Runtime Expression](#runtime-expression) to produce a server URL.                                                                                                                                                                                    |

This object MAY be extended with [Specification Extensions](#specification-extensions).

### Server Object Variable

An object representing a Server Variable for server URL template substitution.

| Field Name                                                   |    Type     | Description                                                                                                                                                                                                                                                                         |
| :----------------------------------------------------------- | :---------: | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="server-object-variable-default"></a>default         |  `string`   | **REQUIRED**. The default value to use for substitution, which SHALL be sent if an alternate value is _not_ supplied. Note this behavior is different than the [Schema Object's](#schema-object) treatment of default values, because in those cases parameter values are optional. |
| <a name="server-object-variable-description"></a>description |  `string`   | An optional description for the server variable. [GitHub Flavored Markdown syntax](https://github.github.com/gfm/) MAY be used for rich text representation.                                                                                                                        |
| <a name="server-object-variable-enum"></a>enum               | \[`string`] | An enumeration of string values to be used if the substitution options are from a limited set.                                                                                                                                                                                      |

## Method Object

Describes the interface for the given method name. The method name is used as the `method` field of the JSON-RPC body.

A method with no `result` is a **notification**. It MUST only be sent as a JSON-RPC
[notification](https://www.jsonrpc.org/specification#notification), & it is never answered. So a notification MUST NOT
list any `errors`, & its [example pairings](#example-pairing-object) MUST NOT have a `result`.

| Field Name                                          |                                                Type                                                 | Description                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| :-------------------------------------------------- | :-------------------------------------------------------------------------------------------------: | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="method-name"></a>name                      |                                              `string`                                               | **REQUIRED**. The canonical name for the method. The name MUST be unique within its list, [`imports` or `exports`](#imports--exports). Names starting with `rpc.` are reserved.                                                                                                                                                                                                                                                                                                                                                                          |
| <a name="method-description"></a>description        |                                              `string`                                               | A verbose explanation of the method behavior. GitHub Flavored Markdown syntax MAY be used for rich text representation.                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| <a name="method-summary"></a>summary                |                                              `string`                                               | A short summary of what the method does.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| <a name="method-servers"></a>servers                |                                 \[[Server Object](#server-object)]                                  | An array of Server Objects, which provide connectivity information to a target server, for [transports](#protocol-object) that reach a server by URL. If the `servers` property is not provided, or is an empty array, the default value would be a [Server Object](#server-object) with a [url](#server-url) value of `localhost`.                                                                                                                                                                                                                      |
| <a name="method-tags"></a>tags                      |                \[[Tag Object](#tag-object) \| [Reference Object](#reference-object)]                | A list of tags for API documentation control. Tags can be used for logical grouping of methods by resources or any other qualifier.                                                                                                                                                                                                                                                                                                                                                                                                                      |
| <a name="method-param-structure"></a>paramStructure |                                              `string`                                               | How the method expects its params: `by-name` (a JSON object, keyed by each param's name), `by-position` (a JSON array, in the order of `params`) or `either`. Defaults to `either`. Only calls that pass params by name carry [`_meta`](#reserved-_meta-param).                                                                                                                                                                                                                                                                                          |
| <a name="method-params"></a>params                  | \[[Content Descriptor Object](#content-descriptor-object) \| [Reference Object](#reference-object)] | **REQUIRED**. A list of parameters that are applicable for this method. The list MUST NOT include duplicated parameters and therefore require [name](#content-descriptor-name) to be unique. The list can use the [Reference Object](#reference-object) to link to parameters that are defined by the [Content Descriptor Object](#content-descriptor-object). All optional params (content descriptor objects with "required": false) MUST be positioned after all required params in the list. No param may be named [`_meta`](#reserved-_meta-param). |
| <a name="method-result"></a>result                  |  [Content Descriptor Object](#content-descriptor-object) \| [Reference Object](#reference-object)   | The description of the result returned by the method. If defined, it MUST be a Content Descriptor or Reference Object. If undefined, the method is a notification, & MUST only be used as a [notification](https://www.jsonrpc.org/specification#notification).                                                                                                                                                                                                                                                                                          |
| <a name="method-errors"></a>errors                  |              \[[Error Object](#error-object) \| [Reference Object](#reference-object)]              | A list of custom application defined errors that MAY be returned. The Errors MUST have unique error codes. A notification MUST NOT list any.                                                                                                                                                                                                                                                                                                                                                                                                             |
| <a name="method-links"></a>links                    |               \[[Link Object](#link-object) \| [Reference Object](#reference-object)]               | A list of possible links from this method call.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| <a name="method-examples"></a>examples              |    \[[Example Pairing Object](#example-pairing-object) \| [Reference Object](#reference-object)]    | Array of [Example Pairing Objects](#example-pairing-object) where each example includes a valid params-to-result [Content Descriptor](#content-descriptor-object) pairing.                                                                                                                                                                                                                                                                                                                                                                               |
| <a name="method-deprecated"></a>deprecated          |                                              `boolean`                                              | Declares this method to be deprecated. Consumers SHOULD refrain from usage of the declared method. Default value is `false`.                                                                                                                                                                                                                                                                                                                                                                                                                             |
| <a name="method-external-docs"></a>externalDocs     |                   [External Documentation Object](#external-documentation-object)                   | Additional external documentation.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |

This object MAY be extended with [Specification Extensions](#specification-extensions).

### Tag Object

Adds metadata to a single tag that is used by the [Method Object](#method-object). It is not mandatory to have a Tag
Object per tag defined in the Method Object instances.

| Field Name                                   |                              Type                               | Description                                                                                                                                    |
| :------------------------------------------- | :-------------------------------------------------------------: | :--------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="tag-name"></a>name                  |                            `string`                             | **REQUIRED**. The name of the tag.                                                                                                             |
| <a name="tag-description"></a>description    |                            `string`                             | A verbose explanation for the tag. [GitHub Flavored Markdown syntax](https://github.github.com/gfm/) MAY be used for rich text representation. |
| <a name="tag-external-docs"></a>externalDocs | [External Documentation Object](#external-documentation-object) | Additional external documentation for this tag.                                                                                                |

This object MAY be extended with [Specification Extensions](#specification-extensions).

### Reference Object

A simple object to allow referencing other components in the document, internally & externally.

The `$ref` string value contains a URI ([RFC3986](https://tools.ietf.org/html/rfc3986)), which identifies the location
of the value being referenced. It resolves against the document, so a reference made only of a fragment, such as
`#/components/errors/NotFound`, refers to a value in the same document. A reference that does not resolve makes the
document invalid.

| Field Name                        |   Type   | Description                         |
| :-------------------------------- | :------: | :---------------------------------- |
| <a name="reference-$ref"></a>$ref | `string` | **REQUIRED**. The reference string. |

### Content Descriptor Object

Content Descriptors are objects that do just as they suggest - describe content. They are reusable ways of describing
either parameters or result. They MUST have a schema.

| Field Name                                               |              Type               | Description                                                                                                                                                                                                                                                        |
| :------------------------------------------------------- | :-----------------------------: | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="content-descriptor-name"></a>name               |            `string`             | **REQUIRED**. Name of the content that is being described. If the content described is a method parameter assignable [`by-name`](#method-param-structure), this field SHALL define the parameter's key (ie name). It MUST NOT be [`_meta`](#reserved-_meta-param). |
| <a name="content-descriptor-description"></a>description |            `string`             | A verbose explanation of the content descriptor behavior. [GitHub Flavored Markdown syntax](https://github.github.com/gfm/) MAY be used for rich text representation.                                                                                              |
| <a name="content-descriptor-summary"></a>summary         |            `string`             | A short summary of the content that is being described.                                                                                                                                                                                                            |
| <a name="content-descriptor-schema"></a>schema           | [Schema Object](#schema-object) | **REQUIRED**. Schema that describes the content.                                                                                                                                                                                                                   |
| <a name="content-descriptor-required"></a>required       |            `boolean`            | Determines if the content is a required field. Default value is `false`.                                                                                                                                                                                           |
| <a name="content-descriptor-deprecated"></a>deprecated   |            `boolean`            | Specifies that the content is deprecated and SHOULD be transitioned out of usage. Default value is `false`.                                                                                                                                                        |

This object MAY be extended with [Specification Extensions](#specification-extensions).

### Error Object

Defines an application level error.

| Field Name                          |   Type    | Description                                                                                                                                                                                                                                                            |
| :---------------------------------- | :-------: | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="error-code"></a>code       | `integer` | **REQUIRED**. A Number that indicates the error type that occurred. This MUST be an integer. The error codes from and including -32768 to -32000 are reserved for pre-defined errors. These pre-defined errors SHOULD be assumed to be returned from any JSON-RPC api. |
| <a name="error-message"></a>message | `string`  | **REQUIRED**. A String providing a short description of the error. The message SHOULD be limited to a concise single sentence.                                                                                                                                         |
| <a name="error-data"></a>data       |    Any    | A Primitive or Structured value that contains additional information about the error. This may be omitted. The value of this member is defined by the Server (e.g. detailed error information, nested errors etc.).                                                    |

### Link Object

An object representing a Link: a possible design-time link from a method's result to another method.

| Field Name                                 |              Type               | Description                                                                                                                                                                                                                                                 |
| :----------------------------------------- | :-----------------------------: | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="link-name"></a>name               |            `string`             | Canonical name of the link.                                                                                                                                                                                                                                 |
| <a name="link-summary"></a>summary         |            `string`             | Short description for the link.                                                                                                                                                                                                                             |
| <a name="link-method"></a>method           |            `string`             | The name of an existing, resolvable OpenRPC method, as defined with a unique `method`. This field MUST resolve to a unique [Method Object](#method-object). As opposed to Open Api, Relative `method` values ARE NOT permitted.                             |
| <a name="link-description"></a>description |            `string`             | A description of the link. [GitHub Flavored Markdown syntax](https://github.github.com/gfm/) MAY be used for rich text representation.                                                                                                                      |
| <a name="link-params"></a>params           |               Any               | A map representing parameters to pass to a method as specified with `method`. The key is the parameter name to be used, whereas the value can be a constant or a [runtime expression](#runtime-expression) to be evaluated and passed to the linked method. |
| <a name="link-server"></a>server           | [Server Object](#server-object) | A server object to be used by the target method.                                                                                                                                                                                                            |

This object MAY be extended with [Specification Extensions](#specification-extensions).

### Example Pairing Object

The Example Pairing object consists of a set of example params and result. The result is what you can expect from the
JSON-RPC service given the exact params.

Each example param's `name` MUST be the name of one of the method's [params](#method-params). An example pairing of a
notification MUST NOT have a `result`.

| Field Name                                            |                                     Type                                      | Description                                                                                                                                                           |
| :---------------------------------------------------- | :---------------------------------------------------------------------------: | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="example-pairing-name"></a>name               |                                   `string`                                    | **REQUIRED**. Name for the example pairing.                                                                                                                           |
| <a name="example-pairing-description"></a>description |                                   `string`                                    | A verbose explanation of the example pairing.                                                                                                                         |
| <a name="example-pairing-params"></a>params           | \[[Example Object](#example-object) \| [Reference Object](#reference-object)] | **REQUIRED**. Example parameters, each named after one of the method's [params](#method-params).                                                                      |
| <a name="example-pairing-result"></a>result           |  [Example Object](#example-object) \| [Reference Object](#reference-object)   | Example result. When not provided, the example pairing represents usage of the method as a notification. It MUST NOT be provided for a method that is a notification. |

#### Example Object

The Example object is an object that defines an example that is intended to match the `schema` of a given
[Content Descriptor](#content-descriptor-object).

| Field Name                                    |   Type   | Description                                                                                                                                                                                                                                                      |
| :-------------------------------------------- | :------: | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| <a name="example-summary"></a>summary         | `string` | Short description for the example.                                                                                                                                                                                                                               |
| <a name="example-value"></a>value             |   Any    | **REQUIRED**. Embedded literal example. The `value` field and `externalValue` field are mutually exclusive. To represent examples of media types that cannot naturally represented in JSON, use a string value to contain the example, escaping where necessary. |
| <a name="example-description"></a>description | `string` | A verbose explanation of the example. [GitHub Flavored Markdown syntax](https://github.github.com/gfm/) MAY be used for rich text representation.                                                                                                                |
| <a name="example-name"></a>name               | `string` | **REQUIRED**. Canonical name of the example.                                                                                                                                                                                                                     |

This object MAY be extended with [Specification Extensions](#specification-extensions).

## Components

Holds a set of reusable objects for different aspects of the document. All objects defined within the components object
will have no effect on the interface unless they are explicitly referenced from properties outside the components
object.

Every key of every map below MUST be one or more ASCII letters, digits, `.`, `_` or `-`, ie: it MUST match the regular
expression `^[A-Za-z0-9._-]+$`, eg: `Dependency.v1_2-beta`.

| Field Name                                                      |                                  Type                                   | Description                                                                          |
| :-------------------------------------------------------------- | :---------------------------------------------------------------------: | :----------------------------------------------------------------------------------- |
| <a name="components-schemas"></a>schemas                        |             Map\[`string`, [Schema Object](#schema-object)]             | An object to hold reusable [Schema Objects](#schema-object).                         |
| <a name="components-links"></a>links                            |               Map\[`string`, [Link Object](#link-object)]               | An object to hold reusable [Link Objects](#link-object).                             |
| <a name="components-errors"></a>errors                          |              Map\[`string`, [Error Object](#error-object)]              | An object to hold reusable [Error Objects](#error-object).                           |
| <a name="components-examples"></a>examples                      |            Map\[`string`, [Example Object](#example-object)]            | An object to hold reusable [Example Objects](#example-object).                       |
| <a name="components-example-pairings"></a>examplePairings       |    Map\[`string`, [Example Pairing Object](#example-pairing-object)]    | An object to hold reusable [Example Pairing Objects](#example-pairing-object).       |
| <a name="components-content-descriptors"></a>contentDescriptors | Map\[`string`, [Content Descriptor Object](#content-descriptor-object)] | An object to hold reusable [Content Descriptor Objects](#content-descriptor-object). |
| <a name="components-tags"></a>tags                              |                Map\[`string`, [Tag Object](#tag-object)]                | An object to hold reusable [Tag Objects](#tag-object).                               |

# Changes from OpenRPC 1.4.1

This specification is **additive**: every change either adds something to OpenRPC 1.4.1 or narrows down one of its
rules, & nothing is removed. Every field & object OpenRPC 1.4.1 defines is still allowed, with its meaning, unless a
change below says otherwise. So a document can be compared with, & this specification proposed back to, OpenRPC 1.4.1.

- **Version marker**: documents declare `openrpc: "2.0.0-rc1"`, & no other value. See [Versions](#versions).
- **YAML**: documents may be written in YAML 1.2, which is preferred, as well as JSON. A YAML document must represent a
  JSON value. Documents are recommended to be named `openrpc.yaml` or `<name>.openrpc.yaml`. See [Format](#format).
- **JSON Schema 2020-12**: Schema Objects are JSON Schema draft 2020-12 instead of draft-07, & any `$schema` they
  declare must be the draft 2020-12 URI. `$ref`s in them resolve against the document. The meta-schema is draft 2020-12
  too. See [Schema Object](#schema-object) & [Meta JSON Schema](#meta-json-schema).
- **Protocol**: an optional `protocol` object declares the `transport` (`stdio` or `http`), `framing` (`content-length`,
  with `stdio` only) & `serialization` (`json`) a component speaks, & this specification defines each on the wire.
  Without it, a document's protocol is unspecified, as in OpenRPC 1.4.1. `servers` keeps its meaning: it is required
  with `http`, ignored with `stdio` & allowed without `protocol`. An `http` document imports nothing. See
  [Protocol Object](#protocol-object).
- **Imports & exports**: `imports` & `exports` are added, & `methods` is kept as an alias of `exports`. A document has
  either `exports` or `methods`, never both, & `imports` is optional. A method's name is unique within its list rather
  than within `methods`, so the same name may be both imported & exported. See [Imports & Exports](#imports--exports).
- **Reserved `rpc.` prefix**: no method may start with `rpc.`, except an exported `rpc.discover`. OpenRPC 1.4.1 said the
  prefix is reserved but allowed any such method. See [Imports & Exports](#imports--exports).
- **Service discovery**: `rpc.discover` is an export, takes no params, has a result & returns the component's own
  document. See [Service Discovery Method](#service-discovery-method).
- **Notifications**: a method with no `result` lists no `errors`, & its example pairings have no `result`. See
  [Method Object](#method-object).
- **Reserved `_meta` param**: `_meta` is reserved in every method's params, for protocol metadata such as W3C trace
  context, carried by calls that pass params by name. No Content Descriptor may be named `_meta`. `paramStructure` keeps
  all three of its values. See [Reserved `_meta` Param](#reserved-_meta-param).
- **Example params**: each example param is named after one of the method's params. See
  [Example Pairing Object](#example-pairing-object).
- **Component keys**: keys in `components` must match `^[A-Za-z0-9._-]+$`. OpenRPC 1.4.1's meta-schema used the
  unanchored pattern `[0-z]+`, which matched nearly any key. See [Components](#components).
- **Objects are objects**: the Info Object & Link Object must be JSON objects, & a Link Object's `name` must be a
  string. OpenRPC 1.4.1's meta-schema didn't say so. See [Info Object](#info-object) & [Link Object](#link-object).
- **Editorial**: the prose is rewritten for an interface between a component & its peer, typos are fixed, & a dangling
  reference to a missing table of runtime expression examples is removed. The [Link Object's](#link-object) `server` is
  documented as a [Server Object](#server-object), rather than repeating the Server Object's fields. None of this
  changes a rule.

# Rules the Meta-Schema Doesn't Check

The [meta-schema](#meta-json-schema) can't check the rules below, as they need references resolved, entries compared
with each other or more than a parsed JSON value. A document that passes the meta-schema but breaks one of them is still
invalid, so tools MUST check them too.

- **References resolve**: every [Reference Object's](#reference-object) `$ref` & every `$ref` in a
  [Schema Object](#schema-object) must resolve. A [Link Object's](#link-object) `method` must resolve to a method.
- **YAML maps onto JSON**: a YAML document's keys must be strings & its values JSON values. The meta-schema only sees
  the parsed value, so this is checked by the parser. See [Format](#format).
- **Unique keys**: [patterned fields](#patterned-field) must have unique keys within their object. A parsed JSON value
  has already lost any duplicates, so this is checked by the parser. See [Format](#format).
- **Unique names & codes**: a method's name is unique within `imports`, & within `exports` (or `methods`). A method's
  params have unique names, & its errors unique codes. See [Imports & Exports](#imports--exports) &
  [Method Object](#method-object).
- **Param order**: a method's optional params come after its required ones. See [Method Object](#method-object).
- **Example param names**: each example param is named after one of the method's params. See
  [Example Pairing Object](#example-pairing-object).
- **Referenced objects**: the meta-schema checks the objects written inline & in `components`. An object a Reference
  Object points at elsewhere, eg: in another document, must follow the same rules once resolved, eg: a method's `rpc.`
  name, `rpc.discover`'s shape & a notification having no errors, or a Content Descriptor not being named `_meta`. A
  notification's example pairings must have no `result` even when given by reference, eg: to `components`, where the
  meta-schema can't tell which method uses them. See [Method Object](#method-object).
- **Formats**: fields that MUST be a URL or an email address aren't checked to be one, as draft 2020-12 validators don't
  assert `format` by default.
