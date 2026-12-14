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
	case KindUnion:
		s = "union"
	case KindNull:
		s = "null"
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

// Scenario: Nullable through anyOf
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
		`{type: "null"}`:                               "null",
		`{const: null}`:                                "null",
		`{enum: [null]}`:                               "null",
		`{type: [string, "null"], enum: [null]}`:       "null",
		`{anyOf: [{const: null}, {type: "null"}]}`:     "null",
		`{type: array, items: {type: "null"}}`:         "list<null>",
	} {
		got, _ := propertyType(t, schema)
		assert.Equal(t, want, got, schema)
	}
}

// Scenario: Only null
func TestNullOnlySchemas(t *testing.T) {
	m := modelOf(t, header+`exports:
  - name: close
    params: []
    result: {name: done, schema: {type: "null"}}
  - name: clear
    params: []
    result: {name: done, schema: {$ref: "#/components/schemas/Nothing"}}
  - name: clearMaybe
    params: []
    result: {name: done, schema: {$ref: "#/components/schemas/MaybeNothing"}}
components:
  schemas:
    Nothing: {const: null}
    MaybeNothing: {oneOf: [{$ref: "#/components/schemas/Nothing"}, {type: "null"}]}
`)
	assert.Empty(t, m.Warnings)
	assert.True(t, IsNull(m.Exports[0].Result))
	assert.True(t, IsNull(m.Exports[1].Result), "a component that only allows null")
	assert.False(t, IsNull(m.Exports[2].Result), "a nullable reference is a pointer to its type, not null itself")
	assert.Equal(t, "null", describe(named(t, m, "Nothing").Def))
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

// Scenario: Conditional schema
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
		`{type: "null", enum: [a, null]}`:                               "allows no value",
		`{type: object, properties: {a: {}}, additionalProperties: {}}`: "`additionalProperties`",
		`{enum: [a, 1]}`: "`enum` mixing",
		`false`:          "`false`",
		`{$ref: "#/components/schemas/Thing", type: object}`:     "`$ref` beside",
		`{$ref: "https://json-schema.org/draft/2020-12/schema"}`: "doesn't refer to a schema in the document",
		`{type: object, properties: {"a\"b": {type: string}}}`:   "can't be used as a field's name",
	} {
		got, m := propertyType(t, schema)
		assert.Equal(t, "raw", got, schema)
		require.Len(t, m.Warnings, 1, schema)
		assert.Equal(t, "/components/schemas/Thing/properties/value", m.Warnings[0].Pointer, schema)
		assert.Contains(t, m.Warnings[0].Message, reason, schema)
	}
}

// variants describes a union's variants, eg: `azure=OIDCCredentialAzure`.
func variants(n *Named) []string {
	var out []string
	for _, v := range n.Union.Variants {
		out = append(out, v.Value+"="+describe(v.Type))
	}
	return out
}

const unionsFixture = header + `exports:
  - name: open
    params:
      - {name: secret, required: true, schema: {$ref: "#/components/schemas/Secret"}}
    result: {name: secrets, schema: {type: array, items: {$ref: "#/components/schemas/Secret"}}}
components:
  schemas:
    Secret:
      oneOf:
        - $ref: "#/components/schemas/ValueSecret"
        - $ref: "#/components/schemas/OIDCSecret"
    ValueSecret:
      type: object
      required: [kind, value]
      properties:
        kind: {const: value}
        value: {type: string}
    OIDCSecret:
      type: object
      required: [kind, credential]
      properties:
        kind: {type: string, const: oidc}
        credential: {$ref: "#/components/schemas/OIDCCredential"}
    OIDCCredential:
      anyOf:
        - type: object
          required: [provider, tenantId]
          properties:
            provider: {const: azure}
            tenantId: {type: string}
        - type: object
          required: [audience, provider]
          properties:
            audience: {type: string}
            provider: {enum: [gcp]}
        - $ref: "#/components/schemas/AwsCredential"
    AwsCredential:
      type: object
      required: [provider]
      properties:
        provider: {$ref: "#/components/schemas/Aws"}
    Aws: {const: aws}
    Holder:
      type: object
      required: [source]
      properties:
        source:
          oneOf:
            - {type: object, required: [from], properties: {from: {const: env}, name: {type: string}}}
            - {type: object, required: [from], properties: {from: {const: file}, path: {type: string}}}
            - {type: "null"}
    NullableSecret:
      oneOf:
        - {type: "null"}
        - $ref: "#/components/schemas/ValueSecret"
        - $ref: "#/components/schemas/OIDCSecret"
`

