package src

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const minimalYAML = `openrpc: "2.0.0-rc1"
info:
  title: Fixture
  version: 1.0.0
exports: []
`

// problemsOf parses a document that must be invalid, & returns its problems.
func problemsOf(t *testing.T, data string, format Format) []Problem {
	t.Helper()
	_, err := Parse([]byte(data), format, "test")
	var invalid *InvalidDocumentError
	require.True(t, errors.As(err, &invalid), "expected an *InvalidDocumentError, got %v", err)
	return invalid.Problems
}

func pointers(problems []Problem) []string {
	out := make([]string, len(problems))
	for i, p := range problems {
		out[i] = p.Pointer
	}
	return out
}

func TestFormatOf(t *testing.T) {
	for path, want := range map[string]Format{"plugin.openrpc.yaml": YAML, "a.yml": YAML, "openrpc.json": JSON} {
		got, err := FormatOf(path)
		require.NoError(t, err)
		assert.Equal(t, want, got, path)
	}
}

func TestLoadRejectsAnUnsupportedExtension(t *testing.T) {
	path := filepath.Join(t.TempDir(), "openrpc.toml")
	require.NoError(t, os.WriteFile(path, []byte(minimalYAML), 0o600))
	_, err := Load(path)
	var unsupported *UnsupportedExtensionError
	require.ErrorAs(t, err, &unsupported)
	assert.Contains(t, err.Error(), "openrpc.toml")
	assert.Contains(t, err.Error(), "unsupported")
}

func TestLoadReadsYAMLAsYAML12(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plugin.openrpc.yaml")
	// YAML 1.1 would read `yes` as a boolean & `1_000` as a number, YAML 1.2 reads both as strings.
	data := minimalYAML + "x-flags:\n  a: yes\n  b: 1_000\n  c: 0x1F\n  d: 2001-12-14\n"
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
	doc, err := Load(path)
	require.NoError(t, err)
	var value map[string]any
	require.NoError(t, json.Unmarshal(doc.JSON(), &value))
	assert.Equal(t, map[string]any{"a": "yes", "b": "1_000", "c": 31.0, "d": "2001-12-14"}, value["x-flags"])
}

func TestJSONMustBeStrictJSON(t *testing.T) {
	data := "{\n  # a comment\n  \"openrpc\": \"2.0.0-rc1\"\n}"
	problems := problemsOf(t, data, JSON)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0].Message, "not valid JSON")
	assert.Equal(t, 2, problems[0].Line)
}

func TestDuplicateKeys(t *testing.T) {
	t.Run("JSON", func(t *testing.T) {
		data := `{"openrpc": "2.0.0-rc1", "info": {"title": "A", "title": "B", "version": "1"}, "exports": []}`
		problems := problemsOf(t, data, JSON)
		assert.Equal(t, []string{"/info/title"}, pointers(problems))
		assert.Contains(t, problems[0].Message, "unique")
	})
	t.Run("YAML", func(t *testing.T) {
		data := "openrpc: \"2.0.0-rc1\"\ninfo:\n  title: A\n  title: B\n  version: \"1\"\nexports: []\n"
		problems := problemsOf(t, data, YAML)
		assert.Equal(t, []Problem{{
			Pointer: "/info/title", Line: 4, Column: 3,
			Message: `keys must be unique within an object, "title" is first written at line 3`,
		}}, problems)
	})
}

func TestYAMLMustMapOntoJSON(t *testing.T) {
	for name, tc := range map[string]struct{ extra, pointer string }{
		"non-string key": {"x-a:\n  true: 1\n", "/x-a/true"},
		"infinity":       {"x-a: .inf\n", "/x-a"},
		"binary":         {"x-a: !!binary aGk=\n", "/x-a"},
		"unknown tag":    {"x-a: !foo bar\n", "/x-a"},
		"alias cycle":    {"x-a: &a [1, *a]\n", "/x-a/1"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, []string{tc.pointer}, pointers(problemsOf(t, minimalYAML+tc.extra, YAML)))
		})
	}
}

