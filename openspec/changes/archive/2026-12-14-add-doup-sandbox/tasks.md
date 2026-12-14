# Tasks

## 1. Decisions

- [x] 1.1 Use the `adr` skill to amend [ADR-0004](../../../docs/decisions/0004-container-runtime-behind-a-strategy.md)
      in place, per design D12. The chosen option & its prose name the `doup_sandbox` module (not `doup_container`). Add
      that its API is intent based: one gateway, sandboxes only the gateway can be reached from, start & run, with the
      strategy internal. Note that doup-go's API is reshaped for ADR-0006's one shared proxy, & link this change. Verify
      `pixi run -- dprint check docs/decisions/*.md` passes.
- [x] 1.2 Use the `adr` skill to amend [ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md) in
      place, per design D4 & D12. Safeguard 2 also says `NET_ADMIN` can never be granted & no container runs privileged,
      with the reason: with `NET_ADMIN`, a container can add another network's address & a route & pass safeguard 1's
      peer check. Extend the Confirmation's end to end test to adding an address & a route. Note in More Information
      that `add-doup-sandbox` lands safeguard 2 & the test. Verify `dprint check` passes & the index row titles in
      `docs/decisions/README.md` still match.

## 2. Module scaffolding

- [x] 2.1 Create the library module `projects/doup_sandbox` (`go mod init
      github.com/brad-jones/doup-openspec/projects/doup_sandbox`) & its tests module `projects/doup_sandbox/tests`, &
      register both with `go work use`, per design D1 & the Go module rules. Verify `go work edit -json` lists both.
- [x] 2.2 `go get` the moby client & api, docker go-sdk `context` & `config`, `golang.org/x/sync` &
      `go.opentelemetry.io/otel` at the versions doup-go's `doup_container` pins (or newer patch releases). Run `pixi
      run -- task tidy` after the first code imports them. Verify `go mod why google.golang.org/grpc` in the module
      finds no path.
- [x] 2.3 Add `projects/doup_sandbox/README.md` with its purpose, requirements (Docker Engine 28+, Linux containers) & a
      layout table. Each later group fills in its own section. Verify `dprint check` passes.
- [x] 2.4 Add `tests/helpers_test.go`. It holds a daemon check that skips without a reachable daemon unless `CI` is set
      (then it fails), a helper that opens a runtime & on cleanup asserts nothing labelled with its session is left, &
      `busybox:stable` as the test image. Add `tests/probe/main.go`, a static program per design D11. It prints JSON:
      its effective uid & capabilities, & whether a raw socket, adding an address or route over netlink (target from
      flags) & a TCP connect (target from a flag) each fail, & with what. Have `TestMain` build it (`CGO_ENABLED=0`,
      `GOOS=linux`, the host's arch) into a temp dir. Verify `go vet ./projects/doup_sandbox/tests/...` passes.

## 3. Descriptions & policy (`sandbox/containers`, `sandbox/isolation`)

- [x] 3.1 In `src/spec.go` & `src/errors.go`, add `Spec` (Image, Entrypoint, Command, Env, WorkingDir, User, Mounts,
      Files, Capabilities, ReadOnlyRoot, Output), `Mount`, `File` (Path, Content, Mode defaulting to `0644`), `Stream`,
      `Result` & the typed errors: `*DaemonUnreachableError`, `*EngineTooOldError`, `*ImagePullError`,
      `*InvalidSpecError`, `*ExitError` & `ErrClosed`. Port doup-go's `spec.go` & `errors.go`, dropping `Network` &
      `Hardened` (design D2). Verify the module builds with `CGO_ENABLED=0`.
- [x] 3.2 Implement validation, per design D4: no image, a bad env entry, a relative mount source or target, file path
      or working dir, files with `ReadOnlyRoot`, & a granted `NET_RAW`, `NET_ADMIN` or `ALL` (any case, with or without
      `CAP_`). Each gives an `*InvalidSpecError` naming the offender. Also normalise granted capability names &
      de-duplicate env (the last value wins). Verify table tests in `src/spec_test.go` cover each invalid description &
      env scenario of the delta specs.
- [x] 3.3 Port `output.go` (line splitting for `Spec.Output`) with its tests. Verify `src/output_test.go` passes,
      including a final line without a newline.

## 4. The strategy agnostic front end (`sandbox/runtime`, `sandbox/containers`, `sandbox/isolation`)

- [x] 4.1 Add `src/strategy.go` with the internal `strategy`, `container` & `network` interfaces & `placement`, per
      design D3. Add `src/fake_strategy_test.go`, an in-memory strategy whose containers are scripted (exit codes,
      output, ignoring stdin EOF) & which records every call. Verify `go vet` passes.
- [x] 4.2 Add `src/runtime.go`: `Runtime` (tracking open sandboxes, the gateway & processes; `Close` idempotent, in the
      order processes → sandboxes → gateway → strategy; `ErrClosed` afterwards) & `Prune` delegating to the strategy.
      Add `src/span.go` for spans & warnings, following `doup_git`'s `span.go` (design D10). Verify fake strategy tests
      cover "Sandbox left open", "Use after close", closing twice & that invalid descriptions never reach the strategy.
- [x] 4.3 Add `src/process.go` (`Process`: `Stdin`, `Stdout`, `Done`, `Wait`, `Stop` with the 5 second grace) &
      `src/run.go` (`Run` built on start: collecting stdout & stderr, lines to `Output`, `*ExitError`, ctx errors after
      kill & remove; removal on `context.WithoutCancel` bounded to 30s, logged on failure), per design D7. Verify fake
      strategy tests cover "Success", "Non-zero exit", "Cancelled run", "Removal fails", "Exits on end of input",
      "Ignores end of input" (with a short injectable grace) & that no span or log holds an env value.
- [x] 4.4 Add `src/gateway.go` (`GatewaySpec`, `Gateway` embedding `Process`, at most one per runtime) &
      `src/sandbox.go` (`SandboxSpec`, `Sandbox` with `GatewayNetwork`, `Start`, `Run` & `Close`: kill its containers,
      leave the gateway, remove the network). Verify fake strategy tests cover "Second gateway", "Offline sandbox"
      reporting no network, & "Close with a running process".

## 5. Docker: daemon, version & images (`sandbox/docker`, `sandbox/runtime`)

- [x] 5.1 Port doup-go's `host.go` (`DOCKER_HOST` with TLS env, contexts, the default socket, `ssh://` refused) with its
      tests. Add `src/docker.go` with `DockerOptions`, `ReaperOptions` & `openDocker`: connect, ping (else
      `*DaemonUnreachableError` with the host), check Engine 28+ (else `*EngineTooOldError`, ported from `version.go`) &
      a random session. Verify `src/docker_host_test.go` covers "Current context" & a version table test covers "Old
      engine".
