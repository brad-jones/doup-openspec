---
status: accepted
date: 2026-12-15
decision-makers: Brad Jones
tags:
  - plugins
  - architecture
  - config
  - security
---

# A plugin container serves one workspace, is configured by env vars & runs tools through `host.run`

## Context and Problem Statement

The plugin interfaces are defined ([ADR-0024](0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md))
& every plugin gets a sandbox & a proxy session of its own ([ADR-0006](0006-share-one-proxy-across-plugins.md)). The
host must still decide how a plugin's containers meet the repos they work on, how a plugin receives its config (its
`with`), & how it runs tools such as a package manager. Each earlier version answered differently:

- The Rust version & doup-go ran plugins as WASM components, handed config to them through a `configure` call (the WIT
  worlds' way), & ran tools through `host-api.run`, doup-go as a sidecar container per call with `/workspace`,
  `/container-init` & `/container-cache` mounted.
- doup-bun ran a container per plugin over JSON-RPC, gave each update a fresh container, passed `with` as env vars
  (`withToEnv`) with no `configure`, & ran tools through `host.run`.

Discovery must see a clone read-only, & each update needs its own worktree writable, untouched by any other update. How
should plugin containers be started, configured & allowed to run tools?

## Decision Drivers

- Discovery must never write to a clone, & one update must never touch another's worktree.
- A plugin in any language should read its config without an SDK.
- No secret reaches a plugin unless config gives it to that plugin.
- A tool must never get more network than its plugin, & nothing of a plugin may still write to a worktree once its
  update has returned.

## Considered Options

How a plugin's containers meet workspaces:

- A container per workspace: read-only for discovery, fresh & writable for each update
- One long-lived container per plugin, with a parent dir mounted

How a plugin receives its config:

- Env vars, as doup-bun's `withToEnv`
- A `configure` call, as the WIT worlds of the Rust version & doup-go
- A mounted config file

How a plugin runs tools:

- `host.run`, only while `applyUpdates` is in flight, in the plugin's own sandbox & session
- `host.run` with the tool choosing its own sandbox or network

## Decision Outcome

Chosen options: "A container per workspace", "Env vars" & "`host.run`, only while `applyUpdates` is in flight, in the
plugin's own sandbox & session", because each workspace is mounted only as it should be, any language reads env vars, &
a tool gets exactly its plugin's network & is gone before its update returns.

- **A container serves one workspace.** An ecosystem plugin is started read-only on a clone for discovery, version &
  release note lookups, & in a fresh container on a writable worktree for each update, running as the workspace's owner.
  A container holds at most one `applyUpdates` call at a time, & a second one in flight is refused. Platform plugins get
  no workspace. There is no handshake: a container is running as soon as it starts.
- **Config is env vars.** Each entry of a plugin's `with` becomes one env var, its key upper-cased, with no prefix, eg:
  `github_token: abc` becomes `GITHUB_TOKEN=abc`. So a `with` is flat: snake_case keys (`[a-z][a-z0-9_]*`) & scalar
  values (strings, numbers & booleans), checked when config loads. Upper-casing such a key is one to one, so two keys
  never give the same var. A plugin needing a list or a nested value encodes it in a string. `${secret:NAME}` references
  become the plugin's session placeholders. The proxy & CA env vars are set after the config's, so a `with` key can't
  point a plugin around the proxy. A plugin checks its config at startup, & either exits with its reason on stderr or
  fails calls with an `InvalidConfig` error.
- **Tools run only during an update.** `host.run` is refused (`RunNotPermitted`) unless an `applyUpdates` call is in
  flight on that container, so read-only & platform containers can't run tools. A tool runs to completion in the
  plugin's own sandbox, with its proxy session's env & CA, as the workspace's owner, with no capabilities, & with
  `/workspace` (writable), `/container-init` (read-only) & `/container-cache` mounted, as in the Rust version's
  `host-api.run` & doup-go's sidecars. Its output goes back to the plugin only. When the update ends, or is abandoned,
  every tool it admitted is killed & removed **before `applyUpdates` returns**.

We rejected "One long-lived container per plugin, with a parent dir mounted", because mounting a parent dir writable
would let discovery write to the clone & let one update touch another's worktree.

We rejected "A `configure` call", because WIT needed one to hand config to a component, but a container already has a
natural way to receive it, & a call needs an SDK or hand-written JSON-RPC before a plugin can read a setting.

We rejected "A mounted config file", because every plugin would need to find, read & parse a file, & a file holding
config is on disk.

We rejected "`host.run` with the tool choosing its own sandbox or network", because a tool must never get more network
than its plugin.

### Consequences

- Good, because a clone is never writable during discovery, & each update's worktree is only ever mounted into its own
  container & that container's tools.
- Good, because a plugin in any language reads its config as any tool would, eg: `GITHUB_TOKEN`, with no SDK.
- Good, because once `applyUpdates` returns, nothing of the plugin's still writes to the worktree.
- Bad, because each update pays a container start, about 0.4 s by doup-go's benchmark, small next to an update.
- Bad, because a plugin needing structured config must parse it out of a string.
- Bad, because when the bot admin disables the proxy, a plugin's env holds the real secrets its config references, so
  they are visible to `docker inspect` on that machine. The same machine & user already hold them (the bot's env), & it
  only happens when the admin turned the proxy off.
- Neutral, because a `with` key such as `path` changes the plugin's own `PATH`, which is accepted: whoever writes the
  repo config also chooses the plugin's image.
- Neutral, because a plugin still chooses its tools' images, as in every prior version, & a tool is no more trusted than
  its plugin.

### Confirmation

`projects/doup_host/tests` runs fixture plugins on a real Docker daemon, covering read-only & writable workspaces, a
second update refused, config arriving as env vars with placeholders in place of secrets, `host.run` refused outside an
update, & every tool killed & removed before `applyUpdates` returns, including when it is abandoned. `doup_config`'s
tests reject nested values, arrays, nulls & non-snake_case keys in a `with`.

## Pros and Cons of the Options

### A container per workspace

- Good, because each workspace is mounted only as its use needs.
- Bad, because a plugin pays a container start per update.

### One long-lived container per plugin, with a parent dir mounted

- Good, because a plugin starts once per repo.
- Bad, because discovery could write to the clone & one update could touch another's worktree.

### Env vars

- Good, because every language reads them, without an SDK or a handshake.
- Bad, because they are flat strings, so config must be too.
- Bad, because with the proxy disabled, real secrets are visible in the container's config.

### A `configure` call

- Good, because config could be any JSON value.
- Bad, because a plugin needs an SDK or hand-written JSON-RPC before it can read a setting, & the host needs a handshake
  before its first call.

### A mounted config file

- Good, because config could be any JSON or YAML value.
- Bad, because each plugin must find & parse a file, & config with secrets is written to disk.

### `host.run`, only while `applyUpdates` is in flight, in the plugin's own sandbox & session

- Good, because a tool has exactly its plugin's network & secrets, & never outlives its update.
- Bad, because a plugin can't run a tool during discovery.

### `host.run` with the tool choosing its own sandbox or network

- Bad, because a tool could get more network than its plugin.

## More Information

Recorded while planning the `add-doup-host` OpenSpec change (see its `design.md`, D7, D8, D9, D10, D13 & D16). When the
bot admin disables the proxy, plugins get direct sandboxes & their real secrets, see
[ADR-0006](0006-share-one-proxy-across-plugins.md) & [ADR-0004](0004-container-runtime-behind-a-strategy.md).
