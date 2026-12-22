# Spec Delta

## MODIFIED Requirements

### Requirement: Official ecosystems are detected from their manifests

doup SHALL know the official ecosystems Go (short name `go`), detected by a `go.mod` or `go.work` file anywhere in the
working tree, & Cargo (short name `cargo`), detected by a `Cargo.toml` file anywhere in the working tree. Only files git
sees SHALL count: tracked or untracked, but never ignored nor under `.git`. Each detected ecosystem SHALL list its
manifests relative to the root, shallowest first, then by path.

#### Scenario: Nested modules

- **GIVEN** a repo with `go.work`, `b/go.mod`, `a/go.mod` & `.gitignore` ignoring `build/`, which holds `build/go.mod`
- **WHEN** it is discovered
- **THEN** Go is detected with the manifests `go.work`, `a/go.mod` & `b/go.mod`

#### Scenario: Rust crates

- **GIVEN** a repo with `Cargo.toml` & `crates/a/Cargo.toml`
- **WHEN** it is discovered
- **THEN** Cargo is detected with the manifests `Cargo.toml` & `crates/a/Cargo.toml`

#### Scenario: No manifests

- **GIVEN** a repo with only `README.md` & `main.c`
- **WHEN** it is discovered
- **THEN** no ecosystem is detected
