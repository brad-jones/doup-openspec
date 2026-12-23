package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recorder answers each method with a canned result or error, & records the params it was called with.
type recorder struct {
	mu      sync.Mutex
	results map[string]any
	errs    map[string]error
	params  map[string]any
}

func newRecorder() *recorder {
	return &recorder{results: map[string]any{}, errs: map[string]error{}, params: map[string]any{}}
}

func (r *recorder) set(method string, result any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results[method] = result
}

func (r *recorder) got(method string) (any, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.params[method]
	return p, ok
}

// answer records params & answers with the canned result, decoded into T as the bindings would.
func answer[T any](r *recorder, method string, params any) (T, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.params[method] = params
	var out T
	if err := r.errs[method]; err != nil {
		return out, err
	}
	b, err := json.Marshal(r.results[method])
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(b, &out)
}

func noParams() map[string]any { return map[string]any{} }

type ecosystemPlugin struct{ r *recorder }

func (p ecosystemPlugin) DiscoverDeps(context.Context) ([]doupplugin.Dependency, error) {
	return answer[[]doupplugin.Dependency](p.r, "discoverDeps", noParams())
}

func (p ecosystemPlugin) LookupVersions(_ context.Context, params doupplugin.LookupVersionsParams,
) (*doupplugin.Versions, error) {
	return answer[*doupplugin.Versions](p.r, "lookupVersions", params)
}

func (p ecosystemPlugin) FetchReleaseNotes(_ context.Context, params doupplugin.EcosystemFetchReleaseNotesParams,
) ([]doupplugin.EcosystemReleaseNote, error) {
	return answer[[]doupplugin.EcosystemReleaseNote](p.r, "fetchReleaseNotes", params)
}

func (p ecosystemPlugin) ResolveSources(_ context.Context, params doupplugin.ResolveSourcesParams,
) ([]doupplugin.ReleaseSource, error) {
	return answer[[]doupplugin.ReleaseSource](p.r, "resolveSources", params)
}

func (p ecosystemPlugin) ApplyUpdates(_ context.Context, params doupplugin.ApplyUpdatesParams) error {
	_, err := answer[any](p.r, "applyUpdates", params)
	return err
}

type ecosystemHost struct{ r *recorder }

func (h ecosystemHost) HostVersion(context.Context) (string, error) {
	return answer[string](h.r, "host.version", noParams())
}

func (h ecosystemHost) HostLog(_ context.Context, params doupplugin.EcosystemHostLogParams) error {
	_, err := answer[any](h.r, "host.log", params)
	return err
}

func (h ecosystemHost) HostRun(_ context.Context, params doupplugin.HostRunParams) (doupplugin.RunOutput, error) {
	return answer[doupplugin.RunOutput](h.r, "host.run", params)
}

type platformPlugin struct{ r *recorder }

func (p platformPlugin) CreatePr(_ context.Context, params doupplugin.CreatePrParams) (doupplugin.PullRequest, error) {
	return answer[doupplugin.PullRequest](p.r, "createPr", params)
}

func (p platformPlugin) UpdatePr(_ context.Context, params doupplugin.UpdatePrParams) (doupplugin.PullRequest, error) {
	return answer[doupplugin.PullRequest](p.r, "updatePr", params)
}

func (p platformPlugin) ClosePr(_ context.Context, params doupplugin.ClosePrParams) (doupplugin.PullRequest, error) {
	return answer[doupplugin.PullRequest](p.r, "closePr", params)
}

func (p platformPlugin) ListOpenPrs(_ context.Context, params doupplugin.ListOpenPrsParams,
) ([]doupplugin.PullRequest, error) {
	return answer[[]doupplugin.PullRequest](p.r, "listOpenPrs", params)
}

func (p platformPlugin) ListClosedPrs(_ context.Context, params doupplugin.ListClosedPrsParams,
) ([]doupplugin.PullRequest, error) {
	return answer[[]doupplugin.PullRequest](p.r, "listClosedPrs", params)
}