- [x] 5.2 Port `images.go` as `src/docker_images.go`: singleflight pulls with the docker config's credentials, digest
      references as given, `*ImagePullError`, warnings logged with ctx. Verify its fake daemon tests cover "Concurrent
      pulls of one image", "Missing image" & "Credential helper".
- [x] 5.3 Re-export `OpenDocker`, `DockerOptions`, `ReaperOptions`, `Runtime`, the spec types & the errors from
      `lib.go`, with no logic. Document opening a runtime & the errors table in the README. Verify an integration test
      in `tests/runtime_test.go` opens & closes a runtime against the local daemon, & covers "Unreachable daemon" (an
      unused `DOCKER_HOST`).

## 6. Docker: containers (`sandbox/containers`, `sandbox/isolation` hardening)

- [x] 6.1 Add `src/docker_containers.go`: translating a `Spec` & `placement` into create options, per design D4 & D7.
      That means `CapDrop: ALL`, `CapAdd`, `no-new-privileges`, `ReadonlyRootfs`, bind mounts, labels
      (`src/docker_labels.go`) & `doup-<role>-<random>` names. Verify `src/docker_containers_test.go` checks those
      options for a job, a process & the gateway, & that `Privileged` is never set.
- [x] 6.2 Write files with an in-memory tar (parents, `0:0`, mode) through `CopyToContainer` before start (design D6).
      Then wait, attach (stdin for processes only), `stdcopy`, start, & remove with `WithoutCancel`. Verify a unit test
      checks the tar's entries, & `tests/containers_test.go` covers every `sandbox/containers` scenario against the
      daemon, including "CA certificate", "Executable file" & "Streaming output".
