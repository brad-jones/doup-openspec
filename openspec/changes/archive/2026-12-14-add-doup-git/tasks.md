# Tasks

## 1. Unique plugin names in doup_config (D5)

- [x] 1.1 In `projects/doup_config/src/repo.go`, replace `checkPluginIDs` with `checkPluginNames`, which fails when two
      plugins have the same `Name()`, whether from `id` or derived from `use`. In `src/errors.go`, replace
      `DuplicatePluginIDError` with `DuplicatePluginNameError{Name, First, Second}`. Its message names both pointers &,
      when either plugin has no `id`, says to give each repeated plugin one. Update the re-export in `lib.go`. Verify
      `go test ./src/...` passes with the updated table in `src/repo_test.go`, covering every scenario in
      `specs/config/repo-config/spec.md`:
  - repeated `use` without ids fails;
  - `bun@^1` & `ghcr.io/brad-jones/doup-openspec/ecosystem-bun:1.2.3` without ids fail;
  - one of two repeated plugins with an id is valid;
  - `id: bun` with `use: bun` is valid;
  - the existing duplicate id & clash cases still fail, naming both pointers.
- [x] 1.2 Rewrite the "Plugin names & ids" section of `projects/doup_config/README.md`: names are unique, repeated
      plugins need ids, & the error is `DuplicatePluginNameError`. Verify `rg -n "DuplicatePluginIDError|share a derived
      name" projects/doup_config` finds nothing, & `pixi run -- task lint` passes for `doup_config`.

## 2. Scaffold doup_git

- [x] 2.1 Create `projects/doup_git` (`go mod init github.com/brad-jones/doup-openspec/projects/doup_git`) with `src/`,
      & `projects/doup_git/tests` as its own module, with a `replace` to `..`. Register both with `go work use`. Verify
      `go work edit -json` lists both.
- [x] 2.2 Add a `lib.go` (`package doupgit`) holding only the package doc, & a skeleton `README.md` (purpose,
      requirements: git 2.31+ & OpenSSH for SSH auth, testing). Verify `pixi run -- task tidy` succeeds & `CGO_ENABLED=0
      go build ./...` succeeds in both modules.

## 3. Core: running git, errors & remote URLs

- [x] 3.1 Port from doup-go's `doup_git/src`, with their unit tests:
  - `run.go`: running git with `LC_ALL=C`, the no-prompt env & context cancellation;
  - `errors.go`: every sentinel & error type;
  - `classify.go`;
  - `parse.go`;
  - `text.go`;
  - `invocations.go`.

  Repoint the imports at this module. Verify `go test ./src/...` passes, covering stderr classification (including
  redacted URLs), `ErrGitNotInstalled` & invocation building.
- [x] 3.2 Add an unexported span helper (D6). It starts a `git.<operation>` span from the global OpenTelemetry tracer,
      records a returned error & sets the span's status to error. Make `run.go` log each git process with
      `slog.DebugContext` (args with URLs redacted, exit code, duration, never env). Verify a unit test with
      `tracetest.SpanRecorder` checks a failed operation's span has error status. Verify another unit test with a
      capturing slog handler checks a logged invocation contains no env & redacts a URL with a password.
- [x] 3.3 Port `remote_url.go` (`SameRepo`, `ParseRemoteLocation`, `RedactURL`) with its unit tests, & re-export them in
      `lib.go`. Verify table tests cover every scenario in `specs/git/repositories/spec.md`'s comparing, parsing &
      redacting requirements.

## 4. Authentication (ADR-0020)

- [x] 4.1 Port `auth.go` (the sealed `Auth`, `HTTPSAuth` & `SSHAuth` with redacting `String`, `GoString`, `Format` &
      `LogValue`) & `ssh_agent.go`, `ssh_agent_unix.go` & `ssh_agent_windows.go`, with their unit tests. Re-export the
      types & `ErrEncryptedSSHKey` in `lib.go`. Verify `go test ./src/...` covers:
  - HTTPS credentials only in env & scoped to the remote's scheme, host & port;
  - encrypted & non-OpenSSH keys rejected without leaking the key;
  - the agent refusing everything but list & sign, & refusing SHA-1 RSA signatures;
  - redaction for every `fmt` verb & `slog`.
- [x] 4.2 Verify the agent code builds everywhere: `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build ./...` succeeds in
      `projects/doup_git` for every combination of `linux`, `darwin` & `windows` with `amd64` & `arm64`.

## 5. Cloning & discovering repos

- [x] 5.1 Port `cloned_repo.go` (`CloneOptions`, `Clone`, `ClonedRepo`, `validateBranch`, `Identity()`) & `identity.go`
      & `local_repo.go` (`DiscoverLocal`, `LocalRepo`), with `local_repo_test.go`. Wrap `Clone` & `DiscoverLocal` in
      spans with the redacted URL & depth as attributes. Re-export them & their errors in `lib.go`. Verify `go test
      ./src/...` passes, including option checks (negative depth, auth mismatch, relative destination made absolute).
