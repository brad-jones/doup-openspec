# Design

## Context

See proposal.md (Why). The relevant decisions are already accepted:

- [ADR-0002](../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md): plugins are OCI containers
  speaking JSON-RPC over stdio, so the runtime must attach to a long running container's stdin & stdout.
- [ADR-0004](../../../docs/decisions/0004-container-runtime-behind-a-strategy.md): the runtime sits behind a strategy,
  the Docker daemon first & goccy/go-linux later. This change amends it (D12).
- [ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md): one proxy per doup invocation, with each
  plugin on its own network that only it & the proxy are on. Safeguard 2 & the end to end test with real containers were
  left for this change. This change amends safeguard 2 (D12).
- [ADR-0023](../../../docs/decisions/0023-control-the-proxy-with-json-rpc-over-its-stdio.md): the host drives the proxy
  over its stdio, so the gateway's stdin & stdout must be attached.
- [ADR-0011](../../../docs/decisions/0011-log-with-slog-and-trace-with-opentelemetry.md): slog & one span around each
  container operation.
- The `doup_proxy` module (archived change `add-doup-proxy`): a session is opened on the proxy's address on the plugin's
  network & that network's prefix (`proxy/sessions`). The proxy reads its interfaces afresh on each connection & dial,
  so networks can be attached after `initialize`. It is shipped as `ghcr.io/brad-jones/doup-openspec/proxy:<VERSION>` &
  runs with `-i` & a cache dir at `/cache`.

Prior art, by the same author & free to copy:

- **doup-go** `projects/doup_container` (~1,900 lines + tests) is an intent based API over the moby client. It has
  daemon discovery with docker contexts, pulls shared with singleflight & docker CLI credentials, run to completion with
  separated output, a `Hardened` flag, a Ryuk reaper, `Prune` & labels. Its `Sandbox` is **one gateway per sandbox**:
  each plugin got its own proxy, created on the sandbox's network. That no longer fits ADR-0006.
- **goccy/go-linux** runs a Linux kernel, translated to Go, inside the process: no daemon & no cgo. `linux.Network`
  assigns members addresses & resolves them by name & alias. In-process servers can join a network (`Network.Listen`),
  `Config.Mounts` & `vm.FS` handle files, & only linux/arm64 images are supported. It shapes D3, but isn't used yet.

## Goals / Non-Goals

**Goals:**

- One API, shaped by what doup needs (a gateway, sandboxes, plugins & tools), that a second strategy can implement
  without callers changing.
- Close the two items ADR-0006 left for this change: safeguard 2, & the end to end test with real containers.
- Port doup-go's code where it is good, rather than rewriting it.

**Non-Goals:**

- The go-linux strategy, or a public interface for third party strategies.
- Knowing what the gateway is. The sandbox doesn't set `HTTPS_PROXY`, trust the CA or open sessions. The plugin host (a
  later change) does that with env, files & the reported gateway network.
- Stdin for a run to completion, TTYs, resource limits, published ports, or exec into a running container.
- Running doup's integration tests anywhere but Linux. The module builds everywhere.

## Decisions

### D1. Module layout

```text
projects/doup_sandbox/               library
├── lib.go                           OpenDocker, OwnerOf, the re-exported types & errors
├── README.md
├── src/
│   ├── runtime.go                   Runtime: the strategy agnostic front end (D3)
│   ├── strategy.go                  the internal strategy interface (D3)
│   ├── spec.go                      Spec, Mount, File, validation, env de-dup, capability policy (D4)
│   ├── process.go                   Process: stdio, Wait, Done, Stop (D7)
│   ├── run.go                       Run, built on start: collect, ExitError (D7)
│   ├── gateway.go, sandbox.go       Gateway & Sandbox (D2, D5)
│   ├── output.go                    splitting output into lines
│   ├── errors.go, span.go           typed errors; spans & logging (D10)
│   ├── owner_unix.go, owner_other.go
│   ├── docker*.go                   the Docker strategy: client & version, host discovery, images, containers,
│   │                                files, networks, labels, reaper, prune (D5, D6, D8, D9)
│   └── fake_strategy_test.go        an in-memory strategy for the front end's unit tests (D11)
└── tests/                           own module: integration & end to end tests (D11)
    └── probe/main.go                a static helper put into containers as a File
```

