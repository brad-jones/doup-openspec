# Spec Delta

## MODIFIED Requirements

### Requirement: Each plugin role is described by a document

Each plugin role, ecosystem, platform & notes, SHALL be described by an extended OpenRPC document that ships with doup.
Its exports SHALL be the methods a plugin of that role implements, & its imports the host methods such a plugin may
call. Every method SHALL pass its params by name.

#### Scenario: Discover

- **GIVEN** a plugin built on its role's generated bindings
- **WHEN** the host calls `rpc.discover`
- **THEN** the plugin answers with its role's document

#### Scenario: Params by name

- **WHEN** any method of any of the three documents is read
- **THEN** its params are passed by name

#### Scenario: Notes role

- **GIVEN** a notes plugin built on the notes role's generated bindings
- **WHEN** the host calls `rpc.discover`
- **THEN** the plugin answers with the notes document, which exports `fetchReleaseNotes` & imports `host.version` &
  `host.log`