- [x] 5.2 Port `tests/helpers_test.go` (the isolated `GIT_CONFIG_GLOBAL` / `GIT_CONFIG_NOSYSTEM` & the `file://`
      fixture), `tests/clone_test.go`, `tests/https_test.go` (local smart HTTP via `git http-backend`, & the GitHub
      clone skipped by `-short`) & `tests/ssh_test.go` (skipped unless `DOUP_TEST_SSH_URL` & `DOUP_TEST_SSH_KEY` are
      set, failing when `CI` is set without them). Verify `pixi run -- task test:integration` passes. It must cover
      every scenario in `specs/git/repositories/spec.md` & `specs/git/auth/spec.md` that needs real git, including:
  - a non-empty destination;
  - not-a-repo & no-origin;
  - a relative origin;
  - authentication failed without prompting;
  - no credential left in the clone.
- [x] 5.3 Document usage, `DiscoverLocal`, remote URLs, authentication & errors in `README.md`, ported from doup-go with
      module paths & links updated. Verify the README's usage snippet compiles as an `Example` test in `tests/`.

## 6. Branch status

- [x] 6.1 Port `branch_status.go` (`RemoteHeads`, `BranchStatus`, `BranchStatusIsolated`), wrapping each in a span with
      the branch as an attribute. Re-export the types in `lib.go`. Verify `CGO_ENABLED=0 go build ./...` & `go vet
      ./...` succeed (doup-go tests these only end to end, in 6.2).
- [x] 6.2 Port `tests/branch_status_test.go`. Verify `pixi run -- task test:integration` passes for every scenario in
      `specs/git/branch-status/spec.md`, including:
  - shallow & full clones;
  - sorted & deduplicated authors;
  - stopping at a merge;
  - at-tip, strictly-behind & merged-in branches;
  - unknown & blank branches;
  - the isolated form leaving the clone untouched & running concurrently.
- [x] 6.3 Document "A branch's status" in `README.md`. Verify it describes the partial clone side effect & recommends
      `BranchStatusIsolated` for many branches.

## 7. Worktrees

- [x] 7.1 Port `worktree.go` (`WorktreeAdd(At)`, `Commit`, `PushForce`, `Remove`), wrapping each in a span with the
      branch as an attribute. Re-export `Worktree`, `DefaultIdentity` & their errors in `lib.go`. Verify `CGO_ENABLED=0
      go build ./...` & `go vet ./...` succeed (tested end to end in 7.2).
- [x] 7.2 Port `tests/worktree_test.go`. Verify `pixi run -- task test:integration` passes for every scenario in
      `specs/git/worktrees/spec.md`, including:
  - invalid branch names;
  - commits made as `doup[bot]` & unsigned, despite the user's config;
  - nothing-to-commit;
  - a stale lease for a moved or created branch;
  - a given lease;
  - pushing again;
  - hooks never running;
  - removing twice;
  - concurrent pushes & deletes.
- [x] 7.3 Document "Worktrees" & "Concurrency" in `README.md`. Verify it shows `defer worktree.Remove(...)` & says which
      operations may run concurrently.

## 8. Branch deletion

- [x] 8.1 Port `delete.go` (`DeleteRemoteBranch`, `DeleteRemoteBranchAt`), wrapping each in a span. Verify
      `CGO_ENABLED=0 go build ./...` & `go vet ./...` succeed (tested end to end in 8.2).
- [x] 8.2 Port `tests/delete_test.go`. Verify `pixi run -- task test:integration` passes for every scenario in
      `specs/git/branch-deletion/spec.md`:
  - fetched & never-fetched branches;
  - a branch moved since it was fetched or listed;
  - a missing branch;
  - the default branch refused;
  - the tracking ref removed.
- [x] 8.3 Document "Deleting branches" in `README.md`. Verify it names both leases & the default branch refusal.

## 9. Update branch names

- [x] 9.1 Port `update_branch.go` (`UpdateBranch`, `BranchPrefix`, the gix-validate sanitiser) with its unit tests.
      Reword `Plugin`'s comment as `DoupRepoPlugin.Name()`, unique per repo config (no wasm or wkg mentions). Re-export
      both in `lib.go`. Verify `go test ./src/...` covers every scenario in `specs/git/update-branches/spec.md`:
  - next & latest;
  - a stable hash;
  - registries, with an empty registry the same as none;
  - `/` replaced;
  - refused characters;
  - truncation to 100 bytes.

  Also verify `tests/delete_test.go`'s `TestUpdateBranchNamesAreAlwaysValid` passes `git check-ref-format`.
- [x] 9.2 Document "Update branch names" in `README.md`, saying the plugin name is unique within a repo config so no
      config hash is needed. Verify `rg -n "wasm|wkg" projects/doup_git` finds nothing.

## 10. Integration checks

- [x] 10.1 Add an integration test that installs a `tracetest.SpanRecorder` provider, clones, reads a branch's status,
      commits & pushes in a worktree, & deletes a branch. Verify it records one `git.<operation>` span per call, with
      redacted URLs & no credentials in any attribute.
- [x] 10.2 Verify that `go list -deps ./...` in `projects/doup_git` lists no other `projects/` module (D4), & that
      `CGO_ENABLED=0 go build ./...` succeeds in `doup_git`, `doup_git/tests` & `doup_config`.
- [x] 10.3 Verify `pixi run -- task tidy` leaves no diff, & `pixi run -- task lint` & `pixi run -- task test` pass for
      every module.

## Workflow follow-up

- Accept ADR-0019 & ADR-0020 (with the `adr` skill) once the change is implemented & reviewed.
- Archive the change, syncing its specs into `openspec/specs/git/` & `openspec/specs/config/repo-config/`.