The Docker strategy lives in `src/` as `docker_*.go` files, because the module rules make `src/` a single package.
**Rejected:** a module per strategy (`doup_sandbox_docker`). It would force the strategy interface to be public & the
front end to be split from its only implementation. Where go-linux lives is left to its change (Open Questions).

Dependencies: `github.com/moby/moby/client` & `.../api`, `github.com/docker/go-sdk/context` & `.../config`,
`golang.org/x/sync` & `go.opentelemetry.io/otel` (trace API only). It depends on no other doup module.

### D2. The intent based API

Callers name what they want, never how. The public surface, as a sketch:

```go
rt, err := doupsandbox.OpenDocker(ctx, doupsandbox.DockerOptions{Logger: logger, Reaper: doupsandbox.ReaperOptions{}})
defer rt.Close(context.WithoutCancel(ctx))

gw, err := rt.StartGateway(ctx, doupsandbox.GatewaySpec{
    Alias: "doup-proxy",
    Spec: doupsandbox.Spec{Image: proxyImage, Command: []string{"--cache-dir", "/cache"}, ReadOnlyRoot: true,
        User: doupsandbox.OwnerOf(cacheDir), Mounts: []doupsandbox.Mount{{Source: cacheDir, Target: "/cache"}}},
})
// gw.Stdin() & gw.Stdout() carry the proxy's management interface (ADR-0023).

sb, err := rt.NewSandbox(ctx, doupsandbox.SandboxSpec{Gateway: gw})  // Gateway: nil makes an offline sandbox
network, ok := sb.GatewayNetwork()                                    // netip.Prefix, eg: 172.18.0.2/16
plugin, err := sb.Start(ctx, doupsandbox.Spec{Image: pluginImage,
    Env:   []string{"HTTPS_PROXY=http://doup-proxy:3128"},
    Files: []doupsandbox.File{{Path: "/etc/doup/ca.pem", Content: caPEM}}})
// plugin.Stdin() & plugin.Stdout() carry the plugin's JSON-RPC; its stderr goes to Spec.Output.
result, err := sb.Run(ctx, toolSpec)                                  // a tool the plugin runs
code, err := plugin.Wait(ctx); err = plugin.Stop(ctx); err = sb.Close(ctx)
report, err := rt.Prune(ctx)                                          // leftovers of earlier runs
```

- `Spec` replaces doup-go's `Network` & `Hardened` fields. There is no network to choose, because where a container runs
  decides that: the gateway has the outside network, & everything else is in a sandbox. Hardening is always on (D4),
  with `Capabilities` & `ReadOnlyRoot` added. `Files` is new (D6).
- `Process` (`Stdin`, `Stdout`, `Done`, `Wait`, `Stop`) is shared by a started plugin & the gateway. `Gateway` embeds it
  & adds its alias.
- `SandboxSpec.Gateway` is an explicit reference, not "whatever gateway the runtime has", so an offline sandbox is
  something a caller asks for, not something that happens when the gateway is missing.
- `GatewayNetwork` returns the gateway's address together with the sandbox network's prefix, which is exactly what
  `sessions.open` takes.
- `Prune` is a runtime method that every strategy has. A strategy with nothing that can outlive the process (go-linux)
  returns an empty report.

**Rejected:** porting doup-go's API as is (`Engine.Run` with `NetworkDirect`, `NewSandbox` with its own gateway). It
would mean one proxy per plugin, against ADR-0006, & it would let a container have unrestricted network access by
setting a field.

### D3. A front end over an internal strategy

`Runtime` is a concrete type holding an unexported `strategy`. The front end owns everything that must be the same for
every strategy:

