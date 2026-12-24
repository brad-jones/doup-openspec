package e2e

import (
	"context"
	"os/exec"
	"testing"

	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/plugin"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const traceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

// startTSPlugin starts gen-ts/fixtureplugin.ts under bun: a TypeScript component over @doup/jsonrpc, driven by the
// Go peer over doup_jsonrpc, so the two runtimes are shown to interoperate.
func startTSPlugin(t *testing.T, h plugin.Imports) *fixturePlugin {
	t.Helper()
	bun, err := exec.LookPath("bun")
	require.NoError(t, err, "bun must be on the PATH, as pixi puts it")
	return startProcess(t, h, exec.Command(bun, "run", "../gen-ts/fixtureplugin.ts"))
}

func TestGoPeerAndTypeScriptComponent(t *testing.T) {
	h := &host{logs: make(chan string, 10)}
	p := startTSPlugin(t, h)

	// The TypeScript handler calls back into the Go host, carrying the call's trace context.
	ctx := doupjsonrpc.WithMeta(context.Background(), doupjsonrpc.Meta{Traceparent: traceparent})
	deps, err := p.exports.DiscoverDeps(ctx)
	require.NoError(t, err, p.stderr.String())
	require.Len(t, deps, 1)
	assert.Equal(t, "serde", deps[0].Name)
	assert.Equal(t, "host 0.1.7", *deps[0].Registry)
	assert.Nil(t, deps[0].Occurrences[0].LockPath, "an optional member left out")
	assert.Equal(t, "info discovering "+traceparent, <-h.logs)

	doc, err := p.exports.Discover(context.Background())
	require.NoError(t, err)
	assert.JSONEq(t, plugin.DocumentJSON, string(doc))

	// Closing its stdin ends the connection, & so the process, which wrote nothing but frames to stdout.
	require.NoError(t, p.stdin.Close())
	require.NoError(t, p.cmd.Wait())
	<-p.frames.done
	assert.NoError(t, p.frames.err, "stdout held something other than framed messages")
	assert.Equal(t, 4, p.frames.frames, "host.log, host.version & the two results")
	assert.Contains(t, p.stderr.String(), "fixtureplugin.ts: discovering dependencies")
}
