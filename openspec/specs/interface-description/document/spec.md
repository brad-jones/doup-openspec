# interface-description/document Specification

## Purpose

Defines what an interface description document is: its formats, version marker, root object, reusable components,
references & data schemas, & how a document is validated. The interfaces between doup's host, its plugins & its proxy
are all described with such documents.

## Requirements

### Requirement: JSON & YAML formats

A document SHALL be written in JSON or YAML 1.2, & YAML SHALL be the preferred format. A YAML document SHALL be valid
only if it represents a JSON value: every mapping key is a string & every value is a string, number, boolean, null,
sequence or mapping. A YAML document & its JSON equivalent SHALL be equally valid.

#### Scenario: YAML & JSON are equivalent

- **GIVEN** a valid JSON document
- **WHEN** the same document is written in YAML
- **THEN** it is valid & describes the same interface

#### Scenario: Non-string key

- **WHEN** a YAML document has an unquoted `true:` mapping key, which YAML 1.2 reads as a boolean
- **THEN** the document is invalid

### Requirement: Version marker

Every document SHALL declare the version of the standard it uses in a required `openrpc` field. For this version of the
standard the value SHALL be exactly `2.0.0-rc1`. Any other value, including any OpenRPC 1.x version, SHALL make the
document invalid.

#### Scenario: Release candidate version

- **WHEN** a document declares `openrpc: "2.0.0-rc1"`
- **THEN** its version marker is valid

#### Scenario: OpenRPC 1.x document

- **WHEN** a document declares `openrpc: "1.4.1"`
- **THEN** the document is invalid

#### Scenario: Missing version

- **WHEN** a document has no `openrpc` field
- **THEN** the document is invalid

### Requirement: Root object

The root object SHALL require `openrpc`, `info` & exactly one of `exports` or `methods`. It SHALL allow `protocol`,
`imports`, `servers`, `externalDocs`, `components`, `$schema` & specification extensions. Any other field SHALL make the
document invalid.

#### Scenario: Minimal document

- **WHEN** a document has only `openrpc`, `info` (with `title` & `version`) & an empty `exports`
- **THEN** the document is valid

#### Scenario: Unknown root field

- **WHEN** a document has a root field named `foo`
- **THEN** the document is invalid

#### Scenario: Editor schema hint

- **WHEN** a document's root `$schema` is the published meta-schema's URI
- **THEN** the document is valid

### Requirement: Nothing is removed from OpenRPC 1.4.1

Every field & object that OpenRPC 1.4.1 defines SHALL remain allowed, with its meaning, except where another requirement
of this standard changes it. A change SHALL only ever add to or narrow down OpenRPC 1.4.1, never remove from it.

#### Scenario: Upstream-shaped document

- **GIVEN** a valid OpenRPC 1.4.1 document with `methods` & `servers`, that breaks none of the rules this standard
  narrows & uses only JSON Schema features draft 2020-12 shares with draft-07
- **WHEN** only its `openrpc` is changed, to `2.0.0-rc1`
- **THEN** the document is valid

#### Scenario: Servers & links

- **WHEN** a document has `servers` at its root & in a method, & a link with a `server`
- **THEN** the document is valid

### Requirement: Objects kept from OpenRPC 1.4.1

The Info, Contact, License, Server, Server Variable, External Documentation, Tag, Error, Link, Example, Example Pairing,
Content Descriptor, Reference & Components objects SHALL keep the fields, required fields & meaning they have in OpenRPC
1.4.1, except where another requirement of this standard changes them.

#### Scenario: Info requires a title

- **WHEN** a document's `info` has a `version` but no `title`
- **THEN** the document is invalid

#### Scenario: Error requires a code & message

- **WHEN** an error in a document has a `message` but no `code`
- **THEN** the document is invalid

### Requirement: Schema Objects use JSON Schema 2020-12

Every Schema Object SHALL be a valid JSON Schema draft 2020-12 schema, & SHALL be interpreted as one. A Schema Object
that declares `$schema` SHALL declare the draft 2020-12 meta-schema URI.

#### Scenario: Draft 2020-12 keyword

- **WHEN** a Schema Object uses `prefixItems`
- **THEN** the schema is valid & is interpreted with draft 2020-12 semantics

#### Scenario: Invalid schema

- **WHEN** a Schema Object is `{ type: 5 }`
- **THEN** the document is invalid

#### Scenario: Other dialect

- **WHEN** a Schema Object declares `$schema: "http://json-schema.org/draft-07/schema#"`
- **THEN** the document is invalid

### Requirement: References resolve against the document

A Reference Object's `$ref`, & a `$ref` inside a Schema Object that has no `$id` of its own, SHALL resolve against the
document itself. So `#/components/schemas/Dependency` SHALL refer to that component of the same document. A reference
that does not resolve SHALL make the document invalid.

#### Scenario: Schema references a component

- **GIVEN** a document with a `Dependency` schema in `components.schemas`
- **WHEN** a method's result schema is `{ $ref: "#/components/schemas/Dependency" }`
- **THEN** the result is described by the `Dependency` component

#### Scenario: Dangling reference

- **WHEN** a method's error is `{ $ref: "#/components/errors/Missing" }` & no such error component exists
- **THEN** the document is invalid

### Requirement: Component keys

Every key of every map in `components` SHALL be one or more ASCII letters, digits, `.`, `_` or `-`.

#### Scenario: Valid key

- **WHEN** a schema component is named `Dependency.v1_2-beta`
- **THEN** the key is valid

#### Scenario: Key with a space

- **WHEN** a schema component is named `My Schema`
- **THEN** the document is invalid

### Requirement: Specification extensions

Fields whose name starts with `x-` SHALL be allowed, with any value, wherever OpenRPC 1.4.1 allows them, & in the
`protocol` object. Tools that do not understand an extension SHALL ignore it.

#### Scenario: Root extension

- **WHEN** a document's root has `x-internal: true`
- **THEN** the document is valid

### Requirement: Published meta-schema

The standard SHALL publish a JSON Schema (draft 2020-12) meta-schema that every valid document passes. It SHALL check
every rule that can be checked without resolving references or comparing entries with each other. The standard SHALL
list every rule it does not check.

#### Scenario: Valid document passes

- **WHEN** a valid document, in JSON or YAML, is validated against the meta-schema
- **THEN** validation passes

#### Scenario: Schema-checkable rule

- **WHEN** a document that breaks a rule the meta-schema checks, eg: an unsupported `framing`, is validated against the
  meta-schema
- **THEN** validation fails & points at the offending location

### Requirement: Rules beyond the meta-schema

A document that passes the meta-schema but breaks one of the rules the standard lists as not checked by it SHALL still
be invalid.

#### Scenario: Duplicate method names pass the meta-schema

- **GIVEN** a document whose `exports` has two methods named `discoverDeps`
- **WHEN** it is validated against the meta-schema
- **THEN** validation passes, but the document is invalid