- validation & the capability policy (D4), so an invalid description never reaches a strategy;
- env de-duplication, defaults & the 5 second stop grace period;
- tracking what is open, for `Close` & the "closed" errors;
- building `Run` from `start` (D7);
- spans & logs (D10).

The strategy only does primitives, sketched as:

```go
type strategy interface {
    name() string
    ensureImage(ctx context.Context, ref string) error
    newNetwork(ctx context.Context) (network, error)           // isolated: no route out, no host address
    start(ctx context.Context, spec *Spec, at placement, stdout, stderr io.Writer) (container, error)
    join(ctx context.Context, gw container, n network, alias string) (netip.Prefix, error)
    leave(ctx context.Context, gw container, n network) error
    removeNetwork(ctx context.Context, n network) error
    prune(ctx context.Context) (PruneReport, error)
    close(ctx context.Context) error
}
// container: stdin() io.WriteCloser, exited() <-chan exit, drained() <-chan struct{} & remove(ctx).
// placement: the gateway's outside network, or a sandbox's network; & whether stdin is attached.
```

`start` writes the files, attaches & starts the container, & writes its stdout & stderr to the given writers from one
goroutine, as doup-go did, so `Spec.Output` is called from one goroutine per container. `drained` says all of it has
been written. Each primitive maps onto go-linux too: a network is a `linux.Network` (`Internal` equivalent: no `Connect`
rules), join is `NetworkConfig.Aliases`, files are written through `vm.FS`, & the gateway's route out is its `Network`
rules. That mapping is checked here only on paper. If the go-linux change finds a gap, it changes this internal
interface, not the public API. **Rejected:** a public `Strategy` interface. It would freeze these primitives before the
second strategy exists to test them.

### D4. Hardening policy

Every container, the gateway included, is created with `CapDrop: ["ALL"]`, `CapAdd: <granted>` & `SecurityOpt:
["no-new-privileges"]`. It is never `Privileged`, & keeps the daemon's default seccomp & AppArmor profiles, which `Spec`
has no field to change. The front end rejects a granted capability of `NET_RAW`, `NET_ADMIN` or `ALL`,
case-insensitively & with or without a `CAP_` prefix, as an `*InvalidSpecError`. Other capability names are passed to
the strategy as given, upper-cased & without the prefix.

`NET_ADMIN` is forbidden, not only `NET_RAW`. With `NET_ADMIN`, a container in sandbox `a` can add an address in `b`'s
prefix to its own interface & a route to the proxy's address on `b`. Linux accepts a packet for any of its addresses on
any interface, so the proxy would see local `b` & peer in `b` & attribute the connection to `b`, which defeats safeguard
1 without raw sockets. `SYS_ADMIN` was considered too. It lets a container create new namespaces, but changing an
existing network namespace needs `NET_ADMIN` in the user namespace that owns it, so it is left grantable.

`ReadOnlyRoot` defaults to false, because tools write to their homes & caches. The plugin host sets it for the gateway.

### D5. Gateway & sandbox networks on Docker

- **Gateway**: created on the daemon's default `bridge` network, its route out, with stdin opened & attached. It joins
  no sandbox until one asks for it.
- **Sandbox**: a new `bridge` network named `doup-<random>`, `Internal: true`, with
  `com.docker.network.bridge.gateway_mode_ipv4` & `_ipv6` set to `isolated`. The host then has no address on it, which
  needs Engine 28. Joining connects the running gateway with its alias (`NetworkConnect` with `Aliases`), then inspects
  it. The gateway's IPv4 address on the network (IPv6 when it has no IPv4) & the network's subnet bits make the reported
  prefix.
- Docker allocates subnets from its address pools & never hands out overlapping ones, so open sandboxes never overlap,
  as `proxy/sessions` requires.
- **Offline**: the same kind of network, with the gateway never joined.
- **Close** removes the sandbox's containers, force-disconnects the gateway, then removes the network.

**Rejected:** `NetworkMode: none` for offline sandboxes. Containers in the sandbox couldn't reach each other, & the
sandbox would behave differently with & without a gateway.

