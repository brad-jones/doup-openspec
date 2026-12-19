# doup_sandbox

The containers doup needs, behind one small **intent based** API, so the rest of doup never deals with a container
runtime itself. Callers say what they want: a **gateway** that can reach the network (doup's proxy), a **sandbox** per
plugin that can only reach that gateway, & a plugin **started** in it or a tool **run** to completion in it. No
runtime's ids, networks or types ever leak out, so the runtime behind it is a **strategy**
([ADR-0004](../../docs/decisions/0004-container-runtime-behind-a-strategy.md)). Today the only strategy talks to the
Docker daemon. One backed by [goccy/go-linux](https://github.com/goccy/go-linux) is planned.

It is ported from
[doup-go's `doup_container`](https://github.com/brad-jones/doup-go/tree/master/projects/doup_container), reshaped for
one shared proxy ([ADR-0006](../../docs/decisions/0006-share-one-proxy-across-plugins.md)). doup-go gave each sandbox a
gateway of its own, where here one gateway joins every sandbox.

## Requirements

- A Docker daemon running **Docker Engine 28 or newer** (for isolated bridge gateways, which keep the host off a
  sandbox's network), with Linux containers. Opening a runtime fails with an `*EngineTooOldError` otherwise.
- The module must keep building with `CGO_ENABLED=0`, so doup cross-compiles easily. Tests may use cgo (eg: `-race`).

## Usage

```go
import doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"

// Once per doup run.
rt, err := doupsandbox.OpenDocker(ctx, doupsandbox.DockerOptions{Logger: logger})
defer rt.Close(context.WithoutCancel(ctx)) // removes anything of this runtime's still around

// The gateway: doup's proxy, the only container with a route out, driven over its stdin & stdout (ADR-0023).
gateway, err := rt.StartGateway(ctx, doupsandbox.GatewaySpec{
	Alias: "doup-proxy", // what containers in a sandbox reach it by
	Spec: doupsandbox.Spec{
		Image:        proxyImage,
		Command:      []string{"--cache-dir", "/cache"},
		User:         doupsandbox.OwnerOf(cacheDir),
		Mounts:       []doupsandbox.Mount{{Source: cacheDir, Target: "/cache"}},
		ReadOnlyRoot: true,
		Output:       func(_ doupsandbox.Stream, line string) { logger.Debug(line) }, // its stderr
	},
})
// gateway.Stdin() & gateway.Stdout(), eg: joined into the stream doup_proxy's NewPeer takes.

// A sandbox per plugin, that the gateway joins.
sandbox, err := rt.NewSandbox(ctx, doupsandbox.SandboxSpec{Gateway: gateway})
defer sandbox.Close(context.WithoutCancel(ctx))
network, _ := sandbox.GatewayNetwork() // eg: 172.18.0.2/16, exactly what the proxy's sessions.open takes

// The plugin: a long running process speaking JSON-RPC over its stdio.
plugin, err := sandbox.Start(ctx, doupsandbox.Spec{
	Image: pluginImage,
	Env:   []string{"HTTPS_PROXY=http://doup-proxy:3128", "SSL_CERT_FILE=/etc/doup/ca.pem"},
	Files: []doupsandbox.File{{Path: "/etc/doup/ca.pem", Content: caCertPEM}},
})
// plugin.Stdin() & plugin.Stdout(); its stderr goes to Spec.Output. plugin.Wait, plugin.Done, plugin.Finished &
// plugin.Stop.

// A tool the plugin asked for: run to completion, in the plugin's sandbox.
result, err := sandbox.Run(ctx, doupsandbox.Spec{
	Image:      "docker.io/library/rust:slim",
	Command:    []string{"cargo", "update"}, // argv, there's no implicit shell
	WorkingDir: "/workspace",
	User:       doupsandbox.OwnerOf(workspace), // so what it writes stays the workspace owner's
	Mounts:     []doupsandbox.Mount{{Source: workspace, Target: "/workspace"}},
})
var exit *doupsandbox.ExitError
switch {
case err == nil:
	// result.Stdout & result.Stderr, collected separately
case errors.As(err, &exit):
	// a non-zero exit: exit.ExitCode, exit.Stdout, exit.Stderr
case errors.Is(err, context.DeadlineExceeded):
	// ctx's deadline passed: the container was killed & removed
}
```

The sandbox doesn't know what its gateway is: the caller points plugins at it (eg: `HTTPS_PROXY`), gives them its CA (a
`File`) & opens a proxy session on `GatewayNetwork()`. Close the proxy's session before closing the sandbox.

### Containers

A `Spec`:

| Field          | Is                                                                                                     |
| -------------- | ------------------------------------------------------------------------------------------------------ |
| `Image`        | Required. By tag, digest or both, or a local image ID. Pulled when missing (see below).                |
| `Entrypoint`   | Overrides the image's entrypoint when not empty.                                                       |
| `Command`      | The argv given to the entrypoint, the image's default when empty.                                      |
| `Env`          | `KEY=value`. A repeated key's last value wins, so appending to a caller's `Env` forces a value.        |
| `WorkingDir`   | Absolute, the image's default when empty.                                                              |
| `User`         | `uid[:gid]` or a name the image knows, see `OwnerOf`.                                                  |
| `Mounts`       | Host paths (absolute & existing) bound into the container, optionally read-only.                       |
| `Files`        | Bytes written at absolute paths in the container before it starts (mode `0644` unless given), as root. |
| `Capabilities` | The only Linux capabilities it gets, see [Hardening](#hardening).                                      |
| `ReadOnlyRoot` | Makes the root filesystem read-only. Can't be used with `Files`, as the daemon can't write them then.  |
| `Output`       | Called with every line written, as it's written. A started process only sends it stderr.               |

A description is checked before anything is pulled or created, failing with an `*InvalidSpecError` naming what's wrong.

- **`Sandbox.Run`** blocks until the container exits & always removes it, however it ended. Its stdin is empty. Bound it
  with ctx (eg: 30 minutes, the pull included): once ctx is done the container is killed & removed, & `ctx.Err()`
  returned.
- **`Sandbox.Start`** (& `StartGateway`) returns once the container is running, with its stdin & stdout attached: ctx
  only bounds starting it. Its stdout **must be read**, or it blocks once it has written enough & isn't removed once it
  exits. `Wait` gives its exit code, `Done` is closed once it exits. `Finished` is closed once it has exited _and_ its
  output has ended: every line of its stderr, a last one without a newline included, has gone to `Output`, & its stdout
  has ended. Wait on `Finished` rather than `Done` to report what a process wrote before it died. `Stop` closes its
  stdin, gives it 5 seconds to exit, kills it if it hasn't & removes it. A process that exits on its own is removed once
  its stdout has been read to the end.

Images are pulled once, even when many calls want the same image at once. Credentials come from the docker config like
the docker CLI's (`auths`, `credsStore` & `credHelpers`, ie: `docker login` & credential helpers), a registry without
any is pulled from anonymously.

**Pull progress.** `DockerOptions.PullProgress` is a listener told how each pull is going, with `PullEvent`s:
`PullStarted`, then for each downloaded part (numbered within its pull in `Part`) `PullProgress` with the bytes `Done`
of `Total` (0 while unknown) & one `PullPartDone`, then `PullEnded` with the pull's `Err` when it failed. Every
`PullStarted` gets one `PullEnded`, even when the request is refused. Parts the daemon already had are not reported, nor
is an image already present or a local image ID. The listener is called one event at a time for a pull, but pulls of
different images (eg: a plugin's & a tool's) may report at once, so it must be safe for that. A caller giving up on a
pull doesn't stop it, as others may wait on it: it is reported until it ends. Without a listener pulls behave the same.

A failed pull's `*ImagePullError` keeps the daemon's own error for callers of the runtime, which may hold credentials.
Its `SafeCause()` is a replacement with none of that text, fit to show or report: cancellation & deadlines as they are,
"not found", "access denied", "registry request failed", "image inspection failed" or a missing local image.

**Local images.** `Runtime.LocalImage(ctx, ref)` gives the local identity of the image the runtime has for `ref`, eg:
one built with `docker build` & never pushed: a content digest (`sha256:` & 64 hex chars, the Docker strategy's image
ID), with `ok` false when the runtime doesn't have it. It never pulls. A `Spec`'s `Image` may be such an ID
(`IsLocalImageID`), which runs exactly that image & is never pulled: once the runtime no longer has it, eg: it was
removed, or lost its tag & was cleaned up, the call fails with an `*ImagePullError` naming it. An identity never comes
to name another image when its tag is moved.

**Image labels.** `Runtime.ImageLabels(ctx, image)` gives the labels of an image, a reference or a local identity, eg:
the `dev.doup.notes.<name>` labels an ecosystem plugin declares its notes plugins with. It pulls the image first when
the runtime doesn't have it, sharing that pull with containers of the image, & never pulls a local identity. A failed
pull or inspection is an `*ImagePullError`, & an image without labels has none.

### Hardening

Every container, the gateway included, drops **every** Linux capability (`--cap-drop ALL`) & can't gain privileges
(`no-new-privileges`, so a setuid binary runs as its caller). It's never privileged, & keeps the daemon's default
seccomp & AppArmor profiles: nothing in a `Spec` can change that. A tool that needs a capability is granted it in
`Spec.Capabilities` (eg: `CHOWN`, with or without `CAP_`), except **`NET_RAW`, `NET_ADMIN` & `ALL`, which are always
refused**: with them a container could send raw packets, or give itself another sandbox's address & a route to the
gateway's address there, & so pass for a member of that sandbox
([ADR-0006](../../docs/decisions/0006-share-one-proxy-across-plugins.md) safeguard 2).

### Gateway & sandboxes

A **sandbox** is a new internal bridge network (`doup-<random>`) with **isolated gateways**, so the host has no address
on it: its containers can't reach the outside network, the host's services or any other sandbox. A sandbox created with
the gateway has the gateway joined to it (under its alias) before `NewSandbox` returns, & that's the only thing its
containers can reach, & only at its address on their own sandbox. Without a gateway it's offline.

A **direct** sandbox (`SandboxSpec{Direct: true}`) has a route of its own to the outside network instead, & no gateway
(`GatewayNetwork` reports none): a bridge network that isn't internal & keeps the daemon's default gateway mode (`nat`),
so its containers reach the network (& the host) through the host. It's for when there's no proxy, eg: a bot admin
turned it off. It still has no route to any other sandbox, direct or not, but that relies on the daemon's own rules
between bridge networks. Hardening, labels & cleanup are the same as any sandbox's. `Direct` with a `Gateway` is an
`*InvalidSpecError`, & nothing is created.

The **gateway** is on the daemon's default network too, its route out, & the only container with one apart from those in
direct sandboxes. A runtime has at most one (`ErrGatewayStarted`). `GatewayNetwork` is its address on a sandbox with the
network's prefix: every container in the sandbox has an address inside it, & the daemon never hands out overlapping
prefixes, as the proxy's sessions require.

`Sandbox.Close` kills the sandbox's containers (their calls fail, `Wait` with `ErrClosed`), detaches the gateway (which
keeps running for the other sandboxes) & removes the network. A gateway that has exited has nothing to detach, so
failing to detach it isn't an error.

Docker's default address pools hold about 31 networks, so a run with more sandboxes than that open at once fails to
create one. Close each sandbox once its plugin is done, or give the daemon more (smaller) pools with
[`default-address-pools`](https://docs.docker.com/reference/cli/dockerd/#daemon-configuration-file).

### Cleanup

Leaving containers behind was a known problem of the Rust doup, so there are three layers:

1. **Explicit removal.** Every container is removed as soon as it's done, with a context that isn't cancelled (but is
   bounded to 30 seconds), so a cancelled run still cleans up. `Sandbox.Close` removes a sandbox, `Runtime.Close`
   anything of the runtime's still around. Failures are logged as warnings.
2. **The reaper**, for when doup can't clean up: a [Ryuk](https://github.com/testcontainers/moby-ryuk) container
   (`DefaultReaperImage`) started in the background alongside the first container or sandbox, that nothing waits for.
   The runtime holds a connection to it, & 10 seconds after that drops (doup exited, however: SIGKILL, a crash, the
   power going) Ryuk removes everything labelled with the runtime's session, then itself. When it can't be started a
   warning is logged & doup carries on without it (`Runtime.WaitCleanup` says why, for those who care). It needs the
   daemon's socket mounted, worked out from the daemon's address (Docker Desktop's is always `/var/run/docker.sock`).
   See `ReaperOptions` to override that, run it privileged (eg: for SELinux), use a mirror of its image or turn it off
   (eg: a remote daemon).
3. **`Runtime.Prune`** removes the containers & networks of every session with no reaper running (but the runtime's
   own), eg: for a `doup cleanup` command. A doup still running with its reaper disabled loses its containers too.

Everything is labelled `dev.doup.managed=true` & `dev.doup.session=<session>` (`ManagedLabel`, `SessionLabel`,
`Runtime.Session()`), so it can be found with eg: `docker ps -a --filter label=dev.doup.managed`. Containers are named
`doup-<role>-<random>` (`gateway`, `process` or `job`). Reapers are named `doup-reaper-<session>` & labelled
`dev.doup.reaper=<session>` instead, & remove themselves once done. The reaper is the only container without the
hardening above, as it needs the daemon's socket.

### Errors

| Error                     | When                                                                                     |
| ------------------------- | ---------------------------------------------------------------------------------------- |
| `*DaemonUnreachableError` | `OpenDocker` can't reach the daemon, with its `Host`.                                    |
| `*EngineTooOldError`      | `OpenDocker` on a daemon older than Docker Engine 28.                                    |
| `*InvalidSpecError`       | A description can't be run as is, eg: no image, a relative mount, `FOO` or `NET_RAW`.    |
| `*ImagePullError`         | An image is missing & can't be pulled.                                                   |
| `*ExitError`              | `Run`'s command exited non-zero, holding the `Result` (its exit code & output).          |
| `ErrGatewayStarted`       | `StartGateway` on a runtime that has a gateway.                                          |
| `ErrClosed`               | The runtime or sandbox has been closed, or `Wait` on a process killed by closing either. |
| `context` errors          | ctx was done first: the container was killed & removed.                                  |

Anything else is the daemon's error, wrapped with what was being done (eg: `start a container of busybox: ...`). An
`ssh://` docker host isn't supported.

### Concurrency & telemetry

A `Runtime`, & every `Sandbox`, `Gateway` & `Process` it returns, is safe for concurrent use: run containers
concurrently with goroutines. Each call blocks only its caller. `Output` is called from one goroutine per container.

Each pull, gateway start, sandbox creation & close, & start or run is an OpenTelemetry span (`sandbox.<operation>`, with
the strategy, the image & a run's exit code). Env values, file contents & output never go in a span or a log.

## Strategies

`Runtime` is the front end every strategy shares: it checks descriptions & the capability policy, tracks what's open,
builds runs to completion & records spans, so a strategy (`src/strategy.go`) only implements primitives: pull, create a
sandbox's network, start a container with its files & output, join & leave the gateway, & remove things. The only one
today is Docker's (`src/docker*.go`). A [goccy/go-linux](https://github.com/goccy/go-linux) strategy is planned: nothing
outside `src/` changes when it lands.

## Layout

| File                                            | Is                                                                                                        |
| ----------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| [`lib.go`](./lib.go)                            | The public API, re-exported from `src`.                                                                   |
| `src/runtime.go`                                | `Runtime`: the front end every strategy shares (validation, tracking, `Close`).                           |
| `src/strategy.go`                               | The internal interface a strategy implements: images, networks & containers.                              |
| `src/spec.go`                                   | `Spec`, its validation, env de-duplication & the capability policy.                                       |
| `src/process.go`, `src/run.go`                  | `Process` (a started container) & `Run` (to completion), built on a strategy start.                       |
| `src/gateway.go`, `src/sandbox.go`              | `Gateway` & `Sandbox`.                                                                                    |
| `src/output.go`                                 | Splitting output into lines for `Spec.Output`.                                                            |
| `src/errors.go`, `src/span.go`                  | The errors; spans & warnings.                                                                             |
| `src/owner_*.go`                                | `OwnerOf`, unix & otherwise.                                                                              |
| `src/docker*.go`                                | The Docker strategy.                                                                                      |
| [`tests/`](./tests), [`tests/e2e`](./tests/e2e) | Integration tests (no Docker), & end to end tests against a real Docker daemon, with their probe program. |

## Dependencies

| Module                                                                                                      | For                                                               |
| ----------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| [`github.com/moby/moby/client`](https://pkg.go.dev/github.com/moby/moby/client)                             | The Docker Engine API (`github.com/docker/docker` is deprecated). |
| [`github.com/moby/moby/api`](https://pkg.go.dev/github.com/moby/moby/api)                                   | Its types, & `stdcopy` to split stdout from stderr.               |
| [`github.com/docker/go-sdk/context`](https://pkg.go.dev/github.com/docker/go-sdk/context)                   | Docker CLI contexts, which moby's client doesn't read.            |
| [`github.com/docker/go-sdk/config`](https://pkg.go.dev/github.com/docker/go-sdk/config)                     | Registry credentials, credential helpers included.                |
| [`github.com/containerd/errdefs/pkg/errhttp`](https://pkg.go.dev/github.com/containerd/errdefs/pkg/errhttp) | Classifying the status codes a pull's stream reports.             |
| [`golang.org/x/sync/singleflight`](https://pkg.go.dev/golang.org/x/sync/singleflight)                       | Sharing concurrent pulls of an image.                             |
| [`go.opentelemetry.io/otel`](https://pkg.go.dev/go.opentelemetry.io/otel)                                   | Spans (the API only, nothing is exported from here).              |

The moby client is `v0.x` & the go-sdk modules are alphas, so breaking changes are possible on upgrades: they're pinned
& only this module needs to change with them.

## Testing

```sh
task test:unit         # src/: descriptions, the front end over a fake strategy, Docker translations, docker contexts,
                       # pulls & the reaper (a fake daemon)
task test:integration  # tests/: pure, so Go's test cache applies (an unreachable daemon is reported)
task test:e2e          # tests/e2e/: against the local Docker daemon, with busybox:stable & the probe (never cached)
```

The e2e tests skip without a reachable daemon, unless `CI` is set (then they fail). `DOUP_TEST_DOCKER=false` always
skips them: CI sets it on runners that can't run Linux containers, as only Linux is tested with Docker
([ADR-0032](../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)). They need Docker
Engine 28+, pull `busybox:stable` & the reaper's image, & check every test leaves nothing behind. `TestMain` builds
[`tests/e2e/probe`](./tests/e2e/probe/main.go), a static program put into containers as a `File`, which reports its uid
& capabilities & whether a raw socket, adding an address or route & TCP connections work. The reaper's test SIGKILLs a
helper process (the test binary, see `TestMain`) & waits for Ryuk to remove what it left. The isolation tests run an
HTTP server on every interface of the host, to prove the gateway & direct sandboxes can reach it & other sandboxes
can't.

`tests/e2e/proxy_e2e_test.go` is [ADR-0006](../../docs/decisions/0006-share-one-proxy-across-plugins.md)'s end to end
test: the real proxy image (`task build:doup_proxy:image`, which `task test:e2e` runs first) as the gateway, with a
session for each of two sandboxes. A plugin in one can't open a raw socket, take the other's address, add a route to it,
or reach the proxy's address there, & its own requests are attributed to its own session. It skips without the image,
unless `CI` is set.
