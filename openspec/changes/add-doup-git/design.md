# Design

## Context

See proposal.md (Why). The repo has two library modules so far: `doup_config` & `doup_netrule`. There is a complete,
tested reference implementation in
[doup-go's `doup_git`](https://github.com/brad-jones/doup-go/tree/master/projects/doup_git). It targets the same Go
version (1.27.5) & module layout rules, imports no other doup module, & has nothing WASI-specific. Its only tie to the
WASI era is one doc comment, on `UpdateBranch.Plugin`. Its README documents the behavior, the API & every difference
from the Rust crate in detail.

doup-go's `doup_git` does not log or trace beyond implementing `slog.LogValuer` for redaction. Nothing in doup-go called
it yet, so the host-side mapping from config auth to git auth was never written.

Relevant ADRs:

- [ADR-0001](../../../docs/decisions/0001-build-the-host-in-go.md): Go.
- [ADR-0011](../../../docs/decisions/0011-log-with-slog-and-trace-with-opentelemetry.md): slog, & a span around each git
  operation.
- [ADR-0018](../../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md): modules own their types & are mapped
  where they meet.
- [ADR-0019](../../../docs/decisions/0019-drive-git-through-the-git-cli.md) (new, proposed): run the `git` executable.
- [ADR-0020](../../../docs/decisions/0020-keep-git-credentials-off-disk-and-out-of-arguments.md) (new, proposed):
  credentials via env & an in-process ssh-agent.

## Goals / Non-Goals

**Goals:**

- A `projects/doup_git` library with doup-go's public API & behavior, so the later `update` command & host can be ported
  from doup-go & the Rust version mechanically.
- Port the code & tests nearly verbatim. Change only what this repo's ADRs, or the plugin name decision (D5), require.
- Every git operation shows up as a span when tracing is on (ADR-0011).

**Non-Goals:**

- Mapping `doup_config`'s `DoupBotRepoAuth` to `doup_git`'s `Auth`, & enforcing `concurrency.git_operations`. Both
  happen in the module that runs updates (the future host).
- Operations doup-go deliberately didn't port from Rust (eg: `list_remote_branches`, the fast-forward only `push`, a
  configurable identity). Add them only when something needs them.
- Pinning SSH host keys from config. ssh accepts a new host key on first use (see Risks).
- An executable. This is a library, so there is no `build:` task.

## Decisions

### D1. Module layout & public API

A library project, following the repo's Go module layout rules:

```text
projects/doup_git/
├── go.mod      # module github.com/brad-jones/doup-openspec/projects/doup_git
├── lib.go      # package doupgit, re-exports only
├── README.md   # ported from doup-go, links & module paths updated
├── src/        # package src, implementation + unit tests (no git, no disk)
└── tests/      # own module: integration tests against real git, via lib.go
```

`lib.go` re-exports exactly what doup-go's does:

- **Functions**: `Clone`, `DiscoverLocal`, `DefaultIdentity`, `SameRepo`, `ParseRemoteLocation` & `RedactURL`.
- **Constant**: `BranchPrefix`.
- **Auth types**: `Auth` (sealed), `HTTPSAuth`, `SSHAuth` & `Identity`.
- **Repo types**: `CloneOptions`, `ClonedRepo`, `RemoteHeads`, `BranchStatus`, `Worktree`, `LocalRepo`, `RemoteLocation`
  & `UpdateBranch`.
- **Errors**: every sentinel & `*XxxError` type.

The operations map one to one onto the specs:

| Spec                  | API                                                                           |
| --------------------- | ----------------------------------------------------------------------------- |
| `git/repositories`    | `Clone`, `DiscoverLocal`, `SameRepo`, `ParseRemoteLocation` & `RedactURL`     |
| `git/auth`            | `HTTPSAuth`, `SSHAuth`                                                        |
| `git/branch-status`   | `ClonedRepo.RemoteHeads`, `BranchStatus` & `BranchStatusIsolated`             |
| `git/worktrees`       | `ClonedRepo.WorktreeAdd(At)`, then `Worktree.Commit`, `PushForce` & `Remove`  |
| `git/branch-deletion` | `ClonedRepo.DeleteRemoteBranch(At)`                                           |
| `git/update-branches` | `UpdateBranch{Plugin, Dependency, Registry, Latest}.String()`, `BranchPrefix` |

