# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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
