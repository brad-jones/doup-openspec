package src

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type handler func(ctx context.Context, params json.RawMessage) (any, error)

// fakePlugin is a plugin side answering whatever its handlers return, valid or not, over net.Pipe to a container.
type fakePlugin struct {
	mu       sync.Mutex
	handlers map[string]handler
	received map[string]int
	imports  *doupjsonrpc.Conn
}

func (f *fakePlugin) on(method string, h handler) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.handlers[method] = h
}

func (f *fakePlugin) calls(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.received[method]
}

func answer(v any) handler {
	return func(context.Context, json.RawMessage) (any, error) { return v, nil }
}

// testContainer is a container of a fake plugin, without a process: its terminal state is settled by the test.
func testContainer(t *testing.T, r role, ws *Workspace) (*container, *fakePlugin) {
	t.Helper()
	h := testHost(t, nil, nil)
	p := &plugin{
		h: h, spec: PluginSpec{Name: "fake", Image: "fake:1"}, role: r, containers: map[*container]struct{}{},
		net: &pluginNetwork{h: h, masker: newMasker([]string{"s3cret"})},
	}
	c := &container{p: p, ws: ws, stderr: newTail(), terminal: make(chan struct{})}
	if ws != nil && !ws.ReadOnly {
		c.slot = &updateSlot{}
	}
	fake := &fakePlugin{handlers: map[string]handler{}, received: map[string]int{}}
	var methods []doupjsonrpc.Method
	for name := range h.methods[r] {
		methods = append(methods, doupjsonrpc.Method{
			Name: name, Kind: doupjsonrpc.Request, ParamStructure: doupjsonrpc.ByName,
			Call: func(ctx context.Context, params json.RawMessage) (any, error) {
				fake.mu.Lock()
				fake.received[name]++
				h, ok := fake.handlers[name]
				fake.mu.Unlock()
				if !ok {
					return nil, &doupjsonrpc.Error{Code: doupjsonrpc.CodeMethodNotFound, Message: "method not found"}
				}
				return h(ctx, params)
			},
		})
	}
	hostEnd, pluginEnd := net.Pipe()
	fake.imports = doupjsonrpc.NewConn(pluginEnd, func(*doupjsonrpc.Conn) *doupjsonrpc.Table {
		return &doupjsonrpc.Table{Methods: methods}
	})
	switch r {
	case roleEcosystem:
		c.conn = doupplugin.NewEcosystemPeer(hostEnd,
			func(*doupplugin.EcosystemExportsClient) doupplugin.EcosystemImports { return &ecosystemImports{c} })
	case rolePlatform:
		c.conn = doupplugin.NewPlatformPeer(hostEnd,
			func(*doupplugin.PlatformExportsClient) doupplugin.PlatformImports { return &platformImports{c} })
	}
	t.Cleanup(func() { _, _ = c.conn.Close(), fake.imports.Close() })
	return c, fake
}

// crash settles the container's end as a crash, as watch does once its process has finished.
func crash(c *container, code int, stderr string) {
	c.stderr.writeLine(stderr)
	c.termErr = &CrashedError{Plugin: c.p.spec.Name, ExitCode: code, Stderr: c.stderr.String()}
	close(c.terminal)
	_ = c.conn.Close()
}

var dep = doupplugin.Dependency{
	Name: "serde", Occurrences: []doupplugin.Occurrence{}, CurrentVersion: "1.0.0",
}

func TestCallDecodesAValidResult(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	fake.on("discoverDeps", answer([]any{map[string]any{
		"name": "serde", "registry": nil, "occurrences": []any{}, "currentVersion": "1.0.0",
	}}))
	deps, err := (&EcosystemContainer{c}).DiscoverDeps(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []doupplugin.Dependency{dep}, deps)

	fake.on("lookupVersions", answer(nil))
	versions, err := (&EcosystemContainer{c}).LookupVersions(t.Context(), dep)
	require.NoError(t, err)
	assert.Nil(t, versions, "up to date")
}

// Scenario: Not found.
func TestCallDeclaredError(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	fake.on("lookupVersions", func(context.Context, json.RawMessage) (any, error) {
		return nil, doupplugin.NewError(doupplugin.ErrNotFound, "serde isn't published",
			errors.New("GET https://crates.io/api/v1/crates/serde: 404"))
	})
	_, err := (&EcosystemContainer{c}).LookupVersions(t.Context(), dep)
	var pe *PluginError
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, PluginError{
		Plugin: "fake", Method: "lookupVersions", Kind: KindNotFound, Code: -32023, Message: "serde isn't published",
		Causes: []string{"GET https://crates.io/api/v1/crates/serde: 404"},
	}, *pe)
	assert.ErrorIs(t, err, doupplugin.ErrNotFound)
}

