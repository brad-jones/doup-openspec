## ADDED Requirements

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
