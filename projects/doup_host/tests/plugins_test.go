package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var offline = &doupconfig.PluginNetwork{Disabled: true}

// Scenario: Read-only workspace.
func TestReadOnlyWorkspace(t *testing.T) {
	w := newWorld(t, nil)
	ws := workspace(t)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}),
		douphost.Workspace{Dir: ws, ReadOnly: true})

	_, err := do(t, c, cmd{"cmd": "write", "path": "/workspace/x", "content": "x"})
	var pe *douphost.PluginError
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, douphost.KindIo, pe.Kind)
	assert.NoFileExists(t, filepath.Join(ws, "x"))
	assert.Equal(t, "", mustDo(t, c, cmd{"cmd": "ls", "path": "/workspace"}))
}

// Scenario: Writable workspace.
func TestWritableWorkspace(t *testing.T) {
	w := newWorld(t, nil)
	ws := workspace(t)
	chownTo(t, w.rt, ws, 1000)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}), douphost.Workspace{Dir: ws})

	assert.Equal(t, "written", mustDo(t, c, cmd{"cmd": "write", "path": "/workspace/x", "content": "x"}))
	info, err := os.Stat(filepath.Join(ws, "x"))
	require.NoError(t, err)
	assert.Equal(t, 1000, ownerUID(info))
}

// Scenario: Update on a read-only container.
func TestUpdateOnAReadOnlyContainer(t *testing.T) {
	w := newWorld(t, nil)
	ws := workspace(t)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}),
		douphost.Workspace{Dir: ws, ReadOnly: true})
	err := c.ApplyUpdates(t.Context(), dep(cmd{"cmd": "stderr", "message": "received"}), "")
	require.ErrorIs(t, err, douphost.ErrReadOnlyWorkspace)
	assert.Contains(t, err.Error(), "read-only")
	time.Sleep(200 * time.Millisecond)
	assert.Empty(t, w.logs.find(func(r record) bool { return r.Message == "received" }), "the plugin never got it")
}

// Scenario: No workspace.
func TestNoWorkspace(t *testing.T) {
	w := newWorld(t, nil)
	c := startPlatform(t, w.platform(t, douphost.PluginSpec{Name: "p", Network: offline}))
	_, err := c.ListOpenPrs(t.Context(), cmd{"cmd": "ls", "path": "/workspace"}.String())
	var pe *douphost.PluginError
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, douphost.KindNotFound, pe.Kind)
	assert.Contains(t, strings.Join(pe.Causes, " "), "no such file or directory")
}

// Scenarios: Env var names & values, & Unknown var.
func TestEnvVarNamesAndValues(t *testing.T) {
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline, With: map[string]any{
		"repository": "acme/app", "retries": 3.0, "draft": true,
	}}), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	env := strings.Split(mustDo(t, c, cmd{"cmd": "environ"}), "\n")
	assert.Subset(t, env, []string{"REPOSITORY=acme/app", "RETRIES=3", "DRAFT=true"})
	// The plugin started normally with vars it doesn't know, eg: PATH & HOME.
	assert.Greater(t, len(env), 3)
}

// Scenario: Config as env vars: a plugin's `with` & the shared `with`, merged by config.
func TestConfigAsEnvVars(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"), []byte("with: { b: two }\n"+
		"platform: { use: github }\n"+
		"ecosystems: [{ use: ghcr.io/acme/eco@sha256:"+strings.Repeat("0", 64)+", with: { a: 1 }, network: false }]\n",
	), 0o600))
	loaded, err := doupconfig.Load[doupconfig.DoupRepoConfigFile](doupconfig.WithStartDir(dir),
		doupconfig.WithEnviron([]string{}))
	require.NoError(t, err)
	repo := loaded.Merged
	plugin := repo.Plugins()[1]
	spec, err := douphost.Resolve(plugin, nil)
	require.NoError(t, err)
	spec.Image = ecosystemImage // A local image stands in for the locked one.

	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, spec), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	env := strings.Split(mustDo(t, c, cmd{"cmd": "environ"}), "\n")
	assert.Subset(t, env, []string{"A=1", "B=two"})
}

// Scenarios: Config rejected, & plugin-interface/shared's Invalid value (a plugin exiting on config it can't use).
func TestConfigRejected(t *testing.T) {
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline, With: map[string]any{
		"fail_config": "invalid repository",
	}}), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	_, err := c.DiscoverDeps(t.Context())
	var crashed *douphost.CrashedError
	require.ErrorAs(t, err, &crashed)
	assert.Equal(t, 1, crashed.ExitCode)
	assert.Equal(t, "invalid repository", crashed.Stderr)
	assert.Equal(t, "p", crashed.Plugin)
}

