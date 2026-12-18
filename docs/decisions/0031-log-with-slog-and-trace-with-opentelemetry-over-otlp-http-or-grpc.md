---
status: accepted
date: 2026-12-16
decision-makers: Brad Jones
tags:
  - tech-stack
  - observability
  - cli
---

# Log with slog & trace with OpenTelemetry, exported over OTLP HTTP or gRPC only when configured

## Context and Problem Statement

[ADR-0011](0011-log-with-slog-and-trace-with-opentelemetry.md) settled how the host logs & traces before the CLI
existed. Planning the CLI (`add-doup-cli`) found two parts of it that don't hold:

- **gRPC can't be kept out of the binary.** ADR-0011 offered only OTLP over HTTP, to keep `google.golang.org/grpc` out
  of the binary. A spike showed the official HTTP exporters import it anyway:
  `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp/internal/otlpconfig` imports
  `google.golang.org/grpc`. So `go mod why google.golang.org/grpc` finds a path & 66 of its packages are linked in,
  whichever protocol is offered.
- **Default `info` logs duplicate the progress lines.** Since
  [ADR-0030](0030-report-progress-as-typed-events-apart-from-logs.md), the CLI shows a run's progress from typed events.
  `doup_core` logs the same moments at `info` ("update available", "planned", "done"), so ADR-0011's default level of
  `info` would show each of them twice.

How should doup log & trace, given both?

## Decision Drivers

- A polished console experience, consistent with the CLI ([ADR-0003](0003-build-the-cli-with-cobra-and-fang.md)).
- Machine readable logs for CI & log aggregators.
- End to end tracing of a run, without sending anything anywhere unless asked to.
- Few dependencies & a small, CGO free binary.
- Secret values must never appear in logs.
- Each moment of a run shown once on the console, by default.

## Considered Options

Exporting telemetry:

- OTLP over HTTP or gRPC, picked by the standard `OTEL_EXPORTER_OTLP_PROTOCOL`
- OTLP over HTTP only, as ADR-0011 said, accepting that gRPC is linked in regardless
- OTLP over HTTP only, through an exporter of our own that doesn't import gRPC

Default verbosity:

- `warn` by default, with each flag one level further than in ADR-0011
- `info` by default, as ADR-0011 said, accepting the duplication

## Decision Outcome

Chosen options: "OTLP over HTTP or gRPC, picked by the standard `OTEL_EXPORTER_OTLP_PROTOCOL`" & "`warn` by default".

- gRPC is linked in whatever is offered. The gRPC trace & log exporters add only about 137 KB on top of the HTTP ones
  (18.09 MB → 18.23 MB in the spike). So there is no reason left to refuse gRPC collectors.
- With progress lines on the console, `info` logs are detail for `-v` rather than the default view.

The rest of ADR-0011 carries over unchanged.

**Logging:**

- All host code logs with `log/slog`, passing the context (eg: `slog.InfoContext(ctx, …)`) so logs carry the current
  trace.
- Logs are written to **stderr**; stdout is kept for command output.
- Verbosity:
  - Default `warn`.
  - `-v` is `info`, `-vv` is `debug` & `-vvv` is `trace` (a custom slog level below debug).
  - `-q` is `error`, & `-qq` turns logging off.
  - `DOUP_LOG=<trace|debug|info|warn|error|off>` overrides the flags.
  - Progress lines are shown only at `warn` or more verbose, so the quiet levels silence them too.
- `--log-format human|json`:
  - Human logs use [charmbracelet/log](https://github.com/charmbracelet/log)'s slog handler, matching fang's styling.
  - JSON logs use the standard `slog.JSONHandler`.
- A redacting handler wraps every other handler & masks known secret values, as defence in depth on top of
  [ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md).

**Tracing:**

- The host creates OpenTelemetry spans: one per command, one per plugin RPC call & one around each container & git
  operation.
- Export is **off unless the standard `OTEL_*` environment variables configure an OTLP exporter**. By default nothing is
  exported & no network calls are made.
- The protocol is picked by `OTEL_EXPORTER_OTLP_PROTOCOL` (or a signal's own `OTEL_EXPORTER_OTLP_<SIGNAL>_PROTOCOL`):
  - `http/protobuf`, the default as the OpenTelemetry spec says, uses `otlptracehttp` & `otlploghttp`.
  - `grpc` uses `otlptracegrpc` & `otlploggrpc`.
  - `http/json` isn't supported by the Go exporters, so it fails as a usage error.
- When export is on, logs are also sent to OpenTelemetry through the
  [otelslog](https://pkg.go.dev/go.opentelemetry.io/contrib/bridges/otelslog) bridge, combined with the console handler
  using `slog.NewMultiHandler`.

How plugins' logs reach the host is a separate decision, see
[ADR-0012](0012-plugins-log-through-a-host-log-notification.md).

### Consequences

- Good, because slog is in the standard library; only charmbracelet/log & the OpenTelemetry modules are added.
- Good, because logs & traces are correlated when exported.
- Good, because by default doup makes no telemetry network calls.
- Good, because both HTTP & gRPC collectors work, configured the standard way.
- Good, because the default console shows each moment of a run once, as a progress line.
- Bad, because `google.golang.org/grpc` is in the binary.
- Neutral, because seeing `info` records now takes `-v`.
- Neutral, because metrics & live progress bars stay out of scope. Progress is shown as plain lines, see ADR-0030.

### Confirmation

- Unit tests cover the verbosity flags, `DOUP_LOG`, protocol selection & redaction.
- `CGO_ENABLED=0 go build` keeps working.
- Nothing is exported without `OTEL_*` env vars, checked by a test that sets none & asserts no exporter is created.

## Pros and Cons of the Options

### OTLP over HTTP or gRPC, picked by the standard `OTEL_EXPORTER_OTLP_PROTOCOL`

- Good, because it serves every OTLP collector, configured as users of any OpenTelemetry SDK expect.
- Good, because the extra exporters cost about 137 KB, as gRPC is linked in anyway.
- Neutral, because a small amount of code picks the exporter per signal.

### OTLP over HTTP only, accepting that gRPC is linked in regardless

- Good, because there is one exporter per signal.
- Bad, because it pays gRPC's size without offering it, so gRPC only collectors must still be pointed at an HTTP
  receiver for no gain.

### OTLP over HTTP only, through an exporter of our own that doesn't import gRPC

- Good, because it keeps gRPC out of the binary, as ADR-0011 wanted.
- Bad, because it means owning & maintaining OTLP encoding, retries & config for traces & logs, which the official
  exporters already do.

### `warn` by default, with each flag one level further than in ADR-0011

- Good, because the console shows each moment of a run once.
- Neutral, because it differs from the Rust version's levels, which doesn't matter as doup has no users yet.

### `info` by default, as ADR-0011 said

- Good, because it matches the Rust version.
- Bad, because every progress line is repeated as an `info` log by default.

## More Information

Supersedes [ADR-0011](0011-log-with-slog-and-trace-with-opentelemetry.md).

- The cobra guide this builds on: <https://cobra.dev/docs/how-to-guides/context-and-tracing/>
- The OpenTelemetry exporter env vars: <https://opentelemetry.io/docs/specs/otel/protocol/exporter/>
- Decided while planning the `add-doup-cli` OpenSpec change.
- [ADR-0043](0043-draw-progress-live-in-a-terminal-and-as-log-records-elsewhere.md) draws progress live in a terminal, &
  timestamps human log records off a terminal.
