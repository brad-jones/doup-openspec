package src

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func patched(t *testing.T, original, updated string) string {
	t.Helper()
	return patchedWith(t, original, "", updated)
}

// patchedWith patches original into updated, with normalized as the original as it would save (none when empty).
func patchedWith(t *testing.T, original, normalized, updated string) string {
	t.Helper()
	var norm []byte
	if normalized != "" {
		norm = []byte(normalized)
	}
	out, ok := patchYAML([]byte(original), norm, []byte(updated))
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

func TestPatchYAMLDropsQuotingAValueSavedAsAnotherTypeNoLongerNeeds(t *testing.T) {
	assert.Equal(t,
		"# Go\nnetwork: false # off\nn: 1\nkept: 'x'\n",
		patched(t, "# Go\nnetwork: \"false\" # off\nn: '1'\nkept: 'y'\n", "network: false\nn: 1\nkept: x\n"),
	)
}

const threeCommentedItems = "ecosystems:\n  # Go\n  - use: go # go's\n  # Bun\n  - use: bun # bun's\n" +
	"  # npm\n  - use: npm # npm's\n"

func TestPatchYAMLRemovesASequencesItemWithItsComments(t *testing.T) {
	assert.Equal(t,
		"ecosystems:\n  # Go\n  - use: go # go's\n  # npm\n  - use: npm # npm's\n",
		patched(t, threeCommentedItems, "ecosystems:\n- use: go\n- use: npm\n"),
	)
}

func TestPatchYAMLRemovesFromAFlowSequence(t *testing.T) {
	assert.Equal(t,
		"ecosystems: [{use: go}, {use: npm}] # all\n",
		patched(t, "ecosystems: [{ use: go }, { use: bun }, { use: npm }] # all\n",
			"ecosystems:\n- use: go\n- use: npm\n"),
	)
}

func TestPatchYAMLRemovingTheFirstItemDropsACommentUnderTheSequencesKey(t *testing.T) {
	// A comment directly under the key is the first item's, so it goes with it.
	assert.Equal(t,
		"ecosystems:\n  # Bun\n  - use: bun # bun's\n  # npm\n  - use: npm # npm's\n",
		patched(t, "ecosystems:\n  # The ecosystems.\n\n"+strings.TrimPrefix(threeCommentedItems, "ecosystems:\n"),
			"ecosystems:\n- use: bun\n- use: npm\n"),
	)
}

func TestPatchYAMLPatchesAShorterSequenceThatIsNotARemovalByPosition(t *testing.T) {
	// bun's comments stay at its position, now cargo's.
	assert.Equal(t,
		"ecosystems:\n  # Go\n  - use: go # go's\n  # Bun\n  - use: cargo # bun's\n",
		patched(t, threeCommentedItems, "ecosystems:\n- use: go\n- use: cargo\n"),
	)
}

func TestPatchYAMLAlignsAKeptItemByHowItSaves(t *testing.T) {
	original := "ecosystems:\n  # Go\n  - use: go # go's\n    network: true\n  # Bun\n  - use: bun\n" +
		"  # npm\n  - use: npm # npm's\n"
	normalized := "ecosystems:\n- use: go\n  network: {}\n- use: bun\n- use: npm\n"
	updated := "ecosystems:\n- use: go\n  network: {}\n- use: npm\n"
	assert.Equal(t,
		"ecosystems:\n  # Go\n  - use: go # go's\n    network: {}\n  # npm\n  - use: npm # npm's\n",
		patchedWith(t, original, normalized, updated),
	)
	// Compared as written, go never matches, so the comments are patched by position onto the wrong items.
	assert.Contains(t, patched(t, original, updated), "# Bun")
}

func TestPatchYAMLGivesUpWithoutAMappingOnBothSides(t *testing.T) {
	for _, pair := range [][2]string{{"- a\n", "a: 1\n"}, {"a: 1\n", "- a\n"}, {"a: [\n", "a: 1\n"}} {
		_, ok := patchYAML([]byte(pair[0]), nil, []byte(pair[1]))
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
