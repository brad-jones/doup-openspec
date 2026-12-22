package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

type fakeHost struct {
	mu   sync.Mutex
	runs []sdk.RunRequest
	do   func(sdk.RunRequest) error
}

func (h *fakeHost) HostVersion(context.Context) (string, error)               { return "test", nil }
func (h *fakeHost) HostLog(context.Context, sdk.EcosystemHostLogParams) error { return nil }
func (h *fakeHost) HostRun(_ context.Context, p sdk.HostRunParams) (sdk.RunOutput, error) {
	h.mu.Lock()
	h.runs = append(h.runs, p.Request)
	h.mu.Unlock()
	if h.do != nil {
		return sdk.RunOutput{}, h.do(p.Request)
	}
	return sdk.RunOutput{}, nil
}

func (h *fakeHost) commands() [][]string {
	var out [][]string
	for _, r := range h.runs {
		out = append(out, r.Command)
	}
	return out
}

// registry serves packuments by package name, recording each request's Authorization header.
func registry(t *testing.T, packuments map[string]any) (*httptest.Server, *[]string) {
	t.Helper()
	var auths []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auths = append(auths, r.Header.Get("Authorization"))
		mu.Unlock()
		name, _ := filepath.Rel("/", r.URL.Path)
		doc, ok := packuments[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(doc)
	}))
	t.Cleanup(srv.Close)
	return srv, &auths
}

func newPlugin(t *testing.T, root string, host *fakeHost, env map[string]string) *plugin {
	t.Helper()
	if host == nil {
		host = &fakeHost{}
	}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	cfg, err := settings(lookup)
	require.NoError(t, err)
	return &plugin{
		cfg:        cfg,
		host:       host,
		http:       http.DefaultClient,
		root:       root,
		env:        lookup,
		packuments: map[string]*packument{},
	}
}

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	return tree(t, files)
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	require.NoError(t, err)
	return string(data)
}

func versionsDoc(latest string, versions map[string]any) map[string]any {
	return map[string]any{"dist-tags": map[string]string{"latest": latest}, "versions": versions}
}

func dep(name string, registry *string, current string, occ ...sdk.Occurrence) sdk.Dependency {
	return sdk.Dependency{Name: name, Registry: registry, CurrentVersion: current, Occurrences: occ}
}

func occ(file, declared string, lock *string) sdk.Occurrence {
	return sdk.Occurrence{ManifestPath: file, CurrentVersion: declared, LockPath: lock}
}

func ptr(s string) *string { return &s }

func TestRedirectsDropCredentials(t *testing.T) {
	var got string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"versions":{}}`))
	}))
	t.Cleanup(target.Close)
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/other/x", http.StatusFound)
	}))
	t.Cleanup(redirect.Close)
	cfg := newPlugin(t, t.TempDir(), nil, nil)
	cfg.http = &http.Client{
		CheckRedirect: func(req *http.Request, _ []*http.Request) error { req.Header.Del("Authorization"); return nil },
	}
	_, err := cfg.fetchPackument(t.Context(), redirect.URL, "Bearer secret", "x", false)
	require.NoError(t, err)
	require.Empty(t, got)
}