// Scenario: Inline variant
func TestTaggedUnions(t *testing.T) {
	m := modelOf(t, unionsFixture)
	assert.Empty(t, m.Warnings)

	secret := named(t, m, "Secret")
	assert.Equal(t, KindUnion, secret.Def.Kind)
	assert.Equal(t, "kind", secret.Union.Tag)
	assert.Equal(t, []string{"value=ValueSecret", "oidc=OIDCSecret"}, variants(secret), "variants by reference")
	assert.Equal(t, "Secret", describe(m.Exports[0].Params[0].Type), "a union referenced from a param")
	assert.Equal(t, "list<Secret>", describe(m.Exports[0].Result))

	credential := named(t, m, "OIDCCredential")
	assert.Equal(t, "provider", credential.Union.Tag, "anyOf works as oneOf does")
	assert.Equal(t, []string{
		"azure=OIDCCredentialAzure", "gcp=OIDCCredentialGcp", "aws=AwsCredential",
	}, variants(credential), "inline variants are named after the union & their tag value")
	assert.Equal(t, "OIDCCredential", fields(named(t, m, "OIDCSecret"))["credential"], "a union inside a record")

	// The tag is implied by each variant's record, rather than one of its fields.
	for name, tag := range map[string]ImpliedTag{
		"ValueSecret":         {"kind", "value"},
		"OIDCSecret":          {"kind", "oidc"},
		"OIDCCredentialAzure": {"provider", "azure"},
		"OIDCCredentialGcp":   {"provider", "gcp"},
		"AwsCredential":       {"provider", "aws"},
	} {
		n := named(t, m, name)
		require.NotNil(t, n.ImpliedTag, name)
		assert.Equal(t, tag, *n.ImpliedTag, name)
		assert.NotContains(t, fields(n), tag.Name, name)
	}
	assert.Equal(t, map[string]string{"tenantId": "string"}, fields(named(t, m, "OIDCCredentialAzure")))
	for _, n := range m.Named {
		assert.NotContains(t, []string{"ValueSecretKind", "OIDCCredentialAzureProvider"}, goName(n.Words),
			"the tags' inline enums are dropped with their fields")
	}
	assert.Equal(t, KindEnum, named(t, m, "Aws").Def.Kind, "a component stays, even when only a tag used it")
}

// Scenario: Inline union property
func TestTaggedUnionsAreNamedLikeInlineObjects(t *testing.T) {
	m := modelOf(t, unionsFixture)
	source := named(t, m, "Holder").Fields[0]
	assert.Equal(t, "HolderSource?", describe(source.Type), "an inline union is named after where it is used")
	assert.Equal(t, []string{"env=HolderSourceEnv", "file=HolderSourceFile"}, variants(source.Type.Named))
}

func TestNullableTaggedUnions(t *testing.T) {
	m := modelOf(t, unionsFixture)
	n := named(t, m, "NullableSecret")
	assert.Equal(t, KindUnion, n.Def.Kind)
	assert.True(t, n.Nullable, "a nullable component makes every use of it nullable")
	assert.Equal(t, []string{"value=ValueSecret", "oidc=OIDCSecret"}, variants(n))

	got, _ := propertyType(t, `{oneOf: [{$ref: "#/components/schemas/Secret"}, {type: "null"}]}
    Secret:
      oneOf:
        - {type: object, required: [k], properties: {k: {const: a}}}
        - {type: object, required: [k], properties: {k: {const: b}}}`)
	assert.Equal(t, "Secret?", got, "a union made nullable is nullable like any other type")
}

