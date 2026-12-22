package main

import (
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

func TestRepositoryForms(t *testing.T) {
	for _, in := range []string{
		"https://github.com/acme/foo", "https://www.github.com/acme/foo/", "https://github.com/acme/foo.git",
		"git+ssh://git@github.com/acme/foo.git", "git+https://github.com/acme/foo.git", "git://github.com/acme/foo",
		"ssh://git@github.com/acme/foo", "git@github.com:acme/foo.git", "github:acme/foo", "acme/foo",
		"https://github.com/acme/foo/tree/main/crates/foo", "https://github.com/acme/foo?tab=readme#x", "  acme/foo ",
	} {
		owner, name, err := parseRepository(in, "https://github.com")
		require.NoError(t, err, in)
		require.Equal(t, "acme", owner, in)
		require.Equal(t, "foo", name, in)
	}
}

func TestRepositoryRejects(t *testing.T) {
	for _, in := range []string{
		"https://gitlab.com/acme/foo", "git@gitlab.com:acme/foo.git", "acme/foo bar", "https://github.com/acme", "acme",
		"ftp://github.com/acme/foo", "https://github.com/acme/..", "https://github.com/ac%20me/foo", "", "../..",
	} {
		_, _, err := parseRepository(in, "https://github.com")
		require.ErrorIs(t, err, sdk.ErrInvalidInput, in)
	}
}

func TestRepositoryOnEnterprise(t *testing.T) {
	_, _, err := parseRepository("https://ghe.example.com:8443/acme/foo", "https://ghe.example.com:8443")
	require.NoError(t, err)
	_, _, err = parseRepository("git@ghe.example.com:acme/foo.git", "https://ghe.example.com:8443")
	require.NoError(t, err)
	_, _, err = parseRepository("https://github.com/acme/foo", "https://ghe.example.com")
	require.ErrorIs(t, err, sdk.ErrInvalidInput)
}

func TestParseSource(t *testing.T) {
	src, err := parseSource(map[string]any{
		"repository":  "acme/foo",
		"directory":   "./crates/foo/",
		"tagPrefixes": []any{"foo", "", "foo"},
		"ref":         "release/1.x",
		"unknown":     1,
	}, "https://github.com")
	require.NoError(t, err)
	require.Equal(
		t,
		source{owner: "acme", name: "foo", directory: "crates/foo", prefixes: []string{"foo", ""}, ref: "release/1.x"},
		src,
	)

	src, err = parseSource(map[string]any{"repository": "acme/foo", "directory": ".", "ref": nil}, "https://github.com")
	require.NoError(t, err)
	require.Equal(t, source{owner: "acme", name: "foo", prefixes: []string{""}}, src)
}

func TestUnusableSources(t *testing.T) {
	for member, raw := range map[string]map[string]any{
		"repository":  {},
		"directory":   {"repository": "acme/foo", "directory": "../other"},
		"tagPrefixes": {"repository": "acme/foo", "tagPrefixes": []any{}},
		"ref":         {"repository": "acme/foo", "ref": "../x"},
	} {
		_, err := parseSource(raw, "https://github.com")
		require.ErrorIs(t, err, sdk.ErrInvalidInput, member)
		require.Contains(t, err.Error(), member)
	}
	for _, raw := range []map[string]any{
		{"repository": 1},
		{"repository": "acme/foo", "directory": "/abs"},
		{"repository": "acme/foo", "directory": 3},
		{"repository": "acme/foo", "tagPrefixes": []any{1}},
		{"repository": "acme/foo", "tagPrefixes": "v"},
		{"repository": "acme/foo", "ref": "a b"},
		{"repository": "acme/foo", "ref": ""},
	} {
		_, err := parseSource(raw, "https://github.com")
		require.ErrorIs(t, err, sdk.ErrInvalidInput, raw)
	}
}

func TestParseVersions(t *testing.T) {
	order, given, err := parseVersions([]string{"v1.3.0", "1.2.0", "1.3.0+build", "1.3.0"})
	require.NoError(t, err)
	require.Equal(t, []string{"1.3.0", "1.2.0"}, order)
	require.Equal(t, "v1.3.0", given["1.3.0"])

	_, _, err = parseVersions([]string{"1.3.0", "latest"})
	require.ErrorIs(t, err, sdk.ErrInvalidInput)
	require.Contains(t, err.Error(), "latest")
}

func TestRepositoryIgnoresQueriesAndFragments(t *testing.T) {
	for _, in := range []string{
		"github:acme/foo#main", "acme/foo?tab=readme", "git@github.com:acme/foo.git#main", "https://github.com/acme/foo.git#readme",
	} {
		owner, name, err := parseRepository(in, "https://github.com")
		require.NoError(t, err, in)
		require.Equal(t, "acme/foo", owner+"/"+name, in)
	}
}

func TestHostsAreNormalizedBeforeComparing(t *testing.T) {
	for _, server := range []string{"https://www.github.com", "https://GitHub.com"} {
		for _, in := range []string{"https://www.github.com/acme/foo", "https://github.com/acme/foo", "git@github.com:acme/foo.git"} {
			_, _, err := parseRepository(in, server)
			require.NoError(t, err, server+" "+in)
		}
	}
}
