package src

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// recordSpans installs a global tracer provider recording every span, until the test ends.
func recordSpans(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		_ = provider.Shutdown(context.Background())
	})
	return exporter
}

func attributes(span tracetest.SpanStub) map[attribute.Key]attribute.Value {
	values := map[attribute.Key]attribute.Value{}
	for _, attr := range span.Attributes {
		values[attr.Key] = attr.Value
	}
	return values
}

// records decodes every JSON log record in buffer.
func records(t *testing.T, buffer *syncBuffer) []map[string]any {
	t.Helper()
	var decoded []map[string]any
	for line := range strings.Lines(buffer.String()) {
		record := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(line), &record))
		decoded = append(decoded, record)
	}
	return decoded
}

func TestTelemetryListTags(t *testing.T) {
	spans := recordSpans(t)
	logger, logs := debugLogger()
	host := startRegistry(t, nil)
	repository := host + "/acme/plugin"
	tagImages(t, repository, []string{"1.0.0", "1.1.0"})

	_, err := testClient(logger, nil).ListTags(context.Background(), repository)
	require.NoError(t, err)

	stubs := spans.GetSpans()
	require.Len(t, stubs, 1)
	assert.Equal(t, "registry.list_tags", stubs[0].Name)
	attrs := attributes(stubs[0])
	assert.Equal(t, repository, attrs[attrRepository].AsString())
	assert.Equal(t, int64(2), attrs[attrTagCount].AsInt64())
	assert.Equal(t, codes.Unset, stubs[0].Status.Code)

	logged := records(t, logs)
	require.Len(t, logged, 1)
	assert.Equal(t, "DEBUG", logged[0]["level"])
	assert.Equal(t, "registry list_tags", logged[0]["msg"])
	assert.Equal(t, repository, logged[0]["registry.repository"])
	assert.EqualValues(t, 2, logged[0]["registry.tag_count"])
	assert.Contains(t, logged[0], "duration")
}

func TestTelemetryResolve(t *testing.T) {
	spans := recordSpans(t)
	logger, logs := debugLogger()
	host := startRegistry(t, nil)
	repository := host + "/acme/plugin"
	digest := pushIndex(t, repository, "1.0.0")

	_, err := testClient(logger, nil).Resolve(context.Background(), repository, "1.0.0")
	require.NoError(t, err)

	stubs := spans.GetSpans()
	require.Len(t, stubs, 1)
	assert.Equal(t, "registry.resolve", stubs[0].Name)
	attrs := attributes(stubs[0])
	assert.Equal(t, repository, attrs[attrRepository].AsString())
	assert.Equal(t, "1.0.0", attrs[attrTag].AsString())
	assert.Equal(t, digest, attrs[attrDigest].AsString())

	logged := records(t, logs)
	require.Len(t, logged, 1)
	assert.Equal(t, "registry resolve", logged[0]["msg"])
	assert.Equal(t, digest, logged[0]["registry.digest"])
}

func TestTelemetryFailedResolve(t *testing.T) {
	spans := recordSpans(t)
	logger, logs := debugLogger()
	host := startRegistry(t, nil)
	repository := host + "/acme/plugin"
	pushImage(t, repository, "1.0.0")

	_, err := testClient(logger, nil).Resolve(context.Background(), repository, "9.9.9")
	require.Error(t, err)

	stubs := spans.GetSpans()
	require.Len(t, stubs, 1)
	assert.Equal(t, codes.Error, stubs[0].Status.Code)
	assert.NotContains(t, attributes(stubs[0]), attrDigest, "no result on failure")
	require.Len(t, stubs[0].Events, 1)
	assert.Equal(t, "exception", stubs[0].Events[0].Name)

	logged := records(t, logs)
	require.Len(t, logged, 1)
	assert.Equal(t, "registry resolve failed", logged[0]["msg"])
	assert.Contains(t, logged[0]["error"], "not found")
}