func TestTheFirstQualifyingPropertyIsTheTag(t *testing.T) {
	_, m := propertyType(t, `{oneOf: [
          {type: object, required: [name, type, kind], properties: {
            name: {const: same}, type: {const: a}, kind: {const: x}}},
          {type: object, required: [kind, type, name], properties: {
            kind: {const: y}, type: {const: b}, name: {const: same}}}]}`)
	n := named(t, m, "ThingValue")
	assert.Equal(t, "type", n.Union.Tag, "`name` isn't distinct, & `type` is before `kind` in the first member")
	assert.Equal(t, []string{"a=ThingValueA", "b=ThingValueB"}, variants(n))
}

// Scenario: Union without a tag
func TestUntaggedUnionsAreRawJSON(t *testing.T) {
	const a = `{type: object, required: [k], properties: {k: {const: a}}}`
	for name, schema := range map[string]string{
		"no shared tag": `{oneOf: [{type: object, properties: {a: {type: string}}}, ` +
			`{type: object, properties: {b: {type: string}}}]}`,
		"duplicate tag values":          `{oneOf: [` + a + `, ` + a + `]}`,
		"a member that isn't an object": `{oneOf: [` + a + `, {type: string}]}`,
		"a tag that isn't required":     `{oneOf: [` + a + `, {type: object, properties: {k: {const: b}}}]}`,
		"a tag of several values":       `{oneOf: [` + a + `, {type: object, required: [k], properties: {k: {enum: [b, c]}}}]}`,
		"a tag that isn't a string":     `{oneOf: [` + a + `, {type: object, required: [k], properties: {k: {const: 1}}}]}`,
		"one member":                    `{oneOf: [` + a + `]}`,
		"keywords beside it":            `{type: object, oneOf: [` + a + `, ` + strings.Replace(a, "const: a", "const: b", 1) + `]}`,
	} {
		got, m := propertyType(t, schema)
		assert.Equal(t, "raw", got, name)
		require.Len(t, m.Warnings, 1, name)
		assert.Equal(t, "/components/schemas/Thing/properties/value", m.Warnings[0].Pointer, name)
		assert.Contains(t, m.Warnings[0].Message, "`oneOf` is outside the supported subset", name)
		for _, n := range m.Named {
			assert.NotEqual(t, "ThingValue", goName(n.Words), name)
		}
	}
}

func TestAVariantOfUnionsWithDifferentTags(t *testing.T) {
	m := modelOf(t, header+`exports: []
components:
  schemas:
    ByKind:
      oneOf:
        - $ref: "#/components/schemas/A"
        - {type: object, required: [kind], properties: {kind: {const: b}}}
    ByType:
      oneOf:
        - $ref: "#/components/schemas/A"
        - {type: object, required: [type], properties: {type: {const: c}}}
    A:
      type: object
      required: [kind, type]
      properties:
        kind: {const: a}
        type: {const: a}
`)
	assert.Equal(t, KindUnion, named(t, m, "ByKind").Def.Kind)
	assert.Equal(t, KindRaw, named(t, m, "ByType").Def.Kind)
	require.Len(t, m.Warnings, 1)
	assert.Equal(t, "/components/schemas/ByType", m.Warnings[0].Pointer)
	assert.Contains(t, m.Warnings[0].Message, `variant whose "type" is "a" is also a variant of another union`)
	assert.Equal(t, map[string]string{"type": "AType"}, fields(named(t, m, "A")))
}

func TestAVariantWithoutARecordType(t *testing.T) {
	m := modelOf(t, header+`exports: []
components:
  schemas:
    U:
      oneOf:
        - $ref: "#/components/schemas/A"
        - {type: object, required: [kind], properties: {kind: {const: b}}}
    A:
      type: object
      required: [kind]
      properties:
        kind: {const: a}
        "a\"b": {type: string}
`)
	assert.Equal(t, KindRaw, named(t, m, "U").Def.Kind)
	require.Len(t, m.Warnings, 2)
	assert.Equal(t, "/components/schemas/A", m.Warnings[0].Pointer)
	assert.Equal(t, "/components/schemas/U", m.Warnings[1].Pointer)
	assert.Contains(t, m.Warnings[1].Message, `variant whose "kind" is "a" has no record type`)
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
