package src

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// checkDoc mirrors the shapes of doup's plugin interfaces: results & params given by `$ref` to schema components, a
// nullable result, nullable members, a null-only result & a notification with an enum param.
const checkDoc = `openrpc: "2.0.0-rc1"
info: {title: Fixture, version: 1.0.0}
imports:
  - name: host.log
    paramStructure: by-name
    params:
      - name: level
        required: true
        schema: {enum: [debug, info, warn, error]}
      - name: message
        required: true
        schema: {type: string}
      - name: attributes
        schema: {type: object}
exports:
  - name: discoverDeps
    paramStructure: by-name
    params: []
    result:
      name: dependencies
      schema:
        type: array
        items: {$ref: "#/components/schemas/Dependency"}
  - name: lookupVersions
    paramStructure: by-name
    params:
      - name: dependency
        required: true
        schema: {$ref: "#/components/schemas/Dependency"}
    result:
      name: versions
      schema:
        oneOf:
          - $ref: "#/components/schemas/Versions"
          - type: "null"
  - name: applyUpdates
    paramStructure: by-position
    params:
      - name: dependency
        required: true
        schema: {$ref: "#/components/schemas/Dependency"}
      - name: to
        required: true
        schema: {type: string}
    result:
      name: nothing
      schema: {type: "null"}
  - name: count
    params: []
    result:
      name: count
      schema: {type: integer, minimum: 0}
components:
  schemas:
    Dependency:
      type: object
      required: [name, registry, occurrences, currentVersion]
      additionalProperties: false
      properties:
        name: {type: string}
        registry: {type: [string, "null"]}
        occurrences: {type: array, items: {type: string}}
        currentVersion: {type: string}
    Versions:
      type: object
      required: [latest, next]
      properties:
        latest: {type: string}
        next: {type: [string, "null"]}
`

func method(t *testing.T, doc *Document, name string) *Method {
	t.Helper()
	for _, m := range append(doc.Exports(), doc.Imports()...) {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("no method %q", name)
	return nil
}

// decode decodes JSON as a caller would, with numbers as json.Number or float64.
func decode(t *testing.T, data string, useNumber bool) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(data))
	if useNumber {
		dec.UseNumber()
	}
	var v any
	require.NoError(t, dec.Decode(&v))
	return v
}

func TestCheckResult(t *testing.T) {
	doc := load(t, checkDoc)
	discoverDeps := method(t, doc, "discoverDeps")
	lookupVersions := method(t, doc, "lookupVersions")
	applyUpdates := method(t, doc, "applyUpdates")
	count := method(t, doc, "count")

	t.Run("Valid result", func(t *testing.T) {
		value := decode(t, `[{ "name": "serde", "registry": null, "occurrences": [], "currentVersion": "1.0.0" }]`, true)
		assert.Empty(t, discoverDeps.CheckResult(value))
	})

	t.Run("Missing required member", func(t *testing.T) {
		value := decode(t, `{ "latest": "2.0.0" }`, true)
		assert.Equal(t, []Problem{{Pointer: "", Message: `"next" is required`}}, lookupVersions.CheckResult(value))
	})

	t.Run("A $ref into components is followed", func(t *testing.T) {
		value := decode(t, `[{ "name": "serde", "registry": 1, "occurrences": [], "currentVersion": "1.0.0", "x": 1 }]`,
			true)
		problems := discoverDeps.CheckResult(value)
		require.Len(t, problems, 2)
		assert.Equal(t, "/0/registry", problems[0].Pointer)
		assert.Equal(t, "/0/x", problems[1].Pointer)
		assert.Equal(t, `"x" is not allowed here`, problems[1].Message)
	})

	t.Run("A nullable member accepts null & its type", func(t *testing.T) {
		assert.Empty(t, lookupVersions.CheckResult(map[string]any{"latest": "2.0.0", "next": nil}))
		assert.Empty(t, lookupVersions.CheckResult(map[string]any{"latest": "2.0.0", "next": "1.1.0"}))
		problems := lookupVersions.CheckResult(map[string]any{"latest": "2.0.0", "next": true})
		require.Len(t, problems, 1)
		assert.Equal(t, "/next", problems[0].Pointer)
	})

	t.Run("A nullable result accepts null", func(t *testing.T) {
		assert.Empty(t, lookupVersions.CheckResult(nil))
	})

	t.Run("A null-only result accepts only null", func(t *testing.T) {
		assert.Empty(t, applyUpdates.CheckResult(nil))
		for _, value := range []any{false, "", float64(0), map[string]any{}, []any{}} {
			problems := applyUpdates.CheckResult(value)
			require.Len(t, problems, 1, "%#v", value)
			assert.Empty(t, problems[0].Pointer)
		}
	})

	t.Run("Numbers may be json.Number, float64 or Go ints", func(t *testing.T) {
		for _, useNumber := range []bool{true, false} {
			assert.Empty(t, count.CheckResult(decode(t, `3`, useNumber)))
			assert.Len(t, count.CheckResult(decode(t, `3.5`, useNumber)), 1)
			assert.Len(t, count.CheckResult(decode(t, `-1`, useNumber)), 1)
		}
		assert.Empty(t, count.CheckResult(3))
	})

	t.Run("A raw JSON value is decoded", func(t *testing.T) {
		assert.Empty(t, count.CheckResult(json.RawMessage(`3`)))
		assert.Len(t, count.CheckResult(json.RawMessage(`"3"`)), 1)
		assert.Len(t, count.CheckResult(json.RawMessage(`{`)), 1)
	})

	t.Run("A value that isn't JSON fails", func(t *testing.T) {
		assert.Len(t, count.CheckResult(struct{}{}), 1)
	})

	t.Run("A notification has no result", func(t *testing.T) {
		problems := method(t, doc, "host.log").CheckResult(nil)
		require.Len(t, problems, 1)
		assert.Contains(t, problems[0].Message, "notification")
	})
}

