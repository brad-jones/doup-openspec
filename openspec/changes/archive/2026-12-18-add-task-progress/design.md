# Design

## Context

See [proposal.md](proposal.md) for why, & the [core/progress](specs/core/progress/spec.md),
[core/update](specs/core/update/spec.md), [sandbox/runtime](specs/sandbox/runtime/spec.md),
[cli/update](specs/cli/update/spec.md) & [cli/progress-preview](specs/cli/progress-preview/spec.md) specs for what.

What exists today:

- `doup_core` reports 10 typed events through `Options.Observer`, serialised by a mutex
  ([ADR-0030](../../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md)). Every one is a moment,
  & only `BranchInspected` carries a count.
- `doup_cli` renders each event as one plain line (`cmd/progress.go`), through a writer shared with log records.
- Image pulls happen in `doup_sandbox`'s Docker strategy: `ensureImage` shares one pull per image through a
  `singleflight`, & `pull` ends in `response.Wait(ctx)`, which discards the daemon's JSON progress stream. The shared
  pull runs on the strategy's own context, so it outlives a caller that gives up.
- Plugin images are pulled when a plugin container starts, & a tool image when a plugin calls `host.run`; both reach
  `Runtime.ensureImage`. `doup_core` opens the runtime (`openLoader`) unless `Options.Runtime` is given.
- The pull stream is available: the Docker client's pull response yields messages with a layer id, a status, & the bytes
  `current` & `total`.

Constraints from the ADRs: the CLI is a thin cobra command rendering polished output
([ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md)); progress is typed events, apart from
logs ([ADR-0030](../../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md)); the progress lines
share one writer with the logs
([ADR-0031](../../../docs/decisions/0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md)).

## Goals / Non-Goals

**Goals:**

- A producer anywhere below `doup_core` can report a task without knowing about the CLI or about events.
- A very chatty producer can't slow a run down.
- The renderer can be developed against a scripted scenario with no Docker, network or token.

**Non-Goals:**

- The live (redrawing) renderer, `--json` output, tasks for clone, git branch inspection (already counted) or actions.
- Special handling for the proxy or reaper: both use the same Docker strategy & their pulls are reported like any other.

## Decisions

### D1. Three generic task events, with a parent & a unit

```go
type TaskID string

type TaskStarted struct {
	ID     TaskID
	Parent TaskID    // empty for a top level task
	Repo   *RepoID   // nil for a task not done for one repo, eg: an image pull
	Kind   TaskKind  // TaskPull, TaskPullPart, TaskLookup
	Label  string    // eg: `ghcr.io/brad-jones/doup-openspec/go:0.0.0-dev`, `lookup`
	Unit   TaskUnit  // UnitBytes for a pull part, UnitCount for a lookup, UnitNone for a pull
	Total  int64     // known at start, 0 if unknown or UnitNone
}

type TaskProgress struct {
	ID    TaskID
	Repo  *RepoID // as in its TaskStarted
	Done  int64
	Total int64 // 0 when unknown
}

type TaskFinished struct {
	ID   TaskID
	Repo *RepoID // as in its TaskStarted
	Err  error   // nil when it succeeded
}
```

`Kind` lets a renderer choose how to draw a task (a docker style row for a pull part, a bar for a count); `Label` is
what to print. Every task event carries its `Repo`, as
[ADR-0030](../../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md) has every event about a repo
identify it. Use only validated, credential-free image references as labels (otherwise `image`), mask configured secret
values & use local part numbers for labels. Keep raw image & layer keys private. D3 uses opaque ids so redacting two
labels to the same text cannot merge tasks.

Keep raw pull diagnostics out of events, including nested reports. Mask non-empty `bot.Secrets` values & repo
credentials in image labels, longest first. Masking a rendered line alone would leave other observers exposed.

