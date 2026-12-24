# A microsandbox Strategy for doup_sandbox

This is in response to issue [#37](https://github.com/brad-jones/doup-openspec/issues/37), which asks for more container
runtime strategies behind `doup_sandbox` ([ADR-0004](../decisions/0004-container-runtime-behind-a-strategy.md)). It
covers a third candidate, [superradcompany/microsandbox](https://github.com/superradcompany/microsandbox), as of its
`v0.8.7` (19 December 2026). The others are covered by
[A go-linux Strategy for doup_sandbox](go-linux-sandbox-strategy.md) &
[A smolvm Strategy for doup_sandbox](smolvm-sandbox-strategy.md).

It answers three questions:

| Question                                    | Answer                                                                 |
| ------------------------------------------- | ---------------------------------------------------------------------- |
| Can it be a strategy inside doup_sandbox?   | **Yes**, as an explicit opt-in. It is the best of the three candidates |
| Can it replace doup_sandbox altogether?     | **No**, doup must still run where there is no hypervisor               |
| Can its network features replace the proxy? | **No**, a plugin can read a real secret when a server echoes it back   |

## Verdict

**If doup gets a second strategy, it should be this one.** doup's real proxy & its real Go plugin both worked with it
unchanged. Compared to smolvm, which is built on the same VM library:

- **The proxy is simpler to connect.** A sandbox can be allowed to reach one port on the host & nothing else, with no
  DNS. That replaces smolvm's "decider", & it doesn't depend on a feature that is missing on Windows.
- **Starting & cleaning up are simpler.** One command starts a VM, attaches its stdio & removes it afterwards. Killing
  that command removes the VM.
- **It has a lighter security record**: 17 published advisories to smolvm's 113.

What stands against it:

1. **It needs a hypervisor**, as smolvm does. That is likely fine on GitHub's amd64 Linux runners, but nothing found
   says the same for arm64.
2. **It is young & moves fast**: about two releases a week, still `0.x`, with a rework of how it supervises VMs already
   in preview for `0.9`.
3. **Docker is already there** in most places doup runs, so few users would gain anything today.

So the decision is still whether running doup without Docker, or running plugins nobody trusts, matters enough. The
first step, a proxy session tied to a listener, is the same one the other two papers ask for.

## What microsandbox is

A command line tool, `msb`, & SDKs that boot a small virtual machine per workload, each with its own Linux kernel. It
uses KVM (Linux), Hypervisor.framework (macOS) or the Windows Hypervisor Platform, through
[libkrun](https://github.com/containers/libkrun). It runs OCI images & needs no root & no daemon. The company behind it
also sells a hosted version, which this paper ignores.

| Host                  | Supported, according to its docs    |
| --------------------- | ----------------------------------- |
| Linux amd64 & arm64   | yes, needs `/dev/kvm` & glibc 2.28+ |
| macOS Apple Silicon   | yes                                 |
| macOS Intel           | no, there is no release build       |
| Windows amd64 & arm64 | in preview, needs WHP enabled       |

**Only Linux amd64 was tested here**, on WSL2. Anything marked "tested" below was tried in a VM there. The rest is from
microsandbox's docs & source.

## Talking to Plugins

**Plugins can keep using stdio.** microsandbox does stream stdin, but it is easy to miss: it is the `--stream` flag of
`msb run` & `msb exec`, or `WithExecStdinPipe()` in the Go SDK. Without `--stream` the output only arrives once the
command ends, which would deadlock JSON-RPC.

| Test of `msb run --stream`                           | Result                                       |
| ---------------------------------------------------- | -------------------------------------------- |
| 32 MiB in & back out                                 | identical, byte for byte                     |
| stderr, the exit code & the end of stdin             | kept apart, passed on & passed on            |
| Round trip of a short message                        | 0.4 ms                                       |
| doup's `ecosystem-go` image, which is `FROM scratch` | answered `rpc.discover`, framed as it is now |
| ...first reply, from starting the command            | 0.6 to 0.7 s (Docker: 0.4 s)                 |
| ...when stdin closes                                 | exits 0, as under Docker                     |

**vsock works too, but isn't worth it.** `--vsock <host socket>:<port>` connected a guest program to a Unix socket on
the host (tested). Moving plugins to it would mean changing the protocol's transport & every language's runtime library,
& Docker would still need stdio. It gains nothing now that stdio works.

### Use the CLI, not the Go SDK

The Go SDK has `import "C"` in its core, so it can't be built with `CGO_ENABLED=0`, which doup requires. It also loads a
45 MB native library at runtime. Running `msb` as a subprocess has neither problem.

## How the Proxy Would Work

As in the other two papers, the proxy runs in doup's own process. Each sandbox gets a listener of its own on the host's
loopback, & microsandbox only lets that sandbox reach that one port:

```text
doup process (static Go)
+-----------------------------------------+
| doup_proxy (in process)                 |
|   session A <-- listener 127.0.0.1:4001 <----+
|   session B <-- listener 127.0.0.1:4002 <--+ |
+-----------------------------------------+  | |
      | runs `msb run --stream`              | |
      v                                      | |
  [VM: plugin A] --- only host port 4001 ------+
  [VM: A's tool] --- only host port 4001 ------+
  [VM: plugin B] --- only host port 4002 ----+
```

```bash
msb run --stream --no-net --net-rule allow@host:tcp:4001 \
  -e HTTPS_PROXY=http://host.microsandbox.internal:4001 <image>
```

The rule is enforced outside the VM, by the `msb` process that owns it. So which listener a connection arrives on says
which session it is, whatever the guest does.

### What was tested

Two VMs ran at the same time against one real `doup_proxy`, with a session each:

| From inside the VM                                                   | Result                                  |
| -------------------------------------------------------------------- | --------------------------------------- |
| npm's registry, through its own listener                             | reached, reported under its own session |
| The other session's listener                                         | refused                                 |
| ...after root gave itself another address (one VM, stand-in servers) | still refused                           |
| Any other port on the host                                           | refused                                 |
| The internet, directly                                               | refused                                 |
| DNS, through the gateway or straight to `1.1.1.1`                    | `NXDOMAIN` for every name, TXT ones too |
| Ping                                                                 | no reply                                |

DNS is closed without any extra work, where smolvm leaked it by default. `host.microsandbox.internal` still resolves, as
it is in the guest's `/etc/hosts`.

How [ADR-0006](../decisions/0006-share-one-proxy-across-plugins.md)'s safeguards would hold:

| Safeguard                             | With microsandbox                                                                 |
| ------------------------------------- | --------------------------------------------------------------------------------- |
| 1. Session from (local, peer) address | replaced: the listener is the session, & each VM can only reach its own           |
| 2. No `NET_RAW` or `NET_ADMIN`        | no longer matters for attribution, as each VM has a network stack of its own      |
| 3. Cache partitioned by credential    | unchanged                                                                         |
| 4. Never dial its own addresses       | more important: loopback is now the user's machine, not the proxy's own container |

Forged packets from a guest weren't tested, only a changed address.

**Other programs on the host can reach the listeners too**, as they are ordinary loopback ports. They would get that
session's network rules, but not its secrets, as they don't know its placeholders. A random password in `HTTPS_PROXY`,
checked by the listener, would close that. Whether every tool sends it is untested.

### An alternative: send everything to the proxy

`msb --proxy http://127.0.0.1:<port>` sends all of a VM's TCP connections to an HTTP proxy on the host, & identifies the
VM with a username & password that the guest never sees. That would catch programs that ignore `HTTPS_PROXY`, which
simply fail in doup today.

It worked (tested): Node, with no proxy settings at all, reached npm's registry through the right session, & a wrong
password was refused. But it isn't the better default:

- **It needs DNS open.** The guest looks names up itself, so when a plugin may reach any public host, it can also
  smuggle data out in the names it looks up.
- **doup's proxy would need changes.** It is asked to `CONNECT` to an IP address, so the name has to be read from the
  TLS handshake. The test did that in a small adapter, for HTTPS only.

It is worth keeping in mind for tools that can't be told about a proxy.

## Can It Replace doup_proxy?

**No.** It does handle `Basic` logins, which smolvm doesn't. But it has a worse gap: **it doesn't remove secrets from
responses.**

A server that echoes the secret it was sent hands the real value to the plugin. This was tested with the same request
through both:

| What the VM got back from the echo | microsandbox        | `doup_proxy`                          |
| ---------------------------------- | ------------------- | ------------------------------------- |
| In a header                        | **the real secret** | the placeholder                       |
| In the body                        | **the real secret** | the placeholder                       |
| In the body, in base64             | **the real secret** | the placeholder, garbled at its edges |

This is by design. Its [docs](https://docs.microsandbox.dev/security/secrets) say an allowed host that echoes a secret
can expose it, & advise limiting which headers get swapped. That narrows the gap but doesn't close it, & "plugins must
never see real secret values" is a decision driver of
[ADR-0005](../decisions/0005-plugins-access-secrets-only-through-a-proxy.md).

It would also lose features doup has today: the response cache, OIDC secrets & a report of every request.

### Secrets in requests

All tested, with made up secrets & a throwaway HTTPS server:

| Where the placeholder is              | `doup_proxy` (from its README) | microsandbox                                       |
| ------------------------------------- | ------------------------------ | -------------------------------------------------- |
| In a header, as it is                 | swapped                        | swapped                                            |
| In `Authorization: Basic`             | swapped (tested)               | **swapped**                                        |
| In base64 in any other header         | swapped                        | sent on unswapped                                  |
| In the query                          | swapped & escaped              | swapped if the secret opts in, but **not escaped** |
| In the URL's path                     | swapped                        | sent on unswapped, even when opted in              |
| In a form or JSON body                | swapped                        | swapped if the secret opts in                      |
| In a gzip body                        | swapped                        | sent on unswapped                                  |
| Two secrets in one request            | both swapped                   | both swapped                                       |
| Sent to a host the secret isn't for   | refused, in a header or URL    | refused, `403`, in a header or `Basic`             |
| A 20 MB upload, with body swapping on | streamed                       | failed, the limit is 16 MiB                        |

Not escaping matters when a secret holds a character like `&`. `REAL+all/2&y` arrived as `?k=REAL+all/2&y`, which a
server reads as a shorter secret & a second parameter.

### Everything else

|                                  | `doup_proxy`                  | microsandbox                                                                   |
| -------------------------------- | ----------------------------- | ------------------------------------------------------------------------------ |
| Isolation between plugins        | enforced by one shared proxy  | structural, each VM's own process holds only its secrets                       |
| Programs that ignore the env var | fail                          | work, it is the VM's gateway                                                   |
| Allow a host, by name            | yes                           | yes, & another site on the same address was refused (tested)                   |
| Limit a host to a port           | yes                           | yes                                                                            |
| Deny rules                       | hosts, addresses & ports      | the same, the first matching rule wins                                         |
| Bot-wide limits                  | an allow list & a deny list   | none, doup would have to merge them into each VM's rules                       |
| Private addresses                | denied by default             | denied by default                                                              |
| Response cache                   | yes, kept apart by credential | none                                                                           |
| OIDC secrets                     | yes, for five providers       | none, though a secret's value can be changed while the VM runs                 |
| Report of every request          | yes                           | not found: an allowed & a refused request both left no log by default (tested) |
| HTTP/2 on decrypted connections  | yes                           | fell back to HTTP/1.1 (tested)                                                 |
| Runs on                          | any runtime with a strategy   | microsandbox only                                                              |

Its hostname rules are good, better by default than smolvm's. With only `registry.npmjs.org` allowed & TLS interception
on, asking the same Cloudflare address for `www.cloudflare.com` was refused, & so was naming one site in the handshake &
another in the request.

Even if the echo gap were fixed, Docker would still need `doup_proxy`, so doup would have two implementations of its
most security sensitive part.

### Where it could still help

When a bot admin [turns the proxy off](../decisions/0006-share-one-proxy-across-plugins.md#more-information), plugins
get real secrets in their env. On microsandbox they could get its placeholders instead. That is a clear improvement,
even with the echo gap. It fits better than smolvm's would: `Basic` logins work, & two VMs given the same secret get the
same placeholder (tested), so a plugin can pass one on to its tools. It is an extra, not something for a first version.

## Can It Replace doup_sandbox?

**No. Keep Docker as the default & doup_sandbox as the seam.**

- **It would make a hypervisor a requirement.** doup would stop working on CI runners, cloud VMs & containers without
  `/dev/kvm`, on Intel Macs, & on Alpine hosts. Docker works in all of those.
- **It would tie doup to one young project.** ADR-0004 chose a strategy to avoid exactly that.
- **It would save little.** The Docker strategy is about 2,100 lines, tests included, & it is already written. The rest
  of `doup_sandbox` (validation, policy, tracing) is needed whatever runs the containers.

Not needing backwards compatibility doesn't change this. The problem isn't old plugins or config, it is the machines
doup has to run on.

## Fit with the Strategy's Primitives

Checked against `projects/doup_sandbox/src/strategy.go`:

| Primitive                    | microsandbox                                                                     |
| ---------------------------- | -------------------------------------------------------------------------------- |
| Gateway, `join` & `leave`    | none, the gateway becomes the proxy in process                                   |
| `newNetwork`                 | open a listener. VMs can't reach each other unless a port is published           |
| Direct sandbox               | `--net public`: the internet works & the host is refused (tested)                |
| Started, with stdio attached | `msb run --stream` (tested)                                                      |
| Run to completion            | `msb run --no-stdin` (tested)                                                    |
| Mounts                       | dirs & single files, read-only or writable. **Needs `stat-virt=off`**, see below |
| `Files`                      | `--mount-file`, read-only (tested with the CA)                                   |
| User                         | `--user uid:gid`. The process then has no effective capabilities (tested)        |
| Capabilities                 | no list to pick from. Root in the guest has all of them                          |
| Read-only root               | not found in the CLI. Only the proxy's container uses it, which wouldn't exist   |
| `ensureImage`                | `msb pull`, by digest too (tested with one of doup's public images)              |
| `imageLabels`, `localImage`  | `msb image inspect --format json` has the labels & a digest (tested)             |
| `waitCleanup` & `prune`      | mostly unnecessary, see [Cleaning up](#cleaning-up)                              |

`--security restricted` also stops a process from gaining privileges, & would suit plugins & tools that don't run as
root.

### Mounts need `stat-virt=off`

By default microsandbox hides the guest's file modes from the host. For a workspace that doup commits from, that is
wrong. This is what the host saw of files the guest made:

| Made in the guest   | On the host, by default             | With `stat-virt=off` |
| ------------------- | ----------------------------------- | -------------------- |
| A symlink           | **a plain file** holding its target | a symlink            |
| An executable       | **not executable**, `0600`          | executable, `0755`   |
| A file, mode `0640` | `0600`                              | `0640`               |

An update that added a script or a symlink would have been committed broken. `stat-virt=off` fixed all of it, & files
kept the right owner, both as root & as the user. A read-only mount stayed read-only, even when root in the guest
remounted it.

### Cleaning up

| What is killed (`SIGKILL`)         | What happened                               |
| ---------------------------------- | ------------------------------------------- |
| `msb run`                          | its VM stopped & was removed                |
| The parent of a plugin's `msb run` | stdin closed, so the plugin & its VM ended  |
| The parent of a tool's `msb run`   | **the tool kept running** until it finished |

So a crash of doup leaves at most a tool that ends by itself. `--max-duration` puts a limit on that (tested). A named VM
leaves a stopped entry behind, so doup shouldn't name them. Giving doup an `MSB_HOME` of its own keeps its VMs & images
apart from the user's.

## Benchmarks

The workloads are those of the [go-linux research](go-linux-sandbox-strategy.md#benchmarks), on the same kind of host
(WSL2 on x86_64, 20 cores, 15 GiB, Docker 29.10.2). A throwaway program (not kept) ran the real `doup_proxy` in process,
with an empty cache for each run. VMs had 4 processors & 4 GiB. Runs were one at a time, with an empty tool cache.

| Workload                  | Requests | Docker, tool only | microsandbox, tool only | Docker, with the start | microsandbox, with the start |
| ------------------------- | -------: | ----------------: | ----------------------: | ---------------------: | ---------------------------: |
| `go mod tidy`             |       90 |             2.4 s |                   2.3 s |                  2.9 s |                        3.4 s |
| `cargo generate-lockfile` |      178 |             3.9 s |                   3.2 s |                  5.7 s |                        5.1 s |
| `bun install`             |      213 |             0.9 s |                   1.1 s |                  1.4 s |                        2.1 s |
| `npm install`             |      217 |             4.3 s |               **7.6 s** |                  5.0 s |                    **8.1 s** |

Tool times are the median of four runs, times with the start the mean of two. No request was denied. When reading these:

- **npm is about 1.8 times slower.** The other three are close to Docker. Why wasn't looked into.
- **Only the microsandbox runs went through the proxy**, & Docker's containers could use all 20 cores.
- **The network is real**, so small differences mean nothing: Cargo under Docker varied from 2.4 to 5.4 s.

Starting:

|                                         | microsandbox |       Docker |
| --------------------------------------- | -----------: | -----------: |
| `alpine`, start to finish               |        0.7 s | not measured |
| `node:24-slim`, start to finish         |        0.7 s |        0.5 s |
| Eight `alpine` at once                  | 1.3 to 1.8 s | 1.4 to 1.5 s |
| Another command in a VM already running |       0.03 s | not measured |

A cached image starts without asking the registry, so doup doesn't need the archive workaround smolvm did. Eight idle
VMs used roughly 0.3 to 0.5 GiB between them. The default VM has 1 processor & 512 MiB, so doup would have to ask for
more.

## Licensing

microsandbox is Apache-2.0. The kernel it boots is GPL-2.0-only, in a separate library (`libkrunfw`) that only `msb`
loads. As with smolvm, doup would run it as a separate program & contain none of it, so doup's own license isn't
affected. Shipping `msb` with doup would mean meeting those licenses' terms for the parts passed on.

This is an explanation, not legal advice.

## Risks

### Security record

GitHub lists 17 advisories, published between 23 June & 7 December 2026: 2 critical, 8 high & 7 medium. These are the
ones closest to what doup would use:

- [IPv4-mapped IPv6 addresses got around DNS rebind protection](https://github.com/superradcompany/microsandbox/security/advisories/GHSA-v693-3rfr-6q3q)
  (critical, fixed in `0.6.3`)
- [A guest could reach another sandbox's files through its disk's journal](https://github.com/superradcompany/microsandbox/security/advisories/GHSA-3f94-vm6x-3jv3)
  (high, fixed in `0.7.9`)
- [NAT64 addresses got around network rules](https://github.com/superradcompany/microsandbox/security/advisories/GHSA-cg9x-2vfm-3j58)
  (high, fixed in `0.7.5`)
- [A guest could change the access rules of files in a mount](https://github.com/superradcompany/microsandbox/security/advisories/GHSA-x9gp-ghhx-g5rq)
  (medium, no fixed version listed)
- [Its files were writable by other users of the host](https://github.com/superradcompany/microsandbox/security/advisories/GHSA-p3pm-rfp7-6h92)
  (medium, no fixed version listed)

The last two look fixed in `v0.8.7`, even though their advisories don't say so. The guest's `setfacl` was refused, & the
VM's process created files with a safe umask. Only the first one's access rules were tried, not its SELinux part.

Fewer advisories than smolvm doesn't prove safer code. It may only mean fewer people have looked. A `0.9` preview adds
an optional [jailer](https://docs.microsandbox.dev/operations/jailer) that confines the host side of a VM on Linux,
which would limit the damage of an escape.

### The project

- **Churn.** Three releases & two release candidates so far in December, eight releases in November. doup would pin one
  exact version & test each bump.
- **Few maintainers**, though more than smolvm: two author names account for 59% of 1,759 commits.
- **Provenance.** Releases have checksums but no GitHub attestation, which is less than doup asks of its own updates
  ([ADR-0038](../decisions/0038-verify-self-updates-against-their-build-provenance-natively-with-sigstore-go.md)).
- **Size.** 36 MB to download & 84 MB unpacked.

### GitHub's runners

- **amd64 Linux is likely fine.** GitHub
  [opened up hardware acceleration](https://github.blog/changelog/2024-04-02-github-actions-hardware-accelerated-android-virtualization-now-available/)
  on its 2 processor Linux runners in 2024, after a step that makes `/dev/kvm` accessible. microsandbox runs its own VM
  tests on GitHub's larger amd64 runners.
- **It isn't guaranteed.** GitHub's [docs](https://docs.github.com/en/actions/concepts/runners/github-hosted-runners)
  call nested virtualization "technically possible" but "not officially supported".
- **arm64 Linux & macOS are unknown.** Nothing found says they work. The jobs microsandbox sets up `/dev/kvm` for only
  run on amd64. Without arm64, half of tier 1
  ([ADR-0032](../decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)) couldn't be tested in CI.

## The Three Candidates

|                               | go-linux                        | smolvm                       | microsandbox                  |
| ----------------------------- | ------------------------------- | ---------------------------- | ----------------------------- |
| Needs a hypervisor            | no                              | yes                          | yes                           |
| License                       | GPL-2.0-only code in the binary | no effect on doup            | no effect on doup             |
| How doup would use it         | a separate GPL helper           | its CLI                      | its CLI                       |
| `npm install`, against Docker | 12 times slower                 | 1.2 times slower             | 1.8 times slower              |
| Telling plugins apart         | a listener per sandbox          | a decider, given the VM's ID | a listener per sandbox        |
| DNS leaks by default          | not covered                     | yes                          | no, with the rules above      |
| Windows                       | slow & no security boundary     | the proxy can't work         | in preview, untested          |
| Cleaning up after a crash     | not covered                     | needs building               | mostly built in               |
| Published advisories          | not covered                     | 113 in two months            | 17 in six months              |
| Verdict                       | not now                         | viable, opt-in               | **viable, opt-in, preferred** |

The npm figures come from different sessions, so only their size means anything.

## If It Is Picked Up

1. **Tie a proxy session to a listener.** Let a session own every connection a given listener accepts, instead of a
   network prefix, & let each strategy provide its own gateway: a container for Docker, the proxy in process for the
   rest. All three papers need this, & it can be built & tested without any of the candidates.
2. **Try it where it hasn't been.** A short workflow that boots one VM on GitHub's standard amd64 & arm64 Linux runners
   would settle the biggest unknown. Then an Apple Silicon Mac & Windows. Stop here if the places that need it can't run
   it.
3. **Build the strategy** behind an explicit setting that a bot admin turns on, never a silent fallback when Docker is
   missing. `msb doctor` already explains what a host lacks, so doup can pass that on.
4. **Record it** in a new ADR, & amend ADR-0006's safeguard 1 to allow a listener as well as a pair of addresses.

Open questions:

- Does the user install `msb`, or does doup download a pinned version?
- Is it better to wait for `0.9`, given it changes how VMs are supervised?
- How much memory & how many processors should each VM get?
- Do `msb pull` & Docker's credential helpers work together for private images? If not, doup can pull images itself
  ([ADR-0029](../decisions/0029-talk-to-oci-registries-with-go-containerregistry.md)) & hand them over with `msb load`.
- Why is npm slower, & does giving the VM more processors help?

## What Would Change the Verdict

- **Towards building it:** users who can't or won't run Docker, or a plan to run plugins from people doup's users don't
  trust.
- **Towards dropping `doup_proxy` on it:** microsandbox removing secrets from responses. The cache, OIDC & reports would
  still need an answer.
- **Away from it:** no `/dev/kvm` on the runners that matter, an escape from the guest that is slow to be fixed, or the
  company putting its hosted version ahead of the local one.
