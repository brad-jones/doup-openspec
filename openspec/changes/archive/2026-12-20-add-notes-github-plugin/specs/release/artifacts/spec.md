# Spec Delta

## MODIFIED Requirements

### Requirement: Official images

Each release SHALL publish these images under `ghcr.io/brad-jones/doup-openspec`, each for `linux/amd64` & `linux/arm64`
under one tag: `proxy`, `platform-github`, `ecosystem-go` & `notes-github`.

#### Scenario: Pulled on arm64

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/platform-github:0.1.0` is pulled on a `linux/arm64` host
- **THEN** the `linux/arm64` image is pulled

#### Scenario: Notes plugin image

- **GIVEN** release `0.1.0`
- **WHEN** `ghcr.io/brad-jones/doup-openspec/notes-github:0.1.0` &
  `ghcr.io/brad-jones/doup-openspec/notes-github:latest` are pulled
- **THEN** both are the same image, for `linux/amd64` & `linux/arm64`, & it starts & exits successfully when its
  standard input closes
