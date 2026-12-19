## Context

The host starts one proxy per run, on demand, & every repo of a run shares it
([ADR-0006](../../../docs/decisions/0006-share-one-proxy-across-plugins.md)). `doup.lock` lives in each repo & pins its
plugins ([ADR-0017](../../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)).

## Goals / Non-Goals

**Goals:** the proxy image of every run is pinned by digest through `doup.lock`, for the official & custom images alike,
without a chicken & egg problem for the release that publishes it.

**Non-Goals:** keeping this repo's lock current automatically (#40), a proxy per image, baking a digest into the build.

## Decisions

### D1: Where the proxy is pinned, & what says which image it is

Recorded in
[ADR-0046](../../../docs/decisions/0046-pin-the-proxy-image-in-the-lock-file-from-the-bot-configs-reference.md): the bot
config's `proxy.image` is the reference, the lock pins it, & the default is the official image's `latest`.

### D2: A `[proxy]` table, not an `images` entry

The proxy isn't a plugin & no plugin's `use` refers to it. In `images` it would be pruned by `Retain` whenever `doup
add`, `doup remove` or `doup upgrade` locked the plugins without knowing the bot config. In a table of its own, those
leave it alone, & only `doup lock` (with the bot config) & `doup init` decide it. `LockedProxy` has the same fields as a
version plus the name, & matches with the same rules (`LockedVersion.matches`).

### D3: Locking takes the bot config, optionally

`LockOptions.Bot` switches proxy locking on: nil leaves the entry as it is. `doup lock` loads the bot config the way
local mode does (`LoadBotOrDefault`), so a missing file is fine. `Init` passes an empty one, locking the official image.
Reporting is `LockReport.Proxy`, not an entry of `Plugins`, so reports of `add`, `remove` & `upgrade`, which list
plugins, don't change.

### D4: Resolution reuses the plugin rules

`ResolveProxy` mirrors `Resolve`: a digest runs as is, otherwise the lock entry's digest, else a `*ProxyNotLockedError`.
`ResolveProxyUnlocked` mirrors `ResolveUnlocked`. The host loader in `doup_core` resolves it per plugin, & only for a
plugin that reaches the proxy (the proxy isn't disabled & the plugin has a network), so a repo of offline plugins needs
no proxy locked.

### D5: One proxy, first plugin wins

The runtime has a single gateway, so the proxy image is `PluginSpec.ProxyImage` of the first plugin to start it. A later
plugin, of another repo, that pins another image runs on the running proxy & logs a warning. Failing it instead would
make a bot's repos fail depending on which loaded first, & locks of one bot's repos usually differ only by when they
were locked. Repos are not told apart by which proxy they get, as the admin chose the reference.

### D6: The host's own fallback stays

A host given no `ProxyImage` still runs the bot config's `proxy.image` as is, else the official image of its version.
That keeps `doup_host`'s tests & embedders working without a lock; `doup_core` always gives one when a proxy is needed.

## Risks / Trade-offs

- A doup may now run another release's proxy: the proxy's JSON-RPC protocol must stay compatible, or locks be upgraded
  with doup. Pre 1.0 there is no promise either way.
- `doup lock` fails on a bot config that doesn't load, eg: one referencing an unset env var.
- Until a release publishes the proxy's `latest`, `doup lock`, & `doup init`, can't lock the official proxy.

## Migration Plan

Roll back by reverting the change: a lock with a `proxy` table is then rejected by an older doup, so delete the table.
