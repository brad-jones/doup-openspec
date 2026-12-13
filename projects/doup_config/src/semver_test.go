package src

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRangeFollowsNpmSemantics(t *testing.T) {
	for _, tc := range []struct {
		name, rng string
		in, out   []string
	}{
		{"caret", "^1.2.3", []string{"1.2.3", "1.9.0"}, []string{"1.2.2", "2.0.0"}},
		{"caret on 0.x", "^0.1.2", []string{"0.1.2", "0.1.9"}, []string{"0.2.0", "0.1.1"}},
		{"caret on 0.0.x", "^0.0.3", []string{"0.0.3"}, []string{"0.0.4", "0.1.0"}},
		{"caret with a partial version", "^1.2", []string{"1.2.0", "1.4.1"}, []string{"1.1.9", "2.0.0"}},
		{"caret with a major only", "^3", []string{"3.0.0", "3.9.9"}, []string{"2.9.9", "4.0.0"}},
		{"tilde", "~1.2.3", []string{"1.2.3", "1.2.9"}, []string{"1.3.0", "1.2.2"}},
		{"tilde with a minor", "~1.2", []string{"1.2.0", "1.2.9"}, []string{"1.3.0"}},
		{"tilde on 0.x", "~0.2.3", []string{"0.2.3", "0.2.9"}, []string{"0.3.0"}},
		{"x range", "1.x", []string{"1.0.0", "1.9.9"}, []string{"0.9.9", "2.0.0"}},
		{"minor x range", "1.2.x", []string{"1.2.0", "1.2.9"}, []string{"1.3.0"}},
		{"star", "*", []string{"0.0.1", "9.9.9"}, nil},
		{"partial", "1.2", []string{"1.2.0", "1.2.9"}, []string{"1.3.0"}},
		{"bare version is exact", "1.2.3", []string{"1.2.3"}, []string{"1.2.4", "1.2.2"}},
		{"comparators", ">=1.2.0 <2", []string{"1.2.0", "1.99.0"}, []string{"1.1.9", "2.0.0"}},
		{"hyphen range", "1.2.3 - 2.3.4", []string{"1.2.3", "2.3.4", "2.0.0"}, []string{"1.2.2", "2.3.5"}},
		{"partial hyphen range", "1.2 - 2.3", []string{"1.2.0", "2.3.9"}, []string{"2.4.0"}},
		{"or", "^1.2.0 || ^3.0.0", []string{"1.5.0", "3.1.0"}, []string{"2.0.0", "4.0.0"}},
		{"extra whitespace", ">=1   <2", []string{"1.5.0"}, []string{"2.0.0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := ParseRange(tc.rng)
			require.NoError(t, err)
			for _, v := range tc.in {
				assert.True(t, r.Matches(v), "%s should match %s", tc.rng, v)
			}
			for _, v := range tc.out {
				assert.False(t, r.Matches(v), "%s should not match %s", tc.rng, v)
			}
		})
	}
}

func TestRangePreReleasesOnlyMatchWhenTheRangeNamesOneOfTheSameVersion(t *testing.T) {
	for _, tc := range []struct {
		rng, version string
		matches      bool
	}{
		{"^1.2.0", "1.3.0-beta.1", false},
		{"^1.2.0", "1.2.0-beta.1", false},
		{"*", "1.0.0-beta.1", false},
		{">=1.2.3-beta.2", "1.2.3-beta.4", true},
		{">=1.2.3-beta.2", "1.2.3-beta.1", false},
		{">=1.2.3-beta.2", "1.3.0-beta.1", false},
		{">=1.2.3-beta.2", "1.2.3", true},
		{">=1.2.3-beta.2", "1.3.0", true},
		{"^1.2.3-beta.2", "1.2.3-beta.7", true},
		{"^1.2.3-beta.2", "1.2.4-beta.1", false},
		{"1.2.3-beta.2", "1.2.3-beta.2", true},
	} {
		r, err := ParseRange(tc.rng)
		require.NoError(t, err, tc.rng)
		assert.Equal(t, tc.matches, r.Matches(tc.version), "%s vs %s", tc.rng, tc.version)
	}
}

func TestInvalidRangesAreRejected(t *testing.T) {
	for _, text := range []string{"", "  ", "latest", "not a range", "^", ">>1"} {
		_, err := ParseRange(text)
		assert.Error(t, err, "%q", text)
	}
}

func TestRangeStringCollapsesWhitespace(t *testing.T) {
	r, err := ParseRange("  >=1   <2 ")
	require.NoError(t, err)
	assert.Equal(t, ">=1 <2", r.String())
}

func TestIsExactVersionIsStrict(t *testing.T) {
	for _, text := range []string{"1.2.3", "0.0.0", "1.2.3-beta.1"} {
		assert.True(t, IsExactVersion(text), text)
	}
	for _, text := range []string{"v1.2.3", "1.2", "1", "latest", "1.x", "^1.2.3", "01.2.3", ""} {
		assert.False(t, IsExactVersion(text), text)
	}
}

func TestHighestMatchingTagIgnoresTagsThatAreNotExactVersions(t *testing.T) {
	r, err := ParseRange("^1.2")
	require.NoError(t, err)

	tag, ok := r.HighestMatchingTag([]string{"1.2.0", "1.4.1", "2.0.0", "latest", "v1.9.0", "1.10.0-rc.1", "1.3.0"})
	assert.True(t, ok)
	assert.Equal(t, "1.4.1", tag)

	tag, ok = r.HighestMatchingTag([]string{"1.9.0", "1.10.0"})
	assert.True(t, ok)
	assert.Equal(t, "1.10.0", tag, "compared as versions, not as text")

	r, err = ParseRange("^3")
	require.NoError(t, err)
	_, ok = r.HighestMatchingTag([]string{"1.0.0", "2.0.0", "latest"})
	assert.False(t, ok)
	_, ok = r.HighestMatchingTag(nil)
	assert.False(t, ok)
}