func TestCallDeclaredErrorWithMalformedData(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	fake.on("discoverDeps", func(context.Context, json.RawMessage) (any, error) {
		return nil, &doupjsonrpc.Error{Code: -32026, Message: "io", Data: json.RawMessage(`"not an object"`)}
	})
	_, err := (&EcosystemContainer{c}).DiscoverDeps(t.Context())
	var pe *PluginError
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, KindIo, pe.Kind)
	assert.Empty(t, pe.Causes)
}

// Scenario: Optional method unsupported & Wrong kind of plugin.
func TestCallUnsupported(t *testing.T) {
	c, fake := testContainer(t, rolePlatform, nil)
	_, err := (&PlatformContainer{c}).InspectBranches(t.Context(), "doup/")
	assert.True(t, IsUnsupported(err), "method not found: %v", err)

	fake.on("inspectBranches", func(context.Context, json.RawMessage) (any, error) {
		return nil, doupplugin.NewError(doupplugin.ErrUnsupported, "", nil)
	})
	_, err = (&PlatformContainer{c}).InspectBranches(t.Context(), "doup/")
	assert.True(t, IsUnsupported(err), "unsupported: %v", err)
}

// Scenario: Undeclared error.
func TestCallUndeclaredError(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	fake.on("discoverDeps", func(context.Context, json.RawMessage) (any, error) { panic("boom s3cret") })
	_, err := (&EcosystemContainer{c}).DiscoverDeps(t.Context())
	var pe *PluginError
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, KindOther, pe.Kind)
	assert.Contains(t, pe.Message, "boom <redacted>")
}

// Scenarios: Malformed result, Missing required member & Non-null result where null is declared.
func TestCallInvalidResults(t *testing.T) {
	cases := map[string]struct {
		method string
		result any
		call   func(*EcosystemContainer) error
	}{
		"malformed result": {"discoverDeps", "not a list", func(e *EcosystemContainer) error {
			_, err := e.DiscoverDeps(t.Context())
			return err
		}},
		"missing required member": {
			"lookupVersions",
			map[string]any{"latest": "2.0.0"},
			func(e *EcosystemContainer) error {
				_, err := e.LookupVersions(t.Context(), dep)
				return err
			},
		},
		"non-null result where null is declared": {"applyUpdates", true, func(e *EcosystemContainer) error {
			return e.ApplyUpdates(t.Context(), dep, "2.0.0")
		}},
		"null array": {"discoverDeps", nil, func(e *EcosystemContainer) error {
			_, err := e.DiscoverDeps(t.Context())
			return err
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c, fake := testContainer(t, roleEcosystem, &Workspace{Dir: t.TempDir()})
			fake.on(tc.method, answer(tc.result))
			err := tc.call(&EcosystemContainer{c})
			var invalid *InvalidResponseError
			require.ErrorAs(t, err, &invalid)
			assert.Equal(t, "fake", invalid.Plugin)
			assert.Equal(t, tc.method, invalid.Method)
			assert.Contains(t, err.Error(), "fake")
			assert.Contains(t, err.Error(), tc.method)
			assert.NotEmpty(t, invalid.Problems)
		})
	}
}

// A crash fails every call in flight, & every later one, with the same error.
func TestCallCrashed(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	started := make(chan struct{}, 2)
	fake.on("discoverDeps", func(ctx context.Context, _ json.RawMessage) (any, error) {
		started <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := (&EcosystemContainer{c}).DiscoverDeps(t.Context())
			errs <- err
		}()
	}
	<-started
	<-started
	crash(c, 2, "boom")
	for range 2 {
		var crashed *CrashedError
		require.ErrorAs(t, <-errs, &crashed)
		assert.Equal(t, CrashedError{Plugin: "fake", ExitCode: 2, Stderr: "boom"}, *crashed)
	}
	_, err := (&EcosystemContainer{c}).DiscoverDeps(t.Context())
	assert.Same(t, c.termErr, err)
}

