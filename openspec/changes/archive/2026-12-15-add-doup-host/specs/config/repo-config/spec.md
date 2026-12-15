# Spec Delta

## MODIFIED Requirements

### Requirement: Plugin config

A plugin's `with` SHALL be an object of scalar values, strings, numbers & booleans, handed to the plugin as is. Every
key SHALL be snake_case (`[a-z][a-z0-9_]*`). A value that is null, an object or an array SHALL be rejected, & a setting
without a value is left out. The plugin, not doup, validates the values.

#### Scenario: Scalar plugin config

- **WHEN** a plugin has `with: { repository: acme/app, retries: 3, draft: true }`
- **THEN** the config is valid & the plugin's `with` holds those three values unchanged

#### Scenario: Nested plugin config

- **WHEN** a plugin has `with: { registries: [{ url: https://x }] }`
- **THEN** loading fails with a schema error at `/platform/with/registries` (or the ecosystem's own pointer)

#### Scenario: Null value

- **WHEN** a plugin has `with: { token: null }`
- **THEN** loading fails with a schema error at the value

#### Scenario: Key not snake_case

- **WHEN** a plugin has `with: { gitHubToken: a }`
- **THEN** loading fails with a schema error at the key

### Requirement: Shared plugin config

A top-level `with`, an object of scalar values like a plugin's, SHALL be shared by every plugin. In the merged view, it
is merged into the `with` of the platform & of each ecosystem, & a plugin's own key SHALL replace the shared key.

#### Scenario: Shared key applied

- **GIVEN** top-level `with: { github_token: a }` & a plugin with no `with`
- **WHEN** the config is loaded
- **THEN** that plugin's merged `with` is `{ github_token: a }`

#### Scenario: Shallow merge

- **GIVEN** top-level `with: { retries: 1, draft: true }` & a plugin with `with: { retries: 3 }`
- **WHEN** the config is loaded
- **THEN** that plugin's merged `with` is `{ retries: 3, draft: true }`
