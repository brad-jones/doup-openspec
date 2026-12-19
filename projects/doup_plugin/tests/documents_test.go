package tests

import (
	"encoding/json"
	"testing"

	doupopenrpc "github.com/brad-jones/doup-openspec/projects/doup_openrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// document is the raw JSON of a document, to compare its parts as written.
type document struct {
	Exports    []map[string]any `json:"exports"`
	Imports    []map[string]any `json:"imports"`
	Components struct {
		Schemas map[string]any `json:"schemas"`
		Errors  map[string]any `json:"errors"`
	} `json:"components"`
}

func rawDocument(t *testing.T, documentJSON string) document {
	t.Helper()
	var d document
	require.NoError(t, json.Unmarshal([]byte(documentJSON), &d))
	return d
}

func method(t *testing.T, methods []map[string]any, name string) map[string]any {
	t.Helper()
	for _, m := range methods {
		if m["name"] == name {
			return m
		}
	}
	t.Fatalf("no method %q", name)
	return nil
}

var pluginErrors = []string{
	"InvalidConfig", "InvalidInput", "InvalidWorkspace", "NotFound", "Http", "InvalidResponse", "Io", "Container",
	"Unsupported", "Other",
}

// Every document declares the same plugin errors, & the same `host.version` & `host.log`.
func TestDocumentsAreConsistent(t *testing.T) {
	eco := rawDocument(t, doupplugin.EcosystemDocumentJSON)
	plat := rawDocument(t, doupplugin.PlatformDocumentJSON)
	notes := rawDocument(t, doupplugin.NotesDocumentJSON)

	for _, name := range pluginErrors {
		require.Contains(t, eco.Components.Errors, name)
		assert.Equal(t, eco.Components.Errors[name], plat.Components.Errors[name], "platform error %s", name)
		assert.Equal(t, eco.Components.Errors[name], notes.Components.Errors[name], "notes error %s", name)
	}
	assert.Len(t, plat.Components.Errors, len(pluginErrors), "the platform declares no other errors")
	assert.Len(t, notes.Components.Errors, len(pluginErrors), "notes declare no other errors")
	assert.Equal(t, eco.Components.Schemas["PluginErrorData"], plat.Components.Schemas["PluginErrorData"])
	assert.Equal(t, eco.Components.Schemas["PluginErrorData"], notes.Components.Schemas["PluginErrorData"])

	for _, name := range []string{"host.version", "host.log"} {
		assert.Equal(t, method(t, eco.Imports, name), method(t, plat.Imports, name), "platform import %s", name)
		assert.Equal(t, method(t, eco.Imports, name), method(t, notes.Imports, name), "notes import %s", name)
	}

	// Every export declares every plugin error.
	for _, d := range []document{eco, plat, notes} {
		for _, m := range d.Exports {
			if m["name"] == "rpc.discover" {
				continue
			}
			var refs []string
			for _, e := range m["errors"].([]any) {
				refs = append(refs, e.(map[string]any)["$ref"].(string))
			}
			var want []string
			for _, name := range pluginErrors {
				want = append(want, "#/components/errors/"+name)
			}
			assert.Equal(t, want, refs, "errors of %s", m["name"])
		}
	}
}

// Scenarios: Imports (a notes plugin can't run tools) & Notes role (what the notes document exports & imports).
func TestNotesDocument(t *testing.T) {
	notes := rawDocument(t, doupplugin.NotesDocumentJSON)
	var imports, exports []string
	for _, m := range notes.Imports {
		imports = append(imports, m["name"].(string))
	}
	for _, m := range notes.Exports {
		exports = append(exports, m["name"].(string))
	}
	assert.Equal(t, []string{"host.version", "host.log"}, imports)
	assert.Equal(t, []string{"fetchReleaseNotes", "rpc.discover"}, exports)
}

func loadDocuments(t *testing.T) map[string]*doupopenrpc.Document {
	t.Helper()
	docs := map[string]*doupopenrpc.Document{}
	for _, role := range []string{"ecosystem", "platform", "notes"} {
		doc, err := doupopenrpc.Load("../" + role + ".openrpc.yaml")
		require.NoError(t, err)
		docs[role] = doc
	}
	return docs
}

// Scenario: Params by name.
func TestParamsByName(t *testing.T) {
	for role, doc := range loadDocuments(t) {
		for _, m := range append(doc.Exports(), doc.Imports()...) {
			assert.Equal(t, doupopenrpc.ByName, m.ParamStructure, "%s %s", role, m.Name)
		}
	}
}

// Every example's params & result match the method's schemas.
//
// The rest of the plugin-interface/ecosystem, plugin-interface/platform & plugin-interface/notes scenarios are the
// behaviour each plugin
// implements, tested by the plugins themselves: none ship with this module. The documents' examples illustrate some:
//
//   - discoverDeps: One dependency in two manifests
//   - lookupVersions: Next & latest
//   - fetchReleaseNotes: Notes up to the target; Version without notes
//   - resolveSources: One source
//   - applyUpdates: Update in place
//   - notes fetchReleaseNotes: Some versions found
//
// The others are:
//
//   - ecosystem: Same name, two registries; Malformed manifest; Locked occurrence; Lowest locked version;
//     Latest is next
//   - ecosystem resolveSources: Sources differ by version; No source known; Not implemented
//   - notes: Nothing found; Unusable source; Rate limited
//   - platform: Round trip; Not made by doup; Long body; Created; Updated; Closed with a comment; Comment fails;
//     Already closed; By prefix; Exact branches; Branches found; Two authors; Merged branch; Unrelated histories
func TestExamplesMatchTheirSchemas(t *testing.T) {
	docs := loadDocuments(t)
	for role, documentJSON := range map[string]string{
		"ecosystem": doupplugin.EcosystemDocumentJSON, "platform": doupplugin.PlatformDocumentJSON,
		"notes": doupplugin.NotesDocumentJSON,
	} {
		raw := rawDocument(t, documentJSON)
		doc := docs[role]
		for _, side := range []struct {
			methods []*doupopenrpc.Method
			raw     []map[string]any
		}{{doc.Exports(), raw.Exports}, {doc.Imports(), raw.Imports}} {
			for _, m := range side.methods {
				if m.Name == "rpc.discover" {
					continue
				}
				examples := examplesOf(t, method(t, side.raw, m.Name))
				require.NotEmpty(t, examples, "%s %s has no example", role, m.Name)
				for _, ex := range examples {
					assert.Empty(t, m.CheckParams(ex.params), "%s %s params", role, m.Name)
					if !m.Notification() {
						assert.Empty(t, m.CheckResult(ex.result), "%s %s result", role, m.Name)
					}
				}
			}
		}
	}
}

type example struct {
	name   string
	params map[string]any
	result any
}

func examplesOf(t *testing.T, m map[string]any) []example {
	t.Helper()
	var out []example
	list, _ := m["examples"].([]any)
	for _, e := range list {
		obj := e.(map[string]any)
		ex := example{name: obj["name"].(string), params: map[string]any{}}
		for _, p := range obj["params"].([]any) {
			p := p.(map[string]any)
			ex.params[p["name"].(string)] = p["value"]
		}
		if r, ok := obj["result"].(map[string]any); ok {
			ex.result = r["value"]
		}
		out = append(out, ex)
	}
	return out
}