- Keep classification in the sandbox per
  [ADR-0004](../../../docs/decisions/0004-container-runtime-behind-a-strategy.md). Give `ImagePullError` a `SafeCause()`
  returning a safe error: preserve the cancellation & deadline sentinels, map `cerrdefs.IsNotFound` to "not found",
  `IsUnauthorized`/`IsPermissionDenied` to "access denied", & use "registry request failed" for unclassified failures,
  including untyped stream errors. Never retain or wrap daemon text in that result. `Ended.Err` carries the same
  `ImagePullError` returned by `pull`. Distinguish non-pull failures first: preserve `errLocalImageMissing` & mark
  inspection failures (including local identity checks) with a private wrapping error so the safe cause is "image
  inspection failed", never a registry diagnosis. Keep cancellation & deadlines identifiable on every path.
- In core, use `errors.As` to replace chains containing an `ImagePullError` with a fresh chain for the operation, safe
  image label & `SafeCause()`; pass unrelated errors through. Apply this to the pull listener & in `plugins.go` at
  `hostLoader.LoadPlatform`/`LoadEcosystem` (lazy proxy startup) & `hostPlatform.Start`/`hostEcosystem.Start` (plugin
  startup, including writable workspaces). This preserves the enclosing repo stage, plugin & action context added by
  their callers, without retaining unsafe wrappers. `douphost.New` doesn't start containers. Tool pull errors already
  lose daemon details in `host.run`; the observer still needs the safe listener path.

A pull's own task has `UnitNone` & never gets a `TaskProgress`: its parts carry the bytes, as `docker pull`'s rows do, &
a renderer wanting an overall figure sums them. Summing in core instead would give a total that jumps whenever a part's
size becomes known.

Alternatives:

- **A typed event per kind** (`PullProgress`, `LookupProgress`, ...). Closer to ADR-0030's literal text, but the
  renderer then needs a case per kind to draw what is always a gauge, & every future producer means a new event. The
  `Kind` field keeps the kind-specific styling without a type per kind.
- **One event with a state field.** Fewer types, but invalid states (progress before start) become representable & a
  type switch is the idiomatic Go dispatch.

This extension of ADR-0030 is recorded as
[ADR-0042](../../../docs/decisions/0042-report-slow-work-as-generic-task-events.md).

### D2. The sandbox reports pulls through a plain listener, not through core's events

`doup_sandbox` must not import `doup_core`. `DockerOptions` gets `PullProgress func(PullEvent)`, where

```go
type PullEvent struct {
	Image string
	Part  string // pull-local part number, empty for Started & Ended
	Kind  PullEventKind // Started, Progress, PartDone, Ended
	Done, Total int64
	Err   error
}
```

The Docker strategy replaces `response.Wait` with a loop over the response's JSON messages (`JSONMessages`), keyed by
each message's layer `id`:

