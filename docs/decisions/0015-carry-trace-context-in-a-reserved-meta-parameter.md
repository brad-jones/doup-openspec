---
status: accepted
date: 2026-12-14
decision-makers: Brad Jones
tags:
  - plugins
  - interface
  - observability
---

# Carry trace context into plugins in a reserved _meta parameter

## Context and Problem Statement

The host traces each plugin RPC call with OpenTelemetry
([ADR-0011](0011-log-with-slog-and-trace-with-opentelemetry.md)), & plugins log through a `host.log` notification
([ADR-0012](0012-plugins-log-through-a-host-log-notification.md)), which deferred carrying trace context into plugins.
When the host has several calls to a plugin in flight, it can't tell which call a `host.log` notification belongs to, so
it can't attach the plugin's logs to the right span. JSON-RPC 2.0 has no headers to carry such metadata. How should
trace context reach plugins?

## Decision Drivers

- Plugin logs must be attached to the span of the call that caused them, even with calls running concurrently.
- Must work with any JSON-RPC library, & be ignorable by plugins that don't care.
- Should follow an established convention.

## Considered Options

- Keep deferring it
- A reserved `_meta` member of `params`
- An extra top-level member of the JSON-RPC message (eg: `meta` next to `params`)

## Decision Outcome

Chosen option: "A reserved `_meta` member of `params`", because it works with every JSON-RPC library, it follows MCP's
convention & it gives the host what it needs to correlate plugin logs today.

- Every request & notification whose params are passed by name (a JSON object) may carry `params._meta`, an object of
  protocol metadata. Methods never declare it themselves; the extended OpenRPC reserves the name in every method's
  params, & the bindings generator adds it.
- The host sends `_meta.traceparent` & `_meta.tracestate` ([W3C Trace Context](https://www.w3.org/TR/trace-context/)) on
  every request.
- The SDKs keep `_meta` in the context of the call being handled, & copy its trace context onto the `host.log`
  notifications sent while handling it. The host uses it to attach those logs to the call's span.
- Plugins still don't create spans of their own, see [ADR-0012](0012-plugins-log-through-a-host-log-notification.md).

### Consequences

- Good, because plugin logs are attached to the right call, even with calls running concurrently.
- Good, because plugins that ignore `_meta` are unaffected.
- Good, because if plugins create spans later, the trace context they need is already there.
- Bad, because `_meta` can't be added to positional params, so a call passing its params by position carries no trace
  context. The extended OpenRPC still allows `by-position` & `either`, but doup's own interfaces always use
  `paramStructure: by-name`.
- Bad, because `_meta` is a reserved name that a method's own params can't use.

## Pros and Cons of the Options

### Keep deferring it

- Bad, because plugin logs from concurrent calls can't be attributed to the right span.

### An extra top-level member of the JSON-RPC message

- Good, because params stay untouched.
- Bad, because JSON-RPC 2.0 doesn't define extra members, so libraries may drop or reject them.

## More Information

MCP reserves `_meta` in `params` for the same purpose: <https://modelcontextprotocol.io/specification>