Alternative: redesign the API. Rejected, for the same reason as config's D1: it has survived two ports & is already
shaped for doup's update flow.

### D2. Port doup-go's code, change only what this repo requires

Copy every file of doup-go's `projects/doup_git` (`src/`, `tests/`, `lib.go` & `README.md`). Then change only these:

- Repoint the module paths (`github.com/brad-jones/doup-go/...` → `github.com/brad-jones/doup-openspec/...`) & the
  README's links.
- Reword `UpdateBranch.Plugin`'s comment & the README's "Update branch names" section. Plugin is
  `DoupRepoPlugin.Name()`, which is now unique within a repo config (D5). Drop the mentions of wasm modules & wkg
  packages.
- Drop the README's "Differences from the Rust version" section, apart from a one-paragraph pointer to doup-go's README.
  That history belongs to doup-go, & this repo doesn't keep compatibility with earlier versions. The rationale for using
  the CLI moves to ADR-0019.
- Add tracing & debug logging (D6).

Dependencies, all pure Go & CGO free, at the versions doup-go pinned (bumped by `task tidy` only if needed):

| Need                      | Library                                                                       |
| ------------------------- | ----------------------------------------------------------------------------- |
| In-process ssh-agent      | `golang.org/x/crypto/ssh` & `ssh/agent`                                       |
| Windows agent pipe        | `github.com/Microsoft/go-winio` (Windows builds only)                         |
| Quoting `GIT_SSH_COMMAND` | `al.essio.dev/pkg/shellescape`                                                |
| Tracing API               | `go.opentelemetry.io/otel` & `go.opentelemetry.io/otel/trace`                 |
| Tests                     | `github.com/stretchr/testify`, `go.opentelemetry.io/otel/sdk/trace/tracetest` |

### D3. git CLI & credentials

These are recorded in [ADR-0019](../../../docs/decisions/0019-drive-git-through-the-git-cli.md) &
[ADR-0020](../../../docs/decisions/0020-keep-git-credentials-off-disk-and-out-of-arguments.md). Their code is in these
files:

- `run.go`, which runs git with `LC_ALL=C` & the no-prompt env;
- `invocations.go`, which builds every git command, with secrets only in env;
- `classify.go`, which maps stderr to typed errors;
- `auth.go`, `ssh_agent*.go`, the ssh-agent with unix & windows transports.

### D4. `doup_git` imports no other doup module

`doup_git` stays a leaf in the module graph. `HTTPSAuth{User, Pass}` & `SSHAuth{Key}` mirror `doup_config`'s auth
shapes, but are separate types. The future host maps one onto the other, as ADR-0018 has the host map config onto the
proxy. `doup_config` validates SSH keys on load (OpenSSH, unencrypted). `doup_git` checks them again when it serves
them, as it can be used without config.

Alternative: `doup_git` takes `doupconfig.DoupBotRepoAuth` directly. Rejected: it would couple git to config loading &
its dependencies (JSON Schema, YAML, TOML) for two small structs.

### D5. Plugin names are unique; update branches hash only the dependency's identity

The config change (its D10) let the same `use` repeat without ids, & planned to tell their update branches apart with a
hash of each plugin's merged `with`. That is dropped. Any edit to a plugin's `with`, or to an env var it references,
would rename every branch it has open & strand the old ones. Instead:

- **`doup_config`**:
  - `checkPluginIDs` becomes `checkPluginNames`: no two plugins may have the same `Name()`, whether it comes from `id`
    or from `use`.
  - `DuplicatePluginIDError` is replaced by `DuplicatePluginNameError{Name, First, Second}`. It names both JSON
    pointers. When either plugin has no `id`, it says to give each repeated plugin one.
  - The schema is unchanged.
  - The unit tests & the README's "Plugin names & ids" section are updated (see the `config/repo-config` delta).
- **`doup_git`**: `UpdateBranch` hashes plugin name, dependency & registry, exactly as doup-go does. With unique names,
  that is enough to keep every dependency of every plugin instance on its own branch.

Alternatives:

