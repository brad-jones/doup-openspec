# Tasks

## 1. Plugin boundary and settings

- [x] 1.1 Create `projects/doup_ecosystem_go/cmd` & the separate `tests` module (design D1), register both in `go.work`,
      use local replacements for doup dependencies & run `pixi run -- task tidy` as imports change. Check both modules
      appear in `go work edit -json` and resolve independently with `GOWORK=off`.
- [x] 1.2 Implement [config](specs/ecosystem-go/config/spec.md), typed errors & redaction. Test public defaults,
      alternate source normalisation, invalid settings together, unknown shared keys and absence of token values.
- [x] 1.3 Wire SDK serving, host logging, fallback CA roots and the four export handlers. Add a subprocess harness using
      the generated peer; verify discovery of the interface, `InvalidConfig` on every export without side effects, clean
      stdout and shutdown on EOF. Document `use: go`, settings, examples & failure behavior in the project README.

## 2. Offline discovery

- [x] 2.1 Parse module & workspace manifests and build the membership and reverse dependency index (D2). Exercise real
      file traversal in `tests` with standalone, nested and shared members, ignored directories, symlinks, missing
      members and invalid files; check exact error kinds & relative paths.
- [x] 2.2 Implement [discovery](specs/ecosystem-go/discovery/spec.md) grouping. Unit test direct/indirect mixtures,
      longest tool provider, workspace overrides, version-specific replacements, fork identities, local placeholders &
      null lock fields despite populated checksum files.
- [x] 2.3 Include `go` and `toolchain` separately. Test declared vs canonical spelling, numeric ordering, missing
      directives and `default`. Assert stable repeated offline RPC results, no tools, no writes & `[]` for an empty
      repo. Document the discovery boundaries and occurrence examples.

## 3. Version lookup

- [x] 3.1 Implement the source client per D3 and
      [ADR-0027](../../../docs/decisions/0027-discover-go-modules-natively-and-apply-with-the-go-toolchain.md). Test
      escaped uppercase paths, alternate base paths, no source fallback, bounded concurrent calls, cancellation,
      `@v/list`, untagged `@latest`, missing paths, failed requests & malformed metadata with controlled responses.
- [x] 3.2 Select eligible module versions per [versions](specs/ecosystem-go/versions/spec.md). Test retraction ranges
      including self-retraction, exclusions, prereleases vs pseudo-versions, incompatible tags, redirects by
      replacement, mixed minimums, no downgrade & the newest compatible fallback with an incompatible higher Go
      requirement.
- [x] 3.3 Probe and validate major paths. Verify exact RPC outputs for two choices, major-only, lagging occurrence & no
      update, plus missing successors, unrelated declarations, existing higher destination versions, `gopkg.in` and
      replacement targets limited to their current path.
- [x] 3.4 Implement official stable Go & toolchain lookup. Test patch, minor, release candidate, mixed and current
      inputs using a fixture feed. Document eligibility, the meaning of `next` & `latest`, and the separate Go upgrade.

## 4. Release history

- [x] 4.1 Build the ordered `(current, target]` interval and official Go history readers per
      [release notes](specs/ecosystem-go/release-notes/spec.md). Test exact versions, links & isolated bodies across a
      major migration, duplicated tags, an unlisted pseudo-version target, Go minor notes and patch history.
- [x] 4.2 Resolve source repositories and module tag prefixes. Implement GitHub release & changelog lookup per D6. Test
      against a fake API with vanity paths, nested modules, competing tags, module vs root changelogs, pagination, an
      enterprise base path & token confinement including redirects.
- [x] 4.3 Verify the RPC returns `No release notes published` plus a version link for missing publications, but typed
      errors for rate limits, outages & malformed responses. Document source order and missing-note behavior.

## 5. Applying targeted updates

- [x] 5.1 Re-index a fresh worktree and validate all supplied occurrences and the requested target before editing (D4).
      Test stale versions, missing or extra declarations, invalid registry, path escapes, newly retracted versions &
      downgrades with no writes or tool calls.
- [x] 5.2 Implement same-path, fork, coordinated minimum and independent toolchain edits. Verify exact fixture diffs,
      including preserved replacement left sides, comments, missing directives, `default`, removed lower or equal
      preferences and preserved higher ones. Test all 20 minimums in a fixed copy of doup's 19-module layout without
      relying on the live module count.
- [x] 5.3 Implement tool requests via `host.run` per D5. Verify image choice & override, absolute working dirs, argv,
      cache paths, compiler sufficiency, explicit workspace mode, proxy settings & no forwarded GitHub token. Exercise
      non-zero exits, failed starts and cancellation, checking diagnostic kinds and context.
- [x] 5.4 Maintain the affected closure and verify independent tidiness. Test real Go resolution with a controlled
      module source and local replacement chain, shared dependant & cycle. Verify required `go.sum` changes and
      unchanged unrelated versions, with no blanket upgrades or workspace sync.
- [x] 5.5 Validate affected workspaces and refresh `go.work.sum` as needed. Test workspace-only relationships without
      remote substitution, plus existing module and workspace vendor trees and the absence of new vendoring.
- [x] 5.6 Verify final versions, graph, Go floors and file scope before success. Test a lost target, implicit Go bump,
      unrelated change and second-module failure. Document [updates](specs/ecosystem-go/updates/spec.md), tool/network
      requirements, vendoring & failure handling.

## 6. Major path migrations

- [x] 6.1 Implement ownership-aware import and tool path edits per D4 &
      [ADR-0028](../../../docs/decisions/0028-rewrite-go-imports-for-major-module-upgrades.md). Compare exact source
      diffs for aliases, tests, build constraints, comments, string literals, longer module paths, `/vN`, `.vN` and
      unchanged unsuffixed or `+incompatible` paths.
- [x] 6.2 Integrate migration with graph maintenance. Test a controlled `go-github/v93` to `/v94` migration across
      plugin and nested tests, a shared destination requirement, remaining transitive old major and unchanged local
      forks. Verify selected packages and no duplicated requirements.
- [x] 6.3 Exercise [migration boundaries](specs/ecosystem-go/major-upgrades/spec.md) with generated files, ambiguous
      ownership and a missing destination package. Assert no manifest-only success. Document that changed APIs and
      regeneration remain the maintainer's responsibility.

## 7. Packaging and end-to-end checks

- [x] 7.1 Add the scratch Dockerfile and `build:doup_ecosystem_go` & `build:doup_ecosystem_go:image` tasks, depending on
      SDK generation and wired into `build` and the existing Docker integration test path. Document the Linux-only image
      targets, build commands and test prerequisites. Verify both CGO-free Linux binaries and the local image tag.
- [x] 7.2 Run the image through `doup_host` with a read-only clone, then a separate writable worktree per update. Verify
      offline discovery, proxy-mediated reads & actual tool callbacks with controlled inputs. Assert that failures leave
      the clone and other worktrees unchanged. Follow the platform plugin's Docker availability/CI rules.
- [x] 7.3 Exercise a disposable copy of doup's workspace with controlled release metadata, distinguishing fixture
      versions from available real toolchains. Verify coordinated Go, ordinary, major & pseudo-version updates in
      separate runs, preserved local replacements, exact changed paths, independent tidy checks & workspace resolution.
- [x] 7.4 Run `pixi run -- task tidy`, `pixi run -- task lint`, `pixi run -- task build` & `pixi run -- task test` with
      Docker available. Verify `CGO_ENABLED=0 pixi run -- go build ./...` in each touched module and `pixi run --
      openspec validate add-doup-ecosystem-go --strict` all pass.
