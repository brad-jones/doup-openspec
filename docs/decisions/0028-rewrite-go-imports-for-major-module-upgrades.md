---
status: accepted
date: 2026-12-15
decision-makers: Brad Jones
tags:
  - plugins
  - go
  - architecture
---

# Rewrite Go imports for major module upgrades

## Context and Problem Statement

Go's [major version suffixes](https://go.dev/ref/mod#major-version-suffixes) make two majors distinct modules. Changing
a requirement from `github.com/google/go-github/v93` to `/v94` alone leaves doup's source importing `/v93`. That can
make maintenance restore the old dependency. The Go plugin needs to offer migrations as well as same-path updates,
without taking ownership of application code changes.

## Considered Options

- Look up only the existing path, as in Dependabot's ordinary Go version lookup.
- Edit manifests only, as Renovate does by default.
- Run an external import migration tool, as Renovate's `gomodUpdateImportPaths` does.
- Use the Go parser in the plugin to edit owned import paths alongside the manifests.

## Decision Outcome

Offer a path-changing major as a separate alternative and migrate matching imports with it. Use `go/parser` & `go/ast`
to locate import literals and changing only their source spans. Use the module graph to distinguish nested modules and
coexisting major paths, and validate the resulting packages with the toolchain
([ADR-0027](0027-discover-go-modules-natively-and-apply-with-the-go-toolchain.md)).

Existing-path lookup misses important releases. Manifest-only edits leave the actual imports behind. In-process parsing
avoids installing another migration executable and lets the plugin enforce file and module boundaries, including tests
and files excluded by the running platform's build constraints.

### Consequences

- This plugin edits source, not just metadata. It must distinguish owned references from generated files, strings, and
  imports belonging to other modules; ambiguous migrations must stop.
- An import migration does not adapt changed APIs. Maintainers still review the result and rely on project CI.

### Confirmation

`add-doup-ecosystem-go` verifies exact file changes in fixtures with parallel majors, nested modules, aliased imports,
build tags, `gopkg.in` suffixes and generated files, and migrates go-github across majors in a copy of doup's workspace.

## More Information

Accepted once `add-doup-ecosystem-go` was implemented and verified with the parser-based approach.
