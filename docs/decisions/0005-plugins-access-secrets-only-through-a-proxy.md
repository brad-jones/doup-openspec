---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - security
  - plugins
  - proxy
---

# Plugins access secrets only through a proxy

## Context and Problem Statement

Plugins need to call authenticated services (eg: registries & platforms) but are arbitrary, possibly third party, code.
How do plugins make authenticated requests without being trusted with real secrets?

## Decision Drivers

- Plugins must never see real secret values.
- One plugin must never be able to see or use another plugin's secrets.

## Considered Options

- Pass secrets to plugins directly (eg: environment variables)
- A proxy that injects secrets into plugins' outbound requests

## Decision Outcome

Chosen option: "A proxy that injects secrets into plugins' outbound requests", because it is the only option where
plugins never hold real secrets. It is how both the [original doup](https://github.com/brad-jones/doup) &
[doup-bun](https://github.com/brad-jones/doup-bun) work.

As plugins are not WASI components any more, no in process library is needed. The proxy is an executable app shipped as
an OCI image.

Whether one proxy is shared by all plugins or each plugin gets its own sidecar is a separate decision, see
[ADR-0006](0006-share-one-proxy-across-plugins.md).

### Consequences

- Good, because a compromised or malicious plugin cannot leak real secrets.
- Bad, because all plugin network traffic must be routed through the proxy.

## More Information

How the proxy handles secrets in request & response bodies is decided in
[ADR-0013](0013-replace-and-scrub-secrets-in-bodies-as-a-stream.md).