func TestInvalidYAMLSyntax(t *testing.T) {
	problems := problemsOf(t, "openrpc: [\n", YAML)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0].Message, "not valid YAML")
	assert.Positive(t, problems[0].Line)
}

func TestProblemsAreLocated(t *testing.T) {
	// A missing member is located at its nearest existing parent.
	data := "openrpc: \"2.0.0-rc1\"\ninfo:\n  version: 1.0.0\nexports: []\n"
	assert.Equal(t, []Problem{{Pointer: "/info/title", Line: 3, Column: 3, Message: `"title" is required`}},
		problemsOf(t, data, YAML))
}

func TestEveryProblemIsReported(t *testing.T) {
	data := `openrpc: "2.0.0-rc1"
info:
  version: 1.0.0
exports:
  - name: discoverDeps
    params:
      - name: _meta
        schema: {}
    result:
      name: dependencies
      schema:
        type: array
`
	problems := problemsOf(t, data, YAML)
	assert.Equal(t, []string{"/info/title", "/exports/0/params/0/name"}, pointers(problems))
	for _, p := range problems {
		assert.Positive(t, p.Line)
		assert.Positive(t, p.Column)
		assert.NotEmpty(t, p.Message)
	}
}

func TestReferenceToAnotherFile(t *testing.T) {
	data := minimalYAML[:len(minimalYAML)-len("exports: []\n")] + `exports:
  - name: version
    params: []
    result:
      $ref: "./shared.openrpc.yaml#/components/contentDescriptors/Version"
`
	problems := problemsOf(t, data, YAML)
	assert.Equal(t, []string{"/exports/0/result"}, pointers(problems))
	assert.Contains(t, problems[0].Message, "references outside the document are not supported")
}

func TestSchemaReferenceToAnotherFile(t *testing.T) {
	data := minimalYAML + `components:
  schemas:
    Version:
      $ref: "./shared.schema.json"
`
	problems := problemsOf(t, data, YAML)
	assert.Equal(t, []string{"/components/schemas/Version/$ref"}, pointers(problems))
	assert.Contains(t, problems[0].Message, "references outside the document are not supported")
}

func TestReferenceCycle(t *testing.T) {
	data := minimalYAML[:len(minimalYAML)-len("exports: []\n")] + `exports:
  - name: a
    params: []
    result: {name: r, schema: {}}
    errors:
      - $ref: "#/components/errors/A"
components:
  errors:
    A:
      $ref: "#/components/errors/B"
    B:
      $ref: "#/components/errors/A"
`
	problems := problemsOf(t, data, YAML)
	assert.Contains(t, pointers(problems), "/exports/0/errors/0")
	found := false
	for _, p := range problems {
		if p.Pointer == "/exports/0/errors/0" {
			assert.Contains(t, p.Message, "cycle")
			found = true
		}
	}
	assert.True(t, found)
}

func TestReferencedObjectsAreCheckedAsWhatTheyStandFor(t *testing.T) {
	// A method given by reference, to somewhere the meta-schema doesn't check as a method.
	data := `openrpc: "2.0.0-rc1"
info:
  title: Fixture
  version: 1.0.0
imports:
  - $ref: "#/x-methods/discover"
exports: []
x-methods:
  discover:
    name: rpc.discover
    params: []
    result: {name: document, schema: {}}
`
	problems := problemsOf(t, data, YAML)
	assert.Equal(t, []string{"/imports/0"}, pointers(problems))
	assert.Contains(t, problems[0].Message, "importMethod")
}

func TestDiscoverResultReferencesTheMetaSchemaOffline(t *testing.T) {
	data := minimalYAML[:len(minimalYAML)-len("exports: []\n")] + `exports:
  - name: rpc.discover
    params: []
    result:
      name: document
      schema:
        $ref: ` + MetaSchemaID + `
`
	_, err := Parse([]byte(data), YAML, "test")
	assert.NoError(t, err)
}

func TestRootSchemaAndSchemaReferenceFixturesLoad(t *testing.T) {
	for _, f := range []string{"document-root-schema.yaml", "document-schema-reference.yaml"} {
		_, err := Load(filepath.Join("..", "testdata", "valid", f))
		assert.NoError(t, err, f)
	}
}
