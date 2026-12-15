# interface-description/loading Specification

## Purpose

Defines how a document is loaded & checked against every rule of the standard, including those the meta-schema can't
check. Also defines what a loaded document offers to the tools built on it, eg: the bindings generator.

## Requirements

### Requirement: Document file formats

A document SHALL be read from a file whose extension is `.json`, `.yaml` or `.yml`, & its format SHALL be chosen by the
extension. A `.json` file SHALL be strict JSON. Any other extension SHALL be rejected.

#### Scenario: YAML document

- **WHEN** a document is loaded from `plugin.openrpc.yaml`
- **THEN** it is parsed as YAML 1.2

#### Scenario: YAML syntax in a JSON file

- **WHEN** a document is loaded from `openrpc.json` & the file contains a `#` comment
- **THEN** loading fails, saying the file is not valid JSON

#### Scenario: Unsupported extension

- **WHEN** a document is loaded from `openrpc.toml`
- **THEN** loading fails with an error that names the file & says the extension is unsupported

### Requirement: Every rule is checked

A document SHALL load only if it breaks none of the standard's rules. That includes the rules the meta-schema checks &
every rule the standard lists as not checked by the meta-schema.

#### Scenario: Valid fixtures load

- **WHEN** each document in the standard's examples & valid fixtures is loaded
- **THEN** each loads without problems

#### Scenario: Meta-schema rule

- **WHEN** a document declaring `framing: newline` is loaded
- **THEN** loading fails with a problem at `/protocol/framing`

#### Scenario: Rule beyond the meta-schema

- **WHEN** a document whose `exports` has two methods named `discoverDeps` is loaded
- **THEN** loading fails with a problem at the second method's name, even though the document passes the meta-schema

### Requirement: Unique keys

A key that appears twice in the same object SHALL make the document fail to load, in JSON & YAML alike.

#### Scenario: Duplicate key in JSON

- **WHEN** a JSON document's `info` object has `title` twice
- **THEN** loading fails with a problem at `/info/title`

#### Scenario: Duplicate key in YAML

- **WHEN** a YAML document's `info` mapping has `title` twice
- **THEN** loading fails with a problem at `/info/title`

### Requirement: Unique param names & error codes

A method's params SHALL have unique names, & its errors unique codes, after references are resolved.

#### Scenario: Duplicate param name

- **WHEN** a method has two params named `path`
- **THEN** loading fails with a problem at the second param

#### Scenario: Duplicate error code through a reference

- **GIVEN** an error component with code `1000`
- **WHEN** a method lists that component by reference & an inline error with code `1000`
- **THEN** loading fails with a problem at the second error

### Requirement: Required params come first

A method's optional params SHALL all come after its required params.

#### Scenario: Optional before required

- **WHEN** a method's first param is optional & its second is required
- **THEN** loading fails with a problem at the second param

### Requirement: Every problem is reported

A document that fails to load SHALL be reported with every problem found, not only the first. Each problem SHALL give
its location as a JSON pointer into the document, & as a line & column in the file. Each problem SHALL also say which
rule it breaks.

#### Scenario: Several problems

- **WHEN** a document has an `info` without a `title` & a method with a param named `_meta`
- **THEN** loading fails & reports both problems, each with its JSON pointer, line & column

### Requirement: References resolve within the document

Every reference SHALL be resolved against the document: Reference Objects, `$ref`s in Schema Objects & a Link Object's
`method`. A reference that does not resolve SHALL make the document fail to load.

#### Scenario: Dangling error reference

- **WHEN** a method's error is `{ $ref: "#/components/errors/Missing" }` & no such error component exists
- **THEN** loading fails with a problem at that reference

#### Scenario: Dangling schema reference

- **WHEN** a result schema's property is `{ $ref: "#/components/schemas/Missing" }` & no such schema exists
- **THEN** loading fails with a problem at that `$ref`

#### Scenario: Link to an unknown method

- **WHEN** a Link Object's `method` names a method the document does not have
- **THEN** loading fails with a problem at the link's `method`

### Requirement: Nothing is fetched

Loading SHALL NOT read any other file or fetch anything over the network. A reference SHALL resolve only to:

- a location in the same document;
- the standard's meta-schema, by its published URI;
- the JSON Schema draft 2020-12 meta-schema.

Any other reference SHALL fail to load as unsupported.

#### Scenario: Reference to the meta-schema

- **WHEN** an exported `rpc.discover`'s result schema is a `$ref` to the meta-schema's published URI
- **THEN** the document loads, without network access

#### Scenario: Reference to another file

- **WHEN** a method's result is `{ $ref: "./shared.openrpc.yaml#/components/contentDescriptors/Version" }`
- **THEN** loading fails with a problem at that reference, saying references outside the document are not supported

### Requirement: Referenced objects follow the rules of what they stand for

An object reached through a reference SHALL follow the rules of the object it stands for in the place it is used. That
includes rules that depend on that place, eg: a notification's example pairings having no `result`.

#### Scenario: Notification with a referenced example

- **GIVEN** an example pairing component with a `result`
- **WHEN** a notification lists it as an example, by reference
- **THEN** loading fails with a problem at that reference

#### Scenario: Unknown example param

- **WHEN** an example pairing of a method that declares no params has a param named `path`
- **THEN** loading fails with a problem at that example param

### Requirement: Normalized view

A loaded document SHALL offer a normalized view of its interface:

- its exports, whether written as `exports` or `methods`, & its imports, empty when absent;
- every reference replaced by what it refers to;
- every default applied, eg: `paramStructure` as `either` & `required` as `false`;
- its protocol, or none when the document has no `protocol`.

#### Scenario: Methods read as exports

- **WHEN** a document listing `discoverDeps` in `methods` is loaded
- **THEN** its normalized view has `discoverDeps` among its exports

#### Scenario: Default param structure

- **WHEN** a method without `paramStructure` is loaded
- **THEN** its normalized view says its params may be passed by name or by position

### Requirement: The document as JSON

A loaded document SHALL be available as a JSON value equal to the document as written, whether it was read from YAML or
JSON. That value is what a component's `rpc.discover` returns.

#### Scenario: YAML document as JSON

- **WHEN** a YAML document is loaded & then taken as JSON
- **THEN** the JSON passes the meta-schema & has the same members & values as the YAML document

### Requirement: Values are checked against a method's schemas

A loaded document SHALL check a JSON value against the schema of a method's result or of one of its params, & report
every problem with the JSON pointer of where it is in the value. A method whose result is declared null SHALL accept
only null. A method without a result SHALL have no result to check.

#### Scenario: Valid result

- **WHEN** `[{ "name": "serde", "registry": null, "occurrences": [], "currentVersion": "1.0.0" }]` is checked against
  `discoverDeps`'s result
- **THEN** no problem is reported

#### Scenario: Missing required member

- **WHEN** `{ "latest": "2.0.0" }` is checked against `lookupVersions`'s result, whose `next` is required
- **THEN** a problem is reported at the value's root, naming `next`

#### Scenario: Value outside an enum

- **WHEN** `{ "level": "fatal", "message": "x" }` is checked against `host.log`'s params, whose `level` is an enum
- **THEN** a problem is reported at `/level`
