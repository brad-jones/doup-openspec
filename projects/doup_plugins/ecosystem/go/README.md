# doup_ecosystem_go

The official Go ecosystem plugin serves the [ecosystem interface](../../../doup_plugin/ecosystem.openrpc.yaml) over
stdin/stdout. It takes no flags, exits successfully on EOF and reports a serving failure on stderr with exit code 1.

```yaml
ecosystems:
  - use: go
    with:
      github_token: ${secret:github_token}
```

All settings are optional. Omit `with` for public modules and anonymous release lookups. The plugin doesn't read the
GitHub settings (`github_token`, `github_api_url`) itself: it declares the [GitHub notes plugin](../../notes/github/)
(see [Release notes](#versions-and-release-notes)), which runs with the same `with` & reads them.

| Setting    | Environment | Meaning                                                                                                                      |
| ---------- | ----------- | ---------------------------------------------------------------------------------------------------------------------------- |
| `goproxy`  | `GOPROXY`   | Single HTTP(S) module source, default `https://proxy.golang.org`. No credentials, query, fragment, lists or direct fallback. |
| `go_image` | `GO_IMAGE`  | Override the Go tool image for every update.                                                                                 |

Invalid settings fail all four operations with `InvalidConfig` naming the settings, not their values. Shared settings
the plugin doesn't recognise are ignored. The module source is independent of doup's network proxy.

## Discovery

Discovery reads all `go.mod` and `go.work` files offline, including standalone and nested modules. It skips `.git`,
`vendor` and symlinks. Workspace membership follows `use`. Keep local replacements and members inside the checkout.
Local dependencies aren't remote updates. Versioned replacements track the right-hand module on its current path.

If `a/go.mod` requires `example.org/m` at `v1.2.0` and `b/go.mod` requires it indirectly at `v1.1.0`, the plugin reports
one dependency at `v1.1.0` with both occurrences. A sibling `go.sum` is reported as the lock file, with the declared
version as locked, when it holds a checksum for that version; otherwise the occurrence has no lock. Indirect-only
dependencies aren't independent targets unless they supply an explicit tool. Existing `go` and versioned `toolchain`
directives each form their own repository-wide dependency; `toolchain default` is left alone.

## Versions and release notes

`next` selects the highest eligible release on the current path. A separate `latest` offers a verified later major path.
If only the migration is available, `next` equals the current version. Both alternatives respect all consumers' Go
minimums, exclusions, replacements and upstream retractions. No occurrence is downgraded. Prereleases need an existing
prerelease (not a pseudo-version). Untagged modules can advance to the proxy's `@latest` pseudo-version. Major probing
stops at the first absent path. The plugin offers one latest stable Go upgrade across all minimums, including new minor
releases; a dependency requiring newer Go waits for that separate change.

Notes cover every published version from the current version (exclusive) through the target. Go notes come from official
release pages and patch history. A module version has no notes of its own: it gets its `pkg.go.dev` link and a null
body, and the plugin's `resolveSources` says where the host's GitHub notes plugin can read them
([ADR-0047](../../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)). A GitHub
origin is the module path or the module source's origin for it; the source holds the repository, the module's directory
in it and its tag prefix (so `service/s3` is only ever `service/s3/v1.2.3`), and a pseudo-version's commit as `ref`. A
module whose major versions moved repository gets a source for each. Modules elsewhere get none, so doup shows no
release notes found. Service failures and malformed data fail the call instead.

The image declares the notes plugin as the label `dev.doup.notes.github`, pinned by digest
([ADR-0048](../../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)). Its
`Dockerfile` requires the build argument `NOTES_GITHUB` for it: the local image build passes the local `notes-github`
image's ID, and the release passes the digest it pushed `notes-github` as.

## Applying an update

The host starts a fresh writable worktree. The plugin rechecks the target and the exact declarations, edits all
occurrences together, then runs Go via `host.run`. Module updates don't raise `go` or `toolchain`. A Go update removes
explicit versioned preferences at or below the new minimum, as Go does when they would only repeat it, but keeps higher
ones and `toolchain default`, and never inserts missing directives. `toolchain` updates affect preferences only. The
default image is `docker.io/library/golang:<release>` at the plugin's build Go release or the newer required release; an
update to Go or the compiler uses the target release. An override must provide a sufficiently new `go` executable on
PATH. Automatic toolchain downloads are disabled.

Affected modules and their local dependants are tidied independently where possible. Workspace-only links must resolve
as checked in. Workspaces are checked without `go work sync`; Go maintains sums and existing vendor trees. Each affected
module is checked on its own (where it resolves without its workspace) and again inside its workspace, loading its
packages both ways. A module requiring the target has the version it selects checked on its own, and a workspace's
selection, which every member shares, is checked once for the workspace. Tool caches are disposable. Allow the module
proxy and checksum service and `go.dev` for Go updates (the notes plugin needs the GitHub API, with the same network
rules). The runtime also needs access to the tool image.

Major migrations move owned imports (including tests and build-tagged files) and `tool` references, not API calls.
Coexisting majors may remain as transitive dependencies. Generated references or ambiguous ownership require manual
intervention. The plugin doesn't run generators. Review API changes and run project CI before merging.

Invalid input or stale declarations fail before editing. A failed tool reports `Container`; inconsistent changes fail
with `InvalidWorkspace`. Discard the failed worktree, even if some edits succeeded. The plugin never commits.

## Development

The executable ships only inside Linux containers. `pixi run -- task plugins:compile:plugin PLUGIN=ecosystem/go`
cross-compiles static Linux amd64 and arm64 binaries into `bin/`. `pixi run -- task plugins:build:image
PLUGIN=ecosystem/go` builds the local `ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.0.0-dev` image for the host
architecture by default.

The tests all live in `tests/e2e/` & run with `pixi run -- task test:e2e` (never cached), as they build & run this
plugin's binary, with Go and Docker available. The subprocess tests use local fixture services and a disposable module
cache. The image test also needs the doup proxy image, Docker's bridge and the official Go tool image (pulled on
demand). Image checks skip locally without Docker or a built plugin; CI requires them. `DOUP_TEST_DOCKER=false` always
skips them, as CI does on runners that can't run Linux containers
([ADR-0032](../../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)).

`TestDoupWorkspace` exercises a temporary copy of this repo's workspace. Each case rolls back one of the checkout's
current pins (the Go version, go-github's version & major, and a pseudo-versioned module) and checks that applying the
original target restores the checkout byte for byte. It first warms the module cache with `go mod tidy -diff` in each
module & `go mod download` in the workspace, and skips if that fails, eg offline or with an untidy module. CI requires
it.
