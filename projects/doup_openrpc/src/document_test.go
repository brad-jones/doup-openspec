package src

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
)

func load(t *testing.T, data string) *Document {
	t.Helper()
	doc, err := Parse([]byte(data), YAML, "test.yaml")
	require.NoError(t, err)
	return doc
}

func TestMethodsReadAsExports(t *testing.T) {
	doc := load(t, `openrpc: "2.0.0-rc1"
info: {title: Fixture, version: 1.0.0}
methods:
  - name: discoverDeps
    params: []
    result: {name: dependencies, schema: {type: array}}
`)
	require.Len(t, doc.Exports(), 1)
	assert.Equal(t, "discoverDeps", doc.Exports()[0].Name)
	assert.Empty(t, doc.Imports())
	assert.Nil(t, doc.Protocol)
}

func TestDefaultsAreApplied(t *testing.T) {
	doc := load(t, `openrpc: "2.0.0-rc1"
info: {title: Fixture, version: 1.0.0}
exports:
  - name: readFile
    params:
      - name: path
        schema: {type: string}
    result: {name: content, schema: {type: string}}
`)
	m := doc.Exports()[0]
	assert.Equal(t, Either, m.ParamStructure)
	assert.False(t, m.Params[0].Required)
	assert.False(t, m.Notification())
}

func TestReferencesAreReplaced(t *testing.T) {
	doc, err := Load("../examples/plugin.openrpc.yaml")
	require.NoError(t, err)

	assert.Equal(t, &Protocol{Transport: "stdio", Framing: "content-length", Serialization: "json"}, doc.Protocol)
	assert.Equal(t, "Example Ecosystem Plugin", doc.Info.Title)

	imports := doc.Imports()
	require.Len(t, imports, 2)
	assert.Equal(t, "host.log", imports[1].Name)
	assert.True(t, imports[1].Notification())
	assert.Equal(t, ByName, imports[1].ParamStructure)
	assert.Equal(t, []string{"level", "message", "attributes"},
		[]string{imports[1].Params[0].Name, imports[1].Params[1].Name, imports[1].Params[2].Name})
	assert.True(t, imports[1].Params[0].Required)

	discover := doc.Exports()[0]
	assert.Equal(t, "discoverDeps", discover.Name)
	assert.Equal(t, "/exports/0", discover.Pointer())
	require.Len(t, discover.Errors, 3)
	// A resolved reference keeps the referring location, & the component it refers to.
	assert.Equal(t, &ErrorObject{
		Code: 1001, Message: "The workspace can't be read as this ecosystem's.",
		Component: "InvalidWorkspace", pointer: "/exports/0/errors/1",
	}, discover.Errors[1])

	// A schema `$ref` resolves to the component's schema.
	result := discover.Result.Schema
	assert.Equal(t, "/exports/0/result/schema", result.Pointer())
	deps := result.Resolve()
	require.NotNil(t, deps)
	assert.Equal(t, "Dependencies", deps.Component())
	dependencies, _ := doc.Components.Schemas.Get("Dependencies")
	assert.Same(t, dependencies, deps)
	dep := deps.Child("items").Resolve()
	assert.Equal(t, "Dependency", dep.Component())
	assert.Equal(t, []string{"type", "required", "properties"}, dep.Keys())
	assert.Equal(t, []string{"Dependencies", "Dependency", "Occurrence"}, doc.Components.Schemas.Keys())
	assert.Equal(t, []string{"InvalidConfig", "InvalidWorkspace", "Io"}, doc.Components.Errors.Keys())

	// The meta-schema `$ref` of rpc.discover's result doesn't resolve within the document.
	assert.Nil(t, doc.Exports()[1].Result.Schema.Resolve())
}

func TestYAMLDocumentAsJSON(t *testing.T) {
	data, err := os.ReadFile("../examples/plugin.openrpc.yaml")
	require.NoError(t, err)
	doc, err := Parse(data, YAML, "plugin.openrpc.yaml")
	require.NoError(t, err)

	// It passes the meta-schema, & every other rule, as JSON.
	_, err = Parse(doc.JSON(), JSON, "plugin.openrpc.json")
	require.NoError(t, err)

	// It has the same members & values as the YAML.
	var fromJSON, fromYAML any
	require.NoError(t, json.Unmarshal(doc.JSON(), &fromJSON))
	require.NoError(t, yaml.Load(data, &fromYAML))
	fromYAMLJSON, err := json.Marshal(fromYAML)
	require.NoError(t, err)
	var normalized any
	require.NoError(t, json.Unmarshal(fromYAMLJSON, &normalized))
	assert.Equal(t, normalized, fromJSON)

	// Keys are in the order written.
	assert.Regexp(
		t,
		`^\{"openrpc":"2.0.0-rc1","info":\{"title":"Example Ecosystem Plugin","version":"0.1.0"`,
		string(doc.JSON()),
	)
}

func TestJSONKeepsNumbersAsWritten(t *testing.T) {
	doc := load(t, minimalYAML+"x-n: [1.50, 12345678901234567890, 0o17]\n")
	assert.Contains(t, string(doc.JSON()), `"x-n":[1.50,12345678901234567890,15]`)
}
