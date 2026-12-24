package e2e

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// buildCLI builds doup_bindgen's command once.
var buildCLI = sync.OnceValues(func() (string, error) {
	bin := filepath.Join(buildDir, exe("doup_bindgen"))
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd").CombinedOutput(); err != nil {
		return "", errors.New(string(out))
	}
	return bin, nil
})

// runCLI runs doup_bindgen with args, returning its exit status & stderr.
func runCLI(t *testing.T, args ...string) (int, string) {
	t.Helper()
	bin, err := buildCLI()
	require.NoError(t, err)
	cmd := exec.Command(bin, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	assert.Empty(t, out, "nothing is written to stdout")
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), stderr.String()
	}
	require.NoError(t, err)
	return 0, stderr.String()
}

func writeDocument(t *testing.T, yaml string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.openrpc.yaml")
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	return path
}

func TestCLIUsageErrors(t *testing.T) {
	for name, args := range map[string][]string{
		"no document":     {"--target", "go", "--out", t.TempDir()},
		"two documents":   {"--target", "go", "--out", t.TempDir(), "a.yaml", "b.yaml"},
		"no target":       {"--out", t.TempDir(), "../testdata/calls.openrpc.yaml"},
		"no output":       {"--target", "go", "../testdata/calls.openrpc.yaml"},
		"an unknown flag": {"--frobnicate", "--target", "go", "--out", t.TempDir(), "../testdata/calls.openrpc.yaml"},
		"a package name for typescript": {
			"--target", "typescript", "--package", "plugin", "--out", t.TempDir(), "../testdata/calls.openrpc.yaml",
		},
	} {
		t.Run(name, func(t *testing.T) {
			status, stderr := runCLI(t, args...)
			assert.Equal(t, 2, status)
			assert.Contains(t, stderr, "Usage: doup_bindgen")
		})
	}
}

func TestCLIUnknownTarget(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	status, stderr := runCLI(t, "--target", "rust", "--out", out, "../testdata/calls.openrpc.yaml")
	assert.Equal(t, 1, status)
	assert.Contains(t, stderr, `unknown target "rust", the supported targets are: go, typescript`)
	assert.NoDirExists(t, out)

	// With a package name too, the target is still reported as unknown.
	status, stderr = runCLI(t, "--target", "rust", "--package", "x", "--out", out, "../testdata/calls.openrpc.yaml")
	assert.Equal(t, 1, status)
	assert.Contains(t, stderr, `unknown target "rust"`)
}

func TestCLIRefusedDocuments(t *testing.T) {
	for name, tc := range map[string]struct{ document, stderr string }{
		"dangling reference": {
			"../../../doup_openrpc/testdata/unchecked/document-dangling-reference.yaml",
			"/exports/0/errors/0",
		},
		"no protocol": {writeDocument(t, `openrpc: "2.0.0-rc1"
info: {title: Fixture, version: 1.0.0}
exports: []
`), "must declare a protocol"},
		"http": {writeDocument(t, `openrpc: "2.0.0-rc1"
info: {title: Fixture, version: 1.0.0}
protocol: {transport: http, serialization: json}
servers: [{url: "https://example.com/rpc"}]
exports: []
`), "the go target doesn't support transport: http"},
	} {
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out")
			status, stderr := runCLI(t, "--target", "go", "--out", out, tc.document)
			assert.Equal(t, 1, status)
			assert.Contains(t, stderr, tc.stderr)
			assert.NoDirExists(t, out, "nothing is written")
		})
	}
}

func TestCLIWarnings(t *testing.T) {
	status, stderr := runCLI(t, "--target", "go", "--out", t.TempDir(), "--package", "types",
		"../testdata/types.openrpc.yaml")
	assert.Equal(t, 0, status)
	assert.Contains(t, stderr, "warning: /components/schemas/Everything/properties/union: ")
	assert.Contains(t, stderr, "warning: /components/schemas/Everything/properties/untagged: `oneOf` is outside the "+
		"supported subset, unless it only makes a schema nullable or is a tagged union")
	assert.Contains(t, stderr, "warning: /exports/1/params/1/schema: ")
}

func TestCLILeavesOtherFilesAlone(t *testing.T) {
	out := t.TempDir()
	handWritten := filepath.Join(out, "plugin.go")
	const content = "package plugin\n\n// Hand written.\n"
	require.NoError(t, os.WriteFile(handWritten, []byte(content), 0o600))
	status, stderr := runCLI(t, "--target", "go", "--out", out, "--package", "plugin",
		"../../../doup_openrpc/examples/plugin.openrpc.yaml")
	require.Equal(t, 0, status, stderr)
	data, err := os.ReadFile(handWritten)
	require.NoError(t, err)
	assert.Equal(t, content, string(data))
	assert.FileExists(t, filepath.Join(out, "bindings_types.go"))
}