// Scenario: Wrong kind of plugin.
func TestWrongKindOfPlugin(t *testing.T) {
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Image: platformImage, Network: offline}),
		douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	_, err := c.DiscoverDeps(t.Context())
	assert.True(t, douphost.IsUnsupported(err), "%v", err)

	p := startPlatform(t, w.platform(t, douphost.PluginSpec{Name: "q", Image: ecosystemImage, Network: offline}))
	_, err = p.ListOpenPrs(t.Context(), "doup/")
	assert.True(t, douphost.IsUnsupported(err), "%v", err)
}

// Scenario: Not found.
func TestNotFound(t *testing.T) {
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}),
		douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	_, err := do(t, c, cmd{"cmd": "error", "kind": "NotFound", "message": "no such crate", "cause": "404"})
	var pe *douphost.PluginError
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, douphost.KindNotFound, pe.Kind)
	assert.Equal(t, "no such crate", pe.Message)
	assert.Equal(t, []string{"404"}, pe.Causes)
	assert.ErrorIs(t, err, doupplugin.ErrNotFound)
}

// Scenarios: Optional method unsupported, & plugin-interface/shared's Optional method not implemented &
// plugin-interface/platform's Not implemented, from the host's side.
func TestOptionalMethodUnsupported(t *testing.T) {
	w := newWorld(t, nil)
	c := startPlatform(t, w.platform(t, douphost.PluginSpec{Name: "p", Network: offline, With: map[string]any{
		"inspect": "unsupported",
	}}))
	_, err := c.InspectBranches(t.Context(), "doup/")
	assert.True(t, douphost.IsUnsupported(err), "%v", err)

	supported := startPlatform(t, w.platform(t, douphost.PluginSpec{Name: "q", Network: offline}))
	branches, err := supported.InspectBranches(t.Context(), "doup/")
	require.NoError(t, err)
	assert.Equal(t, "main", branches.DefaultBranch)
}

// Scenario: Malformed result.
func TestMalformedResult(t *testing.T) {
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline, With: map[string]any{
		"malformed": `"not a list"`,
	}}), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	_, err := c.DiscoverDeps(t.Context())
	var invalid *douphost.InvalidResponseError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "p", invalid.Plugin)
	assert.Equal(t, "discoverDeps", invalid.Method)
}

// Scenario: Plugin exits mid-call.
func TestPluginExitsMidCall(t *testing.T) {
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}),
		douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	_, err := do(t, c, cmd{"cmd": "crash", "code": 2, "stderr": "boom", "newline": true})
	var crashed *douphost.CrashedError
	require.ErrorAs(t, err, &crashed)
	assert.Equal(t, 2, crashed.ExitCode)
	assert.Contains(t, crashed.Stderr, "boom")
}

// Scenario: Last words without a newline. Run with -count to shake out races between exit, output & calls.
func TestLastWordsWithoutANewline(t *testing.T) {
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}),
		douphost.Workspace{Dir: workspace(t), ReadOnly: true})

	slow := make(chan error, 1)
	go func() {
		_, err := do(t, c, cmd{"cmd": "sleep", "ms": 60000})
		slow <- err
	}()
	time.Sleep(200 * time.Millisecond)
	_, err := do(t, c, cmd{"cmd": "crash", "code": 3, "stderr": "fatal"})
	var crashed *douphost.CrashedError
	require.ErrorAs(t, err, &crashed)
	assert.Equal(t, douphost.CrashedError{Plugin: "p", ExitCode: 3, Stderr: "fatal"}, *crashed)

	var other *douphost.CrashedError
	require.ErrorAs(t, <-slow, &other)
	assert.Equal(t, crashed, other, "the same error")
	_, err = c.DiscoverDeps(t.Context())
	require.ErrorAs(t, err, &other)
	assert.Equal(t, crashed, other, "a later call too")
}

// Scenario: Concurrent calls.
func TestConcurrentCalls(t *testing.T) {
	w := newWorld(t, nil)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}),
		douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	replies := make(chan string, 2)
	go func() { replies <- mustDo(t, c, cmd{"cmd": "sleep", "ms": 1500, "reply": "slow"}) }()
	time.Sleep(100 * time.Millisecond)
	go func() { replies <- mustDo(t, c, cmd{"cmd": "sleep", "ms": 10, "reply": "fast"}) }()
	assert.Equal(t, "fast", <-replies)
	assert.Equal(t, "slow", <-replies)
}

