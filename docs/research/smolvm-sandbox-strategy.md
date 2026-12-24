# A smolvm Strategy for doup_sandbox

This is in response to issue [#37](https://github.com/brad-jones/doup-openspec/issues/37), which asks for more container
runtime strategies behind `doup_sandbox` ([ADR-0004](../decisions/0004-container-runtime-behind-a-strategy.md)). It
covers the second candidate, [smol-machines/smolvm](https://github.com/smol-machines/smolvm), as of its `v1.45.3` (24
December 2026). The first is covered by [A go-linux Strategy for doup_sandbox](go-linux-sandbox-strategy.md).

## Verdict

**Technically viable, as an explicit opt-in strategy.** doup's real proxy & its real Go plugin both worked with smolvm
unchanged, tools ran at about Docker's speed, & neither of go-linux's blockers (its license & slow Node) applies. Three
things stand against it:

1. **It changes very fast, & has a heavy security record.** 40 releases so far in December, 85% of its commits by one
   person, & 113 published security advisories in two months, 6 critical & 44 high. All are fixed in the version tested,
   but some were escapes from the guest to the host through features doup would use.
2. **It needs a hypervisor.** That rules out hosts without `/dev/kvm`, & it is unproven on GitHub's hosted runners,
   where doup mostly runs & where Docker is already installed.
3. **Windows can't use it**, as the feature that makes the proxy work isn't available there.

So it is worth building only if running doup without Docker (eg: on a Mac without Docker Desktop), or running plugins
nobody trusts, matters enough. The first step towards it, a proxy session tied to a listener, is small & is needed by
any strategy other than Docker.

## What smolvm is

A command line tool that boots a small virtual machine per workload, each with its own Linux kernel, on KVM (Linux),
Hypervisor.framework (macOS) or the Windows Hypervisor Platform. It is built on a fork of
[libkrun](https://github.com/containers/libkrun), runs OCI images, & needs no root & no daemon. Guests run on the real
processor, so there is no emulation, & an image must match the host's architecture.

| Host                | Supported                  | Mediated egress (see below) |
| ------------------- | -------------------------- | --------------------------- |
| Linux amd64 & arm64 | yes, needs `/dev/kvm`      | yes                         |
| macOS Apple Silicon | yes, macOS 11+             | yes                         |
| macOS Intel         | no release build, untested | no release build            |
| Windows amd64       | yes, needs WHP enabled     | **no**                      |
| Windows arm64       | no                         | no                          |

Only Linux amd64 was tested here. The rest is from smolvm's docs.

## How the Proxy Would Work

The proxy tells plugins apart by the addresses of each connection
([ADR-0006](../decisions/0006-share-one-proxy-across-plugins.md) safeguard 1). That can't work here, as every VM has the
same address, `100.96.0.2`. smolvm has something better, which it calls **mediated egress**: before it opens any TCP
connection for a guest, it asks a listener on the host's loopback what to do, sending a secret token, an ID the host
made for that VM & the destination. The listener answers allow, deny or redirect. On redirect, that same connection
becomes the guest's stream.

So the proxy runs in doup's own process, as in the go-linux design, & a small "decider" hands it connections that are
already attributed:

```text
doup process (static Go)
+---------------------------------------+
| doup_proxy (in process)               |
|   session A <--+                      |
|   session B <--+-- decider listener <------+  token + VM's ID
+---------------------------------------+    |  on every connection
        | runs the smolvm CLI                |
        v                                    |
   [VM: plugin A]  [VM: A's tool]  [VM: plugin B]
   HTTP(S)_PROXY=http://192.0.2.1:3128, a documentation address that only the decider answers for
```

### What was tested

Two VMs shared one decider, which redirected `192.0.2.1:3128` & denied everything else:

| From inside the VM            | Result                                                |
| ----------------------------- | ----------------------------------------------------- |
| The proxy's address           | reached, tagged with that VM's own ID                 |
| The internet over TCP         | refused                                               |
| A server on the host loopback | refused                                               |
| Ping                          | no reply                                              |
| DNS, by default               | **leaked**: the host resolved any name, even TXT ones |
| DNS, with `--dns 192.0.2.53`  | no answer                                             |

The DNS leak matters, as a plugin could smuggle data out in the names it looks up. Pointing the guest's resolver at an
address that never answers closed it, together with `--allow-cidr 192.0.2.1/32`. The benchmarks below ran with both.

How ADR-0006's safeguards would hold:

| Safeguard                             | With smolvm                                                                           |
| ------------------------------------- | ------------------------------------------------------------------------------------- |
| 1. Session from (local, peer) address | replaced by the VM's ID, which the host makes & the guest never sees                  |
| 2. No `NET_RAW` or `NET_ADMIN`        | should no longer matter for attribution, as a VM's packets only reach its own gateway |
| 3. Cache partitioned by credential    | unchanged                                                                             |
| 4. Never dial its own addresses       | more important: loopback is now the user's machine, not the proxy's own container     |

A guest that is root & sends forged packets wasn't tested. Neither were two sessions of the real proxy at once: the two
VM test used a stand-in for it, & the benchmarks used the real proxy with one session.

## Fit with the Strategy's Primitives

Checked against `projects/doup_sandbox/src/strategy.go`:

| Primitive                     | smolvm                                                                                      |
| ----------------------------- | ------------------------------------------------------------------------------------------- |
| Gateway, `join` & `leave`     | none, the gateway becomes the proxy in process                                              |
| `newNetwork`                  | little to do, as VMs can't reach each other unless they are put on a named network          |
| Direct sandbox                | networking without a decider; what else it could then reach on the host needs checking      |
| Started, with stdio attached  | `machine exec -i`, see below                                                                |
| Run to completion             | `machine exec`                                                                              |
| Mounts                        | dirs only, read-only or writable. Files kept the right owner, mode & symlinks on both sides |
| `Files`                       | no direct equivalent: a read-only mounted dir worked for the CA, `machine cp` is untested   |
| User                          | `-u uid:gid`. The process then has no capabilities                                          |
| Capabilities                  | no list to pick from. Root in the guest has all of them                                     |
| Read-only root                | not found in the CLI. Only the proxy's container uses it, which wouldn't exist              |
| `ensureImage` & `imageLabels` | better done by doup itself, see [Starting](#starting)                                       |
| `waitCleanup` & `prune`       | needs building, see [Cleaning up](#cleaning-up)                                             |

**Stdio works.** `machine exec -i` was compared byte for byte over 32 MiB. It kept stderr apart, passed on the exit code
& the end of stdin, & had a round trip of 0.2 ms. doup's real `ecosystem-go` image, which is `FROM scratch`, answered a
`Content-Length` framed JSON-RPC request. Killing the client killed the process in the guest.

### Use the CLI, not the Go SDK

smolvm has a Go SDK that builds with `CGO_ENABLED=0`, but doup can't use it:

- Its stdin is a string given up front, so it can't hold a plugin's JSON-RPC connection.
- It loads its engine with [purego](https://github.com/ebitengine/purego), which makes the program that imports it
  depend on glibc. A static doup would become a dynamic one. A test program built with it didn't start on Alpine.

Running the CLI as a subprocess has neither problem. Don't use `machine run --oci-cache` for a plugin, as it writes a
status line to stdout before the guest's output, which would break the framing. `machine run` has no option for mediated
egress anyway, so each container is a `create`, a `start` & an `exec`.

### Starting

Most of a start is spent asking the registry about the image, even when it is cached & pinned by digest. From a `docker
save` archive on disk, that goes away:

| Start of a cached image | From a registry | From an archive |
| ----------------------- | --------------: | --------------: |
| `alpine`                |           1.6 s |           0.5 s |
| `node:24-slim`          |           1.6 s |           0.7 s |

Eight `alpine` VMs at once took 7.2 s from a registry & 1.9 s from an archive. Eight `docker run`s took 1.5 to 1.7 s. So
doup should pull images itself, which it can already do with go-containerregistry
([ADR-0029](../decisions/0029-talk-to-oci-registries-with-go-containerregistry.md)), & give smolvm archives. Those would
be a new cache in doup's cache dir.

A start from an image smolvm hasn't seen is slower: 8 to 10 s for most images & 23 s for `rust:1-slim`, the pull
included. Eight idle VMs used about 1 GiB of the host's memory between them.

### Cleaning up

A VM made with `create` & `start` keeps running after whatever started it is gone, so a crash of doup would leave VMs
behind. The strategy needs a crash safety net, as the Docker one has with Ryuk, & a `prune`. Giving each doup run a
`--state-dir` of its own would make its VMs easy to find.

## Benchmarks

The method & workloads are those of the [go-linux research](go-linux-sandbox-strategy.md#benchmarks), on the same kind
of host (WSL2 on x86_64, 15 GiB, Docker 29.10.2). A throwaway program (not kept) ran the real `doup_proxy` in process
behind a decider, with one session. Each tool ran in a fresh VM with an empty tool cache, one at a time. These are the
second of two runs, when both runtimes already had the image:

| Workload                  | Requests | Docker | smolvm, tool only | smolvm, with the start | go-linux + proxy |
| ------------------------- | -------: | -----: | ----------------: | ---------------------: | ---------------: |
| `go mod tidy`             |       93 |  2.4 s |             1.5 s |                  3.4 s |            4.8 s |
| `cargo generate-lockfile` |      165 |  2.2 s |             1.6 s |                  3.5 s |            7.9 s |
| `bun install`             |      213 |  1.2 s |             1.0 s |                  2.9 s |            2.5 s |
| `npm install`             |      217 |  5.7 s |         **7.0 s** |                  9.0 s |       **67.6 s** |

No request was denied. When reading these:

- **Docker's times include starting its container, but not the proxy.** The smolvm runs all went through the proxy.
- **The starts are from a registry**, about 1.9 s each. From an archive they should be about a second shorter.
- **There are only two runs of each**, over the real network, so small differences mean nothing.
- **smolvm's disks were in memory** (`/tmp` is a tmpfs on this host), which flatters it a little.
- **The go-linux column is from an earlier session**, so compare its size, not its decimals.

smolvm's README claims it boots in under 200 ms. The quickest here was about 420 ms. WSL2 is itself a VM, which may be
why.

## Licensing

smolvm is Apache-2.0. The kernel it boots is GPL-2.0-only, inside a separate library (`libkrunfw`) that only smolvm
loads. doup would run smolvm as a separate program & contain none of it, so doup's own license isn't affected. If doup
shipped smolvm itself, rather than asking the user to install it, it would have to meet those licenses' terms for the
parts it passes on.

This is an explanation, not legal advice.

## Risks

### Security record

GitHub lists 113 advisories for smolvm, published between 23 October & 24 December 2026:

| Severity | Count |
| -------- | ----: |
| Critical |     6 |
| High     |    44 |
| Medium   |    46 |
| Low      |    17 |

Every one lists a fixed version, none later than `v1.45.3`. Going by their titles, over half are about parts doup
wouldn't use, eg: its HTTP server, checkpoints, packs & Kubernetes shim. But these high severity ones were in what doup
would rely on:

- [Read-only mounts were only enforced inside the guest](https://github.com/smol-machines/smolvm/security/advisories/GHSA-pm5r-23wh-2j8m)
- [A guest could escape a mount on macOS through a symlink](https://github.com/smol-machines/smolvm/security/advisories/GHSA-3f3h-2j75-mchp)
- [An unprivileged workload could run commands as the guest's root](https://github.com/smol-machines/smolvm/security/advisories/GHSA-25xp-f8j6-cjj7)
- [Path traversal while unpacking OCI layers](https://github.com/smol-machines/smolvm/security/advisories/GHSA-c89m-wppr-c4gf)

This can be read two ways. Publishing & fixing this many is what a project that looks hard for its own bugs does. It
also means that "a VM, so it's safer than a container" can't be assumed: a hardware VM is a strong boundary, but the
code around it that shares files & network is young. On macOS that code also isn't confined, so an escape gets
everything the user has ([smolvm#2288](https://github.com/smol-machines/smolvm/issues/2288), still open).

### The project

- **Churn.** With 40 releases in 24 days, doup would have to pin one exact version & test each bump.
- **One maintainer** wrote 85% of the commits.
- **Provenance.** The Linux & Windows builds have checksums but no signatures or attestations, which is less than doup
  asks of its own updates
  ([ADR-0038](../decisions/0038-verify-self-updates-against-their-build-provenance-natively-with-sigstore-go.md)).
- **Size.** 60 MB to download & about 145 MB unpacked. It needs glibc, so it won't run on an Alpine host.

### GitHub's runners

GitHub says nested virtualization is
[possible on its runners but not officially supported](https://docs.github.com/en/actions/concepts/runners/github-hosted-runners),
& that macOS runners don't support it. Nothing found confirms that the arm64 Linux runners have `/dev/kvm`. If they
don't, this strategy couldn't be tested in CI on half of tier 1
([ADR-0032](../decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)).

## If It Is Picked Up

1. **Tie a proxy session to a listener.** Today a session is a network prefix. Let one instead own every connection that
   a given listener accepts, & let each strategy provide its own gateway: a container for Docker, the proxy in process
   for the rest. This is the same change the go-linux research asks for, it helps whichever strategy comes next, & it
   can be built & tested without smolvm.
2. **Test where it hasn't been:** an Apple Silicon Mac, & GitHub's amd64 & arm64 Linux runners. Stop here if the places
   that need it can't run it.
3. **Build the strategy** behind an explicit setting that a bot admin turns on. It should never be a silent fallback
   when Docker is missing, & doup should say clearly when there is no hypervisor or no smolvm.

Open questions:

- Does the user install smolvm, or does doup download a pinned version?
- Should a plugin & its tools share one VM? Starting a process in a running VM took 11 ms, so it would save most starts,
  but the tools would no longer be isolated from the plugin, & it wasn't tested.
- How much memory should each VM get? The default is half of the host's, up to 8 GiB, though it only takes what it uses.
- What should Windows do? Without mediated egress it would need another way to tell plugins apart, or stay on Docker.

## What Would Change the Verdict

- **Towards it:** users who can't or won't run Docker, or a plan to run plugins from people doup's users don't trust.
- **Away from it:** no `/dev/kvm` on the runners that matter, a new guest escape that is slow to be fixed, or smolvm
  dropping mediated egress, which the whole design rests on.
