package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// outcome is what a tool run gave the fixture.
type outcome struct {
	Output *doupplugin.RunOutput `json:"output"`
	Error  *doupjsonrpc.Error    `json:"error"`
}

func parseOutcome(t *testing.T, reply string) outcome {
	t.Helper()
	var o outcome
	require.NoError(t, json.Unmarshal([]byte(reply), &o), reply)
	return o
}

// tool is a `host.run` request for busybox running sh -c script.
func tool(script string) map[string]any {
	return map[string]any{"image": toolImage, "command": []string{"sh", "-c", script}}
}

// runTool runs request through a writable container's applyUpdates, returning the outcome.
func runTool(t *testing.T, c *douphost.EcosystemContainer, ws string, request map[string]any) outcome {
	t.Helper()
	reply, err := apply(t, c, ws, "outcome.json", cmd{"cmd": "run", "request": request})
	require.NoError(t, err)
	return parseOutcome(t, reply)
}

// toolPlugin is a writable container of an offline plugin, & its workspace.
func toolPlugin(t *testing.T, w *world, spec douphost.PluginSpec) (*douphost.EcosystemContainer, string) {
	t.Helper()
	if spec.Name == "" {
		spec.Name = "p"
	}
	ws := workspace(t)
	return startEco(t, w.ecosystem(t, spec), douphost.Workspace{Dir: ws}), ws
}

// Scenario: During discovery.
func TestToolDuringDiscovery(t *testing.T) {
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline, With: map[string]any{
		"discover": cmd{"cmd": "run", "request": tool("true")}.String(),
	}}), douphost.Workspace{Dir: workspace(t)})
	deps, err := c.DiscoverDeps(t.Context())
	require.NoError(t, err)
	o := parseOutcome(t, deps[0].Name)
	require.NotNil(t, o.Error)
	assert.ErrorIs(t, o.Error, doupplugin.ErrRunNotPermitted)
}

// Scenario: After the update.
func TestToolAfterTheUpdate(t *testing.T) {
	w := newWorld(t, nil)
	c, ws := toolPlugin(t, w, douphost.PluginSpec{Network: offline})
	require.NoError(t, c.ApplyUpdates(t.Context(), dep(cmd{
		"cmd": "late-run", "request": tool("true"), "out": "/workspace/late.json",
	}), ""))
	var reply []byte
	require.Eventually(t, func() bool {
		var err error
		reply, err = os.ReadFile(filepath.Join(ws, "late.json"))
		return err == nil && len(reply) > 0
	}, 10*time.Second, 50*time.Millisecond)
	o := parseOutcome(t, string(reply))
	require.NotNil(t, o.Error)
	assert.ErrorIs(t, o.Error, doupplugin.ErrRunNotPermitted)
}

// Scenarios: Tool run & Success.
func TestToolRun(t *testing.T) {
	w := newWorld(t, nil)
	c, ws := toolPlugin(t, w, douphost.PluginSpec{Network: offline})
	o := runTool(t, c, ws, tool("echo ok; echo note >&2"))
	require.Nil(t, o.Error)
	assert.Equal(t, "ok\n", o.Output.Stdout)
	assert.Equal(t, "note\n", o.Output.Stderr)

	// It runs in /workspace by default, with no capabilities.
	o = runTool(t, c, ws, tool("pwd; grep CapEff /proc/self/status"))
	require.Nil(t, o.Error)
	assert.Equal(t, "/workspace\nCapEff:\t0000000000000000\n", o.Output.Stdout)
}

// Scenario: Tool exits non-zero.
func TestToolExitsNonZero(t *testing.T) {
	w := newWorld(t, nil)
	c, ws := toolPlugin(t, w, douphost.PluginSpec{Network: offline})
	o := runTool(t, c, ws, tool("echo out; echo err >&2; exit 101"))
	require.NotNil(t, o.Error)
	assert.ErrorIs(t, o.Error, doupplugin.ErrRunExited)
	var data doupplugin.RunExitedData
	require.NoError(t, json.Unmarshal(o.Error.Data, &data))
	require.NotNil(t, data.Code)
	assert.Equal(t, int64(101), *data.Code)
	assert.Equal(t, "out\n", data.Stdout)
	assert.Equal(t, "err\n", data.Stderr)
}