// Scenario: Overlapping updates.
func TestOverlappingUpdates(t *testing.T) {
	w := newWorld(t, nil)
	ws := workspace(t)
	c := startEco(t, w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}), douphost.Workspace{Dir: ws})
	first := make(chan error, 1)
	go func() {
		first <- c.ApplyUpdates(t.Context(), dep(cmd{"cmd": "sleep", "ms": 1500, "reply": "first"}), "first")
	}()
	time.Sleep(300 * time.Millisecond)
	err := c.ApplyUpdates(t.Context(), dep(cmd{"cmd": "write", "path": "/workspace/second", "content": "x"}), "")
	require.ErrorIs(t, err, douphost.ErrUpdateInProgress)
	assert.Contains(t, err.Error(), "in progress")
	require.NoError(t, <-first)
	assert.NoFileExists(t, filepath.Join(ws, "second"), "the plugin never got it")
}

// Scenario: Cancelled update.
func TestCancelledUpdate(t *testing.T) {
	w := newWorld(t, nil)
	ws := workspace(t)
	c, err := w.ecosystem(t, douphost.PluginSpec{Name: "p", Network: offline}).
		Start(timeout(t, 5*time.Minute), douphost.Workspace{Dir: ws})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(time.Second, cancel)
	err = c.ApplyUpdates(ctx, dep(cmd{"cmd": "write-forever", "path": "/workspace/count"}), "")
	require.ErrorIs(t, err, context.Canceled)

	assert.Empty(t, running(t, w.rt), "the container is gone")
	before, err := os.ReadFile(filepath.Join(ws, "count"))
	require.NoError(t, err)
	time.Sleep(300 * time.Millisecond)
	after, err := os.ReadFile(filepath.Join(ws, "count"))
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after), "the workspace no longer changes")
	_, err = c.DiscoverDeps(t.Context())
	require.ErrorIs(t, err, douphost.ErrClosed)
}

// Scenario: Close a plugin.
func TestCloseAPlugin(t *testing.T) {
	w := newWorld(t, nil)
	e, err := w.host.LoadEcosystem(t.Context(), douphost.PluginSpec{Name: "p", Image: ecosystemImage, Network: offline})
	require.NoError(t, err)
	var containers []*douphost.EcosystemContainer
	for range 2 {
		c, err := e.Start(timeout(t, 5*time.Minute), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
		require.NoError(t, err)
		containers = append(containers, c)
	}
	require.Len(t, running(t, w.rt), 2)

	require.NoError(t, e.Close(t.Context()))
	assertNothingLeft(t, w.rt.Session())
	for _, c := range containers {
		_, err := c.DiscoverDeps(t.Context())
		require.ErrorIs(t, err, douphost.ErrClosed)
	}
	_, err = e.Start(t.Context(), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	require.ErrorIs(t, err, douphost.ErrClosed)
}

// Scenario: Close the host.
func TestCloseTheHost(t *testing.T) {
	requireProxyImage(t)
	rt := open(t)
	host, err := douphost.New(t.Context(), douphost.Options{Runtime: rt, CacheDir: t.TempDir(), TempDir: t.TempDir()})
	require.NoError(t, err)
	var wg sync.WaitGroup
	for _, network := range []*doupconfig.PluginNetwork{nil, offline} {
		e, err := host.LoadEcosystem(timeout(t, 5*time.Minute), douphost.PluginSpec{
			Name: "p", Image: ecosystemImage, Network: network,
		})
		require.NoError(t, err)
		c, err := e.Start(timeout(t, 5*time.Minute), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
		require.NoError(t, err)
		wg.Go(func() {
			_, err := c.LookupVersions(context.Background(), dep(cmd{"cmd": "sleep", "ms": 60000}))
			assert.True(t, errors.Is(err, douphost.ErrClosed), "%v", err)
		})
	}
	assert.Contains(t, running(t, rt), proxyImage)
	time.Sleep(200 * time.Millisecond)

	require.NoError(t, host.Close(t.Context()))
	wg.Wait()
	assertNothingLeft(t, rt.Session())
	_, err = host.LoadEcosystem(t.Context(), douphost.PluginSpec{Name: "p", Image: ecosystemImage, Network: offline})
	require.ErrorIs(t, err, douphost.ErrClosed)
}