- [x] 6.3 Port `owner_unix.go` & `owner_other.go` (`OwnerOf`) & re-export it. Add `tests/hardening_test.go`, using the
      probe as a `File`, for "No capabilities by default", "Granted capability", "Setuid binary" (in one container,
      granted only `SETUID` & `SETGID`: the probe copies itself setuid-root to `/tmp`, drops to uid `65534` & execs the
      copy, which must report euid `65534`), "NET_RAW asked for" & "Raw socket". Document hardening in the README.
      Verify the tests pass against the daemon.

## 7. Docker: gateway & sandboxes (`sandbox/isolation`)

- [x] 7.1 Add `src/docker_networks.go`, per design D5: start the gateway on `bridge` with stdin attached; create
      `doup-<random>` internal networks with isolated IPv4 & IPv6 gateway modes & labels; join the gateway with its
      alias & return its address with the subnet's bits; leave (force disconnect); remove. Verify a unit test covers the
      prefix built from an inspected endpoint (IPv4, then IPv6 only).
- [x] 7.2 Re-export `GatewaySpec`, `Gateway`, `SandboxSpec`, `Sandbox` & `Process`. Add `tests/sandbox_test.go` with an
      HTTP server on every host interface, a listener in another sandbox & the probe. It covers "Gateway reaches the
      network", "No route out", "Host unreachable", "Other sandboxes unreachable", "Gateway by alias", "Gateway's
      address on another sandbox", "Gateway network", "No overlap", "Offline sandbox", "Taking another network's
      address" & "Close with a running process". Verify the tests pass against the daemon.
- [x] 7.3 Document the gateway, sandboxes & `GatewayNetwork` (with the `sessions.open` example & address pool
      exhaustion) & concurrency in the README. Verify `dprint check` passes.

## 8. Docker: cleanup (`sandbox/docker`)

- [x] 8.1 Port `reaper.go` (Ryuk `0.14.0`, its line protocol, socket path, `ReaperOptions`, lazy start, warning on
      failure, named `doup-reaper-<session>`) & `prune.go` (as the strategy's `prune`), with their unit tests. Verify
      `src/docker_reaper_test.go` passes & covers "Reaper can't start".
- [x] 8.2 Add `tests/reaper_test.go` & `tests/prune_test.go`, ported from doup-go with a gateway & a sandbox in the
      helper process. They cover "doup is killed", "Disabled reaper", "Prune after a crash without a reaper", "Live runs
      are left alone" & "Finding doup's containers". Document cleanup & labels in the README. Verify the tests pass
      against the daemon.

## 9. ADR-0006 end to end (`sandbox/isolation`, `proxy/sessions`)

- [x] 9.1 Require `doup_proxy` in the tests module through a `replace` (`../../doup_proxy`) & run `task tidy`. Add
      `tests/proxy_e2e_test.go`, per design D11. It runs the proxy image as the gateway (`--cache-dir /cache`, a temp
      cache dir, `ReadOnlyRoot`), drives it with `doup_proxy`'s peer (`initialize`, `sessions.open` for sandboxes `a` &
      `b` on their reported networks) & runs the probe in `a`. It asserts that a raw socket, adding an address in `b`'s
      prefix, adding a route to it & connecting to the proxy's address on `b` all fail. A request through
      `doup-proxy:3128` to a denied host must be reported by `host.request` with session `a`. Skip without the image
      unless `CI` is set. Verify it passes after `pixi run -- task build:doup_proxy:image`.
- [x] 9.2 Make `test:integration` in `Taskfile.yaml` run `task build:doup_proxy:image` first, behind `if: docker info`
      (design D11). Verify `pixi run -- task test:integration` builds the image & runs the end to end test.

## 10. Verification

- [x] 10.1 Run `pixi run -- task lint` (tidy check, golangci-lint & dprint over every module) & `pixi run -- task test`.
      Verify both pass.
- [x] 10.2 Run `CGO_ENABLED=0 go build ./...` in `projects/doup_sandbox`, & cross-build it for `darwin` & `windows`.
      Verify all succeed.
- [x] 10.3 Run `pixi run -- openspec validate add-doup-sandbox --strict`. Check that every scenario in the four delta
      specs is named in, or commented on, a test. Verify validation passes.

## Workflow follow-up

- Archive the change once implemented & reviewed, after checking the ADR amendments are in & the ADR index is current.