// Scenario: Image can't be pulled.
func TestToolImageCantBePulled(t *testing.T) {
	w := newWorld(t, nil)
	c, ws := toolPlugin(t, w, douphost.PluginSpec{Network: offline})
	const missing = "doup-host-test/does-not-exist:nope"
	o := runTool(t, c, ws, map[string]any{"image": missing, "command": []string{"true"}})
	require.NotNil(t, o.Error)
	assert.ErrorIs(t, o.Error, doupplugin.ErrRunFailed)
	var data doupplugin.RunFailedData
	require.NoError(t, json.Unmarshal(o.Error.Data, &data))
	assert.Contains(t, data.Reason, missing)
}

// Scenario: Empty command, through a real container.
func TestToolInvalidRequest(t *testing.T) {
	w := newWorld(t, nil)
	c, ws := toolPlugin(t, w, douphost.PluginSpec{Network: offline})
	o := runTool(t, c, ws, map[string]any{"image": toolImage, "command": []string{}})
	require.NotNil(t, o.Error)
	assert.ErrorIs(t, o.Error, doupplugin.ErrRunInvalidRequest)
	assert.JSONEq(t, `{"problems":["the command is empty"]}`, string(o.Error.Data))
}

// Scenario: Placeholder in a tool.
func TestPlaceholderInATool(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, &doupconfig.DoupBotConfigFile{Secrets: doupconfig.BotSecrets{
		"npm_token": {Value: "npm_real_secret", Hosts: []string{u.ip}},
	}})
	c, ws := toolPlugin(t, w, douphost.PluginSpec{Network: u.allowing(), With: map[string]any{
		"npm_token": "${secret:npm_token}",
	}})
	placeholder := mustDo(t, c, cmd{"cmd": "env", "name": "NPM_TOKEN"})
	o := runTool(t, c, ws, map[string]any{
		"image": toolImage, "command": []string{
			"wget", "-q", "-O", "-", "--header", "Authorization: " + placeholder,
			u.url("/tool"),
		},
	})
	require.Nil(t, o.Error, "%+v", o.Error)
	assert.Equal(t, "hello from /tool", o.Output.Stdout)
	require.Len(t, u.requests("/tool"), 1)
	assert.Equal(t, "npm_real_secret", u.requests("/tool")[0].Get("Authorization"))
}

// Scenario: Proxy env can't be overridden.
func TestProxyEnvCantBeOverridden(t *testing.T) {
	requireProxyImage(t)
	w := newWorld(t, nil)
	c, ws := toolPlugin(t, w, douphost.PluginSpec{})
	o := runTool(t, c, ws, map[string]any{
		"image":   toolImage,
		"command": []string{"sh", "-c", `echo "$HTTPS_PROXY $MINE $SSL_CERT_FILE"; head -1 "$SSL_CERT_FILE"`},
		"env":     map[string]string{"HTTPS_PROXY": "http://elsewhere:8080", "MINE": "kept"},
	})
	require.Nil(t, o.Error)
	assert.Equal(t, "http://doup-proxy:3128 kept /etc/doup/ca.pem\n-----BEGIN CERTIFICATE-----\n", o.Output.Stdout)
}

// Scenario: Offline plugin's tool.
func TestOfflinePluginsTool(t *testing.T) {
	u := newUpstream(t)
	w := newWorld(t, nil)
	c, ws := toolPlugin(t, w, douphost.PluginSpec{Network: offline})
	o := runTool(t, c, ws, tool("wget -q -T 3 -O - "+u.url("/offline")+" || wget -q -T 3 -O - http://1.1.1.1/"))
	require.NotNil(t, o.Error)
	assert.ErrorIs(t, o.Error, doupplugin.ErrRunExited)
	assert.Empty(t, u.requests("/offline"))
}

