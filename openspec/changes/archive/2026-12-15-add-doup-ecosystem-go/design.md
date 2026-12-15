# Design

## Context

See [the proposal](proposal.md). The [ecosystem document](../../../projects/doup_plugin/ecosystem.openrpc.yaml) carries
a name, registry, occurrences & current version between calls, not a module graph. The caller can start a fresh
container to apply either returned target. No plugin memory, source checkout metadata or tool cache is guaranteed to
follow it. In doup's own checkout, a module and its nested tests can require the same dependency, and local `replace`
chains make the effects of an update extend beyond the files declaring it.

## Goals / Non-Goals

**Goals:** Keep discovery offline, make selection reproducible from manifests & published metadata, and verify each
result against Go itself. Exercise the existing SDK, worktree isolation, proxy and tool callbacks without adding
Go-specific knowledge to the host.

**Non-goals:** No general dependency solver, source compatibility guarantee, persistent plugin cache, separate
orchestrator or changes to the platform plugin. No direct git fallback, private VCS credential setup or arbitrary
`GOPROXY` chains in this first change.

## Decisions

### D1. An executable using the existing SDK

Follow [ADR-0002](../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md),
[ADR-0024](../../../docs/decisions/0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md) &
[ADR-0025](../../../docs/decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md). Mirror
`doup_platform_github`'s `cmd/`, `tests/`, linux amd64/arm64 builds, scratch image & fallback roots. Use
`ServeEcosystem` and its host logger. There is no caller for a new library. Start with immutable settings and a stored
`InvalidConfig` error rather than exiting on bad config. Unknown shared keys do not belong to this plugin.

Keep the module source separate from doup's network proxy: `goproxy` becomes `GOPROXY` for the Go command; the host
controls outbound HTTP(S) and CA settings for both containers. Normalise the base once, reject userinfo and chains, and
never use secrets as dependency identities. Only the GitHub API client receives the optional token. Use request
contexts, bounded concurrency, revalidation of mutable metadata and typed errors with sanitised causes. Do not forward
all plugin environment variables to tools.

### D2. Reconstruct an index from the checkout

Use [ADR-0027](../../../docs/decisions/0027-discover-go-modules-natively-and-apply-with-the-go-toolchain.md). Read
`modfile.Parse` and `ParseWork` results in two passes: enumerate real manifests under `/workspace`, then link workspace
members, replacement scopes, tool providers and reverse edges to local dependants. Resolve local paths relative to their
declaring file and enforce root containment, including symlinks, before any access. Do not infer membership from the
nearest `go.work`. Keep standalone modules even in a repo with workspaces.

Internally keep the declaration kind, original path/version pair for `replace`, applicable workspaces, exclusions, Go
floors & owned source roots. Apply exact-version and wildcard replacements with Go's workspace precedence. Retain all
contexts for a shared file: if a single edit cannot satisfy them, fail explicitly rather than using the first one.
Distinguish a local member from a remote module sharing its name outside that workspace. Match `tool` paths by longest
component prefix. Include indirect occurrences only after determining the set of direct, tool & versioned replacement
targets across the repo. Sort identities and occurrences for stable responses.

Project that index onto the existing dependency schema, not custom fields or synthetic registry fragments. Keep module
versions including `v`, and compare them using module semantics. Use `go/version` with the `go` prefix internally for
language versions; `1.27` is not `1.27.0`. See [discovery](specs/ecosystem-go/discovery/spec.md). On a fresh call
reconstruct missing context. On application match the supplied dependency to the new projection before editing; never
treat supplied paths as instructions to open arbitrary files.

### D3. Bound version lookup by what can actually be applied

