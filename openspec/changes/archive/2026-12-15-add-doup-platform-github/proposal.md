# Proposal

## Why

The platform plugin interface is defined (`doup_plugin`'s `platform.openrpc.yaml`) & the host can start a platform
plugin & call it (`doup_host`), but no platform plugin exists yet. The update flow, the next stage, can't open or manage
a single pull request without one. GitHub is the platform doup is built on & for. The Rust version already shipped a
working GitHub platform plugin (`projects/plugins/platform/github`), so this change ports it as doup's first official
plugin. It also proves the plugin SDK, the image build & config by env vars on a real plugin.

## What Changes

- **A new official platform plugin**, `projects/doup_platform_github`, an executable-only Go module built into a `FROM
  scratch` image, `ghcr.io/brad-jones/doup-openspec/platform-github`. So `platform: { use: github }` resolves to it
  ([ADR-0002](../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md), the
  `config/plugin-references` short names). It is served with `doup_plugin`'s SDK & implements every export of the
  platform interface, including the optional `inspectBranches`:
  - **Config** from env vars
    ([ADR-0025](../../../docs/decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)):
    `github_repository` (`owner/name`), `github_token` & an optional `github_api_url` for GitHub Enterprise Server. The
    names match GitHub Actions' own env vars, so a repo config can pass `${env:GITHUB_REPOSITORY}` straight through.
    Invalid config fails every call with `InvalidConfig`. The token is only ever the proxy's placeholder when the proxy
    is on, & is never logged or put in an error.
  - **Pull requests**: create, update, close (optionally commenting first), list open ones by head branch prefix & list
    closed ones by exact head branch. Pull requests from forks are ignored. The version & fingerprint are kept in hidden
    markers at the top of the body, so they survive a maintainer editing the title. Bodies & comments are truncated to
    fit GitHub's limit.
  - **Branch inspection**: the default branch & its tip, & every branch under a prefix with its tip, its authors &
    whether it is behind. Each branch is compared to the same default tip. A comparison that can't be complete, eg:
    unrelated histories or a commit without an author email, is null, so doup never touches that branch.
  - **Talking to GitHub through its REST API with `google/go-github`**, never hand-built HTTP requests & no GraphQL. A
    new ADR records why. REST can do everything the interface needs. GraphQL would only cut the request count of
    `listClosedPrs` & `inspectBranches`, which the proxy cache's revalidation & bounded concurrency already soften. Both
    methods sit behind small internal functions, so GraphQL can replace them later if rate limits bite.
  - **Being a good API citizen**: every read asks caches to revalidate, so answers are never stale. A `304` from GitHub
    is free against its rate limit. Requests are bounded in flight, secondary rate limits are retried after GitHub's
    `Retry-After`, & an exhausted primary rate limit fails fast, saying when it resets.
- **`listClosedPrs` returns pull requests closed without being merged**, in the platform interface's spec & document
  description. A closed, unmerged pull request means someone declined that update. A merged one says nothing the
  dependency's version doesn't already. This matches the Rust plugin.
- **Build & test wiring**: `build:doup_platform_github` (linux amd64 & arm64, the image's platforms) &
  `build:doup_platform_github:image` tasks, registered in `build`. `test:integration` builds the image when a docker
  daemon is available.
- **Out of scope**:
  - Publishing images to ghcr.io & any release pipeline. No official image is published yet, not even the proxy.
  - GitHub App authentication (minting installation tokens), which belongs in the proxy, as OIDC secrets do.
  - Platform features the interface doesn't carry: labels, reviewers, assignees, drafts, auto-merge & milestones.
  - Other platforms (GitLab, Gitea, Azure DevOps…).
  - The update flow that calls the plugin, & the CLI.

## Capabilities

### New Capabilities

- `platform-github/config`: the GitHub plugin's settings, how they're validated, the default & Enterprise Server API
  URLs, & how invalid config is reported.
- `platform-github/pull-requests`: how the plugin creates, updates, closes & lists pull requests on GitHub. Covers the
  version & fingerprint markers, body & comment truncation, ignoring forks, the merged/unmerged split & error kinds.
- `platform-github/branches`: how the plugin inspects branches. Covers the prefix match, comparing every branch to one
  default tip, complete authors, `behind`, & when a comparison is null.
- `platform-github/requests`: how the plugin behaves towards GitHub's API: fresh reads, bounded concurrency, rate
  limits, the user agent & keeping the token out of logs & errors.

### Modified Capabilities

- `plugin-interface/platform`: "List closed pull requests" returns only pull requests closed without being merged.

## Impact

- **New module** `projects/doup_platform_github` (executable only, `cmd/`) & its tests module
  `projects/doup_platform_github/tests`, both registered in `go.work`. Also a `Dockerfile`, a README & the build tasks.
- **Changed module** `projects/doup_plugin`: the `listClosedPrs` description in `platform.openrpc.yaml`, & its
  regenerated `gen/platform` bindings & README.
- **New dependencies** (in `doup_platform_github` only): `github.com/google/go-github/v93`, `golang.org/x/sync` (bounded
  fan-out) & `golang.org/x/crypto/x509roots/fallback` (CA roots for a `scratch` image when the proxy is off, as
  `doup_proxy` does). All are pure Go & CGO free. The tests module also uses `doup_host` to run the image.
- **ADRs**: one new ADR, talking to GitHub through its REST API with go-github, & the index updated.
