---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - plugins
  - interface
  - observability
---

# Plugins log through a host.log notification, with stderr as a fallback

## Context and Problem Statement

Plugins speak JSON-RPC over stdio ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md)), so stdout is the
protocol channel & can't carry logs. In doup-bun, plugins wrote unstructured lines to stderr. The host logs with slog &
traces with OpenTelemetry ([ADR-0011](0011-log-with-slog-and-trace-with-opentelemetry.md)). How should plugins' logs
reach the host, & should plugins take part in tracing?

## Decision Drivers

- Plugin logs should be structured (level, message, attributes) & appear alongside the host's.
- Plugins must stay easy to write, in any language; authors should just use their language's normal logger.
- Output from third party tools run inside a plugin container must not be lost, especially when a plugin crashes.
- Plugins can't reach a telemetry collector, as their network traffic goes through the proxy
  ([ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md)).

## Considered Options

- A `host.log` notification, with stderr captured as a fallback
- A `host.log` notification only, with stderr ignored unless the plugin crashes
- Structured JSON lines on stderr only

## Decision Outcome

Chosen option: "A `host.log` notification, with stderr captured as a fallback", because it gives structured logs over
the protocol plugins already speak, without losing anything written to stderr.

- The host provides (imports, in [ADR-0007](0007-describe-the-plugin-interface-with-extended-openrpc.md)'s terms) a
  `host.log` JSON-RPC **notification** carrying a level, a message & attributes. The host logs each one through slog,
  tagged with the plugin.
- The official SDKs ([ADR-0008](0008-generate-plugin-bindings-with-our-own-generator.md)) connect each language's normal
  logger to `host.log` (eg: a slog handler in Go).
- The host also captures each plugin's **stderr**, logging every line at debug, tagged with the plugin. When a plugin
  crashes, the tail of its stderr is included in the error.
- **Plugins don't create spans for now.** The host's span around each RPC call
  ([ADR-0011](0011-log-with-slog-and-trace-with-opentelemetry.md)) gives their timing. Passing trace context into
  plugins (eg: a W3C `traceparent` on each request) is deferred to the protocol description work.

### Consequences

- Good, because plugin logs are structured & part of the host's log stream (& exported traces, when enabled).
- Good, because noisy or unexpected stderr output is kept, but out of the way unless `-v` is used or the plugin crashes.
- Bad, because the plugin interface & every SDK must implement `host.log`.
- Neutral, because spans inside plugins aren't visible yet.

## Pros and Cons of the Options

### A `host.log` notification only

- Good, because there is one channel for logs.
- Bad, because output from third party tools is dropped unless the plugin crashes.

### Structured JSON lines on stderr only

- Good, because no protocol change is needed.
- Bad, because every plugin & third party tool must agree on a line format, & anything else must be guessed at.

## More Information

Trace context is now carried into plugins, so `host.log` notifications can be attached to the right call, see
[ADR-0015](0015-carry-trace-context-in-a-reserved-meta-parameter.md). Plugins still create no spans of their own.