### D6. Files

After the container is created & before it starts, the Docker strategy writes files with `CopyToContainer` at `/`. It
sends an in-memory tar holding each file (owned by `0:0`, with its mode) & its missing parent directories. The daemon
refuses to copy onto a read-only root filesystem, so the front end rejects files together with `ReadOnlyRoot`.

**Rejected:** bind mounting temp files. That leaves files on the host & depends on Docker Desktop's file sharing.
**Rejected:** passing content through env, which has size limits & shows in `docker inspect`.

### D7. Processes & runs

Ported from doup-go's `run.go` & its gateway handling:

- The Docker strategy waits on & attaches to every container before it starts (`ContainerWait` with `next-exit`, then
  `ContainerAttach`), so neither its exit nor any of its output is missed. `stdcopy` splits stdout from stderr.
- **Start**: stdin is opened (`OpenStdin`, `StdinOnce`) & attached. Stdout is an `io.Pipe` the caller must read, so back
  pressure reaches the container rather than growing a buffer. Stderr is split into lines for `Spec.Output`.
- **Run**: built on `start` with stdin not opened. Both streams are collected into buffers (& lines to `Spec.Output`),
  then it waits. A non-zero exit becomes an `*ExitError` holding the `Result`. When ctx is done, the container is killed
  & `ctx.Err()` returned.
- **Stop**: closes stdin (`CloseWrite`), waits up to 5 seconds, kills, removes.
- Removal always runs with `context.WithoutCancel`, bounded to 30 seconds. A failure is logged as a warning & doesn't
  fail the call.
- Containers are named `doup-<role>-<random>`, with roles `gateway`, `process` & `job`. The reaper is
  `doup-reaper-<session>` (D9).

### D8. Daemon, credentials & engine version