func (p platformPlugin) ListNewPrs(_ context.Context, params doupplugin.ListNewPrsParams,
) ([]doupplugin.PullRequest, error) {
	return answer[[]doupplugin.PullRequest](p.r, "listNewPrs", params)
}

func (p platformPlugin) InspectBranches(_ context.Context, params doupplugin.InspectBranchesParams,
) (doupplugin.RemoteBranches, error) {
	return answer[doupplugin.RemoteBranches](p.r, "inspectBranches", params)
}

type platformHost struct{ r *recorder }

func (h platformHost) HostVersion(context.Context) (string, error) {
	return answer[string](h.r, "host.version", noParams())
}

func (h platformHost) HostLog(_ context.Context, params doupplugin.PlatformHostLogParams) error {
	_, err := answer[any](h.r, "host.log", params)
	return err
}

// decode converts an example's params into a bindings type.
func decode[T any](t *testing.T, v any) T {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	var out T
	require.NoError(t, json.Unmarshal(b, &out))
	return out
}

func assertSameJSON(t *testing.T, want, got any, msgAndArgs ...any) {
	t.Helper()
	w, err := json.Marshal(want)
	require.NoError(t, err)
	g, err := json.Marshal(got)
	require.NoError(t, err)
	assert.JSONEq(t, string(w), string(g), msgAndArgs...)
}

type call func(ctx context.Context, params map[string]any) (any, error)

type ecosystemPair struct {
	plugin, host *recorder
	client       *doupplugin.EcosystemExportsClient
	imports      doupplugin.EcosystemImports
}

func newEcosystemPair(t *testing.T) *ecosystemPair {
	t.Helper()
	hostEnd, pluginEnd := net.Pipe()
	p := &ecosystemPair{plugin: newRecorder(), host: newRecorder()}
	ready := make(chan struct{})
	component := doupplugin.NewEcosystemComponent(pluginEnd,
		func(imports doupplugin.EcosystemImports) doupplugin.EcosystemExports {
			p.imports = imports
			close(ready)
			return ecosystemPlugin{p.plugin}
		})
	peer := doupplugin.NewEcosystemPeer(hostEnd,
		func(c *doupplugin.EcosystemExportsClient) doupplugin.EcosystemImports {
			p.client = c
			return ecosystemHost{p.host}
		})
	<-ready
	t.Cleanup(func() { _, _ = peer.Close(), component.Close() })
	return p
}

type notesPlugin struct{ r *recorder }

func (p notesPlugin) FetchReleaseNotes(_ context.Context, params doupplugin.NotesFetchReleaseNotesParams,
) ([]doupplugin.NotesReleaseNote, error) {
	return answer[[]doupplugin.NotesReleaseNote](p.r, "fetchReleaseNotes", params)
}

type notesHost struct{ r *recorder }

func (h notesHost) HostVersion(context.Context) (string, error) {
	return answer[string](h.r, "host.version", noParams())
}

func (h notesHost) HostLog(_ context.Context, params doupplugin.NotesHostLogParams) error {
	_, err := answer[any](h.r, "host.log", params)
	return err
}

type notesPair struct {
	plugin, host *recorder
	client       *doupplugin.NotesExportsClient
	imports      doupplugin.NotesImports
}

func newNotesPair(t *testing.T) *notesPair {
	t.Helper()
	hostEnd, pluginEnd := net.Pipe()
	p := &notesPair{plugin: newRecorder(), host: newRecorder()}
	ready := make(chan struct{})
	component := doupplugin.NewNotesComponent(pluginEnd, func(imports doupplugin.NotesImports) doupplugin.NotesExports {
		p.imports = imports
		close(ready)
		return notesPlugin{p.plugin}
	})
	peer := doupplugin.NewNotesPeer(hostEnd, func(c *doupplugin.NotesExportsClient) doupplugin.NotesImports {
		p.client = c
		return notesHost{p.host}
	})
	<-ready
	t.Cleanup(func() { _, _ = peer.Close(), component.Close() })
	return p
}

