# A go-linux Strategy for doup_sandbox

This is in response to issue [#37](https://github.com/brad-jones/doup-openspec/issues/37), which asks for more container
runtime strategies behind `doup_sandbox` ([ADR-0004](../decisions/0004-container-runtime-behind-a-strategy.md)). It
covers the first candidate, [goccy/go-linux](https://github.com/goccy/go-linux), as of its `v0.3.0` (December 2026).
smolvm, the issue's other candidate, isn't covered here.

## Verdict

**Not worth pursuing right now.** go-linux works, & works better than expected for most of doup's tools, but:

1. **Licensing.** Every binary built with go-linux carries the Linux kernel & BusyBox, translated to Go, under
   GPL-2.0-only. doup's own dependencies are mostly Apache-2.0, which can't be combined with GPL-2.0-only code in one
   binary. Relicensing doup to the GPL wouldn't fix that. The only way to ship it is a separate GPL executable, which is
   another binary to build, sign & release.
2. **Node is very slow.** npm ran about 12 times slower than under Docker (7 times with V8's JIT turned off). Go, Cargo
   & Bun were only 1.3 to 2.7 times slower.

If it is picked up again, it would be an explicit opt-in strategy that a bot admin turns on in the bot config, never an
automatic fallback when Docker is missing. A silent fallback would make doup suddenly much slower with no explanation.

## What go-linux is

A Linux kernel ([unkernel](https://github.com/pithings/unkernel)'s: Linux with an emulated 64-bit ARM processor, as
WebAssembly) translated to Go by [wasm2go](https://github.com/goccy/wasm2go). A library call starts a machine with its
own kernel, processes, file systems & network stack, in the calling Go process, with no daemon, root, hypervisor or cgo.
It runs OCI images, but only their **linux/arm64** variant, whatever the host's processor, as the guest's processor is
always an emulated arm64. Two opt-in JITs translate the guest's code to native code (`BasicBlockJIT` on amd64 & arm64,
`RegionJIT` on arm64). Windows is only partly supported: there's no JIT, & the guest's memory has no guard, so a machine
there isn't a security boundary.

A machine's zero `Config` reaches nothing of the host. Network access is granted from Go (allow & deny rules, judged on
the host for every connection), as are mounts. Several machines can share a `linux.Network`, where they reach each other
by name, & **a server in the host process can join one** with `Network.Listen("tcp", "name:port")`.

## Why the proxy can't run inside go-linux

The obvious approach is to keep running `doup_proxy`'s OCI image, as a go-linux machine instead of a Docker container.
That doesn't work, & speed is only the third reason. The proxy works out which plugin a connection belongs to from the
proxy address it arrived on & the peer's address ([ADR-0006](../decisions/0006-share-one-proxy-across-plugins.md)
safeguard 1). go-linux breaks that in three ways:

```text
Docker today                          go-linux, proxy as a machine
------------                          ----------------------------
sandbox A 172.18/16 --+               sandbox A (linux.Network) 198.18.0.1 ...
                      +--> proxy      sandbox B (linux.Network) 198.18.0.1 ...  <-- same range,
sandbox B 172.19/16 --+   (on N nets)                                               same counter
                                      proxy machine: ONE Join only
(local, peer) -> session              inbound conns land on the guest's 127.0.0.1
```

1. **A machine joins one network.** `NetworkConfig.Join` is a single `*Network`, but the gateway has to be on every
   sandbox's network.
2. **Inbound connections arrive on the guest's loopback.** A server in a machine sees every connection on `127.0.0.1`,
   so it can't tell which network one came from.
3. **Every `linux.Network` hands out the same addresses**, from `198.18.0.1` up in `198.18.0.0/15`. Every sandbox would
   report the same gateway network, & `sessions.open` would fail with `SessionConflict`.

The proxy is also the most CPU heavy part of doup. It terminates the plugin's TLS & makes its own upstream, rewrites
bodies as a stream, decodes & re-encodes gzip, brotli & zstd, & runs argon2id (19 MiB, 2 passes) for every secret when a
session opens. In a machine, all of that would run on an emulated processor, & every byte would cross two emulated
kernels.

## The proxy in process

What does work is running `doup_proxy` in the host's process, listening on each sandbox's network with
`Network.Listen("tcp", "doup-proxy:3128")`:

```text
host process
+--------------------------------------------------------------+
|  doup_host --JSON-RPC over net.Pipe--> doup_proxy (library)  |
|                                            ^      ^          |
|                      per-sandbox listener  |      |          |
|   +------ linux.Network A ------+          |      |          |
|   | plugin vm   tool vm  ---------> Listen("doup-proxy:3128") |
|   +-----------------------------+                 |          |
|   +------ linux.Network B ------+                 |          |
|   | plugin vm   ------------------> Listen("doup-proxy:3128") |
|   +-----------------------------+                            |
|                         proxy dials out from host sockets -----> upstream
+--------------------------------------------------------------+
```

Little of doup would have to change:

- `doup_proxy` is already a library: `doupproxy.New` & `Proxy.Serve` over a `net.Pipe` is how its tests run, so
  `doup_host` would keep driving it through the generated peer.
- Attribution sits behind one seam, `attributingListener` in `projects/doup_proxy/src/registry.go`. The proxy would need
  a second kind of session, tied to a listener rather than a network prefix, where every connection from that listener
  is the session's. `network` would become optional in `sessions.open`.
- `doup_host` only depends on the gateway through `StartGateway` (for the proxy's stdio) & `GatewayNetwork()` (for a
  session's prefix). The gateway would become something each strategy provides: a container for Docker, a listener per
  sandbox for go-linux.

This is simpler than the in process proxy of the [original Rust doup](https://github.com/brad-jones/doup-rs). There,
WASI handed the host each request in plain text, so the in process path skipped TLS interception & the CA. Plugins under
go-linux are real Linux programs making real TLS connections, so the request pipeline stays exactly as it is; only how
connections arrive changes.

ADR-0006's safeguards would hold as follows:

| Safeguard                             | Docker (proxy container) | go-linux (proxy in process)                                                       |
| ------------------------------------- | ------------------------ | --------------------------------------------------------------------------------- |
| 1. Session from (local, peer) address | needed                   | replaced: the listener _is_ the session, so it holds by construction              |
| 2. No `NET_RAW` or `NET_ADMIN`        | needed                   | far less important: a guest's packets never leave its kernel. Keep it anyway      |
| 3. Cache partitioned by credential    | needed                   | unchanged                                                                         |
| 4. Never dial its own addresses       | needed                   | more important: loopback is now the user's machine, not the proxy's own container |

## Licensing

go-linux's own code is MIT, but `github.com/goccy/linuxwasm2go`, the translated kernel every go-linux program contains,
is **GPL-2.0-only** (see go-linux's README & `THIRD-PARTY.md`). Running such a binary yourself is fine. Distributing one
(doup's releases, its GitHub Action, its images) means distributing it under the GPL-2.0's terms.

Relicensing doup as GPL-2.0 would cost little, as all of doup's code has one author, but it **doesn't help**:

- doup depends on Apache-2.0 modules, eg: `spf13/cobra`, `moby/moby/client`, `go.opentelemetry.io/otel`,
  `sigstore/sigstore-go` & `google/go-containerregistry`.
- Both the Apache Software Foundation & the FSF hold that Apache-2.0 is incompatible with GPLv2: its patent termination
  clause is an additional restriction that GPLv2 forbids. Apache-2.0 is compatible with GPLv3, but the kernel is
  GPL-2.0-only, so it can't move to v3.
- So a `doup` binary with go-linux in it would combine code that can't legally be distributed together, whatever doup
  itself is licensed under.

The only way to ship it is a **separate GPL-2.0 executable** that doup talks to over pipes or sockets, the usual
"aggregate" case of two programs. Even then the helper can't contain `doup_proxy`, as the proxy depends on
`aws-sdk-go-v2` (Apache-2.0) for SigV4 & AWS OIDC.

This is an explanation, not legal advice.

## arm64 Images

go-linux only runs linux/arm64 images, so every plugin & tool image needs that variant. Checked against Docker Hub on
2026-12-24, every image doup's plugins use, & the obvious next ones, have one:

| Image                                         | linux/arm64 |
| --------------------------------------------- | ----------- |
| `rust:slim`, `rust:alpine`                    | yes         |
| `golang`, `golang:alpine`                     | yes         |
| `node:lts-slim`, `node:lts-alpine`, `node:24` | yes         |
| `oven/bun`, `oven/bun:alpine`                 | yes         |
| `python:3-slim`, `ruby:slim`, `php:cli`       | yes         |
| `composer`, `maven`, `gradle`                 | yes         |
| `eclipse-temurin:21`                          | yes         |

doup's own plugins are already built for linux on amd64 & arm64. So doup wouldn't have to build arm64 variants of any
package manager.

## Benchmarks

### Method

A throwaway Go program (not kept) linked go-linux `v0.3.0` & the real `doup_proxy`, built with `CGO_ENABLED=0` (80 MB).
For each tool it ran one real workload, on a cold cache & a fresh work dir, in three ways:

- **Docker**: `docker run --rm` with the work dir mounted, as the native baseline, on Docker's default network.
- **go-linux direct**: a machine allowed to reach any destination (`net.AllowAll()`).
- **go-linux + proxy**: a machine on a `linux.Network` whose only member is `doup-proxy:3128`, a `Network.Listen` in the
  same process. Each connection was bridged over loopback to `doup_proxy`, which was initialized with one session, so
  every request took the real path: CONNECT, TLS interception, policy, the cache & upstream TLS. Its CA was mounted at
  `/etc/doup/ca.pem`, with the same env vars `doup_host` sets (`HTTPS_PROXY`, `SSL_CERT_FILE`, `NODE_EXTRA_CA_CERTS`,
  ...), plus `CARGO_HTTP_CAINFO`.

Machines had 4 guest processors, 4 GiB of memory & `BasicBlockJIT`, unless a row says otherwise. Runs were one at a
time, so they didn't compete for CPU.

The workloads:

| Tool  | Image             | Command                                                                                                 |
| ----- | ----------------- | ------------------------------------------------------------------------------------------------------- |
| go    | `golang:1-alpine` | `go mod tidy` on a module importing `spf13/cobra`, `x/sync/errgroup` & `stretchr/testify/require`       |
| cargo | `rust:1-slim`     | `cargo generate-lockfile` on `serde`, `tokio`, `clap`, `reqwest` & `anyhow`                             |
| bun   | `oven/bun:1`      | `bun install --lockfile-only` on `express`, `react`, `lodash`, `axios`, `typescript`, `eslint` & `vite` |
| npm   | `node:24-slim`    | `npm install --package-lock-only --ignore-scripts` on the same `package.json`                           |

The host was WSL2 on x86_64 (20 cores, 15 GiB), with Docker Engine 29.10.2. The tools were go1.27.5, cargo 1.100.1, npm
11.21.3 & bun 1.5.0.

### Results

| Workload                  | Requests | Docker | go-linux direct | go-linux + proxy | + proxy, no JIT |
| ------------------------- | -------: | -----: | --------------: | ---------------: | --------------: |
| `go mod tidy`             |       88 |  3.4 s |           5.0 s | **4.8 s** (1.4×) |           5.5 s |
| `cargo generate-lockfile` |      169 |  2.9 s |           6.5 s | **7.9 s** (2.7×) |           8.6 s |
| `bun install`             |      226 |  1.9 s |           2.8 s | **2.5 s** (1.3×) |           4.3 s |
| `npm install`             |      229 |  5.5 s |          64.6 s | **67.6 s** (12×) |         not run |
| npm, `--jitless`          |      229 |        |                 |      37.1 s (7×) |                 |
| npm, 1 guest processor    |      228 |        |                 |    52.5 s (9.5×) |                 |

Startup, with 4 machines starting at once:

| Tool              | Time   |
| ----------------- | ------ |
| `go version`      | 662 ms |
| `cargo --version` | 588 ms |
| `bun --version`   | 250 ms |
| `npm --version`   | 8.0 s  |

Booting a machine took 0.8 to 1.3 s. Pulling & converting an image took 11 to 17 s the first time & about 2 s once
cached. The converted `rust:1-slim` is 843 MB on disk.

### What They Show

- **Go, Cargo & Bun are network bound**, so the emulated processor barely shows. Even the interpreter alone, which is
  all Windows hosts get, stays within about 3 times of Docker.
- **The in process proxy costs almost nothing**: 0 to 20% over go-linux direct, with no denials across 700+ requests.
- **Node is the problem.** V8 compiles JavaScript to arm64 code at runtime, which the emulator then translates again.
  Turning V8's JIT off (`NODE_OPTIONS=--jitless`) nearly halves the time, but it's still 7 times slower than Docker.
  Even `npm --version` takes 8 s. Every JavaScript ecosystem update running npm (or pnpm or yarn, which run on Node)
  would pay this.
- **More guest processors can be slower.** npm was faster on 1 guest processor than on 4, as go-linux's README warns
  that guest processors waking each other costs host time.
- **Booting is slower than the README's 23 to 50 ms.**
  [ADR-0025](../decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md) starts a container per
  workspace & per update, about 0.4 s under Docker, so this would add a little to every update.
- Memory use per machine wasn't measured.

## What doup_golinux Might Look Like

Given the licensing, the strategy would be a separate GPL-2.0 executable, `doup_golinux`, holding go-linux & nothing of
doup's that isn't MIT. As `doup_proxy` can't go in it either, the proxy stays in the `doup` process & the helper sends
each sandbox's proxy connections back to it:

```text
doup (MIT)                                       doup_golinux (GPL-2.0, separate executable)
+------------------------------------+           +-------------------------------------------+
| doup_sandbox "golinux" strategy ---|--stdio--->| JSON-RPC: pull, newSandbox, start, run,   |
|                                    |  control  |           join/leave, close               |
| doup_proxy (in process)            |           |                                           |
|   session A <-- listener A <--+    |           |  linux.Network A: plugin vm, tool vms     |
|   session B <-- listener B <--+    |           |     "doup-proxy:3128" = Network.Listen    |
|                               |    |           |  linux.Network B: ...                     |
|   host socket (unix / pipe) <-+----|-----------|-- per guest connection: dial host socket, |
|   1st frame names the sandbox      |  streams  |   send sandbox id, then copy bytes         |
+------------------------------------+           +-------------------------------------------+
```

- **The helper is thin.** It manages machines, networks, mounts & converted images behind the primitives of
  `projects/doup_sandbox/src/strategy.go`, & knows nothing about secrets.
- **The proxy gets sessions tied to a listener.** The host makes an in-memory listener per session. Its socket acceptor
  reads the sandbox the helper names & hands the connection to that session's listener. Guests can't reach the host
  socket, as they have no route out, & only doup's own helper dials it.
- **Registry credentials come from the host.** go-linux's `oci.Pull` only takes a username & password, so the host would
  resolve docker credential helpers & pass the result on.
- **It is opt-in.** A bot admin turns it on in the bot config. If doup can't find the helper it fails with a clear
  error, & never falls back to Docker or from Docker.

Open questions it would raise:

- Does `doup_golinux` ship alongside doup, or is it downloaded on demand, like a plugin?
- How much memory does each machine actually use, with many plugins at once?
- Should the strategy set `NODE_OPTIONS=--jitless` by default? It halves npm's time, but changes how a tool runs.
- How many guest processors should each tool get, given npm was faster on 1 than on 4?

## What Would Change the Verdict

- **A license that can ship in doup**, eg: a go-linux built on a kernel that isn't GPL-2.0-only, or doup dropping its
  Apache-2.0 dependencies, which isn't realistic.
- **Much faster JavaScript**, eg: go-linux translating code that guests generate at runtime better, or Node workloads
  moving to Bun, which ran close to native.
- **Real demand for running without Docker**, eg: users who can't run a Docker daemon at all, for whom slower is better
  than not at all. A separate helper might then be worth its cost.

Even without go-linux, the listener-tied proxy session may be worth having for another strategy, eg: smolvm, where the
proxy might also not be able to sit on every sandbox's network.