// Scenario: Script from the scratch dir.
func TestScriptFromTheScratchDir(t *testing.T) {
	w := newWorld(t, nil)
	c, ws := toolPlugin(t, w, douphost.PluginSpec{Network: offline})
	reply, err := apply(t, c, ws, "outcome.json", cmd{"cmd": "seq", "steps": []cmd{
		{
			"cmd":     "write",
			"path":    "/container-init/run.sh",
			"content": "echo ran\ntouch /container-init/x || echo read-only\n",
		},
		{"cmd": "run", "request": map[string]any{"image": toolImage, "command": []string{"sh", "/container-init/run.sh"}}},
	}})
	require.NoError(t, err)
	o := parseOutcome(t, strings.TrimPrefix(reply, "written\n"))
	require.Nil(t, o.Error)
	assert.Equal(t, "ran\nread-only\n", o.Output.Stdout)
}

// Scenarios: Cache shared between tools & Cache hidden from the plugin.
func TestToolCache(t *testing.T) {
	w := newWorld(t, nil)
	e := w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline})
	first := workspace(t)
	c1 := startEco(t, e, douphost.Workspace{Dir: first})
	o := runTool(t, c1, first, tool("echo cached > /container-cache/f"))
	require.Nil(t, o.Error)

	second := workspace(t)
	c2 := startEco(t, e, douphost.Workspace{Dir: second})
	o = runTool(t, c2, second, tool("ls /container-cache"))
	require.Nil(t, o.Error)
	assert.Equal(t, "f\n", o.Output.Stdout, "a later tool, from another container, sees it")

	_, err := do(t, c2, cmd{"cmd": "ls", "path": "/container-cache"})
	var pe *douphost.PluginError
	require.ErrorAs(t, err, &pe, "the plugin can't see it")
	assert.Equal(t, douphost.KindNotFound, pe.Kind)
}

// Scenario: Workspace owned by another user.
func TestWorkspaceOwnedByAnotherUser(t *testing.T) {
	w := newWorld(t, nil)
	ws := workspace(t)
	chownTo(t, w.rt, ws, 4242)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}), douphost.Workspace{Dir: ws})
	reply, err := apply(t, c, ws, "outcome.json", cmd{"cmd": "seq", "steps": []cmd{
		{"cmd": "write", "path": "/container-init/x", "content": "x"},
		{"cmd": "run", "request": tool("id -u; echo y > /container-cache/y && echo cached")},
	}})
	require.NoError(t, err, "the plugin wrote to its /container-init")
	o := parseOutcome(t, strings.TrimPrefix(reply, "written\n"))
	require.Nil(t, o.Error, "%+v", o.Error)
	assert.Equal(t, "4242\ncached\n", o.Output.Stdout, "the tool wrote to /container-cache")
}

// Scenario: Files keep their owner.
func TestFilesKeepTheirOwner(t *testing.T) {
	w := newWorld(t, nil)
	ws := workspace(t)
	chownTo(t, w.rt, ws, 1000)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}), douphost.Workspace{Dir: ws})
	o := runTool(t, c, ws, tool("touch /workspace/made-by-tool && id -u"))
	require.Nil(t, o.Error)
	assert.Equal(t, "1000\n", o.Output.Stdout)
	info, err := os.Stat(filepath.Join(ws, "made-by-tool"))
	require.NoError(t, err)
	assert.Equal(t, 1000, ownerUID(info))
}

// Scenario: Update ends first.
func TestUpdateEndsFirst(t *testing.T) {
	w := newWorld(t, nil)
	c, _ := toolPlugin(t, w, douphost.PluginSpec{Network: offline})
	require.NoError(t, c.ApplyUpdates(t.Context(), dep(cmd{
		"cmd": "bg-run", "request": tool("sleep 600"), "ms": 3000,
	}), ""))
	images := running(t, w.rt)
	assert.Equal(t, 0, countImage(images, toolImage), "the tool is gone once applyUpdates has returned: %v", images)
	assert.Equal(t, 1, countImage(images, ecosystemImage))
}