- `Started` is sent before the pull is requested, & every `Started` gets exactly one `Ended`, including when the request
  itself fails (eg: the image doesn't exist, or access is refused), with that error. `Progress` & `PartDone` always name
  a part; the pull itself only gets `Started` & `Ended`.
- Check the iterator error & the message's `Error` before inspecting status or id, as `Wait` does. Request, decode,
  transport, cancellation & daemon errors all end the pull once & return an `ImagePullError` naming the image, even
  without a listener. `JSONMessages` closes the response. Preserve `Wait`'s classification of a coded stream failure:
  use public `errhttp.ToNative` for error statuses (including 401, 403 & 404), matching the client's
  invalid-argument/internal fallbacks for unknown 4xx/5xx codes. Preserve the original stream error & message for
  sandbox callers via `Unwrap` & expose the classification via `Is`; leave uncoded errors unclassified. Do not import
  client internals.
- `Pulling fs layer` & `Waiting` are tentative: a subsequent `Already exists` means no part. Ignore cached ids, messages
  without ids, `Extracting` & unknown statuses. On `Downloading`, emit `Progress`, retaining the last byte counts when
  fields are absent (initially zero). Give each downloaded layer a pull-local part number, not the daemon's id, so the
  listener stays strategy independent.
- The first `Download complete` or `Pull complete` for a non-cached layer emits `PartDone`, even if there was no
  `Downloading`. Ignore later messages for completed parts. On clean EOF also complete any open parts. Set `Done` to the
  last known positive `Total` on completion, otherwise retain the last byte count with `Total` zero. On failure send
  only `Ended` with the error, never synthesize successful completions.

Move `ImageInspect` inside `singleflight.DoChan` with the pull, both using the strategy context. Checking outside can
leave a stale miss that triggers another request, even after a failed pull. Concurrent waiters share the inspection &
result; a request after failure can retry. Return silently on a hit & propagate inspection errors other than not-found
without starting a pull. Reject an already cancelled caller before joining. Once joined, cancelling a waiter does not
cancel the shared work. Only the shared operation calls the listener, serially for that pull; different images can
report concurrently.

Alternatives:

- **A `Runtime` method to subscribe after opening.** Flexible, but then a caller-supplied runtime could be subscribed
  twice or too late; an option at open time is simpler & the strategy never races a subscriber.
- **Pass a callback per `Start`/`Run` call.** The pull is shared between calls, so whose callback gets the stream?

`Options.Runtime` supplied by a caller is configured by that caller, so it won't report pulls through core's observer.
Factor the runtime selection out of `openLoader` with an opener argument (`doupsandbox.OpenDocker` in production). When
core opens Docker, pass the run's listener as `DockerOptions.PullProgress`. Unit tests can capture that option with a
fake opener & replay scripted events alongside repo events without needing a daemon or changing package globals. With a
supplied runtime, assert identity & that the opener is never called. `Options.Plugins` still skips runtime setup.

### D3. Core owns the task ids, the throttle & the gate

A `tasks` reporter in `doup_core` turns a `PullEvent` into task events, builds the ids (`pull:<n>`, `pull:<n>:<part
number>`, `lookup:<repo index>`), & emits through the existing observer. `n` counts all pulls started within the run, so
even a retry gets a fresh id. Keep one active pull per image. It:

- **Starts a child on the first `Progress` or `PartDone`** for its part, with the total then known, then reports its
  bytes. On `PartDone` send a known positive total if not already sent, then finish the child. For an unknown total, do
  not flush a suppressed update on completion. For a part only seen at completion with no byte data, just start & finish
  it.

- **Throttles** `TaskProgress` per task to at most one every 100ms, with no timer: an update within 100ms of the last
  one sent for its task is dropped, & the next one sent carries the latest `Done`. The first update, the first `Done ==
  Total` with `Total > 0`, & the finish always pass. Ignore duplicates at total. A chatty pull would otherwise serialise
  thousands of events through one mutex, which ADR-0030 warns about. A dropped update is harmless, as `Done` is
  cumulative. With no timer, nothing is ever sent from another goroutine or after its task's finish. Tests drive it with
  a fake clock.
- **Finishes children before their parent**: when a pull ends, any part not yet finished is finished with the pull's
  error, then the pull.
- **Ends every open task, then closes, at the run's end.** The shared pull runs on the strategy's context & can still be
  going when the last repo is done, eg: after a cancelled run, as closing the runtime cancels the pull without waiting
  for it. Just before `RunFinished`, the reporter finishes every task still open as failed with `context.Canceled`,
  children before their parent, then drops every later event, so the spec's "every task ends by the run's end" &
  "nothing after the run's end" both hold.
- **Checks & emits under one lock.** The reporter keeps its state (open tasks, the last time each was sent, whether it
  is closed) under one lock, held across the check & the emit, so an event from the pull goroutine either goes out
  before `RunFinished` or is dropped, never after it.

The lookup task is made by the repo itself, & only when it has at least one dependency: `TaskStarted` when the stage
begins with `Total` the number of dependencies, a `TaskProgress` each time a lookup returns (success or failure), &
`TaskFinished` when the stage ends, succeeded, or failed with the cancellation when the stage is cancelled. Each lookup
goroutine rechecks `ctx.Err()` immediately inside `pluginCalls.with`: cancellation & a free slot can win the same race.
If already cancelled, return without calling or counting. Otherwise count & report under one lock after `LookupVersions`
& any `UpdateAvailable`, so 39 cannot arrive after 40. Finish after `wg.Wait` using the stage's `ctx.Err()`, before any
next stage or `RepoFinished`. The throttle applies.

Alternative: **throttle in the CLI renderer.** Every observer would then have to, & the mutex would still be hammered.

### D4. Plain lines for tasks now; the live renderer later

`progress.line` gets cases for the new events: a line on `TaskStarted` & on `TaskFinished` for a top level task with no
repo (a pull), naming its label in place of an origin, & none for `TaskProgress`, for children or for a task of one repo
(a lookup), which already has its stage's line & its updates' lines. As `TaskFinished` carries the repo but not the
label or parent, `progress` remembers only displayed tasks' labels by id. On finish, print & delete a matching entry,
otherwise skip it. `doup_core` never calls it concurrently, so this needs no locking. This is the non-terminal & CI
fallback the live renderer will keep, so it is worth having on its own: a pull is no longer silent.

The live renderer (docker style rows, a bar for counts, one block per repo) is deliberately a later change, built
against D5.

### D5. A build tagged `preview-progress` command plays scripted events through the real renderer

`doup_cli/cmd/preview.go`, with `//go:build preview`, registers a hidden `preview-progress [scenario]` command. As
`root.go`'s list of subcommands is fixed, `root.go` gets a package-level `extraCommands []func(*app) *cobra.Command`,
empty in a release build, which `preview.go`'s `init` appends to & `command()` adds to the root. A scenario is a
function returning a slice of `{at time.Duration, event doupcore.Event}`; the command sleeps between events (scaled by
`--speed`, a multiplier of the playback speed, 1 by default: `2` plays twice as fast & `0` instantly) & feeds each to
`newProgress(...).observe`, exactly the observer `doup update` installs, then calls `writeReport` with a mocked
`UpdateReport`. Nothing in it opens a runtime, reads config or touches the network.

Scenarios live in `cmd/preview_scenarios.go` (same tag): `typical`, `many-repos`, `pulls`, `long-lookup`, `failed-pull`,
`failed-repo`, `nothing-to-do` & `unknown-total`, `typical` being the default when no scenario is named. They are
deterministic data, with no randomness, so a rendering can be compared before & after. A test (also tagged) asserts
every scenario is a valid event stream: starts before progress, children inside parents, a single run start & end.

Why a build tag & not a flag or a normal hidden command: the release binary stays free of development tooling & of the
mock data, the command can't be run against a real repo by mistake, & the tag costs nothing in a Go module layout that
already has `cmd/` as `package main`. A separate `main` package can't import `package main`, which rules out a second
binary.

`task run:preview-progress` builds with `-tags preview` to a temp path & runs it with `{{.CLI_ARGS}}`, like
`run:update`, & needs no Docker, token or `gh`. A second invocation with `-- --list` lists the scenarios.

Keep the ordinary untagged passes, including a `!preview` test that the command is absent. In `scripts/go-workspace.ts`
add a second pass for `./projects/doup_cli` only: `task test:unit` runs `gotestsum` with `-tags preview` & the usual
platform race flags, & `task lint` runs `golangci-lint run --build-tags preview`. Reusing the runner keeps that platform
policy & failure reporting in one place. Leave integration, tidy & release builds untagged.

Alternative: **a flag on `doup update`, eg `--mock`.** It would put mock plumbing in the real command's path. Rejected.

## Risks / Trade-offs

- [The shared pull outlives the run & emits late] → The reporter ends it as cancelled before `RunFinished` & drops
  whatever the stream reports afterwards (D3).
- [Daemons differ in the pull stream's messages] → Parts are keyed by the message's `id`; a message without one is
  ignored, & a part without byte counts has an unknown total. Unknown statuses are ignored. Covered by a unit test over
  recorded streams, & by the cold-cache integration test (task 2.3) on a fresh Linux Docker host.
- [Registries that don't report a layer's size until it starts] → `Total` is 0 (unknown) until known; a renderer treats
  it as such.
- [Mock scenarios drift from what a real run emits] → The scenario validity test (D5) checks the invariants the specs
  state, & core's tests check the stream a run reports against the same invariants.
- [Two reporters of one fact, logs & events] → Already accepted by ADR-0030. Leave diagnostic logging unchanged.

## Migration Plan

Rolling back is reverting the change: the events, the listener & the command are additive, & nothing is stored.

## Open Questions

- The scenarios' exact timings can be tuned once the live renderer exists without changing their event sequences.
