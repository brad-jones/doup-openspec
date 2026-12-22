package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustVersion(t *testing.T, s string) version {
	t.Helper()
	v, err := parseVersion(s)
	require.NoError(t, err)
	return v
}

func matches(t *testing.T, req, ver string) bool {
	t.Helper()
	r, err := parseRequirement(req)
	require.NoError(t, err, req)
	return r.matches(mustVersion(t, ver))
}

func TestRequirementMatching(t *testing.T) {
	for _, tc := range []struct {
		req, ver string
		want     bool
	}{
		{"1.2", "1.9.0", true},
		{"1.2", "2.0.0", false},
		{"1.2", "1.1.9", false},
		{"0.8", "0.8.5", true},
		{"0.8", "0.9.0", false},
		{"0", "0.9.0", true},
		{"0.0.3", "0.0.3", true},
		{"0.0.3", "0.0.4", false},
		{"^1.2.3", "1.2.2", false},
		{"~1.2.3", "1.2.9", true},
		{"~1.2.3", "1.3.0", false},
		{"~1", "1.9.0", true},
		{"=1.2", "1.2.7", true},
		{"=1.2.3", "1.2.4", false},
		{"1.*", "1.7.0", true},
		{"1.2.*", "1.3.0", false},
		{"*", "9.9.9", true},
		{">=1, <1.5", "1.4.9", true},
		{">=1, <1.5", "1.5.0", false},
		{">1", "1.9.0", false},
		{">1", "2.0.0", true},
		{"<=1", "1.9.0", true},
		{"<2", "2.0.0-rc.1", false},
		{"^1", "2.0.0-rc.1", false},
		{"^2.0.0-rc.1", "2.0.0-rc.2", true},
		{"^2.0.0-rc.1", "2.0.0", true},
		{"^1", "1.5.0-beta", false},
	} {
		assert.Equal(t, tc.want, matches(t, tc.req, tc.ver), "%s vs %s", tc.req, tc.ver)
	}
}

func TestRequirementErrors(t *testing.T) {
	for _, bad := range []string{"", "1.2.3.4", "^", "1.x.2", "01.2", ">=", "1.2-", "latest"} {
		_, err := parseRequirement(bad)
		assert.Error(t, err, bad)
	}
}

func TestVersionOrder(t *testing.T) {
	order := []string{
		"1.0.0-alpha",
		"1.0.0-alpha.1",
		"1.0.0-alpha.beta",
		"1.0.0-beta",
		"1.0.0-beta.2",
		"1.0.0-beta.11",
		"1.0.0-rc.1",
		"1.0.0",
	}
	for i := 1; i < len(order); i++ {
		assert.Negative(t, compareVersions(mustVersion(t, order[i-1]), mustVersion(t, order[i])), order[i])
	}
	assert.Zero(t, compareVersions(mustVersion(t, "1.0.0+a"), mustVersion(t, "1.0.0+b")))
}

func TestLowest(t *testing.T) {
	for req, want := range map[string]string{"1.2": "1.2.0", "*": "0.0.0", "<2": "0.0.0", ">=1.4, <2": "1.4.0", "^1.0.100": "1.0.100"} {
		r, err := parseRequirement(req)
		require.NoError(t, err)
		assert.Equal(t, want, r.lowest().String(), req)
	}
}

func TestBump(t *testing.T) {
	for _, tc := range []struct{ original, to, want string }{
		{"1.0.100", "1.0.228", "1.0.228"},
		{"^1.2", "1.9.4", "^1.9"},
		{"1", "1.9.4", "1"},
		{"^1.0", "1.0.228", "^1.0"},
		{"~1.2.3", "1.2.9", "~1.2.9"},
		{"= 1.2.3", "1.2.9", "= 1.2.9"},
		{"0.8", "0.9.1", "0.9"},
		{"1.*", "2.0.0", "2.*"},
		{"1.2.*", "1.3.0", "1.3.*"},
		{"*", "3.0.0", "*"},
		{"*", "3.0.0-rc.1", "3.0.0-rc.1"},
		{"1.0.0", "2.0.0-rc.1", "2.0.0-rc.1"},
		{">=1, <2", "1.5.0", ">=1, <2"},
		{">=1, <2", "2.3.0", "2.3.0"},
		{"<2", "2.3.0", "2.3.0"},
		{">=1", "1.5.0", ">=1"},
		{" 1.2 ", "1.9.0", " 1.9 "},
		{"^1", "2.1.0", "^2"},
	} {
		assert.Equal(t, tc.want, bump(tc.original, mustVersion(t, tc.to)), "%s to %s", tc.original, tc.to)
	}
}
