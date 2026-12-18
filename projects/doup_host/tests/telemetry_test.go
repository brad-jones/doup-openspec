package tests

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// spans installs an in-memory span exporter as the global tracer provider for the test. Tests using it can't run in
// parallel.
func spans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		_ = provider.Shutdown(context.Background())
	})
	return recorder
}

// spanText is every ended span as text: names, attributes, events & statuses, to check what never shows up in them.
func spanText(recorder *tracetest.SpanRecorder) string {
	var parts []any
	for _, s := range recorder.Ended() {
		attrs := map[string]any{}
		for _, a := range s.Attributes() {
			attrs[string(a.Key)] = a.Value.String()
		}
		var events []any
		for _, e := range s.Events() {
			eventAttrs := map[string]any{}
			for _, a := range e.Attributes {
				eventAttrs[string(a.Key)] = a.Value.String()
			}
			events = append(events, map[string]any{"name": e.Name, "attrs": eventAttrs})
		}
		parts = append(parts, map[string]any{
			"name": s.Name(), "attrs": attrs, "events": events, "status": s.Status().Description,
		})
	}
	b, _ := json.Marshal(parts)
	return string(b)
}

// Scenario: Failed call.
func TestFailedCallSpan(t *testing.T) {
	recorder := spans(t)
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}),
		douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	_, err := do(t, c, cmd{"cmd": "error", "kind": "NotFound", "message": "no such crate"})
	require.Error(t, err)

	var found bool
	for _, s := range recorder.Ended() {
		if s.Name() != "plugin.lookupVersions" {
			continue
		}
		found = true
		attrs := map[string]string{}
		for _, a := range s.Attributes() {
			attrs[string(a.Key)] = a.Value.String()
		}
		assert.Equal(t, "p", attrs["doup.plugin"])
		assert.Equal(t, ecosystemImage, attrs["doup.plugin.image"])
		assert.Equal(t, "lookupVersions", attrs["rpc.method"])
		assert.Equal(t, codes.Error, s.Status().Code)
		assert.Contains(t, s.Status().Description, "no such crate")
	}
	assert.True(t, found, "a span for the call")
	assert.Contains(t, spanText(recorder), `"name":"plugin.start"`)
}

// Scenario: Denied request.
func TestDeniedRequestLogged(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "npm", Network: &doupconfig.PluginNetwork{
		Allow: []string{"registry.npmjs.org"},
	}}), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	mustDo(t, c, cmd{"cmd": "fetch", "url": u.url("/denied")})

	r := w.logs.wait(t, func(r record) bool { return r.Message == "plugin request" && r.Attrs["decision"] == "denied" })
	assert.Equal(t, slog.LevelWarn, r.Level)
	assert.Equal(t, "npm", r.Attrs["plugin"])
	assert.Equal(t, "GET", r.Attrs["method"])
	assert.Equal(t, u.url("/denied"), r.Attrs["url"])
	assert.NotEmpty(t, r.Attrs["reason"])
}

// directWorld is a world with the proxy disabled & a plugin configured with a real secret.
func directWorld(t *testing.T) (*world, *douphost.EcosystemContainer, string) {
	t.Helper()
	w, c, _, secret := directWorldObserved(t, nil)
	return w, c, secret
}

// directWorldObserved is directWorld with observer on the container, & its workspace.
func directWorldObserved(t *testing.T, observer douphost.ContainerObserver,
) (*world, *douphost.EcosystemContainer, string, string) {
	t.Helper()
	const secret = "s3cret-value-for-telemetry"
	bot := &doupconfig.DoupBotConfigFile{Secrets: doupconfig.BotSecrets{
		"token": {Value: secret, Hosts: []string{"example.com"}},
	}}
	bot.Proxy.Disabled = true
	w := newWorld(t, bot)
	ws := workspace(t)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", With: map[string]any{
		"token": "${secret:token}", "marker": "config-marker-value",
	}}), douphost.Workspace{Dir: ws, Observer: observer})
	return w, c, ws, secret
}

// Scenario: Direct plugin's config, & no record holds a plugin's config, nor a span a tool's output.
func TestDirectPluginsConfig(t *testing.T) {
	recorder := spans(t)
	w, c, secret := directWorld(t)
	_, err := c.DiscoverDeps(t.Context())
	require.NoError(t, err)
	mustDo(t, c, cmd{"cmd": "log", "level": "debug", "message": "hello"})
	require.NoError(t, c.ApplyUpdates(t.Context(), dep(cmd{
		"cmd": "run", "request": tool("echo tool-output-marker; echo tool-stderr-marker >&2"),
	}), ""))

	logs, traces := w.logs.text(), spanText(recorder)
	for _, never := range []string{secret, "config-marker-value"} {
		assert.NotContains(t, logs, never)
		assert.NotContains(t, traces, never)
	}
	for _, line := range []string{"tool-output-marker", "tool-stderr-marker"} {
		assert.Contains(t, logs, line, "a tool's output is logged at debug")
		assert.NotContains(t, traces, line, "no span holds a tool's output")
	}
	assert.Contains(t, logs, "hello", "the plugin's own records are logged")
}

// Scenario: Secret echoed by a plugin.
func TestSecretEchoedByAPlugin(t *testing.T) {
	recorder := spans(t)
	w, c, secret := directWorld(t)
	_, err := do(t, c, cmd{"cmd": "echo", "name": "TOKEN"})

	var pe *douphost.PluginError
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, "echo <redacted>", pe.Message)
	assert.Equal(t, []string{"because <redacted>"}, pe.Causes)
	assert.NotContains(t, err.Error(), secret)

	logged := w.logs.wait(
		t,
		func(r record) bool { return strings.HasPrefix(r.Message, "echo") && r.Attrs["stream"] == nil },
	)
	assert.Equal(t, "echo <redacted>", logged.Message)
	assert.Equal(t, "<redacted>", logged.Attrs["value"])
	assert.Equal(t, map[string]any{"value": "<redacted>"}, logged.Attrs["nested"])
	line := w.logs.wait(t, func(r record) bool { return r.Attrs["stream"] == "stderr" })
	assert.Equal(t, "echo <redacted>", line.Message)

	assert.NotContains(t, w.logs.text(), secret)
	assert.NotContains(t, spanText(recorder), secret)
	assert.Contains(t, spanText(recorder), "echo \\u003credacted\\u003e")
}
