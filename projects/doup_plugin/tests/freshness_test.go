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

// The committed bindings in gen/ecosystem, gen/platform & gen/notes must be what doup_bindgen generates from the
// documents.
func TestGeneratedBindingsAreFresh(t *testing.T) {
	for _, role := range []string{"ecosystem", "platform", "notes"} {
		t.Run(role, func(t *testing.T) {
			// Generated beside the committed package, so the document's path relative to it, in each file's header, is
			// the same.
			out, err := os.MkdirTemp(filepath.Join("..", "gen"), ".fresh-"+role+"-")
			require.NoError(t, err)
			t.Cleanup(func() { _ = os.RemoveAll(out) })
			_, err = doupbindgen.Generate(doupbindgen.Options{
				Document: filepath.Join("..", role+".openrpc.yaml"), Target: "go", Out: out, Package: role,
			})
			require.NoError(t, err)

			committed := filepath.Join("..", "gen", role)
			assert.Equal(t, fileNames(t, out), fileNames(t, committed))
			for _, name := range fileNames(t, out) {
				want, err := os.ReadFile(filepath.Join(out, name))
				require.NoError(t, err)
				got, err := os.ReadFile(filepath.Join(committed, name))
				require.NoError(t, err)
				assert.True(t, bytes.Equal(want, got), "%s/%s is stale, run `pixi run -- task generate:doup_plugin`",
					committed, name)
			}
		})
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
