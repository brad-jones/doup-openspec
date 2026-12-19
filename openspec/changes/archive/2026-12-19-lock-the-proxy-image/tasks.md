## 1. Config

- [x] 1.1 In `doup_config`, add `ParseProxyRef` & `OfficialProxyRepository`, validate `proxy.image` with it & update the
      bot schema. Verify with `plugin_ref_test.go` & `bot_test.go`.
- [x] 1.2 Add the `[proxy]` entry to `DoupLockFile` (`FindProxy`, `SetProxy`, `ClearProxy`, `Proxy`). Verify with
      `lock_test.go`: round trip, matching, pinned images.

## 2. Host

- [x] 2.1 Add `ResolveProxy`, `ResolveProxyUnlocked`, `ProxyNotLockedError` & `PluginSpec.ProxyImage`; start the proxy
      with the first plugin's image & warn about another. Verify with `resolve_test.go`.

## 3. Core & CLI

- [x] 3.1 Lock the proxy image in `planLock` (`LockOptions.Bot`, `LockReport.Proxy`, upgrade by `proxy`), & from `Init`.
      Verify with `lock_test.go` & `init_test.go`.
- [x] 3.2 Resolve the proxy image in the host loader, only for plugins that reach the proxy. Verify with
      `plugins_test.go`.
- [x] 3.3 Make `doup lock` load the bot config & report the proxy. Verify with `go test ./projects/doup_cli/...`.

## 4. Docs & tooling

- [x] 4.1 Point `task run:update` at the local proxy image; update the READMEs & `docs/releasing.md`.
- [x] 4.2 Add ADR-0046 & its index row.
