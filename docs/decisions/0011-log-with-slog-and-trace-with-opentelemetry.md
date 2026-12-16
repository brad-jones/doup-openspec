---
status: superseded by ADR-0031
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - tech-stack
  - observability
---

# Log with slog & trace with OpenTelemetry, exported only when configured

## Context and Problem Statement

The [Rust version of doup](https://github.com/brad-jones/doup) used `tracing` to write logs to stderr, with `-v`/`-q`
verbosity flags, a `--log-format human|json` flag & a `DOUP_LOG` environment variable override. The Go host
([ADR-0001](0001-build-the-host-in-go.md)) needs an equivalent. doup runs both interactively & in CI, and a single run
touches the CLI, git, containers, plugins & the proxy, so it should be observable end to end. How should the host log &
trace?

## Decision Drivers

- A polished console experience, consistent with the CLI ([ADR-0003](0003-build-the-cli-with-cobra-and-fang.md)).
- Machine readable logs for CI & log aggregators.
- End to end tracing of a run, without sending anything anywhere unless asked to.
- Few dependencies & a small, CGO free binary.
- Secret values must never appear in logs.

## Considered Options

- `log/slog` for logs, OpenTelemetry for traces
- A third party logger (zap, zerolog or logrus)
- The OpenTelemetry logs API directly

## Decision Outcome

Chosen option: "`log/slog` for logs, OpenTelemetry for traces", because slog is the standard library's structured logger
& bridges cleanly to OpenTelemetry, so logs & traces line up without coupling the code to an exporter.

**Logging:**

- All host code logs with `log/slog`, passing the context (eg: `slog.InfoContext(ctx, …)`) so logs carry the current
  trace.
- Logs are written to **stderr**; stdout is kept for command output.
- Verbosity, ported from the Rust version: `-v` debug, `-vv` trace (a custom slog level below debug), `-q` warnings
  only, `-qq` errors only. `DOUP_LOG=<level>` overrides the flags. The Rust version's per crate filtering is dropped; Go
  libraries rarely log through slog, so there is nothing noisy to filter.
- `--log-format human|json`: human logs use [charmbracelet/log](https://github.com/charmbracelet/log)'s slog handler,
  matching fang's styling; JSON logs use the standard `slog.JSONHandler`.
- A redacting handler wraps every other handler & masks known secret values, as defence in depth on top of
  [ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md).

**Tracing:**

- The host creates OpenTelemetry spans: one per command, one per plugin RPC call & one around each container & git
  operation.
- Export is **off unless the standard `OTEL_*` environment variables configure it**. By default nothing is exported & no
  network calls are made.
- Only OTLP over HTTP/protobuf is supported (`otlptracehttp` & `otlploghttp`), not gRPC, to keep
  `google.golang.org/grpc` out of the binary.
- When export is on, logs are also sent to OpenTelemetry through the
  [otelslog](https://pkg.go.dev/go.opentelemetry.io/contrib/bridges/otelslog) bridge, combined with the console handler
  using `slog.NewMultiHandler`.

How plugins' logs reach the host is a separate decision, see
[ADR-0012](0012-plugins-log-through-a-host-log-notification.md).

### Consequences

- Good, because slog is in the standard library; only charmbracelet/log & the OpenTelemetry modules are added.
- Good, because logs & traces are correlated when exported.
- Good, because by default doup makes no telemetry network calls.
- Bad, because OTLP over gRPC isn't supported; users of a gRPC only collector must use its HTTP receiver.
- Neutral, because metrics & progress bars (the Rust version used indicatif) are out of scope, to be decided separately.

### Confirmation

Unit tests cover the verbosity flags, `DOUP_LOG` & redaction. `CGO_ENABLED=0 go build` keeps working, & `go mod why
google.golang.org/grpc` finds no path from the CLI.

## Pros and Cons of the Options

### `log/slog` for logs, OpenTelemetry for traces

- Good, because slog is the standard library logger, with a handler ecosystem (eg: charmbracelet/log, otelslog).
- Good, because OpenTelemetry is the industry standard for traces; the Go logs API & SDK are now stable.
- Neutral, because slog has no trace level, so one is defined.

### A third party logger (zap, zerolog or logrus)

- Good, because zap & zerolog are faster than slog.
- Bad, because doup's logging volume doesn't need the speed, & they add a dependency that slog makes unnecessary.

### The OpenTelemetry logs API directly

- Bad, because it is designed as a bridge target, not for console output; a console logger would still be needed.

## More Information

- The cobra guide this builds on: <https://cobra.dev/docs/how-to-guides/context-and-tracing/>
- The Rust version's logging: <https://github.com/brad-jones/doup/blob/master/projects/cli/src/logging.rs>
- Superseded by [ADR-0031](0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md): the OTLP/HTTP
  exporters import gRPC regardless, so gRPC export is offered too, & the default log level became `warn` now that
  progress is shown as lines.
