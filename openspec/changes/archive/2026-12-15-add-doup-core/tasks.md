# Tasks

## 1. Decisions

- [x] 1.1 Use the `adr` skill to record
      [ADR-0030](../../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md), "Report progress as
      typed events, apart from logs", & add its row to `docs/decisions/README.md`. Verify `pixi run -- dprint check
      docs/decisions/*.md` passes.

## 2. Unlocked local images in `doup_sandbox` & `doup_host`

- [x] 2.1 In `doup_sandbox`, add `(*Runtime).LocalImage(ctx, ref) (id string, ok bool, err error)` behind the strategy
      interface, with the Docker strategy's image inspect giving the image ID, per design D4. Re-export it from `lib.go`
      & document it in the README. Verify unit tests with the fake strategy, & integration tests for the "Image
      present", "Image absent" & "Retagged" scenarios of the `sandbox/runtime` delta, against the daemon with tiny
      images built by the docker CLI.
- [x] 2.2 In `doup_sandbox`, accept a container image given as a local image ID (`sha256:<64 hex>`), which is never
      pulled: a missing one fails with an `*ImagePullError` naming it, per design D4. Update the README. Verify unit
      tests of spec validation, & integration tests for the "Run by local identity" & "Image removed" scenarios,
      checking nothing is pulled.
- [x] 2.3 In `doup_host`, add `PluginSpec.Digest` (from the lock, the pinned `use`, or the local ID) & set it in
      `Resolve`. Add `(*Host).ResolveUnlocked(ctx, plugin, lock)`, which falls back to the runtime's local ID only for
      an exact tag with no lock entry, per design D4. Re-export it & document both in the README. Verify unit tests with
      a fake lookup (locked, pinned, unlocked present, unlocked absent, range, script), & an integration test per
      `host/plugins` delta scenario ("Locally built image", "Tag not present", "Range without a lock", "Locked plugin
      with the opt-in").
- [x] 2.4 Verify `pixi run -- task lint` passes & `CGO_ENABLED=0 go build ./...` succeeds in `doup_sandbox` &
      `doup_host`.

## 3. The `doup_core` module

- [x] 3.1 Create `projects/doup_core` (`go.mod`, `lib.go`, `src/`, `README.md` stub) & `projects/doup_core/tests`, per
      design D1 & the Go module layout. Register both with `go work use` & run `pixi run -- task tidy`. Verify `pixi
      run -- go work edit -json` lists both & `CGO_ENABLED=0 go build ./...` succeeds in each.

## 4. Reconciliation

- [x] 4.1 Implement the action types, update kinds & typed reasons (`CreateReason`, `UpdateReason`, `SkipReason`,
      `CloseReason`, `DeleteReason`), each with `String()` ported from the Rust version's sentences, &
      `Action.Describe()`, per design D6. Verify unit tests render every reason & description.
- [x] 4.2 Implement `RepoState` & the pure `reconcile`: `next` & `latest` updates, foreign branches, creating, the
      closed version rule, rebuilding (version, fingerprint, behind), closing unclaimed pull requests, deleting unused
      branches, protected branches & the deterministic order, per design D6. Verify one unit test per
      `core/reconciliation` scenario, plus ordering.
- [x] 4.3 Document reconciliation in the README: the decision table, foreign branches, protection & reasons. Verify the
      table matches the `core/reconciliation` spec row for row.

## 5. Pull request content & fingerprints

- [x] 5.1 Implement the fingerprint, per design D7: `HostRevision`, the rendered parts, the `with` hash over the literal
      view with the literal shared `with` merged in (canonical JSON), & the lenient comparison listing what changed.
      Verify unit tests for each `core/pull-requests` fingerprint scenario ("Fingerprint parts", "Rotated secret",
      "Reordered keys", "Unknown part", "Empty fingerprint"), & a config built from env alone hashing `with` as empty.
- [x] 5.2 Implement release notes, per design D7: lenient versions, filtering to the update's version, newest first with
      unreadable versions kept after, collapsible sections (the newest open). Verify unit tests for "Shared notes",
      "Lenient versions" & "Two notes".
- [x] 5.3 Implement the title, commit message, body (summary, latest warning, other update's note, both tables, notes,
      rebuild note, missing notes note, footer) & close comment, with values shown safely & the body trimmed to
      `MaxBodyLen` (60,000 bytes): older notes become links, then a count. Verify unit tests for every
      `core/pull-requests` content scenario, including "Pipe in a name" & "Too many notes".
- [x] 5.4 Document the pull request content & fingerprint in the README, including when to bump `HostRevision`, & add
      the same note as a comment beside the constant. Verify the README's fingerprint format matches the code's output
      in a test.

## 6. Events, report & errors

- [x] 6.1 Implement the report types (`UpdateReport`, `RepoReport`, `ActionResult`, `Outcome`, `RepoID`) with
      `Success()` & `FailedRepos()`, & the errors (`*RepoError` with its `Stage`, `*DependencyError`, `*ActionError`
      with its `Op`, `ErrNothingChanged`), each describing only its own context & unwrapping its cause, per design D9.
      Verify unit tests of success rules, `errors.Is`/`errors.As` through each wrapper, & a cancelled stage matching
      `context.Canceled`.
- [x] 6.2 Implement the sealed `Event` types & the serialising observer wrapper, per design D8 & ADR-0030. Verify a unit
      test under `-race` that concurrent senders never call the observer at once, & that a nil observer is a no-op.
- [x] 6.3 Document the report, errors & events in the README, with the table of events. Verify every event type in the
      code is listed.

## 7. Plugins & the update pipeline

- [x] 7.1 Define the public `PluginLoader`, `Ecosystem`, `Platform`, `EcosystemContainer` & `PlatformContainer`
      interfaces, & the default loader over one `*douphost.Host`, choosing `Resolve` or `ResolveUnlocked` by
      `Options.AllowUnlocked`, per design D3 & D4. Verify unit tests that the host loader maps a config plugin & lock to
      the right resolve call & digest.
- [x] 7.2 In `tests/`, build the harness: bare `file://` remotes seeded with `doup.yaml`, `doup.lock` & manifests, & a
      fake `PluginLoader` whose ecosystem edits the worktree it was started on & whose platform keeps pull requests in
      memory & reads branches from the remote, with hooks to fail or delay any call, per design D14. Verify a smoke test
      runs one repo end to end & opens one pull request.
- [x] 7.3 Implement `Update` & `Options`: opening the runtime (unless given) & one host, the `repos` & `apply_updates`
      semaphores, a goroutine per repo, closing the host & runtime afterwards, & failing every repo when either won't
      open, per design D2 & D5. Verify integration tests for "Two repos", "Shared proxy" (one host loader for every
      repo, with the fake), "Repo limit" & "Apply limit across repos".
- [x] 7.4 Implement the clone, config & plugins stages: shallow clone with the repo's or shared auth, loading the repo
      config with its env scope, allowed env vars & bot config, the lock, keeping the literal view, & loading plugins
      concurrently, per design D5. Verify integration tests for "Shared https auth", "Clone fails", "Repo config
      missing", "Per-repo override", "Env var not allowed" & "Unlocked plugin".
- [x] 7.5 Implement the discover, lookup & observe stages, with the `plugin_calls` & `git_operations` semaphores, the
      git fallback when `inspectBranches` is unsupported, & foreign detection by the clone's identity, per design D5.
      Verify integration tests for "Two ecosystems", "Discovery fails", "One lookup fails", "Observed", "Platform
      without branch inspection" & "Platform inspection fails".
- [x] 7.6 Implement execute: updates in worktrees leased at their observed tips, behind the per-clone write lock, a
      fresh writable container per update, commit, push & create or update the pull request with lazily fetched release
      notes; then closes; then deletes (not attempted after a failed close); & dry runs, per design D5 & D7. Verify
      integration tests for "Update applied", "Nothing changed", "Close fails", "Pushed to since observed", "Concurrent
      updates", "Dry run" & "Notes unavailable", with the content asserted on the fake platform's pull requests.
- [x] 7.7 Emit every event from the pipeline in order, per design D8. Verify integration tests for every `core/progress`
      scenario ("No observer", "One update", "Interleaved repos", "Ordered stages", "Three branches", the progress "Dry
      run" & "Origin with a token").
- [x] 7.8 Implement cancellation & cleanup: stage checks, cancelled repos that hadn't started, closing containers,
      plugins, worktrees & clones with `context.WithoutCancel`, per design D5 & D9. Verify integration tests for
      "Cancelled mid-run" & "Failed repo cleaned up", each checking no temp dir of the run is left, & the report
      scenarios "Mixed outcomes", "One failed action" & "Clone error chain".
- [x] 7.9 Add spans & logs, per design D13. Verify unit tests with an in-memory span exporter & a capturing slog handler
      that each stage & action has its span, errors are recorded, & no plugin config is logged.
- [x] 7.10 Document `Update`, `Options`, the pipeline, concurrency, dry runs, cancellation & telemetry in the README,
      with a usage example compiled in `tests/example_test.go`. Verify the example compiles under `go test`.

## 8. Local mode

- [x] 8.1 Implement `UpdateLocal`: `DiscoverLocal`, matching a bot repo with `SameRepo`, loading the checkout's config
      (any env var, the matched scope) & lock before cloning, & running the pipeline on a fresh clone of the chosen
      origin, per design D10. Verify integration tests for every `core/local-mode` scenario ("From a subdirectory", "Not
      a repo", "No origin", "No bot config", "Uncommitted change", "Broken config fails fast", "Stray file", "SSH
      checkout, HTTPS bot repo", "No matching bot repo" & "Local dry run").
- [x] 8.2 Document local mode in the README, including `AllowUnlocked` for trying out locally built plugin images.
      Verify the README's steps match the integration tests' setup.

## 9. Locking

- [x] 9.1 Implement `Lock`, `LockOptions` & `LockReport`: finding the config as written, checking upgrade names, keeping
      matching entries, resolving ranges & exact tags (each identical reference once, up to 4 at once), pruning, &
      writing only a changed lock after every plugin resolved, per design D11. Verify unit tests against an in-memory
      registry on loopback `httptest` for every `core/lock` scenario, including that no registry request is made for
      kept & pinned plugins.
- [x] 9.2 Document locking in the README: sticky entries, upgrades, pruning & the report. Verify a usage example
      compiled in `tests/example_test.go`.

## 10. Integration checks

- [x] 10.1 Run `pixi run -- task tidy`, then verify `pixi run -- task lint` & `pixi run -- task test` pass across the
      workspace, & `CGO_ENABLED=0 go build ./...` succeeds in `doup_core`, `doup_host` & `doup_sandbox`.
- [x] 10.2 Verify `pixi run -- openspec validate add-doup-core --strict` passes, & that the README of each changed
      module describes the behaviour the code now has.

## Workflow follow-up

- Verify the change with `openspec-verify-change`, then archive it with `openspec-archive-change`, checking design.md's
  lasting decisions are recorded as ADRs & the ADR index is current.