Use the [Go proxy protocol](https://go.dev/ref/mod#goproxy-protocol) with escaped module paths and versions. Resolve
`@v/list`, consulting `@latest` for untagged modules; an empty list is not proof that an untagged dependency is current.
Do not list git refs. Read retraction intervals from the highest published release's `.mod` before filtering
retractions, using the highest prerelease if no stable tag exists. Parse candidate manifests for identity & Go minimum
using dependency-compatible parsing. Account for the implicit Go minimum where a directive is absent. Reject invalid
metadata rather than treating it as an empty list. Distinguish missing speculative paths from failures of the configured
source.

Consider releases newest first per path. Combine exclusions and effective replacement constraints; check the candidate's
declared floor against each affected consumer, including reverse dependants that must resolve it. Keep Go compatibility
as an eligibility rule even for `latest`: that alternative escapes the current module path, not the separate Go upgrade
policy. This differs from letting `go get` raise minimums. A transitive conflict visible only during application fails
that worktree, never substitutes a different target. Recheck eligibility of a supplied target without requiring it still
be the newest if another version has appeared.

Follow
[Renovate's major probing](https://github.com/renovatebot/renovate/blob/main/lib/modules/datasource/go/releases-goproxy.ts):
derive the base and major with `module.SplitPathVersion`, probe successive `/vN` paths starting at 2 or the next major
(`.vN` for `gopkg.in`), stopping at the first absent path. Verify the target module declaration. Don't infer a rename
for `+incompatible` or unverified paths. Limit mixed groups containing a fork target to same-path updates, since a
single version must work for every occurrence.

`next` is required, even for a migration alone. Use `next == currentVersion` and a distinct `latest` in that case, as in
the [Bun reconciler](https://github.com/brad-jones/doup-bun/blob/master/projects/doup-core/src/reconcile.ts). Returning
only `latest` fails the host's schema check. Suppressing a no-op branch belongs to the future update flow. Use the
official release feed's stable entries for the two synthetic dependencies, not the tool image tag list.

### D4. Plan edits before invoking Go

Revalidate the target and determine the complete write set first. Change the selected `require`, `replace` right side,
`go` or `toolchain` declarations using parsed locations, preserving comments and unrelated content. For a minimum
increase, remove explicit versioned preferences at or below the new minimum. Raised to it they would only repeat it, and
`go mod tidy` deletes such a line, so keeping one could never pass the tidiness check. Preserve higher ones and
`default`. Plan directive edits in the form Go itself writes, and fail with `InvalidWorkspace` on any directive the
toolchain still inserts or removes, rather than writing it back. Update **all** minimums before checking workspace
consistency.

For path changes follow [ADR-0028](../../../docs/decisions/0028-rewrite-go-imports-for-major-module-upgrades.md). Map
package references to the longest owning module path, not a string prefix. Scan each affected source tree once, stopping
at nested modules, vendor trees, symlinks and repository metadata. Include tests and all build constraints. Check
generated markers before modifying files. Plan literal edits by byte offset, applying from the end of each file. Also
migrate tool references. Merge an existing destination requirement without downgrading it; never rename a dependency
inside another publisher's code. Check the destination packages exist, including packages referenced only by other
platforms. An old indirect edge can legitimately survive the migration.

### D5. Verify affected graphs rather than synchronising the checkout

Use the reverse closure of local consumers, dependency before dependant, not all workspace members. This follows
[Renovate's dependent tidy](https://github.com/renovatebot/renovate/blob/main/lib/modules/manager/gomod/package-tree.ts)
rather than
[Dependabot's workspace sync](https://github.com/dependabot/dependabot-core/blob/main/go_modules/lib/dependabot/go_modules/file_updater/go_mod_updater.rb):
`go work sync` can raise unrelated requirements. Deduplicate shared dependants and process cycles as a group, verifying
the final state of every member rather than relying on a single topological pass.

- Run Go through `host.run` with argument arrays, absolute working directories, `GOTOOLCHAIN=local`, an explicit
  `GOPROXY`, writable `HOME`, `GOMODCACHE` & `GOCACHE` under `/container-cache` and normal checksum verification. Select
  the official image per [config](specs/ecosystem-go/config/spec.md), using a concrete stable patch for language-only
  requirements. Verify the running compiler can satisfy the resulting project even with an override.
- For ordinary resolvable requirements use targeted `go get path@version` where resolution is needed, never `-u ./...`.
  For forks edit the replacement itself, not `go get` on the fork as a new requirement. Run `GOWORK=off go mod tidy` and
  check `go mod tidy -diff` for independently resolvable affected modules, matching this repo's `task tidy`. For
  workspace-only members identified by the local graph, don't try to fetch a local member remotely or swallow a failed
  tidy. Check those members in their explicit workspace instead.
- Validate each affected workspace with its absolute `GOWORK`, loading the module list & packages including tests,
  allowing required `go.work.sum` entries. Use non-vendor resolution for graph maintenance, then refresh only existing
  `go mod vendor` or `go work vendor` trees at the owning scope and check vendored resolution. Don't hand-edit sums or
  vendored source.
- Compare the resulting manifests, selected versions and changed paths with the plan. Fail on unrequested minimum
  changes, unrelated upgrades or a requested version lost during resolution. Surface `host.run` errors as `Container`
  with operation, working directory & redacted diagnostics; inconsistent results as `InvalidWorkspace`. Return null only
  on success. The caller owns the disposable worktree; no plugin-side commit or reset.

### D6. Build a version history independently of target eligibility

Enumerate the published interval before filtering candidates for updates. Include the requested pseudo-version
explicitly. For Go, read the official version sections of [release history](https://go.dev/doc/devel/release) & the
corresponding language release pages. For modules, use repository information from the proxy's version metadata where
available, otherwise known GitHub paths and verified vanity mappings. Do not infer a repository by stripping arbitrary
path segments. Account for nested tag prefixes and major suffixes separately.

Use [ADR-0026](../../../docs/decisions/0026-talk-to-github-through-its-rest-api-with-go-github.md) for GitHub. Match
releases by the exact module tag, then try the module and repository changelog at that revision. Isolate the matching
section, not an entire rolling changelog. For confirmed absence use a version-specific release, tag or
`pkg.go.dev/<path>@<version>` link and the explicit message in
[release notes](specs/ecosystem-go/release-notes/spec.md). Unlike omitting an entry, this meets the existing interface.
Do not turn a failed request into missing notes.

## Risks / Trade-offs

- **Incomplete metadata or a gap in major paths**: conservative probing can miss a successor. Never migrate to an
  unverified identity. Test missing paths, malformed responses and a proxy outage separately.
- **A major migration can still break compilation**: verify import ownership & package availability, not API
  compatibility. Fail explicitly on generated references and leave application fixes to maintainers.
- **Toolchain or image availability can lag a Go release**: report the actual failure and document `go_image`. Do not
  lower the target, silently switch compilers or turn off checksum verification.
- **Cost scales with modules and releases**: reuse immutable metadata within a call, limit concurrent requests and rely
  on the host's proxy & per-plugin tool cache. Test a cold fresh container as well.

## Migration Plan

Build the local image and exercise it through `doup_host` before enabling `use: go` in a repo. To roll back, remove that
ecosystem entry and its lock entry, then revert the plugin, workspace registrations and build wiring. Updates already
merged into consumer repos are ordinary changes to revert separately.
