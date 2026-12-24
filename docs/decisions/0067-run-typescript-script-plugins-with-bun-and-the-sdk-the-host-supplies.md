---
status: accepted
date: 2026-12-24
decision-makers: Brad Jones
tags:
  - plugins
  - host
  - sdk
---

# Run TypeScript script plugins with Bun, in an image the bot admin picks, with the SDK the host supplies

## Context and Problem Statement

Script plugins run in a runtime container with inline dependencies
([ADR-0010](0010-script-plugins-declare-dependencies-inline.md)), & their authors use doup's SDK rather than JSON-RPC
([ADR-0066](0066-generate-typescript-bindings-checked-at-run-time-over-a-vscode-jsonrpc-runtime.md)). For TypeScript,
which image runs the script, how does the script reach `@doup/plugin` while Bun still installs its inline dependencies,
how is the script put in the container, & what identifies the plugin where an image plugin has a digest? The issue's
owner asked that the bot admin set the image of each script runtime, & pin it with a digest if they want.

## Decision Drivers

- A script is one file, with no `package.json`, build step or published package.
- The SDK must match the host that runs it.
- A script plugin keeps every guarantee of an image plugin: sandbox, proxy, secrets & network rules.
- What runs must be what the plugin's identity says, as pull request fingerprints use it.

## Considered Options

- The host writes the script & its own SDK bundle into a bot-configured Bun image
- `@doup/plugin` published to npm, & installed like any inline dependency
- An official runtime image with the SDK baked in
- The script's file bind mounted into the container

## Decision Outcome

Chosen option: "The host writes the script & its own SDK bundle into a bot-configured Bun image".

- **Image**: the bot config's `script_runtimes.typescript`, by default `docker.io/oven/bun:1-slim`. It isn't locked: a
  tag runs whatever the container runtime has under it, & the admin pins it with a digest. Keying by language leaves
  room for `python`.
- **SDK**: `doup_host` embeds a bundle of `@doup/plugin` (with its runtime & `vscode-jsonrpc` inlined), built by its
  `generate` task with `bun build` & committed in `gen/`. It is written into every script container as
  `/doup/node_modules/@doup/plugin`, so it matches the host & needs no network.
- **Script**: its content, read when the plugin is resolved, is written into the container at `/doup/plugin/<file>`. It
  runs as `bun run --install=fallback /doup/plugin/<file>` in `/doup/plugin`: `fallback` resolves `@doup/plugin` from
  `node_modules` & still auto-installs inline, versioned imports (eg: `yaml@2`) through the proxy. A repo's own
  `bunfig.toml` or `node_modules` never apply.
- **Identity**: the plugin's digest is `sha256:` & the SHA-256 of the script's content.

We rejected "`@doup/plugin` published to npm", because releasing it needs registry credentials & a release step, & a
script could pin an SDK that doesn't match its host. "An official runtime image", because the owner wants bot admins to
pick the image. "Bind mounting the script", because an edit after the digest was taken would run under that digest, &
Docker Desktop would need the path shared.

### Consequences

- Good, because a script author writes one file & imports `@doup/plugin`, which always matches the host.
- Good, because the admin controls & can pin the runtime image without a repo or lock file changing.
- Good, because everything after a container starts is shared with image plugins.
- Bad, because an image by tag moves, unless the admin pins it.
- Bad, because editors can't type check `@doup/plugin` until it is also published, a follow-up.
- Bad, because each container installs the script's packages again, through the proxy's cache.
- Neutral, because `--install=fallback` & versioned imports are Bun behaviors the host's end to end tests pin.

### Confirmation

`projects/doup_host/tests/e2e` runs script plugins in Docker: one using only the SDK with no network, one importing
`yaml@2` through the proxy, one whose install is refused, & a platform script. A unit test checks the embedded bundle
exports the SDK's `serve*` functions.

## More Information

Refines how [ADR-0010](0010-script-plugins-declare-dependencies-inline.md) puts a script in its container (written, not
mounted) & its example image. Accepted as part of the `add-typescript-script-plugins` OpenSpec change (design D5 to D7),
produced unattended by the openspec-factory skill; it takes effect when that change merges. Python scripts follow in a
later change, with a `uv` image under `script_runtimes.python`. A throwaway check (not kept) confirmed the Bun behavior
in `docker.io/oven/bun:1-slim` (Bun 1.5) as a non-root user.
