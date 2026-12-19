# Spec Delta

## ADDED Requirements

### Requirement: An ecosystem's notes plugins come from its image's labels

A notes plugin of an ecosystem SHALL be the image its ecosystem's image declares under `dev.doup.notes.<name>`, & SHALL
run exactly that image. Asking for a name the image doesn't declare SHALL fail with an "unknown notes plugin" error
naming the ecosystem & the name. A value that isn't an image pinned by digest, nor a local image ID, SHALL fail with an
"invalid notes plugin" error naming the ecosystem & the label, & nothing SHALL be started.

#### Scenario: Declared by digest

- **GIVEN** an ecosystem `go` whose image is labelled `dev.doup.notes.github=ghcr.io/acme/notes-github@sha256:<64 hex>`
- **WHEN** its notes plugin `github` is asked for
- **THEN** its containers run `ghcr.io/acme/notes-github@sha256:<64 hex>`

#### Scenario: Declared by local image ID

- **GIVEN** an ecosystem whose image is labelled `dev.doup.notes.github=sha256:<64 hex>`, an image the runtime has
- **WHEN** its notes plugin `github` is asked for, without the unlocked local images opt-in
- **THEN** its containers run that exact image, & nothing is pulled

#### Scenario: Not declared

- **GIVEN** an ecosystem `go` whose image declares no `gitlab` notes plugin
- **WHEN** its notes plugin `gitlab` is asked for
- **THEN** it fails with an "unknown notes plugin" error naming `go` & `gitlab`

#### Scenario: Not pinned

- **GIVEN** an ecosystem `go` whose image is labelled `dev.doup.notes.github=ghcr.io/acme/notes-github:1.2.3`
- **WHEN** its notes plugin `github` is asked for
- **THEN** it fails with an "invalid notes plugin" error naming `go` & `dev.doup.notes.github`, & nothing is started

### Requirement: A notes plugin is loaded once, when first needed

An ecosystem's notes plugin SHALL be loaded & its container started the first time it is asked for, & later requests
SHALL share that container, or the error that loading or starting it failed with. Loading SHALL NOT stop when the caller
that started it gives up, so the others still get its result. An ecosystem whose notes plugins are never asked for SHALL
start none. Closing the ecosystem SHALL close its notes plugins.

#### Scenario: Shared container

- **WHEN** an ecosystem's notes plugin `github` is asked for twice, concurrently
- **THEN** one container of it is started, & both get it

#### Scenario: Closed with its ecosystem

- **GIVEN** an ecosystem whose notes plugin `github` has a started container
- **WHEN** the ecosystem is closed
- **THEN** the notes container & its sandbox are removed, & asking for `github` again fails with a "closed" error

#### Scenario: Failed load is kept

- **GIVEN** an ecosystem whose notes plugin `github` failed to load because its image couldn't be pulled
- **WHEN** `github` is asked for again
- **THEN** it fails with the same error, without pulling again

#### Scenario: First caller gives up

- **GIVEN** two concurrent requests for the notes plugin `github`, while its image is being pulled
- **WHEN** the first caller's context is cancelled
- **THEN** the first gets its cancellation, & the second still gets the started container

#### Scenario: Never needed

- **GIVEN** an ecosystem whose image declares a notes plugin
- **WHEN** a run never asks for it
- **THEN** no container or sandbox of the notes plugin is created

### Requirement: A notes plugin runs with its ecosystem's config

A notes plugin SHALL be given its ecosystem's config, its `with` with the shared `with` merged in & its secret
references resolved, & its ecosystem's network access, but SHALL run in a sandbox & proxy session of its own. Its name,
in logs & errors, SHALL be `<ecosystem>/<name>`.

#### Scenario: Same config

- **GIVEN** an ecosystem `go` with `with: { github_token: "${secret:github_token}" }` & a notes plugin `github`
- **WHEN** the notes plugin's container is started
- **THEN** it has the env var `GITHUB_TOKEN` resolved as the ecosystem's is, & its name is `go/github`

#### Scenario: Same network

- **GIVEN** an ecosystem with `network: { allow: [api.github.com] }`
- **WHEN** its notes plugin tries to reach `example.com`
- **THEN** it is refused, as the ecosystem would be

### Requirement: A notes container has no workspace

A notes plugin's container SHALL be started without any workspace.

#### Scenario: No workspace

- **GIVEN** a started notes container
- **WHEN** the plugin lists `/workspace`
- **THEN** it doesn't exist
