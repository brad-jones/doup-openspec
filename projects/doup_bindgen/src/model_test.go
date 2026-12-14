package src

import (
	"strings"
	"testing"

	doupopenrpc "github.com/brad-jones/doup-openspec/projects/doup_openrpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const header = `openrpc: "2.0.0-rc1"
info: {title: Fixture, version: 1.0.0}
protocol: {transport: stdio, framing: content-length, serialization: json}
`

func loadDoc(t *testing.T, yaml string) *doupopenrpc.Document {
	t.Helper()
	doc, err := doupopenrpc.Parse([]byte(yaml), doupopenrpc.YAML, "test.yaml")
	require.NoError(t, err)
	return doc
}

func modelOf(t *testing.T, yaml string) *Model {
	t.Helper()
	return buildModel(loadDoc(t, yaml), goTarget{}.validField)
}

// describe writes a type compactly, eg: `list<Dependency>?`.
func describe(t *Type) string {
	var s string
	switch t.Kind {
	case KindString:
		s = "string"
	case KindInteger:
		s = "integer"
	case KindNumber:
		s = "number"
	case KindBoolean:
		s = "boolean"
	case KindList:
		s = "list<" + describe(t.Elem) + ">"
	case KindMap:
		s = "map<" + describe(t.Elem) + ">"
	case KindAny:
		s = "any"
	case KindRaw:
		s = "raw"
	case KindNamed:
		s = goName(t.Named.Words)
	case KindRecord:
		s = "record"
	case KindEnum:
		s = "enum"
	}
	if t.Nullable {
		s += "?"
	}
	return s
}

func named(t *testing.T, m *Model, name string) *Named {
	t.Helper()
	for _, n := range m.Named {
		if goName(n.Words) == name {
			return n
		}
	}
	t.Fatalf("no named type %s", name)
	return nil
}

func fields(n *Named) map[string]string {
	out := map[string]string{}
	for _, f := range n.Fields {
		out[f.Name] = describe(f.Type)
	}
	return out
}

// propertyType maps one property's schema, in a component, & returns its type & the model.
func propertyType(t *testing.T, schema string) (string, *Model) {
	t.Helper()
	m := modelOf(t, header+"exports: []\ncomponents:\n  schemas:\n    Thing:\n      type: object\n      properties:\n"+
		"        value: "+schema+"\n")
	return fields(named(t, m, "Thing"))["value"], m
}

func TestSchemaComponentsBecomeNamedTypes(t *testing.T) {
	m := modelOf(t, header+`exports:
  - name: discoverDeps
    params: []
    result:
      name: dependencies
      schema: {type: array, items: {$ref: "#/components/schemas/Dependency"}}
components:
  schemas:
    Dependency:
      type: object
      required: [name, currentVersion]
      properties:
        name: {type: string}
        currentVersion: {type: string}
        source:
          type: object
          properties:
            url: {type: string}
    Version: {type: string}
`)
	assert.Equal(t, "list<Dependency>", describe(m.Exports[0].Result))
	dep := named(t, m, "Dependency")
	assert.Equal(t, KindRecord, dep.Def.Kind)
	assert.Equal(t, "Dependency", dep.Component)
	assert.Equal(t, []string{"name", "currentVersion", "source"},
		[]string{dep.Fields[0].Name, dep.Fields[1].Name, dep.Fields[2].Name})
	assert.Equal(t, "CurrentVersion", goName(dep.Fields[1].Words))
	assert.True(t, dep.Fields[0].Required)
	assert.False(t, dep.Fields[2].Required)
	assert.Equal(t, "DependencySource", describe(dep.Fields[2].Type), "inline types are named after where they are used")
	assert.Equal(t, "string", describe(named(t, m, "Version").Def), "an unused component is still a named type")
}

func TestInlineTypesAreNamedAfterWhereTheyAreUsed(t *testing.T) {
	m := modelOf(t, header+`imports:
  - name: ping
    params:
      - {name: payload, schema: {type: object, properties: {a: {type: string}}}}
    result: {name: pong, schema: {type: object, properties: {b: {type: string}}}}
exports:
  - name: ping
    params:
      - {name: level, schema: {enum: [low, high]}}
    result:
      name: pong
      schema:
        type: array
        items: {type: object, properties: {c: {type: string}}}
`)
	assert.Equal(t, "ExportPingParams", goName(m.Exports[0].ParamsType.Words))
	assert.Equal(t, "ImportPingParams", goName(m.Imports[0].ParamsType.Words))
	assert.Equal(t, "ImportPingPayload", describe(m.Imports[0].Params[0].Type))
	assert.Equal(t, "ImportPingResult", describe(m.Imports[0].Result))
	assert.Equal(t, "ExportPingLevel", describe(m.Exports[0].Params[0].Type))
	assert.Equal(t, "list<ExportPingResultItem>", describe(m.Exports[0].Result))
}

func TestTypeMapping(t *testing.T) {
	for schema, want := range map[string]string{
		`{type: string}`:                             "string",
		`{type: integer}`:                            "integer",
		`{type: number}`:                             "number",
		`{type: boolean}`:                            "boolean",
		`{type: array, items: {type: string}}`:       "list<string>",
		`{type: array}`:                              "list<any>",
		`{type: object}`:                             "map<any>",
		`{type: object, additionalProperties: true}`: "map<any>",
		`{type: object, additionalProperties: {type: integer}}`: "map<integer>",
		`{type: [string, "null"]}`:                              "string?",
		`{anyOf: [{type: string}, {type: "null"}]}`:             "string?",
		`{oneOf: [{type: "null"}, {type: integer}]}`:            "integer?",
		`{type: [array, "null"], items: {type: string}}`:        "list<string>?",
		`{}`:                        "any",
		`true`:                      "any",
		`{description: anything}`:   "any",
		`{allOf: [{type: string}]}`: "string",
		`{enum: [1, 2, 3]}`:         "integer",
		`{enum: [1.5, 2]}`:          "number",
		`{const: true}`:             "boolean",
		`{type: string, pattern: "^v", minLength: 1, format: uri}`: "string",
		`{type: integer, minimum: 0}`:                              "integer",
		`{type: array, items: {type: string}, minItems: 1}`:        "list<string>",
		`{enum: [a, b]}`: "ThingValue",
		`{const: a}`:     "ThingValue",
		`{type: [string, "null"], enum: [a, b, null]}`: "ThingValue?",
		`{$ref: "#/components/schemas/Thing"}`:         "Thing",
	} {
		got, _ := propertyType(t, schema)
		assert.Equal(t, want, got, schema)
	}
}

func TestStringEnums(t *testing.T) {
	m := modelOf(t, header+`exports: []
imports:
  - name: host.log
    params:
      - {name: level, required: true, schema: {enum: [debug, info, warn, error]}}
`)
	level := m.Imports[0].Params[0].Type
	assert.Equal(t, "HostLogLevel", describe(level))
	assert.Equal(t, KindEnum, level.Named.Def.Kind)
	assert.Equal(t, []string{"debug", "info", "warn", "error"}, level.Named.Values)
	assert.True(t, m.Imports[0].Notification)
}

func TestRawJSONFallback(t *testing.T) {
	for schema, reason := range map[string]string{
		`{oneOf: [{type: string}, {type: integer}]}`:                    "`oneOf`",
		`{anyOf: [{type: string}, {type: integer}, {type: "null"}]}`:    "`anyOf`",
		`{allOf: [{type: object}, {required: [a]}]}`:                    "`allOf`",
		`{if: {type: string}, then: {minLength: 1}}`:                    "`if`",
		`{not: {type: string}}`:                                         "`not`",
		`{type: object, patternProperties: {"^x-": {}}}`:                "`patternProperties`",
		`{type: object, dependentSchemas: {a: {}}}`:                     "`dependentSchemas`",
		`{type: array, prefixItems: [{type: string}]}`:                  "`prefixItems`",
		`{type: [string, integer]}`:                                     "`type` list",
		`{type: "null"}`:                                                "only allows null",
		`{type: object, properties: {a: {}}, additionalProperties: {}}`: "`additionalProperties`",
		`{enum: [a, 1]}`:                                                "`enum` mixing",
		`false`:                                                         "`false`",
		`{$ref: "#/components/schemas/Thing", type: object}`:            "`$ref` beside",
		`{$ref: "https://json-schema.org/draft/2020-12/schema"}`:        "doesn't refer to a schema in the document",
		`{type: object, properties: {"a\"b": {type: string}}}`:          "can't be used as a field's name",
	} {
		got, m := propertyType(t, schema)
		assert.Equal(t, "raw", got, schema)
		require.Len(t, m.Warnings, 1, schema)
		assert.Equal(t, "/components/schemas/Thing/properties/value", m.Warnings[0].Pointer, schema)
		assert.Contains(t, m.Warnings[0].Message, reason, schema)
	}
}

func TestRecursiveSchemas(t *testing.T) {
	m := modelOf(t, header+`exports: []
components:
  schemas:
    Node:
      type: object
      required: [name, children]
      properties:
        name: {type: string}
        children: {type: array, items: {$ref: "#/components/schemas/Node"}}
    Chain:
      type: object
      required: [next]
      properties:
        next: {$ref: "#/components/schemas/Link"}
    Link:
      type: object
      required: [back]
      properties:
        back: {$ref: "#/components/schemas/Chain"}
    A: {$ref: "#/components/schemas/B"}
    B: {$ref: "#/components/schemas/A"}
`)
	node := named(t, m, "Node")
	assert.Equal(t, "list<Node>", describe(node.Fields[1].Type))
	assert.False(t, node.Fields[1].Indirect, "a list breaks the cycle")

	// One field on a cycle of required records becomes indirect, which is enough to make the types finite.
	chain, link := named(t, m, "Chain"), named(t, m, "Link")
	assert.True(t, chain.Fields[0].Indirect)
	assert.False(t, link.Fields[0].Indirect)

	// Schemas that only refer to each other describe no value.
	assert.Equal(t, KindRaw, named(t, m, "A").Def.Kind)
	require.Len(t, m.Warnings, 1)
	assert.Equal(t, "/components/schemas/A", m.Warnings[0].Pointer)
}

func TestDescriptionsBecomeDocumentation(t *testing.T) {
	m := modelOf(t, header+`exports:
  - name: readFile
    summary: Reads a file.
    description: Reads the whole file.
    deprecated: true
    params:
      - name: encoding
        summary: The file's encoding.
        deprecated: true
        schema: {type: string}
    result:
      name: content
      schema: {title: Content, description: The file's content., type: string}
`)
	method := m.Exports[0]
	assert.Equal(t, Doc{Summary: "Reads a file.", Description: "Reads the whole file.", Deprecated: true}, method.Doc)
	assert.Equal(t, Doc{Summary: "The file's encoding.", Deprecated: true}, method.Params[0].Doc)
	assert.False(t, method.Params[0].Required)
	assert.Equal(t, doupopenrpc.Either, method.ParamStructure)
}

func TestErrors(t *testing.T) {
	m := modelOf(t, header+`exports:
  - name: discoverDeps
    params: []
    result: {name: deps, schema: {}}
    errors:
      - $ref: "#/components/errors/InvalidWorkspace"
      - {code: 2000, message: Too many.}
components:
  errors:
    InvalidConfig: {code: 1000, message: Invalid config.}
    InvalidWorkspace: {code: 1001, message: Invalid workspace., data: {path: x}}
`)
	require.Len(t, m.Errors, 3)
	assert.Equal(t, "InvalidConfig", goName(m.Errors[0].Words))
	assert.Equal(t, "DiscoverDeps2000", goName(m.Errors[2].Words))
	assert.Equal(t, []*ErrorDecl{m.Errors[1], m.Errors[2]}, m.Exports[0].Errors)
	assert.JSONEq(t, `{"path":"x"}`, string(m.Errors[1].Data))
}

func TestDiscoverIsAnsweredByTheRuntime(t *testing.T) {
	doc, err := doupopenrpc.Load("../../doup_openrpc/examples/plugin.openrpc.yaml")
	require.NoError(t, err)
	m := buildModel(doc, goTarget{}.validField)
	assert.True(t, m.Discover)
	require.Len(t, m.Exports, 1, "rpc.discover isn't one of the exports a component implements")
	assert.Equal(t, "discoverDeps", m.Exports[0].Name)
	assert.Empty(t, m.Warnings)
	assert.JSONEq(t, string(doc.JSON()), string(m.Document))
}

func TestTheDocumentMustDeclareAProtocol(t *testing.T) {
	doc := loadDoc(
		t,
		strings.Replace(header, "protocol: {transport: stdio, framing: content-length, serialization: json}\n",
			"", 1)+"exports: []\n",
	)
	err := checkProtocol(doc, "go", goTarget{})
	var noProtocol *NoProtocolError
	require.ErrorAs(t, err, &noProtocol)
	assert.Contains(t, err.Error(), "must declare a protocol")
}

func TestProtocolsATargetSupports(t *testing.T) {
	assert.NoError(t, checkProtocol(loadDoc(t, header+"exports: []\n"), "go", goTarget{}))

	doc := loadDoc(t, `openrpc: "2.0.0-rc1"
info: {title: Fixture, version: 1.0.0}
protocol: {transport: http, serialization: json}
servers: [{url: "https://example.com/rpc"}]
exports: []
`)
	err := checkProtocol(doc, "go", goTarget{})
	var unsupported *UnsupportedProtocolError
	require.ErrorAs(t, err, &unsupported)
	assert.Equal(t, "the go target doesn't support transport: http", err.Error())
}
