# ecosystem-go/config Specification

## Purpose

Defines how a repo selects the Go plugin's module source & tool image, & how the GitHub settings it is given reach the
notes plugin instead.

## Requirements

### Requirement: Module source

The plugin SHALL use `https://proxy.golang.org` by default. `goproxy` SHALL select a single absolute HTTP or HTTPS base
URL without credentials, query or fragment for both lookup & update. Neither phase SHALL fall back to another source or
direct version control access.

#### Scenario: Alternate source

- **WHEN** `goproxy` is `https://modules.example/go/`
- **THEN** the plugin looks up and downloads modules under `https://modules.example/go` and never retries a missing
  module on the public proxy

#### Scenario: Public defaults

- **WHEN** the repo specifies only `use: go`
- **THEN** the plugin uses the public module proxy and needs no GitHub credentials

### Requirement: Tool image

Updates SHALL use the official Go image at the target release for Go and toolchain updates, and at the plugin's build Go
release for module updates, raised if necessary to meet the affected project's requirements. `go_image` SHALL override
the image with a valid image reference. An insufficient toolchain SHALL fail the update, not change the project to fit
the image.

#### Scenario: Upgrading beyond the plugin's build version

- **WHEN** applying Go `1.28.1` with a plugin built with Go `1.27.5` and no override
- **THEN** the tool image is `docker.io/library/golang:1.28.1`

#### Scenario: Custom image

- **WHEN** `go_image` is `registry.example/go:custom`
- **THEN** all tools in the update use that image

### Requirement: Optional GitHub settings

The plugin SHALL NOT read or validate `github_api_url`, `github_token` or any other GitHub setting, nor send a request
to GitHub. A repo config SHALL still give them in its `with`, & the plugin's notes plugin, which runs with the same
`with`, reads them.

#### Scenario: Shared GitHub settings

- **WHEN** shared config supplies a GitHub token to the Go plugin
- **THEN** the Go plugin ignores it & sends it nowhere, & the token reaches only the GitHub API, through `notes-github`

### Requirement: Invalid config

The plugin SHALL ignore unknown settings. A malformed source or image SHALL fail every call with `InvalidConfig` naming
the invalid settings without their values, before accessing the workspace, network or tools.

#### Scenario: Multiple invalid settings

- **WHEN** `goproxy` is `direct`, `go_image` is `not an image` & `github_repository` is also set
- **THEN** discovery fails naming `GOPROXY` & `GO_IMAGE` only, without disclosing their values

#### Scenario: Invalid GitHub setting

- **WHEN** `github_token` contains whitespace
- **THEN** the Go plugin's calls are unaffected (the notes plugin validates the setting itself, see
  [`notes-github/config`](../../../../specs/notes-github/config/spec.md))
