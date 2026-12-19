package src

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"testing"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/ecosystem"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/notes"
	"github.com/brad-jones/doup-openspec/projects/doup_plugin/gen/platform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type sent struct {
	level, message string
	attrs          map[string]any
}

func capture(opts *slog.HandlerOptions) (*slog.Logger, *[]sent) {
	var records []sent
	h := newLogHandler(opts, func(_ context.Context, level, message string, attrs map[string]any) error {
		records = append(records, sent{level, message, attrs})
		return nil
	})
	return slog.New(h), &records
}

func TestLogHandlerLevels(t *testing.T) {
	logger, records := capture(&slog.HandlerOptions{Level: slog.Level(-8)})
	for _, l := range []slog.Level{
		-8, slog.LevelDebug, slog.LevelInfo, slog.LevelInfo + 2, slog.LevelWarn,
		slog.LevelError, slog.LevelError + 4,
	} {
		logger.Log(context.Background(), l, "m")
	}
	var levels []string
	for _, r := range *records {
		levels = append(levels, r.level)
	}
	assert.Equal(t, []string{"debug", "debug", "info", "info", "warn", "error", "error"}, levels)
}

func TestLogHandlerDefaultLevelIsInfo(t *testing.T) {
	logger, records := capture(nil)
	logger.Debug("hidden")
	logger.Info("shown")
	require.Len(t, *records, 1)
	assert.Equal(t, "shown", (*records)[0].message)
}

func TestLogHandlerGroupsAndAttributes(t *testing.T) {
	logger, records := capture(nil)
	logger.With("plugin", "cargo").WithGroup("dep").With("name", "serde").
		Info("found", "version", "1.0.0", slog.Group("loc", "line", 3), slog.Group("empty"),
			"took", 2*time.Second, "err", errors.New("boom"), "ok", true)
	require.Len(t, *records, 1)
	assert.Equal(t, map[string]any{
		"plugin": "cargo",
		"dep": map[string]any{
			"name": "serde", "version": "1.0.0", "loc": map[string]any{"line": int64(3)},
			"took": "2s", "err": "boom", "ok": true,
		},
	}, (*records)[0].attrs)
}

func TestLogHandlerNoAttributes(t *testing.T) {
	logger, records := capture(nil)
	logger.WithGroup("unused").Info("plain")
	require.Len(t, *records, 1)
	assert.Nil(t, (*records)[0].attrs)
}

func TestLogHandlerReplaceAttr(t *testing.T) {
	logger, records := capture(&slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == "token" {
			return slog.String("token", "<redacted>")
		}
		return a
	}})
	logger.Info("m", "token", "secret")
	assert.Equal(t, map[string]any{"token": "<redacted>"}, (*records)[0].attrs)
}

type logged struct {
	params ecosystem.HostLogParams
	meta   doupjsonrpc.Meta
}

// host is the host's side of the ecosystem interface, recording what the plugin logs.
type host struct{ logs chan logged }

func (h *host) HostVersion(context.Context) (string, error) { return "1.2.3", nil }
func (h *host) HostLog(ctx context.Context, params ecosystem.HostLogParams) error {
	meta, _ := doupjsonrpc.MetaFrom(ctx)
	h.logs <- logged{params, meta}
	return nil
}

func (h *host) HostRun(context.Context, ecosystem.HostRunParams) (ecosystem.RunOutput, error) {
	return ecosystem.RunOutput{}, ecosystem.ErrRunNotPermitted
}

// plugin logs through the SDK's handler while handling discoverDeps.
type plugin struct{ logger *slog.Logger }

func (p *plugin) DiscoverDeps(ctx context.Context) ([]ecosystem.Dependency, error) {
	p.logger.WarnContext(ctx, "skipping a manifest", "manifest", "Cargo.toml")
	return []ecosystem.Dependency{}, nil
}

func (p *plugin) LookupVersions(context.Context, ecosystem.LookupVersionsParams) (*ecosystem.Versions, error) {
	return nil, nil
}

func (p *plugin) FetchReleaseNotes(
	context.Context,
	ecosystem.FetchReleaseNotesParams,
) ([]ecosystem.ReleaseNote, error) {
	return []ecosystem.ReleaseNote{}, nil
}

func (p *plugin) ResolveSources(context.Context, ecosystem.ResolveSourcesParams) ([]ecosystem.ReleaseSource, error) {
	return nil, NewError(ecosystem.ErrUnsupported, "unsupported", nil)
}
func (p *plugin) ApplyUpdates(context.Context, ecosystem.ApplyUpdatesParams) error { return nil }

