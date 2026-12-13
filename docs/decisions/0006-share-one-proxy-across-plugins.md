---
status: accepted
date: 2026-12-13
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
2. **Plugin containers, & the containers they run, drop all Linux capabilities by default**, & always `NET_RAW`, so they
   can't send raw packets at all.
3. **Responses to requests that carry a secret are never cached.** The response cache is shared between plugins, so a
   response obtained with one plugin's secret, which may even echo the secret, must never be served to another.
4. **The proxy never connects to any of its own addresses**, whatever a session's network rules allow, so it can't be
   made to forward a request into another session.

### Consequences

- Good, because only one proxy container runs per doup invocation.
- Good, because isolation holds whatever container runtime is used, not just Docker with its default firewall.
- Bad, because isolation between plugins is enforced by the proxy, so it must stay covered by cross session tests.
- Bad, because responses to requests that carry a secret are always fetched upstream, never from the cache.
- Neutral, because a tool that needs a capability must be granted it explicitly (never `NET_RAW`).

### Confirmation

The proxy's tests cover two sessions sharing one proxy, showing that:

- each connection is attributed to the session of its network, & one with a peer from another network is refused;
- a plugin sending another plugin's placeholder sends it as is, never the other plugin's secret;
- a response to a request that carried a secret is never served from the cache;
- the proxy refuses to forward to any of its own addresses.

An end to end test runs a plugin container that tries to open a raw socket & to spoof a connection to the proxy's
address on another plugin's network, & checks both fail.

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
