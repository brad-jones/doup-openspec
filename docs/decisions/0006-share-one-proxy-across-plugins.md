---
status: proposed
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
- Fewer moving parts & lower resource usage.

## Considered Options

- One proxy shared by all plugins
- One sidecar proxy per plugin

## Decision Outcome

Proposed option: "One proxy shared by all plugins", as done by [doup-bun](https://github.com/brad-jones/doup-bun), on
the condition that it can be shown to isolate each plugin's secrets.

This stays `proposed` until the doup-bun architecture has been explored & the isolation confirmed. If it can't be made
safe, this ADR is rejected in favor of one sidecar proxy per plugin, as in the
[original Rust version](https://github.com/brad-jones/doup).

### Confirmation

Before accepting: review the doup-bun proxy architecture, & add tests showing a plugin cannot obtain, or make requests
with, the secrets of another plugin.

## Pros and Cons of the Options

### One proxy shared by all plugins

- Good, because only one proxy runs per doup invocation.
- Bad, because isolation between plugins must be enforced by the proxy itself, which is harder to get right.

### One sidecar proxy per plugin

- Good, because isolation is structural, each proxy only holds one plugin's secrets.
- Bad, because there are more containers to run & coordinate.
