package src

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func patched(t *testing.T, original, updated string) string {
	t.Helper()
	out, ok := patchYAML([]byte(original), []byte(updated))
	require.True(t, ok, "patch failed")
	readBack, err := decodeYAML(out)
	require.NoError(t, err)
	want, err := decodeYAML([]byte(updated))
	require.NoError(t, err)
	assert.Equal(t, want, readBack, string(out))
	return string(out)
}

func TestPatchYAMLKeepsCommentsWhileEditingAScalar(t *testing.T) {
	assert.Equal(t, "# A comment.\nname: b # the name\n", patched(t, "# A comment.\nname: a # the name\n", "name: b\n"))
}

func TestPatchYAMLAppendsToASequenceKeepingCommentsAndTheNewKeyOrder(t *testing.T) {
	original := "# The repo's config.\n$schema: ./schema.json\n\nplatform:\n  use: github # the platform\n\n" +
		"ecosystems:\n  # Rust\n  - use: cargo@1\n"
	updated := "$schema: ./schema.json\nplatform:\n  use: github\necosystems:\n- use: cargo@1\n" +
		"- use: npm@2\n  id: npm-app\n  with:\n    a: ${secret:b}\n"
	assert.Equal(t,
		"# The repo's config.\n$schema: ./schema.json\nplatform:\n  use: github # the platform\n"+
			"ecosystems:\n  # Rust\n  - use: cargo@1\n  - use: npm@2\n    id: npm-app\n"+
			"    with:\n      a: ${secret:b}\n",
		patched(t, original, updated),
	)
}

func TestPatchYAMLAppendsToAFlowSequence(t *testing.T) {
	// Flow style is kept, a `:` within a flow scalar is quoted to be safe.
	assert.Equal(t,
		"platform: {use: github}\necosystems: [{use: 'cargo:1'}, {use: 'npm:2'}]\n",
		patched(t,
			"platform: { use: github }\necosystems: [{ use: 'cargo:1' }]\n",
			"platform:\n  use: github\necosystems:\n- use: cargo:1\n- use: npm:2\n",
		),
	)
}

func TestPatchYAMLEditsRemovesAndAddsValues(t *testing.T) {
	out := patched(t,
		"a: 1 # one\nb:\n  c: x # see\n  d: [1, 2]\ne: gone\nl:\n  - 1\n  - 2\n",
		"a: 2\nb:\n  c: y\n  d: [1]\nf: true\nl: [1]\n",
	)
	assert.Contains(t, out, "# one")
	assert.Contains(t, out, "# see")
	assert.NotContains(t, out, "gone")
}

func TestPatchYAMLKeepsQuotingAndQuotesWhatNeedsIt(t *testing.T) {
	assert.Equal(t, "a: 'x' # q\nb: 'true'\n", patched(t, "a: 'y' # q\nb: x\n", "a: x\nb: 'true'\n"))
}

func TestPatchYAMLGivesUpWithoutAMappingOnBothSides(t *testing.T) {
	for _, pair := range [][2]string{{"- a\n", "a: 1\n"}, {"a: 1\n", "- a\n"}, {"a: [\n", "a: 1\n"}} {
		_, ok := patchYAML([]byte(pair[0]), []byte(pair[1]))
		assert.False(t, ok, pair)
	}
}

func TestToYAMLIsBlockStyleInFieldOrder(t *testing.T) {
	config, err := FromJSON[DoupRepoConfigFile]([]byte(`{
		"ecosystems": [{"use": "cargo", "with": {"n": "1", "b": true, "m": "a\nb\n"}}],
		"platform": {"network": false, "use": "github"}
	}`))
	require.NoError(t, err)
	out, err := config.ToYAML()
	require.NoError(t, err)
	assert.Equal(t,
		"platform:\n  use: github\n  network: false\necosystems:\n  - use: cargo\n    with:\n"+
			"      b: true\n      m: |\n        a\n        b\n      n: '1'\n",
		string(out),
	)
}
