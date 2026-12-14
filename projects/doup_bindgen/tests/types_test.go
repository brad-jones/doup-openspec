package tests

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"

	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/plugin"
	"github.com/brad-jones/doup-openspec/projects/doup_bindgen/tests/gen/types"
	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupopenrpc "github.com/brad-jones/doup-openspec/projects/doup_openrpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// typesComponent echoes the types document's values back.
type typesComponent struct{}

func (typesComponent) Ping(_ context.Context, p types.ExportPingParams) (types.ExportPingResult, error) {
	return types.ExportPingResult{Echo: doupjsonrpc.Ptr(strings.Repeat("ping ", int(p.Count)))}, nil
}

func (typesComponent) Everything(_ context.Context, p types.EverythingParams) (types.Everything, error) {
	return p.Value, nil
}

type typesPeer struct{}

func (typesPeer) Ping(context.Context, types.ImportPingParams) (types.ImportPingResult, error) {
	return types.ImportPingResult{}, nil
}

// typesPair connects the types document's two sides over a pipe.
func typesPair(t *testing.T) (*types.ExportsClient, *doupjsonrpc.Conn, *doupjsonrpc.Conn) {
	t.Helper()
	a, b := net.Pipe()
	component := types.NewComponent(a, func(types.Imports) types.Exports { return typesComponent{} })
	var exports *types.ExportsClient
	peer := types.NewPeer(b, func(c *types.ExportsClient) types.Imports {
		exports = c
		return typesPeer{}
	})
	t.Cleanup(func() { _ = component.Close(); _ = peer.Close() })
	return exports, component, peer
}

// roundTrip decodes data into a value of type T, & encodes it back.
func roundTrip[T any](t *testing.T, data string) (T, string) {
	t.Helper()
	var v T
	require.NoError(t, json.Unmarshal([]byte(data), &v))
	out, err := json.Marshal(v)
	require.NoError(t, err)
	return v, string(out)
}

// everything is a value of the Everything schema with every member set.
const everything = `{
  "str": "not matching ^v",
  "int": 42,
  "num": 1.5,
  "bool": true,
  "strings": ["a", "b"],
  "anything": [1, "two", {"three": 3}],
  "attributes": {"path": "Cargo.toml", "depth": 2},
  "counts": {"a": 1, "b": 2},
  "requiredNullable": "x",
  "optionalNullable": "y",
  "anyOfNullable": 7,
  "oneOfNullableRecord": {"manifestPath": "Cargo.toml", "lockPath": "Cargo.lock"},
  "nullableList": ["n"],
  "optionalString": "",
  "optionalRecord": {"manifestPath": "go.mod"},
  "level": "warn",
  "priority": 2,
  "kind": "dependency",
  "wrapped": "w",
  "any": {"nested": [true, null]},
  "alsoAny": "anything",
  "source": {"url": "https://example.com"},
  "occurrences": [{"path": "a"}, {"path": "b"}],
  "node": {"name": "root", "children": [
    {"name": "a", "children": [{"name": "a1", "children": []}]},
    {"name": "b", "children": []}
  ]},
  "union": 12,
  "legacy": "old"
}`

func TestValuesSurviveARoundTrip(t *testing.T) {
	v, out := roundTrip[types.Everything](t, everything)
	assert.JSONEq(t, everything, out)

	// Every row of the mapping decodes into its native type.
	assert.Equal(t, int64(42), v.Int)
	assert.Equal(t, types.LevelWarn, v.Level)
	assert.Equal(t, types.EverythingKindDependency, *v.Kind)
	assert.Equal(t, map[string]int64{"a": 1, "b": 2}, v.Counts)
	assert.Equal(t, "Cargo.lock", *v.OneOfNullableRecord.LockPath)
	assert.Equal(t, "a1", v.Node.Children[0].Children[0].Name, "a nested tree decodes intact")
	assert.Equal(t, json.RawMessage(`12`), v.Union, "a schema outside the subset is raw JSON")
	assert.Equal(t, "not matching ^v", v.Str, "validation keywords aren't checked")
	assert.Equal(t, "", *v.OptionalString, "an empty string is a value")
}

func TestValuesSurviveTheWire(t *testing.T) {
	exports, _, _ := typesPair(t)
	var value types.Everything
	require.NoError(t, json.Unmarshal([]byte(everything), &value))
	echoed, err := exports.Everything(context.Background(), types.EverythingParams{Value: value})
	require.NoError(t, err)
	out, err := json.Marshal(echoed)
	require.NoError(t, err)
	assert.JSONEq(t, everything, string(out))

	pong, err := exports.Ping(context.Background(), types.ExportPingParams{Count: 2})
	require.NoError(t, err)
	assert.Equal(t, "ping ping ", *pong.Echo)
}

func TestOptionalMembers(t *testing.T) {
	t.Run("left out", func(t *testing.T) {
		out, err := json.Marshal(plugin.Occurrence{ManifestPath: "Cargo.toml", CurrentVersion: "1.0.0"})
		require.NoError(t, err)
		assert.JSONEq(t, `{"manifestPath":"Cargo.toml","currentVersion":"1.0.0"}`, string(out))
	})
	t.Run("decoded as no value", func(t *testing.T) {
		v, _ := roundTrip[plugin.Occurrence](t, `{"manifestPath":"Cargo.toml","currentVersion":"1.0.0"}`)
		assert.Nil(t, v.LockPath, "distinguishable from an empty string")
	})
}

func TestNullableMembers(t *testing.T) {
	t.Run("required", func(t *testing.T) {
		out, err := json.Marshal(types.Everything{})
		require.NoError(t, err)
		assert.Contains(t, string(out), `"requiredNullable":null`)
	})
	t.Run("optional", func(t *testing.T) {
		v, out := roundTrip[plugin.Dependency](t, `{"name":"serde","registry":null,"currentVersion":"1","occurrences":[]}`)
		assert.Nil(t, v.Registry)
		assert.NotContains(t, out, "registry")
	})
}

// The example result of discoverDeps, in the standard's plugin example, survives a round trip, apart from its optional
// `registry: null`, which is left out.
func TestDiscoverDepsExampleRoundTrip(t *testing.T) {
	doc, err := doupopenrpc.Load("../../doup_openrpc/examples/plugin.openrpc.yaml")
	require.NoError(t, err)
	var value struct {
		Exports []struct {
			Name     string
			Examples []struct {
				Result struct {
					Value json.RawMessage
				}
			}
		}
	}
	require.NoError(t, json.Unmarshal(doc.JSON(), &value))
	require.Equal(t, "discoverDeps", value.Exports[0].Name)
	example := string(value.Exports[0].Examples[0].Result.Value)
	require.Contains(t, example, `"registry":null`)

	_, out := roundTrip[plugin.Dependencies](t, example)
	assert.JSONEq(t, strings.Replace(example, `"registry":null,`, "", 1), out)
}
