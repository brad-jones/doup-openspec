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

// fixtures are the documents whose bindings are committed under gen/, by package name.
var fixtures = []struct{ name, document string }{
	{"types", "testdata/types.openrpc.yaml"},
	{"calls", "testdata/calls.openrpc.yaml"},
	{"plugin", "../../doup_openrpc/examples/plugin.openrpc.yaml"},
}

// TestGeneratedBindingsAreFresh regenerates each fixture & compares it, byte for byte, with the committed copy. That
// also shows generating is deterministic.
func TestGeneratedBindingsAreFresh(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			// Generated beside gen/<name>, so the document's path relative to it, in each file's header, is the same.
			out, err := os.MkdirTemp("gen", ".fresh-"+f.name+"-")
			require.NoError(t, err)
			t.Cleanup(func() { _ = os.RemoveAll(out) })
			_, err = doupbindgen.Generate(doupbindgen.Options{
				Document: f.document, Target: "go", Out: out,
				Package: f.name,
			})
			require.NoError(t, err)

			committed := filepath.Join("gen", f.name)
			assert.Equal(t, fileNames(t, out), fileNames(t, committed))
			for _, name := range fileNames(t, out) {
				want, err := os.ReadFile(filepath.Join(out, name))
				require.NoError(t, err)
				got, err := os.ReadFile(filepath.Join(committed, name))
				require.NoError(t, err)
				assert.True(t, bytes.Equal(want, got),
					"%s/%s is stale, run `pixi run -- task bindgen:generate`", committed, name)
			}
		})
	}
}

// TestGeneratedTypeScriptIsFresh does the same for the TypeScript fixtures, committed under gen/typescript/.
func TestGeneratedTypeScriptIsFresh(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			out, err := os.MkdirTemp(filepath.Join("gen", "typescript"), ".fresh-"+f.name+"-")
			require.NoError(t, err)
			t.Cleanup(func() { _ = os.RemoveAll(out) })
			_, err = doupbindgen.Generate(doupbindgen.Options{Document: f.document, Target: "typescript", Out: out})
			require.NoError(t, err)

			want, err := os.ReadFile(filepath.Join(out, "bindings.ts"))
			require.NoError(t, err)
			committed := filepath.Join("gen", "typescript", f.name, "bindings.ts")
			got, err := os.ReadFile(committed)
			require.NoError(t, err)
			assert.True(t, bytes.Equal(want, got), "%s is stale, run `pixi run -- task bindgen:generate`", committed)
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