type platformPair struct {
	plugin, host *recorder
	client       *doupplugin.PlatformExportsClient
	imports      doupplugin.PlatformImports
}

func newPlatformPair(t *testing.T) *platformPair {
	t.Helper()
	hostEnd, pluginEnd := net.Pipe()
	p := &platformPair{plugin: newRecorder(), host: newRecorder()}
	ready := make(chan struct{})
	component := doupplugin.NewPlatformComponent(pluginEnd,
		func(imports doupplugin.PlatformImports) doupplugin.PlatformExports {
			p.imports = imports
			close(ready)
			return platformPlugin{p.plugin}
		})
	peer := doupplugin.NewPlatformPeer(hostEnd, func(c *doupplugin.PlatformExportsClient) doupplugin.PlatformImports {
		p.client = c
		return platformHost{p.host}
	})
	<-ready
	t.Cleanup(func() { _, _ = peer.Close(), component.Close() })
	return p
}

// roundTrip calls each method with each of its examples' params, answering with the example's result, & checks the
// params & result arrive as the example has them.
func roundTrip(t *testing.T, methods []map[string]any, calls map[string]call, answerer *recorder) {
	t.Helper()
	for _, m := range methods {
		name := m["name"].(string)
		if name == "rpc.discover" {
			continue
		}
		do, ok := calls[name]
		require.True(t, ok, "no call for %s", name)
		for _, ex := range examplesOf(t, m) {
			t.Run(name+"/"+ex.name, func(t *testing.T) {
				answerer.set(name, ex.result)
				result, err := do(t.Context(), ex.params)
				require.NoError(t, err)
				// A notification's handler may run after Notify returns.
				require.Eventually(t, func() bool { _, called := answerer.got(name); return called }, 5*time.Second,
					10*time.Millisecond)
				got, _ := answerer.got(name)
				assertSameJSON(t, ex.params, got, "params")
				if _, hasResult := m["result"]; hasResult {
					assertSameJSON(t, ex.result, result, "result")
				}
			})
		}
	}
}

func TestEcosystemExamplesRoundTrip(t *testing.T) {
	p := newEcosystemPair(t)
	raw := rawDocument(t, doupplugin.EcosystemDocumentJSON)
	roundTrip(t, raw.Exports, map[string]call{
		"discoverDeps": func(ctx context.Context, _ map[string]any) (any, error) { return p.client.DiscoverDeps(ctx) },
		"lookupVersions": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.LookupVersions(ctx, decode[doupplugin.LookupVersionsParams](t, params))
		},
		"fetchReleaseNotes": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.FetchReleaseNotes(ctx, decode[doupplugin.EcosystemFetchReleaseNotesParams](t, params))
		},
		"resolveSources": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.ResolveSources(ctx, decode[doupplugin.ResolveSourcesParams](t, params))
		},
		"applyUpdates": func(ctx context.Context, params map[string]any) (any, error) {
			return nil, p.client.ApplyUpdates(ctx, decode[doupplugin.ApplyUpdatesParams](t, params))
		},
	}, p.plugin)
	roundTrip(t, raw.Imports, map[string]call{
		"host.version": func(ctx context.Context, _ map[string]any) (any, error) { return p.imports.HostVersion(ctx) },
		"host.log": func(ctx context.Context, params map[string]any) (any, error) {
			return nil, p.imports.HostLog(ctx, decode[doupplugin.EcosystemHostLogParams](t, params))
		},
		"host.run": func(ctx context.Context, params map[string]any) (any, error) {
			return p.imports.HostRun(ctx, decode[doupplugin.HostRunParams](t, params))
		},
	}, p.host)
}

