# Spec Delta

## MODIFIED Requirements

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