func TestCheckParam(t *testing.T) {
	doc := load(t, checkDoc)
	hostLog := method(t, doc, "host.log")

	assert.Empty(t, hostLog.CheckParam("level", "info"))
	problems := hostLog.CheckParam("level", "fatal")
	require.Len(t, problems, 1)
	assert.Empty(t, problems[0].Pointer)

	problems = method(t, doc, "lookupVersions").CheckParam("dependency", map[string]any{"name": "serde"})
	assert.ElementsMatch(t, []Problem{
		{Message: `"registry" is required`},
		{Message: `"occurrences" is required`},
		{Message: `"currentVersion" is required`},
	}, problems)

	problems = hostLog.CheckParam("severity", "info")
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0].Message, `no param "severity"`)
}

func TestCheckParams(t *testing.T) {
	doc := load(t, checkDoc)
	hostLog := method(t, doc, "host.log")

	t.Run("Value outside an enum", func(t *testing.T) {
		problems := hostLog.CheckParams(decode(t, `{ "level": "fatal", "message": "x" }`, true))
		require.Len(t, problems, 1)
		assert.Equal(t, "/level", problems[0].Pointer)
		assert.Contains(t, problems[0].Message, "debug")
	})

	t.Run("Valid params, with _meta", func(t *testing.T) {
		assert.Empty(t, hostLog.CheckParams(json.RawMessage(
			`{ "level": "info", "message": "x", "_meta": { "traceparent": "00-x-y-01" } }`)))
	})

	t.Run("Missing & unknown params", func(t *testing.T) {
		assert.ElementsMatch(t, []Problem{
			{Message: `the param "message" is required`},
			{Pointer: "/severity", Message: `the method "host.log" has no param "severity"`},
		}, hostLog.CheckParams(map[string]any{"level": "info", "severity": "x"}))
		assert.Len(t, hostLog.CheckParams(nil), 2)
	})

	t.Run("Params passed the wrong way", func(t *testing.T) {
		assert.Len(t, hostLog.CheckParams([]any{"info", "x"}), 1)
		assert.Len(t, method(t, doc, "applyUpdates").CheckParams(map[string]any{}), 1)
	})

	t.Run("Params by position", func(t *testing.T) {
		applyUpdates := method(t, doc, "applyUpdates")
		dep := map[string]any{"name": "serde", "registry": nil, "occurrences": []any{}, "currentVersion": "1.0.0"}
		assert.Empty(t, applyUpdates.CheckParams([]any{dep, "2.0.0"}))
		assert.Equal(t, []Problem{{Pointer: "/1", Message: "got number, want string"}},
			applyUpdates.CheckParams([]any{dep, 2.0}))
		assert.Equal(t, []Problem{{Message: `the param "to" is required`}}, applyUpdates.CheckParams([]any{dep}))
		assert.Len(t, applyUpdates.CheckParams([]any{dep, "2.0.0", "extra"}), 1)
	})
}

func TestCheckIsSafeForConcurrentUse(t *testing.T) {
	doc := load(t, checkDoc)
	discoverDeps := method(t, doc, "discoverDeps")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { assert.Empty(t, discoverDeps.CheckResult([]any{})) })
	}
	wg.Wait()
}
