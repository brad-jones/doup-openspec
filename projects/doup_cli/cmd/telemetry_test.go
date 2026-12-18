package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	collogs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

func TestDetectTelemetry(t *testing.T) {
	http := signalConfig{on: true, protocol: protocolHTTP}
	grpc := signalConfig{on: true, protocol: protocolGRPC}
	cases := []struct {
		name string
		env  map[string]string
		want telemetryConfig
		err  string
	}{
		{name: "Nothing set"},
		{
			name: "Endpoint set", env: map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4318"},
			want: telemetryConfig{traces: http, logs: http},
		},
		{
			name: "Signal endpoint", env: map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://localhost:4318"},
			want: telemetryConfig{traces: http},
		},
		{
			name: "Exporter otlp", env: map[string]string{"OTEL_LOGS_EXPORTER": "otlp"},
			want: telemetryConfig{logs: http},
		},
		{name: "gRPC collector", env: map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4317", "OTEL_EXPORTER_OTLP_PROTOCOL": "grpc",
		}, want: telemetryConfig{traces: grpc, logs: grpc}},
		{name: "Signal protocol wins", env: map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4317", "OTEL_EXPORTER_OTLP_PROTOCOL": "grpc",
			"OTEL_EXPORTER_OTLP_LOGS_PROTOCOL": "http/protobuf",
		}, want: telemetryConfig{traces: grpc, logs: http}},
		{name: "Exporter none", env: map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4318", "OTEL_TRACES_EXPORTER": "none",
		}, want: telemetryConfig{logs: http}},
		{name: "SDK disabled", env: map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4318", "OTEL_SDK_DISABLED": "TRUE",
		}},
		{name: "Unsupported protocol", env: map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4318", "OTEL_EXPORTER_OTLP_PROTOCOL": "http/json",
		}, err: `invalid argument "http/json" for OTEL_EXPORTER_OTLP_PROTOCOL: must be http/protobuf or grpc`},
		{
			name: "Unsupported exporter", env: map[string]string{"OTEL_TRACES_EXPORTER": "zipkin"},
			err: `invalid argument "zipkin" for OTEL_TRACES_EXPORTER: must be otlp or none`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := detectTelemetry(func(k string) string { return c.env[k] })
			if c.err != "" {
				require.EqualError(t, err, c.err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

// Scenario: "Nothing set".
func TestNothingIsExportedUnlessConfigured(t *testing.T) {
	r := runDoup(t, nil, fakes{}, "update", "--local")
	assert.Equal(t, 0, r.code)
	assert.Nil(t, r.app.telemetry)
}

// Scenario: "Unsupported protocol".
func TestAnUnsupportedProtocolIsAUsageError(t *testing.T) {
	env := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "http://x", "OTEL_EXPORTER_OTLP_PROTOCOL": "http/json"}
	r := runDoup(t, env, fakes{}, "update", "--local")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "must be http/protobuf or grpc")
	assert.Nil(t, r.local, "nothing runs")
}

// Scenario: "Unsupported exporter".
func TestAnUnsupportedExporterIsAUsageError(t *testing.T) {
	r := runDoup(t, map[string]string{"OTEL_TRACES_EXPORTER": "zipkin"}, fakes{}, "update", "--local")
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, "must be otlp or none")
	assert.Nil(t, r.local, "nothing runs")
}

// collector is a fake OTLP collector, recording what it receives.
type collector struct {
	mu    sync.Mutex
	spans []*tracepb.Span
	logs  []*logspb.LogRecord
	coltrace.UnimplementedTraceServiceServer
}

func (c *collector) Export(_ context.Context, req *coltrace.ExportTraceServiceRequest) (
	*coltrace.ExportTraceServiceResponse, error,
) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, rs := range req.GetResourceSpans() {
		for _, ss := range rs.GetScopeSpans() {
			c.spans = append(c.spans, ss.GetSpans()...)
		}
	}
	return &coltrace.ExportTraceServiceResponse{}, nil
}

// logsService serves the logs half of the collector, as both services name their method Export.
type logsService struct {
	collogs.UnimplementedLogsServiceServer
	c *collector
}

func (s logsService) Export(_ context.Context, req *collogs.ExportLogsServiceRequest) (
	*collogs.ExportLogsServiceResponse, error,
) {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	for _, rl := range req.GetResourceLogs() {
		for _, sl := range rl.GetScopeLogs() {
			s.c.logs = append(s.c.logs, sl.GetLogRecords()...)
		}
	}
	return &collogs.ExportLogsServiceResponse{}, nil
}