// Scenarios: Logging while handling a call, & Log record (level `warn`, a message & `manifest: Cargo.toml`).
func TestLoggingWhileHandlingACall(t *testing.T) {
	hostEnd, pluginEnd := net.Pipe()
	served := make(chan error, 1)
	go func() {
		served <- serveEcosystem(pluginEnd, func(imports ecosystem.Imports) ecosystem.Exports {
			return &plugin{logger: slog.New(EcosystemLogHandler(imports, nil))}
		})
	}()
	h := &host{logs: make(chan logged, 1)}
	var client *ecosystem.ExportsClient
	conn := ecosystem.NewPeer(hostEnd, func(c *ecosystem.ExportsClient) ecosystem.Imports {
		client = c
		return h
	})

	const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	ctx := doupjsonrpc.WithMeta(context.Background(), doupjsonrpc.Meta{Traceparent: traceparent})
	_, err := client.DiscoverDeps(ctx)
	require.NoError(t, err)

	got := <-h.logs
	assert.Equal(t, ecosystem.HostLogLevelWarn, got.params.Level)
	assert.Equal(t, "skipping a manifest", got.params.Message)
	assert.Equal(t, map[string]any{"manifest": "Cargo.toml"}, got.params.Attributes)
	assert.Equal(t, traceparent, got.meta.Traceparent)

	// Scenario: Served by the SDK, serving ends cleanly once the host closes its end.
	require.NoError(t, conn.Close())
	select {
	case err := <-served:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("serving didn't end")
	}
}

type platformPlugin struct{ platform.Exports }

// Scenario: Served by the SDK.
func TestServePlatformEndsOnEOF(t *testing.T) {
	hostEnd, pluginEnd := net.Pipe()
	served := make(chan error, 1)
	go func() {
		served <- servePlatform(pluginEnd, func(platform.Imports) platform.Exports { return platformPlugin{} })
	}()
	require.NoError(t, hostEnd.Close())
	select {
	case err := <-served:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("serving didn't end")
	}
}

// notesHost is the host's side of the notes interface, recording what the plugin logs.
type notesHost struct{ logs chan notes.HostLogParams }

func (h *notesHost) HostVersion(context.Context) (string, error) { return "1.2.3", nil }
func (h *notesHost) HostLog(ctx context.Context, params notes.HostLogParams) error {
	meta, _ := doupjsonrpc.MetaFrom(ctx)
	params.Attributes["traceparent"] = meta.Traceparent
	h.logs <- params
	return nil
}

// notesPlugin logs through the SDK's handler while handling fetchReleaseNotes.
type notesPlugin struct{ logger *slog.Logger }

func (p *notesPlugin) FetchReleaseNotes(ctx context.Context, params notes.FetchReleaseNotesParams,
) ([]notes.ReleaseNote, error) {
	p.logger.InfoContext(ctx, "listing releases", "versions", len(params.Versions))
	return []notes.ReleaseNote{}, nil
}

// A notes plugin served by the SDK logs through NotesLogHandler, with the call's trace context, & stops serving once
// the host closes its end.
func TestServeNotesAndLog(t *testing.T) {
	hostEnd, pluginEnd := net.Pipe()
	served := make(chan error, 1)
	go func() {
		served <- serveNotes(pluginEnd, func(imports notes.Imports) notes.Exports {
			return &notesPlugin{logger: slog.New(NotesLogHandler(imports, nil))}
		})
	}()
	h := &notesHost{logs: make(chan notes.HostLogParams, 1)}
	var client *notes.ExportsClient
	conn := notes.NewPeer(hostEnd, func(c *notes.ExportsClient) notes.Imports {
		client = c
		return h
	})

	const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	ctx := doupjsonrpc.WithMeta(context.Background(), doupjsonrpc.Meta{Traceparent: traceparent})
	_, err := client.FetchReleaseNotes(ctx, notes.FetchReleaseNotesParams{
		Source: map[string]any{"repository": "https://example.com/acme/x"}, Versions: []string{"1.3.0"},
	})
	require.NoError(t, err)

	got := <-h.logs
	assert.Equal(t, notes.HostLogLevelInfo, got.Level)
	assert.Equal(t, "listing releases", got.Message)
	assert.Equal(t, map[string]any{"versions": float64(1), "traceparent": traceparent}, got.Attributes)

	require.NoError(t, conn.Close())
	select {
	case err := <-served:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("serving didn't end")
	}
}

// Scenario: Error with causes.
func TestNewErrorWithCauses(t *testing.T) {
	_, readErr := os.ReadFile("Cargo.toml")
	require.ErrorIs(t, readErr, fs.ErrNotExist)
	err := NewError(ecosystem.ErrIo, "failed to read Cargo.toml", readErr)

	assert.ErrorIs(t, err, ecosystem.ErrIo)
	assert.Equal(t, "failed to read Cargo.toml", err.Message)
	var data ecosystem.PluginErrorData
	require.NoError(t, json.Unmarshal(err.Data, &data))
	assert.Equal(t, []string{"open Cargo.toml", "no such file or directory"}, data.Causes)
}

func TestNewErrorDefaults(t *testing.T) {
	err := NewError(ecosystem.ErrUnsupported, "", nil)
	assert.Equal(t, ecosystem.ErrUnsupported.Message, err.Message)
	assert.JSONEq(t, `{"causes":[]}`, string(err.Data))
}

func TestCauses(t *testing.T) {
	base := errors.New("connection refused")
	wrapped := fmt.Errorf("fetching index: %w", fmt.Errorf("%w", base))
	assert.Equal(t, []string{"fetching index", "connection refused"}, Causes(wrapped))
	assert.Equal(t, []string{"a\nb"}, Causes(errors.Join(errors.New("a"), errors.New("b"))))
	assert.Equal(t, []string{}, Causes(nil))
}
