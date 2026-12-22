package main

import (
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/stretchr/testify/require"
)

func TestBump(t *testing.T) {
	for _, c := range []struct{ in, to, want string }{
		{"^1.2.3", "2.1.0", "^2.1.0"},
		{"^1.2", "1.9.0", "^1.9"},
		{"^1", "2.1.0", "^2"},
		{"~1.2.3", "2.1.0", "~2.1.0"},
		{"~1.2", "1.3.4", "~1.3"},
		{"1.x", "2.1.0", "2.x"},
		{"1.x", "2.0.0-beta.2", "2.0.0-beta.2"},
		{"1.2.x", "2.1.0", "2.1.x"},
		{"1.*", "2.1.0", "2.*"},
		{"1.2.3", "2.1.0", "2.1.0"},
		{"=1.2.3", "2.1.0", "=2.1.0"},
		{"v1.2.3", "2.1.0", "v2.1.0"},
		{"*", "2.1.0", "*"},
		{">=1.2 <2", "2.1.0", "^2.1.0"},
		{">=1.2 <3", "2.1.0", ">=1.2 <3"},
		{"^1.2.3", "2.0.0-beta.1", "^2.0.0-beta.1"},
	} {
		require.Equal(t, c.want, bump(c.in, semver.MustParse(c.to)), "%s -> %s", c.in, c.to)
	}
}

func TestWiden(t *testing.T) {
	require.Equal(t, "^1.2.0 || ^2.0.0", widen("^1.2.0", semver.MustParse("2.0.0")))
	require.Equal(t, "^1.2.0", widen("^1.2.0", semver.MustParse("1.4.0")))
	require.Equal(t, "^0.4.0 || ^0.5.0", widen("^0.4.0", semver.MustParse("0.5.1")))
}

func TestAllowsAndLowest(t *testing.T) {
	require.True(t, allows("^1.2.3", semver.MustParse("1.4.0")))
	require.False(t, allows("^1.2.3", semver.MustParse("2.0.0")))
	require.False(t, allows("^1.2.3", semver.MustParse("1.5.0-beta.1")))
	require.Equal(t, "1.2.0", lowest("~1.2").String())
	require.Equal(t, "0.0.0", lowest("*").String())
	require.Equal(t, "1.0.0", lowest(">=1 <2").String())
	_, ok := parseRange("latest")
	require.False(t, ok)
}

func TestRangesFollowNpm(t *testing.T) {
	require.False(t, allows("~0.0.0", semver.MustParse("1.0.0")))
	require.True(t, allows("~0.0.0", semver.MustParse("0.0.5")))
	require.True(t, allows("^0.0.3", semver.MustParse("0.0.3")))
	require.False(t, allows("^0.0.3", semver.MustParse("0.0.4")))
	require.True(t, allows("^1.2", semver.MustParse("1.9.0")))
	require.False(t, allows("~1.2", semver.MustParse("1.3.0")))
	require.True(t, allows("^1.0.0 || ^2.0.0", semver.MustParse("2.4.0")))
}

func TestPrereleasesNeedTheSameTuple(t *testing.T) {
	require.False(t, allows("^1.2.3-beta.1", semver.MustParse("1.3.0-beta.1")))
	require.True(t, allows("^1.2.3-beta.1", semver.MustParse("1.2.3-beta.2")))
	require.True(t, allows("^1.2.3-beta.1", semver.MustParse("1.2.4")))
	require.False(t, allows("^1.2.3", semver.MustParse("1.2.4-beta.1")))
}

func TestLowestIsTheMinimumOfTheRange(t *testing.T) {
	for in, want := range map[string]string{
		"<2.0.0": "0.0.0", ">1.2.3": "1.2.4", "0.0.0-beta.1": "0.0.0-beta.1", ">=0.0.0-rc.1 <1": "0.0.0-rc.1", ">1.2.3-beta.1": "1.2.3-beta.1.0", ">1.2": "1.3.0", ">1": "2.0.0", ">1.2.x": "1.3.0", ">=1.2 <3": "1.2.0", "^2.0.0 || ^1.5.0": "1.5.0", "1.2.3 - 2.0.0": "1.2.3",
		"~1.2.3": "1.2.3", ">= 1.4.0": "1.4.0", "1.x": "1.0.0", "^0.0.3": "0.0.3",
	} {
		require.Equal(t, want, lowest(in).String(), in)
	}
}

func TestWidenKeepsTheTargetsPatchBelow0_1(t *testing.T) {
	require.Equal(t, "^0.0.3 || ^0.0.4", widen("^0.0.3", semver.MustParse("0.0.4")))
}
