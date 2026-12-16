package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const (
	protocolHTTP = "http/protobuf"
	protocolGRPC = "grpc"
)

// signalConfig says whether a signal (traces or logs) is exported, & over which OTLP protocol.
type signalConfig struct {
	on       bool
	protocol string
}

type telemetryConfig struct {
	traces, logs signalConfig
}

func (c telemetryConfig) on() bool { return c.traces.on || c.logs.on }

// detectTelemetry reads OpenTelemetry's standard env vars. Nothing is exported unless they configure an OTLP
// exporter, see ADR-0031.
func detectTelemetry(getenv func(string) string) (telemetryConfig, error) {
	if strings.EqualFold(strings.TrimSpace(getenv("OTEL_SDK_DISABLED")), "true") {
		return telemetryConfig{}, nil
	}
	traces, err := detectSignal(getenv, "TRACES")
	if err != nil {
		return telemetryConfig{}, err
	}
	logs, err := detectSignal(getenv, "LOGS")
	if err != nil {
		return telemetryConfig{}, err
	}
	return telemetryConfig{traces: traces, logs: logs}, nil
}

func detectSignal(getenv func(string) string, signal string) (signalConfig, error) {
	exporterVar := "OTEL_" + signal + "_EXPORTER"
	exporter := strings.ToLower(strings.TrimSpace(getenv(exporterVar)))
	switch exporter {
	case "none":
		return signalConfig{}, nil
	case "", "otlp":
	default:
		return signalConfig{}, fmt.Errorf("invalid argument %q for %s: must be otlp or none", exporter, exporterVar)
	}
	if exporter == "" && getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" &&
		getenv("OTEL_EXPORTER_OTLP_"+signal+"_ENDPOINT") == "" {
		return signalConfig{}, nil
	}
	protocolVar, protocol := "OTEL_EXPORTER_OTLP_"+signal+"_PROTOCOL", ""
	if protocol = strings.TrimSpace(getenv(protocolVar)); protocol == "" {
		protocolVar = "OTEL_EXPORTER_OTLP_PROTOCOL"
		protocol = strings.TrimSpace(getenv(protocolVar))
	}
	switch protocol {
	case "":
		protocol = protocolHTTP
	case protocolHTTP, protocolGRPC:
	default:
		return signalConfig{}, fmt.Errorf("invalid argument %q for %s: must be %s or %s",
			protocol, protocolVar, protocolHTTP, protocolGRPC)
	}
	return signalConfig{on: true, protocol: protocol}, nil
}

// telemetry is the providers exporting a command's traces & logs.
type telemetry struct {
	traces   *sdktrace.TracerProvider
	logs     *sdklog.LoggerProvider
	previous trace.TracerProvider
}

// startTelemetry creates the providers of every signal config turns on, & makes the tracer provider the global one.
// The exporters read the rest of the standard env vars (endpoints, headers, timeouts, TLS) themselves.
func startTelemetry(ctx context.Context, config telemetryConfig, version string) (*telemetry, error) {
	res, err := resource.New(ctx,
		resource.WithAttributes(attribute.String("service.name", "doup"), attribute.String("service.version", version)),
		resource.WithTelemetrySDK(),
		resource.WithFromEnv(),
	)
	if err != nil {
		return nil, err
	}
	t := &telemetry{previous: otel.GetTracerProvider()}
	if config.traces.on {
		var exporter sdktrace.SpanExporter
		if config.traces.protocol == protocolGRPC {
			exporter, err = otlptracegrpc.New(ctx)
		} else {
			exporter, err = otlptracehttp.New(ctx)
		}
		if err != nil {
			return nil, err
		}
		t.traces = sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter), sdktrace.WithResource(res))
		otel.SetTracerProvider(t.traces)
	}
	if config.logs.on {
		var exporter sdklog.Exporter
		if config.logs.protocol == protocolGRPC {
			exporter, err = otlploggrpc.New(ctx)
		} else {
			exporter, err = otlploghttp.New(ctx)
		}
		if err != nil {
			t.shutdown(ctx)
			return nil, err
		}
		t.logs = sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)),
			sdklog.WithResource(res))
	}
	return t, nil
}

// logHandler sends records to the log exporter, or nowhere when logs aren't exported.
func (t *telemetry) logHandler() slog.Handler {
	if t.logs == nil {
		return slog.DiscardHandler
	}
	return otelslog.NewHandler("github.com/brad-jones/doup-openspec/projects/doup_cli",
		otelslog.WithLoggerProvider(t.logs))
}

// shutdown flushes & closes the providers, until ctx is done, & restores the previous global tracer provider.
func (t *telemetry) shutdown(ctx context.Context) {
	var errs []error
	if t.traces != nil {
		errs = append(errs, t.traces.Shutdown(ctx))
		otel.SetTracerProvider(t.previous)
	}
	if t.logs != nil {
		errs = append(errs, t.logs.Shutdown(ctx))
	}
	if err := errors.Join(errs...); err != nil {
		otel.Handle(err)
	}
}
