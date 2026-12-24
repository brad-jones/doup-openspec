# bindings/types Specification

## Purpose

Defines how the schemas in a document become native types in generated bindings, so each side works with typed values
rather than raw JSON. Also defines what happens to a schema that has no natural native type.

## Requirements

### Requirement: Schema components become named types

Every schema in `components.schemas` SHALL become a named type, named after its component key (see
`bindings/generator`). Every schema that refers to that component SHALL use that type.

#### Scenario: Referenced component

- **GIVEN** a `Dependency` schema component
- **WHEN** a result schema is `{ type: array, items: { $ref: "#/components/schemas/Dependency" } }`
- **THEN** the result's type is a list of the `Dependency` type

### Requirement: Inline schemas are named after where they are used

An inline schema that needs a named type, ie: an object with properties or a string enum, SHALL be named after where it
is used:

- a method's params as a whole: `<Method>Params`;
- a param: `<Method><Param>`;
- a result: `<Method>Result`;
- a property: `<Parent><Property>`;
- an array's items: `<Parent>Item`.

When the same method name is both imported & exported, the import's types SHALL be prefixed `Import` & the export's
`Export`.

#### Scenario: Inline property object

- **WHEN** a `Dependency` component has an inline object property `source`
- **THEN** that property's type is named `DependencySource`

#### Scenario: Same method name both ways

- **WHEN** a document imports & exports a method named `ping`, each with params
- **THEN** their params types are named `ImportPingParams` & `ExportPingParams`

### Requirement: Scalar types

A schema whose `type` is `string`, `integer`, `number` or `boolean` SHALL become the target's matching native type. With
the `go` target these SHALL be `string`, `int64`, `float64` & `bool`.

#### Scenario: Integer param

- **WHEN** Go bindings are generated for a param whose schema is `{ type: integer }`
- **THEN** the param's type is `int64`

### Requirement: Arrays

A schema whose `type` is `array` SHALL become a list of the type of its `items`, or a list of any JSON value when it has
no `items`.

#### Scenario: Array of strings

- **WHEN** Go bindings are generated for `{ type: array, items: { type: string } }`
- **THEN** the type is `[]string`

### Requirement: Objects with properties

An object schema with `properties` SHALL become a record type with one field per property, named after the property &
encoded under the property's name. Members not listed in `properties` SHALL be ignored when decoding, unless
`additionalProperties` is a schema.

#### Scenario: Object component

- **WHEN** Go bindings are generated for a `Dependency` component with properties `name` & `currentVersion`
- **THEN** the `Dependency` type is a struct with fields `Name` & `CurrentVersion`, encoded as `name` & `currentVersion`

### Requirement: Required & optional members

A property listed in its object's `required` SHALL always be encoded. Any other property SHALL be optional. An optional
property without a value SHALL be left out when encoding, & a missing one SHALL decode as "no value", distinct from its
type's zero value.

#### Scenario: Optional member left out

- **GIVEN** an `Occurrence` component whose `lockPath` is optional
- **WHEN** an `Occurrence` without a `lockPath` is encoded
- **THEN** the JSON object has no `lockPath` member

#### Scenario: Optional member decoded

- **WHEN** `{ "manifestPath": "Cargo.toml", "currentVersion": "1.0.0" }` is decoded as an `Occurrence`
- **THEN** its `lockPath` has no value, which is distinguishable from an empty string

### Requirement: Nullable values

A schema whose `type` is a type & `null`, or an `anyOf` or `oneOf` of a schema & `{ type: null }`, SHALL become that
type, able to hold "no value", which SHALL encode as `null`. An optional, nullable property SHALL read both a missing
member & `null` as "no value", & SHALL encode "no value" by leaving the member out.

#### Scenario: Required nullable member

- **WHEN** a required property `registry` with `type: [string, "null"]` has no value & is encoded
- **THEN** the JSON object has `"registry": null`

#### Scenario: Optional nullable member

- **WHEN** `{ "registry": null }` is decoded into a type whose optional `registry` is `[string, "null"]`, & encoded
  again
- **THEN** the encoded object has no `registry` member

### Requirement: Maps

An object schema without `properties` SHALL become a map from strings to the type of its `additionalProperties`. When
`additionalProperties` is absent or `true`, the map's values SHALL be any JSON value.

#### Scenario: Attributes object

- **WHEN** Go bindings are generated for a param whose schema is `{ type: object }`
- **THEN** the param's type is `map[string]any`

### Requirement: String enums

A schema whose `enum` or `const` values are all strings SHALL become a named string type with one named constant per
value.

#### Scenario: Log level

- **WHEN** Go bindings are generated for `host.log`'s param `level`, with `enum: [debug, info, warn, error]`
- **THEN** the param's type is `HostLogLevel`, with the constants `HostLogLevelDebug`, `HostLogLevelInfo`,
  `HostLogLevelWarn` & `HostLogLevelError`

### Requirement: Any JSON value

A schema that allows any JSON value, ie: `true` or `{}`, SHALL become a type that holds any JSON value.

