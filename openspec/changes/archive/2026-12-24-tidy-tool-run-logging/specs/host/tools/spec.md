# Spec Delta

## ADDED Requirements

### Requirement: A tool's reported start names its working dir

When the host reports a tool starting to its container's starter, it SHALL include the dir the tool runs in, inside its
container: the working dir the request gives, or `/workspace` when it gives none. The dir SHALL be masked like
everything else reported.

#### Scenario: Working dir

- **GIVEN** a container started with a listener for its tools
- **WHEN** its plugin runs a tool with the working dir `/workspace/lib`, & then one without a working dir
- **THEN** the listener gets the first tool's start with the dir `/workspace/lib`, & the second's with `/workspace`

#### Scenario: Secret in working dir

- **GIVEN** a direct plugin configured with a real secret, & a container of it started with a listener
- **WHEN** it runs a tool whose working dir holds the secret
- **THEN** the listener gets the tool's start with the secret masked in its dir, & the tool runs in the dir as given