- Hash `with` into the branch (the config change's plan). Rejected: config edits rename branches.
- Give `UpdateBranch` an opaque `Variant` field & let the caller decide. Rejected: it defers the same problem.
- Require an `id` on _every_ repeated plugin, even when one could keep its derived name. Rejected as unnecessary: a
  unique name is all branch naming needs. The error still tells the user to add ids.

### D6. Tracing & logging inside `doup_git`

ADR-0011 calls for a span around each git operation. `doup_git` creates them itself, so every caller gets them:

- It uses the global tracer from the OpenTelemetry API
  (`otel.Tracer("github.com/brad-jones/doup-openspec/projects/doup_git")`). It never configures a provider. Until the
  CLI installs one, spans are no-ops & nothing is exported.
- There is one span per public operation:
  - `Clone` & `DiscoverLocal`;
  - `RemoteHeads`, `BranchStatus` & `BranchStatusIsolated`;
  - `WorktreeAdd(At)`, `Commit`, `PushForce` & `Remove`;
  - `DeleteRemoteBranch(At)`.

  Each is named `git.<operation>` (eg: `git.clone`), with attributes for the redacted URL, branch & depth where they
  apply. A failed operation records its error & sets the span's status to error.
- Each git process is logged with `slog.DebugContext`: its args, exit code & duration. Its env is never logged, as it
  holds the credentials (ADR-0020). URLs in the args are redacted.

Alternative: leave spans to callers, as doup-go did. Rejected: every caller would wrap the same operations, & spans
inside the module can carry the redacted details callers don't have.

### D7. Testing

- **`src/*_test.go`** (unit tests): ported as is. They run no git & touch no disk. They cover invocations, classifying
  stderr, parsing, remote URLs, the agent's refusals, redaction & update branch names.
- **`tests/`** (integration tests): ported as is, plus a span recorder test (D6). They use real git against a `file://`
  fixture & a local smart HTTP remote (`git http-backend`), with `GIT_CONFIG_GLOBAL` & `GIT_CONFIG_NOSYSTEM` isolating
  them from the developer's config.
  - The GitHub HTTPS clone needs the network, & is skipped with `-short`.
  - The GitHub SSH test is skipped unless `DOUP_TEST_SSH_URL` & `DOUP_TEST_SSH_KEY` are set (eg: in `.env`, which `task`
    loads), & fails when `CI` is set without them.
- **`go.work`** registers `doup_git` & `doup_git/tests`, so `task lint`, `task tidy`, `task test:unit` & `task
  test:integration` pick them up.
- **Cross-compiling**: `CGO_ENABLED=0` builds for `linux`, `darwin` & `windows` (amd64 & arm64) prove the unix & Windows
  agent code compiles everywhere.
- **Leaf check**: `go list -deps ./...` in `doup_git` lists no `projects/` module (D4).

## Risks / Trade-offs

- [stderr classification breaks on a new git version] → Integration tests run real git, & an unrecognised failure still
  surfaces as a `CommandError` with git's stderr, never silently.
- [`StrictHostKeyChecking=accept-new` trusts a host key on first use & records it in the user's `known_hosts`] →
  Inherited from doup-go & documented in the README. Pinning known hosts from config can come later, without changing
  the API.
- [Renaming a plugin's `id` renames its branches, so the old ones are stranded] → Expected & rare. The `update` command
  can find stale branches by `BranchPrefix`. Recorded for that change.
- [Configs that repeated a plugin without ids now fail to load] → Intended (D5). The error says how to fix it.
- [`BranchStatus` turns the clone into a partial clone] → Later operations may fetch missing blobs lazily. Only
  `BranchStatusIsolated` avoids it, & the host should prefer it (as doup-go's README says).
- [Integration tests need network & system git] → `-short` skips the network test. git 2.31+ & `git-http-backend` are
  expected on developer machines & CI runners, as AGENTS.md lists git as a machine tool.

## Migration Plan

Nothing to migrate. To roll back, remove `projects/doup_git` & its `go.work` entries, & revert `doup_config`'s name
check to `checkPluginIDs`. ADR-0019 & ADR-0020 move from `proposed` to `accepted` once this change is implemented &
reviewed.

## Open Questions

- Commits are made as `doup[bot] <doup[bot]@users.noreply.github.com>`. A GitHub App's commits normally use
  `<app-id>+<slug>[bot]@users.noreply.github.com` so GitHub links them to the app. Whether the platform plugin should
  supply the identity can be settled when the platform plugin & `update` command are built. `Identity` is already a
  type, so it would be an additive option.
