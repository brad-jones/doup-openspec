---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - plugins
---

# Script plugins declare their dependencies inline

## Context and Problem Statement

Besides OCI image plugins ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)), doup will support script
plugins: a local file path (eg: `./.doup/ecosystems/apm.ts`) for those bespoke occasions where you might otherwise reach
for [Renovate's custom regex manager](https://docs.renovatebot.com/modules/manager/regex/). They need a lower barrier to
entry than building & publishing an image. How do script plugins run, & how do they get their dependencies?

## Decision Drivers

- Must be cheaper & quicker to write than an OCI image plugin.
- Must still run inside a container, like every other plugin.
- Must not require a separate manifest or build step.

## Considered Options

- Scripts with their own project files (eg: `package.json`, `requirements.txt`)
- Scripts with dependencies declared inline, run in a runtime container

## Decision Outcome

Chosen option: "Scripts with dependencies declared inline, run in a runtime container", because a single file is the
lowest barrier to entry.

The host mounts the script into an appropriate runtime image (eg: `oven/bun:latest` or `astral/uv:latest`). Only scripts
with dependency metadata embedded in them are supported:

- Bun: <https://bun.com/docs/runtime/auto-install>
- Python (uv): <https://docs.astral.sh/uv/guides/scripts/#declaring-script-dependencies>

### Consequences

- Good, because a plugin is a single file, with no build step.
- Good, because script plugins are still isolated in containers.
- Bad, because only languages whose runtimes support inline dependency metadata can be supported.
- Neutral, because script authors still shouldn't deal with JSON-RPC details, they use the official SDKs (see
  [ADR-0008](0008-generate-plugin-bindings-with-our-own-generator.md)).

## More Information

How TypeScript scripts reach their container & which image they run in is refined by
[ADR-0068](0068-run-typescript-script-plugins-with-bun-and-the-sdk-the-host-supplies.md): the host writes the script's
content into the container rather than mounting it, & the image is the bot admin's choice, by default
`docker.io/oven/bun:1-slim` rather than `latest`.
