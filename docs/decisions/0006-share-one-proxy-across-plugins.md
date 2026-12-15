---
status: accepted
date: 2026-12-15
decision-makers: Brad Jones
tags:
  - security
  - plugins
  - proxy
---

# Share one proxy across all plugins

## Context and Problem Statement

Plugins access secrets only through a proxy ([ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md)). Should
all plugins share one proxy, or should each plugin get its own sidecar proxy?

## Decision Drivers

- **Critical:** one plugin must never be able to see or use the secrets of another.
- Isolation must hold whatever container runtime is used ([ADR-0004](0004-container-runtime-behind-a-strategy.md)), not
  only on Docker with its default host firewall.
- Fewer moving parts & lower resource usage.

## Considered Options

- One proxy shared by all plugins
- One sidecar proxy per plugin

## Decision Outcome

Chosen option: "One proxy shared by all plugins", as done by [doup-bun](https://github.com/brad-jones/doup-bun), because
its isolation was verified to hold (see [More Information](#more-information)) once the safeguards below are added. It
runs one proxy per doup invocation rather than one per plugin.

As in doup-bun, each plugin gets its own internal network that only it & the proxy are on, a session in the proxy holds
that plugin's secrets & network rules, & each secret is replaced by a random, per plugin placeholder that only the proxy
can swap for the real value.

The proxy must also enforce these safeguards, which doup-bun lacked:

1. **A connection belongs to a session only if both of its addresses are on that session's network.** doup-bun picks the
   session by the proxy address a connection arrived on alone. Linux accepts a packet for any of its addresses on any
   interface, so a plugin able to send raw packets can reach the proxy's address on another plugin's network. Checking
   that the peer is on the same network as that address stops this without relying on the host's firewall.
2. **Plugin containers, & the containers they run, drop all Linux capabilities by default**, & can never be granted
   `NET_RAW` or `NET_ADMIN`, nor run privileged. So they can't send raw packets, or change their own addresses & routes.
   With `NET_ADMIN`, a container could add an address in another plugin's network to its own interface & a route to the
   proxy's address there. The proxy would then see both addresses on that network, & safeguard 1's peer check would
   pass.
3. **A response to a request that carries a secret is only ever served to requests carrying the same secret, & is never
   stored when it echoes one.** The response cache is shared between plugins, so a response obtained with one plugin's
   secret must never be served to a plugin that doesn't hold that secret, & a response that echoes a secret must never
   be stored at all.
4. **The proxy never connects to any of its own addresses**, whatever a session's network rules allow, so it can't be
   made to forward a request into another session.

### Consequences

- Good, because only one proxy container runs per doup invocation.
- Good, because isolation holds whatever container runtime is used, not just Docker with its default firewall.
- Bad, because isolation between plugins is enforced by the proxy, so it must stay covered by cross session tests.
- Bad, because a response to a request that carries a secret is only cached per credential, so it is fetched upstream
  for every other secret, & always when it echoes a secret.
- Neutral, because a tool that needs a capability must be granted it explicitly (never `NET_RAW` or `NET_ADMIN`).

### Confirmation

The proxy's tests cover two sessions sharing one proxy, showing that:

- each connection is attributed to the session of its network, & one with a peer from another network is refused;
- a plugin sending another plugin's placeholder sends it as is, never the other plugin's secret;
- a response to a request that carried a secret is only ever served from the cache to requests carrying the same secret,
  & is never stored when it echoes one;
- the proxy refuses to forward to any of its own addresses.

An end to end test runs a plugin container that tries to open a raw socket, to add an address in another plugin's
network or a route to it, & to connect to the proxy's address on that network, & checks all of them fail.

## Pros and Cons of the Options

### One proxy shared by all plugins

- Good, because only one proxy runs per doup invocation.
- Bad, because isolation between plugins must be enforced by the proxy itself, which is harder to get right.

### One sidecar proxy per plugin

- Good, because isolation is structural, each proxy only holds one plugin's secrets.
- Bad, because there are more containers to run & coordinate.
- Neutral, because a cache shared between sidecars (doup-bun's cache supports a shared volume) would still need
  safeguard 3.

## More Information

Accepted after verifying doup-bun's proxy (`master` at [333d23b](https://github.com/brad-jones/doup-bun/commit/333d23b))
with throwaway proof of concept tests & containers, which were not kept:

- **Session attribution:** two sessions sharing one proxy were each attributed correctly, & a placeholder from another
  session was sent as is, not swapped for that session's secret. Placeholders are 160 random bits.
- **Shared cache, a leak:** session B fetched a `Cache-Control: public` response that echoed its secret; session A then
  got it, & B's real secret, from the cache. Not caching responses to requests that carry a secret fixed it, with all of
  doup-bun's proxy tests still passing.
- **Raw packets, a leak without Docker's firewall:** a plugin keeps Docker's default capabilities, including `NET_RAW`.
  It sent a spoofed TCP handshake to the proxy's address on another network via its own network. The proxy's kernel
  accepted it & answered from that other address, so the proxy would have taken the plugin for another session. On
  Docker 29 this is only stopped by Docker's `DOCKER-INTERNAL` iptables rules for internal networks, which apply to
  bridged traffic only while `br_netfilter` is on. In a lab without those rules the attack worked. Checking the peer's
  address (safeguard 1) refused it, & dropping capabilities (safeguard 2) made raw sockets fail with `EPERM`. The
  attacking plugin still couldn't use the other session's secrets without its placeholder, but did get its network
  rules.
- **The proxy calling itself:** asking the proxy to forward to its own address on another network was refused, but only
  as a side effect of it forwarding in origin-form & denying non-public addresses by default, hence safeguard 4.

Safeguard 3 was amended while planning the `add-doup-proxy` OpenSpec change (design D14). It first said responses to
requests that carry a secret are never cached. But the leak found above was a **shared entry** that every session could
read, not caching itself, & authenticated `GET`s need caching, eg: GitHub's API, where the token is there to raise rate
limits & a revalidation answered `304` is close to free. So the cache is partitioned by credential instead: an entry
obtained with secrets only ever answers requests carrying the same secrets, & a response in which the proxy scrubbed a
secret is never stored.

The `add-doup-proxy` change covers safeguards 1, 3 & 4 with in-process tests over several local addresses. The end to
end test with real containers (a raw socket & a spoofed connection) lands with the container runtime change, as does
safeguard 2.

Safeguard 2 was amended while planning that change, `add-doup-sandbox` (see its `design.md`, D4): it first only named
`NET_RAW`, but `NET_ADMIN` allows the same attack without raw sockets, by giving a container another network's address.
`SYS_ADMIN` was considered too & left grantable: changing an existing network namespace needs `NET_ADMIN` in the user
namespace that owns it. `add-doup-sandbox` lands safeguard 2 & the end to end test.

Amended while planning the `add-doup-host` OpenSpec change (see its `design.md`, D7, D12 & D13): the bot admin may
disable the proxy. Plugins then get direct sandboxes ([ADR-0004](0004-container-runtime-behind-a-strategy.md)), each
with a route out of its own, & the real values of the secrets their config references, in their env
([ADR-0025](0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)). The safeguards the proxy enforces
(1, 3 & 4), its network rules & its placeholders then don't apply. A plugin still only gets the secrets its own config
references, its containers still drop their capabilities (safeguard 2), & separation between plugins rests on the
container runtime's network isolation, eg: Docker's rules between bridge networks, rather than on the proxy.