func (c *collector) serveHTTP(t *testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	handle := func(path string, req, resp proto.Message, export func(proto.Message)) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.NoError(t, proto.Unmarshal(body, req))
			export(req)
			out, err := proto.Marshal(resp)
			require.NoError(t, err)
			w.Header().Set("Content-Type", "application/x-protobuf")
			_, _ = w.Write(out)
		})
	}
	handle("/v1/traces", &coltrace.ExportTraceServiceRequest{}, &coltrace.ExportTraceServiceResponse{},
		func(m proto.Message) { _, _ = c.Export(context.Background(), m.(*coltrace.ExportTraceServiceRequest)) })
	handle("/v1/logs", &collogs.ExportLogsServiceRequest{}, &collogs.ExportLogsServiceResponse{},
		func(m proto.Message) {
			_, _ = logsService{c: c}.Export(context.Background(), m.(*collogs.ExportLogsServiceRequest))
		})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func (c *collector) serveGRPC(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := grpc.NewServer()
	coltrace.RegisterTraceServiceServer(srv, c)
	collogs.RegisterLogsServiceServer(srv, logsService{c: c})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return "http://" + lis.Addr().String()
}

// Scenarios: "Endpoint set", "gRPC collector" & "Update trace".
func TestCommandIsExportedAsOneTraceWithItsLogs(t *testing.T) {
	for _, protocol := range []string{protocolHTTP, protocolGRPC} {
		t.Run(protocol, func(t *testing.T) {
			c := &collector{}
			endpoint := c.serveHTTP(t)
			if protocol == protocolGRPC {
				endpoint = c.serveGRPC(t)
			}
			env := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": endpoint, "OTEL_EXPORTER_OTLP_PROTOCOL": protocol}
			for k, v := range env {
				t.Setenv(k, v) // the exporters read the process env themselves
			}
			r := runDoup(t, env, fakes{local: func(ctx context.Context, _ string, opts doupcore.Options) (
				*doupcore.UpdateReport, error,
			) {
				// As doup_core's spans are: started from the run's context, with the global tracer.
				ctx, span := otel.Tracer("test").Start(ctx, "repo")
				defer span.End()
				opts.Logger.WarnContext(ctx, "bridged record")
				// Progress is written as records too, but as progress, never exported as logs.
				opts.Observer(doupcore.RunStarted{Repos: 1})
				opts.Observer(doupcore.RunFinished{Report: &doupcore.UpdateReport{}})
				return &doupcore.UpdateReport{}, nil
			}}, "update", "--local")
			require.Equal(t, 0, r.code, r.stderr)
			require.Contains(t, r.stderr, "run started")

			c.mu.Lock()
			defer c.mu.Unlock()
			require.Len(t, c.spans, 2)
			spans := map[string]*tracepb.Span{}
			for _, span := range c.spans {
				spans[span.GetName()] = span
			}
			root, child := spans["doup update"], spans["repo"]
			require.NotNil(t, root)
			require.NotNil(t, child)
			assert.Empty(t, root.GetParentSpanId(), "the command's span is the root")
			assert.Equal(t, root.GetSpanId(), child.GetParentSpanId(), "the run's spans are beneath the root")
			assert.Equal(t, root.GetTraceId(), child.GetTraceId(), "one trace")
			require.Len(t, c.logs, 1)
			assert.Equal(t, "bridged record", c.logs[0].GetBody().GetStringValue())
			assert.Equal(t, root.GetTraceId(), c.logs[0].GetTraceId(), "the log carries the command's trace")
			assert.Equal(t, child.GetSpanId(), c.logs[0].GetSpanId(), "& the span it was made in")
		})
	}
}

// Scenarios: "Default level" & "Debug" of cli/logging: a tool's output, logged at debug, is only exported when debug
// was asked for.
func TestExportedLogsFollowTheLogLevel(t *testing.T) {
	for _, tc := range []struct {
		args     []string
		exported []string
	}{
		{nil, []string{"a warning"}},
		{[]string{"-vv"}, []string{"tool output", "a warning"}},
	} {
		t.Run(strings.Join(append([]string{"default"}, tc.args...), " "), func(t *testing.T) {
			c := &collector{}
			env := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": c.serveHTTP(t)}
			for k, v := range env {
				t.Setenv(k, v)
			}
			r := runDoup(t, env, fakes{local: func(ctx context.Context, _ string, opts doupcore.Options) (
				*doupcore.UpdateReport, error,
			) {
				opts.Logger.DebugContext(ctx, "tool output", "line", "go: downloading x")
				opts.Logger.WarnContext(ctx, "a warning")
				return &doupcore.UpdateReport{}, nil
			}}, append([]string{"update", "--local"}, tc.args...)...)
			require.Equal(t, 0, r.code, r.stderr)

			c.mu.Lock()
			defer c.mu.Unlock()
			var bodies []string
			for _, record := range c.logs {
				bodies = append(bodies, record.GetBody().GetStringValue())
			}
			assert.Equal(t, tc.exported, bodies)
		})
	}
}

// Scenario: "Collector down".
func TestAnUnreachableCollectorNeitherFailsNorHangs(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	endpoint := "http://" + lis.Addr().String()
	require.NoError(t, lis.Close()) // nothing listens there any more, so connections are refused
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", endpoint)

	start := time.Now()
	r := runDoup(t, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": endpoint},
		fakes{configure: func(a *app) { a.flushTimeout = 500 * time.Millisecond }}, "update", "--local")
	assert.Equal(t, 0, r.code)
	assert.Less(t, time.Since(start), 5*time.Second)
}
