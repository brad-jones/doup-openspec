---
status: accepted
date: 2026-12-15
decision-makers: Brad Jones
tags:
  - plugins
  - go
  - architecture
---

# Discover Go modules natively and apply with the Go toolchain

## Context and Problem Statement

Dependabot can use `go mod edit` and `go list` while deciding what to update. doup's official plugins ship in `scratch`
([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)), with read-only discovery and tools available only
during an update ([ADR-0025](0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)). How can the Go
plugin select releases without also taking on responsibility for dependency resolution?

## Considered Options

- Invoke the Go command in every phase.
- Implement discovery, version selection and the entire module resolver in the plugin.
- Use Go libraries and published metadata for reads, and the Go command for changes to the dependency graph.

## Decision Outcome

Use `golang.org/x/mod` (`modfile`, `module`, `semver`) for manifests, module paths & versions, and `go/version` for
language and toolchain versions. Read the [module proxy protocol](https://go.dev/ref/mod#goproxy-protocol) and the
[Go release feed](https://go.dev/dl/?mode=json&include=all) directly through the plugin's normal network session. Use
the real Go toolchain via `host.run` for resolution, tidying, checksums & vendoring during application.

Running the Go command for reads would require changing the isolation model or bundling a toolchain and handling its
writes in discovery. Reimplementing minimal version selection, package loading, checksums & vendoring would duplicate
the toolchain and risk producing changes Go rejects. The split keeps read-only calls independent of any installed
compiler and leaves the resulting graph to Go.

### Consequences

- Lookups must account for proxy path escaping, retractions & Go minimums themselves. They cannot guarantee that
  transitive resolution will succeed; application must check the result before reporting success.
- A module source must serve proxy metadata. A direct-only VCS checkout is not a substitute for it.

### Confirmation

`add-doup-ecosystem-go` exercises the image with a read-only checkout and controlled metadata, then applies in a fresh
worktree and verifies independent module & workspace results with Go, including on a copy of doup's own workspace.

## More Information

Accepted once `add-doup-ecosystem-go` was implemented and verified with these libraries and data sources.
