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

The plugin SHALL accept `github_api_url` (default `https://api.github.com`, including support for an enterprise API base
path) & optional `github_token` for release notes. It SHALL send the token only to the configured GitHub API, never to
the module source, Go release feed, other origins, tools, logs or error messages.

#### Scenario: Shared GitHub settings

- **WHEN** shared config supplies a GitHub token and the plugin looks up a module and its GitHub release
- **THEN** only the GitHub API request carries the token

### Requirement: Invalid config

The plugin SHALL ignore unknown settings. A malformed source, image or API URL, or an explicitly empty or
whitespace-containing token, SHALL fail every call with `InvalidConfig` naming the invalid settings without their
values, before accessing the workspace, network or tools.

#### Scenario: Multiple invalid settings

- **WHEN** `goproxy` is `direct`, `github_token` contains whitespace & `github_repository` is also set
- **THEN** discovery fails naming `GOPROXY` & `GITHUB_TOKEN` only, without disclosing their values
