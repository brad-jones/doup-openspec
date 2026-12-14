package tests

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"reflect"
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
type typesComponent struct {
	peer types.Imports
}

// Clear flushes the peer, & fails when asked to.
func (c typesComponent) Clear(ctx context.Context, p types.ClearParams) error {
	if err := c.peer.Flush(ctx); err != nil {
		return err
	}
	if p.Fail != nil && *p.Fail {
		return errors.New("clear failed")
	}
	return nil
}

func (typesComponent) Ping(_ context.Context, p types.ExportPingParams) (types.ExportPingResult, error) {
	return types.ExportPingResult{Echo: doupjsonrpc.Ptr(strings.Repeat("ping ", int(p.Count)))}, nil
}

func (typesComponent) Everything(_ context.Context, p types.EverythingParams) (types.Everything, error) {
	return p.Value, nil
}

func (typesComponent) Secret(_ context.Context, p types.SecretParams) (types.Secret, error) {
	return p.Secret, nil
}

type typesPeer struct{}

func (typesPeer) Ping(context.Context, types.ImportPingParams) (types.ImportPingResult, error) {
	return types.ImportPingResult{}, nil
}

func (typesPeer) Flush(context.Context) error { return nil }

// typesPair connects the types document's two sides over a pipe.
func typesPair(t *testing.T) (*types.ExportsClient, *doupjsonrpc.Conn, *doupjsonrpc.Conn) {
	t.Helper()
	a, b := net.Pipe()
	component := types.NewComponent(a, func(peer types.Imports) types.Exports { return typesComponent{peer: peer} })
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
  "legacy": "old",
  "secret": {"kind": "value", "value": "v"},
  "secrets": [
    {"kind": "oidc", "credential": {"provider": "azure", "tenantId": "t", "clientId": "c"}},
    {"kind": "oidc", "credential": {"provider": "aws", "roleArn": "r", "region": "us-east-1"}},
    {"kind": "oidc", "credential": {"provider": "gcp", "audience": "a"}},
    {"kind": "value", "value": "w"}
  ],
  "valueSecret": {"kind": "value", "value": "alone"},
  "credential": {"kind": "value", "value": "c"},
  "untagged": {"a": "x"},
  "nothing": null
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
	assert.Equal(t, "v", v.Secret.Value.Value)
	assert.Equal(t, "r", v.Secrets[1].Oidc.Credential.Aws.RoleArn, "a tagged union in an array")
	assert.Equal(t, "c", v.Credential.Value.Value, "a nullable tagged union")
	assert.JSONEq(t, `{"a":"x"}`, string(v.Untagged), "a union without a tag is raw JSON")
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

// unionFields are the names & types of a union's fields.
func unionFields[T any]() map[string]string {
	typ := reflect.TypeFor[T]()
	out := map[string]string{}
	for i := range typ.NumField() {
		out[typ.Field(i).Name] = typ.Field(i).Type.String()
	}
	return out
}

// Scenario: OIDC credential
// Scenario: Variants by reference
func TestTaggedUnionsHaveOneFieldPerVariant(t *testing.T) {
	assert.Equal(t, map[string]string{
		"Azure": "*types.OIDCCredentialAzure",
		"Aws":   "*types.OIDCCredentialAws",
		"Gcp":   "*types.OIDCCredentialGcp",
	}, unionFields[types.OIDCCredential](), "inline variants are named after the union & their tag value")
	assert.Equal(t, map[string]string{
		"Value": "*types.ValueSecret",
		"Oidc":  "*types.OIDCSecret",
	}, unionFields[types.Secret](), "variants by reference are their components")
	assert.Equal(t, map[string]string{"Value": "string"}, unionFields[types.ValueSecret](), "a variant has no tag field")
	assert.Equal(t, map[string]string{"TenantID": "string", "ClientID": "string"},
		unionFields[types.OIDCCredentialAzure]())
}

// Scenario: Encoding a variant
func TestTaggedUnionEncodesTheTagFirst(t *testing.T) {
	out, err := json.Marshal(types.OIDCCredential{Azure: &types.OIDCCredentialAzure{TenantID: "t", ClientID: "c"}})
	require.NoError(t, err)
	assert.Equal(t, `{"provider":"azure","tenantId":"t","clientId":"c"}`, string(out))

	out, err = json.Marshal(types.ValueSecret{Value: "v"})
	require.NoError(t, err)
	assert.Equal(t, `{"kind":"value","value":"v"}`, string(out), "a variant used on its own still encodes its tag")
}

// Scenario: Unknown tag
func TestTaggedUnionDecodingNeedsAKnownTag(t *testing.T) {
	for data, want := range map[string]string{
		`{"provider":"okta"}`:  `OIDCCredential: unknown "provider": "okta"`,
		`{"tenantId":"t"}`:     `OIDCCredential: missing "provider"`,
		`{"provider":7}`:       "cannot unmarshal number",
		`"azure"`:              "cannot unmarshal string",
		`{"provider":"azure"}`: "", // the variant's own members aren't checked, as validation keywords aren't
	} {
		var v types.OIDCCredential
		err := json.Unmarshal([]byte(data), &v)
		if want == "" {
			assert.NoError(t, err, data)
			continue
		}
		assert.ErrorContains(t, err, want, data)
	}

	var secret types.ValueSecret
	assert.ErrorContains(
		t,
		json.Unmarshal([]byte(`{"kind":"oidc"}`), &secret),
		`ValueSecret: "kind" is "oidc", not "value"`,
	)
	assert.ErrorContains(t, json.Unmarshal([]byte(`{"value":"v"}`), &secret), `ValueSecret: missing "kind"`)
}

// Scenario: Two variants
func TestTaggedUnionHoldsExactlyOneVariant(t *testing.T) {
	_, err := json.Marshal(types.OIDCCredential{
		Azure: &types.OIDCCredentialAzure{TenantID: "t", ClientID: "c"},
		Aws:   &types.OIDCCredentialAws{RoleArn: "r"},
	})
	assert.ErrorContains(t, err, "OIDCCredential must hold exactly one variant, it holds 2")

	_, err = json.Marshal(types.Secret{})
	assert.ErrorContains(t, err, "Secret must hold exactly one variant, it holds 0")
}

// Scenario: Null credential
func TestNullableTaggedUnion(t *testing.T) {
	var v types.Everything
	require.NoError(t, json.Unmarshal([]byte(`{"credential":null}`), &v))
	assert.Nil(t, v.Credential)

	v, out := roundTrip[types.Everything](
		t,
		`{"credential":{"kind":"oidc","credential":{"provider":"gcp","audience":"a"}}}`,
	)
	assert.Equal(t, "a", v.Credential.Oidc.Credential.Gcp.Audience)
	assert.Contains(t, out, `"credential":{"kind":"oidc","credential":{"provider":"gcp","audience":"a"}}`)
}

func TestTaggedUnionsSurviveTheWire(t *testing.T) {
	exports, _, _ := typesPair(t)
	for _, secret := range []types.Secret{
		{Value: &types.ValueSecret{Value: "v"}},
		{Oidc: &types.OIDCSecret{Credential: types.OIDCCredential{Aws: &types.OIDCCredentialAws{RoleArn: "r"}}}},
	} {
		echoed, err := exports.Secret(context.Background(), types.SecretParams{Secret: secret})
		require.NoError(t, err)
		assert.Equal(t, secret, echoed)
	}

	_, err := exports.Secret(context.Background(), types.SecretParams{})
	assert.ErrorContains(t, err, "Secret must hold exactly one variant", "an invalid union is refused before it is sent")
}

// Scenario: Closing a session
// Scenario: Failing to close a session
func TestRequestsWithANullResultReturnOnlyAnError(t *testing.T) {
	exports, _, _ := typesPair(t)
	// Only an error is returned, so the call's single value is assignable to one.
	err := exports.Clear(context.Background(), types.ClearParams{})
	require.NoError(t, err, "the component calls the peer's flush too")
	err = exports.Clear(context.Background(), types.ClearParams{Fail: doupjsonrpc.Ptr(true)})
	assert.ErrorContains(t, err, "clear failed")
}

// Scenario: Closing a session
func TestANullResultIsNullOnTheWire(t *testing.T) {
	r := rawPeer(t, func(s io.ReadWriteCloser) *doupjsonrpc.Conn {
		return types.NewComponent(s, func(peer types.Imports) types.Exports { return typesComponent{peer: peer} })
	})
	r.send(`{"jsonrpc":"2.0","id":1,"method":"clear","params":{}}`)

	// The component's call of flush accepts the peer's null result.
	flush := r.read()
	assert.Equal(t, "flush", flush["method"])
	id, err := json.Marshal(flush["id"])
	require.NoError(t, err)
	r.send(`{"jsonrpc":"2.0","id":` + string(id) + `,"result":null}`)

	answer := r.read()
	assert.Contains(t, answer, "result")
	assert.Nil(t, answer["result"])
	assert.NotContains(t, answer, "error")
}

// Scenario: Null property
// Scenario: Not null
func TestNullValues(t *testing.T) {
	t.Run("encoded as null", func(t *testing.T) {
		out, err := json.Marshal(types.Everything{MaybeNothing: &types.Null{}})
		require.NoError(t, err)
		assert.Contains(t, string(out), `"nothing":null`)
		assert.Contains(t, string(out), `"maybeNothing":null`)
	})
	t.Run("optional", func(t *testing.T) {
		// Like any optional, nullable member, both a missing member & null are no value, which is left out.
		for _, data := range []string{`{"nothing":null}`, `{"nothing":null,"maybeNothing":null}`} {
			v, out := roundTrip[types.Everything](t, data)
			assert.Nil(t, v.MaybeNothing, data)
			assert.NotContains(t, out, "maybeNothing", data)
		}
	})
	t.Run("only decoded from null", func(t *testing.T) {
		for _, data := range []string{`{"nothing":1}`, `{"nothing":"null"}`, `{"nothing":{}}`, `{"maybeNothing":[]}`} {
			var v types.Everything
			assert.ErrorContains(t, json.Unmarshal([]byte(data), &v), "is not null", data)
		}
	})
}