#### Scenario: Empty schema

- **WHEN** Go bindings are generated for a result whose schema is `{}`
- **THEN** the result's type is `any`

### Requirement: Raw JSON fallback

A schema outside the supported subset SHALL become a raw JSON type, which holds the JSON value undecoded, & the
generator SHALL warn about it.

#### Scenario: Union

- **WHEN** Go bindings are generated for a property whose schema is `oneOf: [{ type: string }, { type: integer }]`
- **THEN** its type is `json.RawMessage` & the generator warns, naming the property's JSON pointer

### Requirement: Schemas outside the supported subset

These schemas SHALL be outside the supported subset:

- `oneOf` or `anyOf`, unless they only make a schema nullable or form a tagged union;
- `allOf` with more than one member;
- `if`/`then`/`else`, `not`, `patternProperties`, `dependentSchemas` & `prefixItems`;
- a `type` list other than one type & `null`;
- `properties` together with an `additionalProperties` schema;
- an `enum` mixing JSON types.

#### Scenario: Conditional schema

- **WHEN** Go bindings are generated for a param whose schema uses `if` & `then`
- **THEN** the param's type is `json.RawMessage`

#### Scenario: Nullable through anyOf

- **WHEN** Go bindings are generated for `anyOf: [{ type: string }, { type: "null" }]`
- **THEN** the type is a nullable string, not raw JSON

#### Scenario: Only null

- **WHEN** Go bindings are generated for `{ type: "null" }`
- **THEN** the type is `Null`, not raw JSON, & the generator doesn't warn

#### Scenario: Union without a tag

- **WHEN** Go bindings are generated for a `oneOf` of two objects that share no required `const` property
- **THEN** the type is `json.RawMessage` & the generator warns, naming the schema's JSON pointer

### Requirement: Validation keywords don't change types

Keywords that only constrain values SHALL NOT change the generated types, & the bindings SHALL NOT check values against
them. Examples are `minLength`, `pattern`, `format`, `minimum` & `minItems`.

#### Scenario: Pattern on a string

- **WHEN** Go bindings are generated for `{ type: string, pattern: "^v" }`
- **THEN** the type is `string`, & a value not matching the pattern is encoded & decoded as is

### Requirement: Recursive schemas

A schema that refers to itself, directly or through other schemas, SHALL be supported.

#### Scenario: Tree

- **WHEN** Go bindings are generated for a `Node` component whose `children` property is an array of `Node`
- **THEN** the bindings build, & a nested tree encodes & decodes intact

### Requirement: Descriptions become documentation

A schema's, param's or method's `summary` & `description` SHALL become the documentation of its generated type, field or
function. Anything marked `deprecated` SHALL be marked deprecated in the target's convention.

#### Scenario: Deprecated param

- **WHEN** Go bindings are generated for a param marked `deprecated: true`
- **THEN** its field's doc comment has a `Deprecated:` paragraph

### Requirement: Values survive a round trip

A JSON value that is valid against a supported schema SHALL decode into its generated type & encode back to an equal
JSON value. The only exception SHALL be an optional, nullable member that is `null`, which is encoded as absent.

#### Scenario: Example result round trip

- **WHEN** the example result of `discoverDeps` in the standard's plugin example is decoded as its generated type &
  encoded again
- **THEN** the JSON is equal to the example, apart from the optional `registry: null`, which is left out

### Requirement: Tagged unions

A `oneOf` or `anyOf` of two or more object schemas, each declaring the same required property (the tag) as a single
string `const` (or one-value `enum`) that differs between them, SHALL become a union type holding exactly one of its
variants. Each variant SHALL be named after its tag value.

#### Scenario: OIDC credential

- **WHEN** Go bindings are generated for an `OIDCCredential` component that is a `oneOf` of objects whose required
  `provider` is `const: azure`, `const: aws` & so on
- **THEN** `OIDCCredential` is a struct with one optional field per variant, `Azure`, `Aws` & so on, & no other fields

#### Scenario: Variants by reference

- **WHEN** a tagged union's members are `$ref`s to the `ValueSecret` & `OIDCSecret` components
- **THEN** the variants' types are `ValueSecret` & `OIDCSecret`

### Requirement: The tag is implied by the variant

A variant's type SHALL have no member for the tag. Encoding a variant SHALL always write its tag value, & decoding SHALL
choose the variant by the tag. A value whose tag is missing or matches no variant SHALL fail to decode.

#### Scenario: Encoding a variant

- **WHEN** an `OIDCCredential` holding its `Azure` variant with `tenantId: t` is encoded
- **THEN** the JSON is `{"provider":"azure","tenantId":"t", ...}`

#### Scenario: Unknown tag

- **WHEN** `{"provider":"okta"}` is decoded as an `OIDCCredential`
- **THEN** decoding fails, naming the tag & its value

### Requirement: A union holds exactly one variant

Encoding a union value that holds no variant, or more than one, SHALL fail.