func TestCallCancelled(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	fake.on("discoverDeps", func(ctx context.Context, _ json.RawMessage) (any, error) {
		<-ctx.Done()
		return nil, nil
	})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := (&EcosystemContainer{c}).DiscoverDeps(ctx)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestCallClosed(t *testing.T) {
	c, _ := testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	c.closed.Store(true)
	_, err := (&EcosystemContainer{c}).DiscoverDeps(t.Context())
	assert.ErrorIs(t, err, ErrClosed)
}

// Scenario: Update on a read-only container.
func TestApplyUpdatesReadOnly(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	err := (&EcosystemContainer{c}).ApplyUpdates(t.Context(), dep, "2.0.0")
	assert.ErrorIs(t, err, ErrReadOnlyWorkspace)
	assert.Zero(t, fake.calls("applyUpdates"))
}

// Scenario: Overlapping updates.
func TestApplyUpdatesInProgress(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{Dir: t.TempDir()})
	release, started := make(chan struct{}), make(chan struct{})
	fake.on("applyUpdates", func(context.Context, json.RawMessage) (any, error) {
		close(started)
		<-release
		return nil, nil
	})
	first := make(chan error, 1)
	go func() { first <- (&EcosystemContainer{c}).ApplyUpdates(t.Context(), dep, "2.0.0") }()
	<-started
	err := (&EcosystemContainer{c}).ApplyUpdates(t.Context(), dep, "2.0.0")
	assert.ErrorIs(t, err, ErrUpdateInProgress)
	close(release)
	require.NoError(t, <-first)
	assert.Equal(t, 1, fake.calls("applyUpdates"))
}

// Scenario: Concurrent calls.
func TestConcurrentCalls(t *testing.T) {
	c, fake := testContainer(t, roleEcosystem, &Workspace{ReadOnly: true})
	slow := make(chan struct{})
	fake.on("lookupVersions", func(_ context.Context, params json.RawMessage) (any, error) {
		var p doupplugin.LookupVersionsParams
		_ = json.Unmarshal(params, &p)
		if p.Dependency.Name == "slow" {
			<-slow
		}
		return map[string]any{"next": p.Dependency.Name + "-next"}, nil
	})
	order := make(chan string, 2)
	for _, name := range []string{"slow", "fast"} {
		go func() {
			d := dep
			d.Name = name
			v, err := (&EcosystemContainer{c}).LookupVersions(t.Context(), d)
			assert.NoError(t, err)
			order <- v.Next
		}()
	}
	assert.Equal(t, "fast-next", <-order)
	close(slow)
	assert.Equal(t, "slow-next", <-order)
}

func TestPlatformCalls(t *testing.T) {
	c, fake := testContainer(t, rolePlatform, nil)
	pr := map[string]any{
		"number": 12, "url": "https://x/12", "headBranch": "doup/a", "baseBranch": "main", "version": "1.4.0",
		"fingerprint": "",
	}
	for _, m := range []string{"createPr", "updatePr", "closePr"} {
		fake.on(m, answer(pr))
	}
	fake.on("listOpenPrs", answer([]any{pr}))
	fake.on("listClosedPrs", answer([]any{}))
	p := &PlatformContainer{c}
	content := doupplugin.PullRequestContent{
		BaseBranch:  "main",
		Title:       "t",
		Body:        "b",
		Version:     "1.4.0",
		Fingerprint: "f",
	}

	got, err := p.CreatePr(t.Context(), "doup/a", content)
	require.NoError(t, err)
	assert.Equal(t, int64(12), got.Number)
	_, err = p.UpdatePr(t.Context(), 12, content)
	require.NoError(t, err)
	_, err = p.ClosePr(t.Context(), 12, nil)
	require.NoError(t, err)
	open, err := p.ListOpenPrs(t.Context(), "doup/")
	require.NoError(t, err)
	assert.Len(t, open, 1)
	closed, err := p.ListClosedPrs(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, closed)
}

// ListNewPrs sends its since in UTC, as RFC 3339.
func TestListNewPrsSendsSinceInUTC(t *testing.T) {
	c, fake := testContainer(t, rolePlatform, nil)
	var sent doupplugin.ListNewPrsParams
	fake.on("listNewPrs", func(_ context.Context, raw json.RawMessage) (any, error) {
		return []any{}, json.Unmarshal(raw, &sent)
	})
	since := time.Date(2026, 12, 24, 20, 0, 0, 0, time.FixedZone("AEST", 10*60*60))
	prs, err := (&PlatformContainer{c}).ListNewPrs(t.Context(), "doup/", since)
	require.NoError(t, err)
	assert.Empty(t, prs)
	assert.Equal(t, 1, fake.calls("listNewPrs"))
	assert.Equal(t, "doup/", sent.HeadBranchPrefix)
	assert.Equal(t, "2026-12-24T10:00:00Z", sent.Since)
}

// host.version & host.log reach the host from a plugin.
func TestImports(t *testing.T) {
	_, fake := testContainer(t, rolePlatform, nil)
	var version string
	require.NoError(t, fake.imports.Call(t.Context(), "host.version", nil, &version))
	assert.Equal(t, "1.2.3", version)
}