`host.go` (`DOCKER_HOST`, TLS env, contexts via the go-sdk, the default socket) & `images.go` (singleflight pulls with
the docker config's credentials) are ported as is. A digest reference is pulled & run as given. The Engine 28 check
moves from `NewSandbox` to `OpenDocker`, because every container but the gateway now runs in a sandbox, so a runtime is
of no use without it.

### D9. Cleanup

Ported as is: explicit removal (D7), the Ryuk reaper (`docker.io/testcontainers/ryuk:0.14.0`, its line protocol, socket
path worked out from the daemon's address, `ReaperOptions`), & `Prune` (sessions without a running reaper, except its
own). Labels are `dev.doup.managed`, `dev.doup.session`, `dev.doup.role` & `dev.doup.reaper`. The reaper starts lazily
with the first container or network, as in doup-go.

The reaper is the one container D4 doesn't apply to: no `Spec` describes it, it needs the daemon's socket, & it may run
privileged (`ReaperOptions.Privileged`). It carries `dev.doup.reaper=<session>` instead of `dev.doup.session`, so it
never reaps itself & `Prune` can tell which sessions are live.

### D10. Tracing & logging

Spans follow `doup_git`'s `span.go` (`otel.Tracer`): `sandbox.pull`, `sandbox.gateway.start`, `sandbox.create`,
`sandbox.close`, `sandbox.start` & `sandbox.run`. They carry the strategy, the image & the outcome (the exit code for a
run). `DockerOptions.Logger` (discarded when nil) gets the warnings, with ctx. Env values, file contents & output are
never put in spans or logs. The output callback decides what to do with output.

### D11. Testing

- **Unit** (`src/`, no daemon): validation & the capability policy for each invalid description scenario; env de-dup;
  output lines; the fake strategy driving the front end (Run collecting, ExitError, Stop's grace period, Close's order,
  the "closed" errors, invalid descriptions never reaching the strategy); Docker translations (`Spec` → create options:
  `CapDrop`, `CapAdd`, `no-new-privileges`, `ReadonlyRootfs`, labels, the files tar); host discovery; pulls against a
  fake daemon; the reaper protocol.
- **Integration** (`tests/`, a real daemon, `busybox:stable`): one test per scenario in `sandbox/containers`,
  `sandbox/isolation` & `sandbox/docker`. They skip without a reachable daemon, unless `CI` is set (then they fail), &
  each checks it left nothing labelled with its session behind. The reaper test SIGKILLs a helper process (the test
  binary, via `TestMain`) as in doup-go. Isolation uses an HTTP server on every host interface & a listener in another
  sandbox.
- **Probe**: `tests/probe` is a small static Go program that `TestMain` builds (`CGO_ENABLED=0`, `GOOS=linux`, the
  host's arch). The tests put it into containers as a `File`. It reports in JSON its effective capabilities & whether
  each of these fails: a raw socket, adding an address or route over netlink, & a TCP connect to a given address. So the
  tests don't depend on what tools an image happens to have.
- **ADR-0006 end to end** (`tests/proxy_e2e_test.go`): it starts the proxy image (`0.0.0-dev`, skipped without it unless
  `CI` is set) as the gateway & drives it with `doup_proxy`'s public peer (`initialize`, then `sessions.open` on two
  sandboxes with their reported networks). The probe in sandbox `a` must fail to open a raw socket, to add an address in
  `b`'s prefix or a route to it, & to connect to the proxy's address on `b`. An HTTP request through `doup-proxy:3128`
  to a denied host must be reported by `host.request` under session `a`. That proves attribution without internet
  access. The tests module requires `doup_proxy` through a `replace`, so `task tidy` carries its dependencies (go-tidy
  rule).
- `test:integration` runs `task build:doup_proxy:image` first, when `docker info` succeeds (a task `if:`).

### D12. ADR amendments

Made in place with the `adr` skill, as earlier changes did with accepted ADRs:

- **ADR-0004**: the abstraction is the `doup_sandbox` module, not `doup_container`. Its API is intent based (a gateway,
  sandboxes, start & run), with the strategy internal. Link this change.
- **ADR-0006**: safeguard 2 also forbids granting `NET_ADMIN` & running privileged, with D4's reason. The Confirmation
  end to end test also covers adding an address & a route. More Information notes that this change landed safeguard 2 &
  the test.

No new ADR. The intent based API & the hardening are refinements of these two decisions, not new ones.

## Risks / Trade-offs

- [Engine 28+ is required for any use] → Checked at open with a clear `*EngineTooOldError`. Engine 28 shipped in early
  2025, & Docker Desktop has carried it since.
- [Docker's default address pools hold ~31 networks, so a run with more plugins than that open at once fails to create a
  sandbox] → Sandboxes are closed as each plugin finishes. The daemon's error is wrapped with what was being done, & the
  README points at `default-address-pools`.
- [Dropping every capability breaks tools that expect root's, eg: `chown` or `apt`] → Callers grant what a tool needs
  explicitly, as ADR-0006 accepted. Only the network capabilities are off limits.
- [The moby client is `v0.x` & the go-sdk modules are alphas] → Pinned, & only this module changes with them.
- [D3's mapping to go-linux is untested] → The strategy interface is internal, so the go-linux change can reshape it
  without touching callers or specs. Its known limits (arm64 images only, its own kernel per machine) are noted for that
  change.
- [The reaper mounts the daemon's socket, ie: root equivalent on the host] → Ryuk's own image, never a plugin, &
  `ReaperOptions.Disabled` for those who don't want it, as in doup-go.
- [The end to end test needs the proxy image] → `test:integration` builds it when a daemon is reachable. CI sets `CI`,
  so the test can't silently skip there.

## Migration Plan

A new module only. Rolling back means removing `projects/doup_sandbox`, its `go.work` entries & the `test:integration`
step, & reverting the two ADR amendments.

## Open Questions

- Should the go-linux strategy live in this module, behind a build tag, or in a module of its own? A machine embeds a
  translated kernel, so binaries that don't want it may want to leave it out. That is for the go-linux change to decide.
  Nothing here depends on the answer.