func TestPlatformExamplesRoundTrip(t *testing.T) {
	p := newPlatformPair(t)
	raw := rawDocument(t, doupplugin.PlatformDocumentJSON)
	roundTrip(t, raw.Exports, map[string]call{
		"createPr": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.CreatePr(ctx, decode[doupplugin.CreatePrParams](t, params))
		},
		"updatePr": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.UpdatePr(ctx, decode[doupplugin.UpdatePrParams](t, params))
		},
		"closePr": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.ClosePr(ctx, decode[doupplugin.ClosePrParams](t, params))
		},
		"listOpenPrs": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.ListOpenPrs(ctx, decode[doupplugin.ListOpenPrsParams](t, params))
		},
		"listClosedPrs": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.ListClosedPrs(ctx, decode[doupplugin.ListClosedPrsParams](t, params))
		},
		"listNewPrs": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.ListNewPrs(ctx, decode[doupplugin.ListNewPrsParams](t, params))
		},
		"inspectBranches": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.InspectBranches(ctx, decode[doupplugin.InspectBranchesParams](t, params))
		},
	}, p.plugin)
	roundTrip(t, raw.Imports, map[string]call{
		"host.version": func(ctx context.Context, _ map[string]any) (any, error) { return p.imports.HostVersion(ctx) },
		"host.log": func(ctx context.Context, params map[string]any) (any, error) {
			return nil, p.imports.HostLog(ctx, decode[doupplugin.PlatformHostLogParams](t, params))
		},
	}, p.host)
}

func TestNotesExamplesRoundTrip(t *testing.T) {
	p := newNotesPair(t)
	raw := rawDocument(t, doupplugin.NotesDocumentJSON)
	roundTrip(t, raw.Exports, map[string]call{
		"fetchReleaseNotes": func(ctx context.Context, params map[string]any) (any, error) {
			return p.client.FetchReleaseNotes(ctx, decode[doupplugin.NotesFetchReleaseNotesParams](t, params))
		},
	}, p.plugin)
	roundTrip(t, raw.Imports, map[string]call{
		"host.version": func(ctx context.Context, _ map[string]any) (any, error) { return p.imports.HostVersion(ctx) },
		"host.log": func(ctx context.Context, params map[string]any) (any, error) {
			return nil, p.imports.HostLog(ctx, decode[doupplugin.NotesHostLogParams](t, params))
		},
	}, p.host)
}

// Scenario: Discover.
func TestDiscover(t *testing.T) {
	eco := newEcosystemPair(t)
	doc, err := eco.client.Discover(t.Context())
	require.NoError(t, err)
	assert.JSONEq(t, doupplugin.EcosystemDocumentJSON, string(doc))

	plat := newPlatformPair(t)
	doc, err = plat.client.Discover(t.Context())
	require.NoError(t, err)
	assert.JSONEq(t, doupplugin.PlatformDocumentJSON, string(doc))

	// Scenario: Notes role.
	notes := newNotesPair(t)
	doc, err = notes.client.Discover(t.Context())
	require.NoError(t, err)
	assert.JSONEq(t, doupplugin.NotesDocumentJSON, string(doc))
}

// Scenario: Host version.
func TestHostVersion(t *testing.T) {
	p := newPlatformPair(t)
	p.host.set("host.version", "1.2.3")
	version, err := p.imports.HostVersion(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "1.2.3", version)
}

// Scenario: Error with causes.
func TestErrorWithCauses(t *testing.T) {
	p := newEcosystemPair(t)
	cause := fmt.Errorf("open Cargo.toml: %w", errors.New("no such file or directory"))
	p.plugin.errs["discoverDeps"] = doupplugin.NewError(doupplugin.ErrIo, "failed to read Cargo.toml", cause)

	_, err := p.client.DiscoverDeps(t.Context())
	require.ErrorIs(t, err, doupplugin.ErrIo)
	var rpcErr *doupjsonrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	assert.Equal(t, "failed to read Cargo.toml", rpcErr.Message)
	data := decode[doupplugin.EcosystemPluginErrorData](t, json.RawMessage(rpcErr.Data))
	assert.Equal(t, []string{"open Cargo.toml", "no such file or directory"}, data.Causes)
}
