# Proposal

## Why

Plugins are OCI containers ([ADR-0002](../../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md)), &
they reach the network only through one proxy that all of them share
([ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md)). `doup_proxy` is built, but nothing can run
it, give each plugin a network of its own that only the proxy is on, or start a plugin & the tools it runs. The plugin
host & the `update` command both need this, so the container runtime is the next stage to build.

[ADR-0004](../../../docs/decisions/0004-container-runtime-behind-a-strategy.md) puts the runtime behind a strategy: the
Docker daemon first, & [goccy/go-linux](https://github.com/goccy/go-linux) later. ADR-0006 also left two items for "the
container runtime change": safeguard 2 (plugin containers, & the containers they run, drop every capability) & its end
to end test with real containers.

## What Changes

- A new Go library module, `projects/doup_sandbox`. It is an **intent based** API for the containers doup needs: callers
  say what they want, such as "a gateway that can reach the network", "a sandbox that can only reach the gateway",
  "start this plugin in it" or "run this tool in it". They never see docker networks, ids or types, so the
  implementation behind it is a **strategy**. It ports
  [doup-go's `doup_container`](https://github.com/brad-jones/doup-go/tree/master/projects/doup_container), reshaped for
  one shared gateway:
  - **Runtime**: one per doup run, opened with a strategy. It is safe for concurrent use. Images are pulled once, with
    the user's registry credentials. Failures are typed errors.
  - **Gateway**: one long running container per runtime (the proxy). It is the only one with a route to the outside
    network. Its stdin & stdout are attached, so it can be driven over its stdio (ADR-0023).
  - **Sandboxes**: one per plugin. Each is an isolated network with no route anywhere, the host & other sandboxes
    included. The only exception is the gateway: it joins the sandbox under a known alias. The sandbox reports the
    gateway's address & prefix on that network, which is what `sessions.open` takes. A sandbox can also be offline, with
    no gateway.
  - **Containers in a sandbox**: **start** a long running process with its stdio attached (a plugin speaking JSON-RPC),
    or **run** one to completion & collect its output & exit code (a tool the plugin runs). Each is described by its
    image, entrypoint, command, env, working dir, user, mounts & **files**. Files are bytes written into the container
    before it starts, eg: the proxy's CA certificate. Every container is removed once done, however it ended.
  - **Hardening (ADR-0006 safeguard 2)**: every container drops every Linux capability & can't gain privileges. A caller
    may grant capabilities explicitly, except `NET_RAW` & `NET_ADMIN`, which can never be granted. Privileged containers
    can't be asked for at all.
  - **Cleanup**: explicit removal, a reaper that removes what a crashed doup left behind, & a prune for leftovers of
    earlier runs.
- **The Docker strategy**. It finds the daemon the way the docker CLI does, uses the docker CLI's registry credentials &
  needs Docker Engine 28 or newer, for isolated network gateways.
- **Room for go-linux**. The strategy interface is internal & speaks in the same intents. Validation, hardening policy,
  tracing & the run-to-completion logic sit above it, so a second strategy only implements the primitives.
- ADR-0006's **end to end test**: a plugin container in a real sandbox tries to open a raw socket, give itself another
  network's address & reach the proxy's address on another plugin's network. The test checks that all three fail, & that
  the plugin's own requests are attributed to its own session.
- **ADR amendments** (using the `adr` skill):
  - ADR-0004 names the abstraction `doup_sandbox` & says its API is intent based.
  - ADR-0006 safeguard 2 also forbids `NET_ADMIN` & privileged containers. A container with `NET_ADMIN` can add another
    network's address to its own interface & so pass safeguard 1's peer check.
- Each container operation is traced & logged, as ADR-0011 requires.
- **Out of scope**:
  - The go-linux strategy itself.
  - Driving the proxy (`initialize`, `sessions.open`) & speaking JSON-RPC to plugins. Those are the plugin host's job,
    in a later change. This change only uses them in its end to end test.
  - Choosing a strategy from config or a CLI flag.
  - Resolving plugin references & version ranges to images. That is the config & lock file's job.
  - Script plugins & which runtime image each kind of script gets.
  - Podman, remote daemons over `ssh://`, & Windows containers.

## Capabilities

### New Capabilities

- `sandbox/runtime`: opening a runtime with a strategy, closing it, concurrency, pulling images once, & the typed errors
  every strategy reports.
- `sandbox/containers`: describing a container & checking the description, starting a long running process with its
  stdio attached, running one to completion, output, files & mounts, & removing every container once done.
- `sandbox/isolation`: the gateway, sandboxes as isolated networks that only the gateway can be reached from, offline
  sandboxes, the gateway's address on each sandbox, & the capability policy every container runs under.
- `sandbox/docker`: what the Docker strategy does beyond the shared intents: finding the daemon & registry credentials
  the way the docker CLI does, the minimum engine version, the labels on everything it creates, the crash reaper &
  pruning leftovers.

### Modified Capabilities

None. No existing spec describes running containers. `proxy/sessions` already says a session is a network given as the
proxy's address & prefix, & this change provides those without changing that requirement.

## Impact

- **New modules**: `projects/doup_sandbox` (library) & `projects/doup_sandbox/tests` (integration & end to end tests
  against a real Docker daemon). Both are registered in `go.work`, so `task lint`, `task tidy` & `task test` pick them
  up. The tests module also uses `doup_proxy`'s public API & its image, for ADR-0006's end to end test.
- **New dependencies**: all pure Go & CGO free. The moby Engine API client & types, the docker go-sdk's context & config
  modules (CLI contexts & registry credentials), `golang.org/x/sync` (sharing pulls) & the OpenTelemetry trace API. None
  of them bring in gRPC.
- **Runtime requirement**: a Docker daemon running Docker Engine 28 or newer, with Linux containers.
- **Taskfile**: `test:integration` builds the proxy image first when a daemon is reachable, so the end to end test has
  it.
- **ADRs**: amend ADR-0004 (the name & the intent based API) & ADR-0006 (safeguard 2 also forbids `NET_ADMIN` &
  privileged containers). No new ADR.
