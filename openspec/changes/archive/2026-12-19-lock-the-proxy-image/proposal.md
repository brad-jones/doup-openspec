## Why

doup's own runs should use a fixed, verifiable proxy image, & so should a custom one (issue #41). Today a doup of
version `X` runs the proxy image tagged `X`, or the bot config's `proxy.image` as a tag. Pinning the digest in the
config has a chicken & egg problem: the release that publishes a proxy image is the one that needs its digest. Plugins
already avoid it, as `doup.lock` pins what they resolve to.

## What Changes

- `doup.lock` also pins the proxy image, in a `[proxy]` table beside `images`.
- The bot config's `proxy.image` becomes a reference written as a plugin's `use` is (tag, `@range` or `@digest`),
  defaulting to the official proxy image's `latest` instead of doup's own version.
- `doup lock` reads the bot config (optional), & locks the proxy image as `proxy`, kept, upgraded & reported like a
  plugin. `doup init` locks the official one.
- `doup update` runs the image the repo's lock pins, & fails a repo whose proxy image isn't locked. `--allow-unlocked`
  also runs an exact tag the runtime has, as it does for a plugin.
- The host takes the proxy image from the plugin it is loading, falling back to its previous behavior (the bot config's
  image as is, else the official image of its version) for embedders without a lock.
- `task run:update` points the proxy at the locally built `0.0.0-dev` image.
- Record the decision in ADR-0046.

Out of scope: keeping this repo's own `doup.lock` current (it needs a release that publishes the proxy's `latest` tag,
then `doup lock --upgrade`), a doup ecosystem plugin that does it (#40), & baking a digest into doup at build time.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `config/lock-file`: the optional `proxy` entry.
- `config/bot-config`: `proxy.image` is a reference that defaults to the official image's `latest`.
- `core/lock`: locks the proxy image too.
- `cli/lock`: the command pins it, from the bot config.
- `cli/update`: runs the locked proxy image, & `--allow-unlocked` covers it; doup's version no longer chooses it.
- `host/proxy`: the image a plugin is given, & one proxy per run.
- `release/artifacts`: `latest` is what a doup locks by default.

## Impact

- `doup_config`: `ParseProxyRef`, `DoupLockFile` proxy methods, bot config validation & schema.
- `doup_host`: `ResolveProxy`, `ResolveProxyUnlocked`, `PluginSpec.ProxyImage`, `ProxyNotLockedError`.
- `doup_core`: `LockOptions.Bot`, `LockReport.Proxy`, the host loader, `Init`.
- `doup_cli`: `doup lock` loads the bot config & reports the proxy.
- `Taskfile.yaml`, READMEs, `docs/releasing.md`, ADR-0046 & the ADR index.
