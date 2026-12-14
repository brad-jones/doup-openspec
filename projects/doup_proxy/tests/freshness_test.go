package tests

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	doupbindgen "github.com/brad-jones/doup-openspec/projects/doup_bindgen"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The committed bindings in gen/management must be what doup_bindgen generates from proxy.openrpc.yaml.
func TestGeneratedBindingsAreFresh(t *testing.T) {
	// Generated beside gen/management, so the document's path relative to it, in each file's header, is the same.
	out, err := os.MkdirTemp(filepath.Join("..", "gen"), ".fresh-management-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(out) })
	_, err = doupbindgen.Generate(doupbindgen.Options{
		Document: filepath.Join("..", "proxy.openrpc.yaml"), Target: "go", Out: out, Package: "management",
	})
	require.NoError(t, err)

	committed := filepath.Join("..", "gen", "management")
	assert.Equal(t, fileNames(t, out), fileNames(t, committed))
	for _, name := range fileNames(t, out) {
		want, err := os.ReadFile(filepath.Join(out, name))
		require.NoError(t, err)
		got, err := os.ReadFile(filepath.Join(committed, name))
		require.NoError(t, err)
		assert.True(t, bytes.Equal(want, got), "%s/%s is stale, run `pixi run -- task generate:doup_proxy`", committed,
			name)
	}
}

func fileNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}