#### Scenario: Two variants

- **WHEN** an `OIDCCredential` holding both its `Azure` & `Aws` variants is encoded
- **THEN** encoding fails

### Requirement: Nullable tagged unions

A tagged union whose `oneOf` or `anyOf` also has a `{ type: null }` member SHALL become a nullable union, holding "no
value" for `null`.

#### Scenario: Null credential

- **WHEN** a property whose schema is a nullable tagged union is decoded from `null`
- **THEN** the property has no value

### Requirement: Tagged unions are named like inline objects

An inline tagged union SHALL be named after where it is used, like an inline object with properties. An inline variant
of a tagged union SHALL be named `<Union><Tag value>`.

#### Scenario: Inline union property

- **WHEN** a `Secret` component has an inline tagged union property `source`
- **THEN** that property's type is named `SecretSource`

#### Scenario: Inline variant

- **WHEN** an `OIDCCredential` tagged union has an inline member whose `provider` is `const: gcp`
- **THEN** that variant's type is named `OIDCCredentialGcp`

### Requirement: Null-only schemas

A schema that only allows `null`, ie: `type: "null"`, `const: null` or `enum: [null]`, SHALL become a type that always
encodes as `null` & only decodes from `null`. With the `go` target it SHALL be the bindings' own `Null` type, declared
only when used. An optional member of that type SHALL behave like any other optional, nullable member: both a missing
member & `null` decode as "no value", which is left out when encoding.

#### Scenario: Null property

- **WHEN** a required property whose schema is `{ type: "null" }` is encoded
- **THEN** the JSON object has the property as `null`

#### Scenario: Not null

- **WHEN** `1` is decoded as a property whose schema is `{ const: null }`
- **THEN** decoding fails

### Requirement: TypeScript scalars, lists & maps

With the `typescript` target, `string` & `boolean` SHALL become `string` & `boolean`, `integer` & `number` SHALL both
become `number`, a list SHALL become an array of its items' type, a map SHALL become a `Record` from `string` to its
values' type, a string enum SHALL become a union of its string literals, any JSON value & the raw JSON fallback SHALL
become `unknown`, & a null-only schema SHALL become `null`.

#### Scenario: Integer param

- **WHEN** TypeScript bindings are generated for a param whose schema is `{ type: integer }`
- **THEN** the param's type is `number`

#### Scenario: Enum

- **WHEN** TypeScript bindings are generated for `host.log`'s param `level`, with `enum: [debug, info, warn, error]`
- **THEN** its type is `"debug" | "info" | "warn" | "error"`, named after where it is used

### Requirement: TypeScript records

With the `typescript` target, a record SHALL become an interface whose members keep their names from the document. A
required member SHALL be required, & an optional one SHALL be optional (`?`). A nullable type SHALL add `| null`. An
optional member that is missing or `null` SHALL decode as missing, which encodes by leaving the member out.

#### Scenario: Optional member decoded

- **WHEN** `{ "manifestPath": "Cargo.toml", "currentVersion": "1.0.0" }` is decoded as an `Occurrence` whose `lockPath`
  is optional
- **THEN** its `lockPath` is `undefined`, distinct from an empty string

#### Scenario: Required nullable member

- **WHEN** TypeScript bindings are generated for a required property `registry` with `type: [string, "null"]`
- **THEN** the member is `registry: string | null`

### Requirement: TypeScript tagged unions

With the `typescript` target, a tagged union SHALL become a union, one alternative per variant, each the variant's
record joined with an object holding only the tag & its value, so a variant's record has no tag member while every value
of the union holds one.

#### Scenario: OIDC credential

- **WHEN** TypeScript bindings are generated for an `OIDCCredential` that is a `oneOf` of objects whose required
  `provider` is `const: azure`, `const: aws` & so on
- **THEN** `OIDCCredential` is `({ provider: "azure" } & OIDCCredentialAzure) | ({ provider: "aws" } &
  OIDCCredentialAws) | ...`, & `OIDCCredentialAzure` has no `provider` member

### Requirement: TypeScript bindings check values at run time

TypeScript types are erased at run time, so the `typescript` target's bindings SHALL check every value against its type
as it is decoded & as it is encoded: a member's presence & type, an integer being whole, an enum's values & a union's
tag. A value that doesn't match SHALL fail to decode or encode, naming the path to the offending value.

#### Scenario: Wrong member type

- **WHEN** `{ "name": 1 }` is decoded as a record whose required `name` is a string
- **THEN** decoding fails, naming `name` & saying it isn't a string

#### Scenario: Not whole

- **WHEN** `1.5` is decoded as an integer
- **THEN** decoding fails, saying it isn't an integer

#### Scenario: Unknown tag

- **WHEN** `{"provider":"okta"}` is decoded as an `OIDCCredential`
- **THEN** decoding fails, naming the tag & its value

#### Scenario: Encoding an invalid value

- **WHEN** a handler's result is encoded as a record but lacks one of its required members
- **THEN** encoding fails, naming that member
