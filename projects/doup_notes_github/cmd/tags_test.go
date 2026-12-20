package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"1.2.3": "1.2.3", "v1.2.3": "1.2.3", "V1.2.3": "1.2.3", "1.2.3-rc.1": "1.2.3-rc.1", "v2.0.0+incompatible": "2.0.0",
		"1.2.3-rc.1+build.5": "1.2.3-rc.1", "0.0.0": "0.0.0",
	} {
		got, ok := normalize(in)
		require.True(t, ok, in)
		require.Equal(t, want, got, in)
	}
	for _, in := range []string{"", "1.2", "v1.2", "1.2.3.4", "01.2.3", "1.02.3", "latest", "1.2.3-", "1.2.3 ", "x1.2.3"} {
		_, ok := normalize(in)
		require.False(t, ok, in)
	}
}

func TestMatchTag(t *testing.T) {
	for name, tc := range map[string]struct {
		tag      string
		prefixes []string
		version  string
		rank     int
		ok       bool
	}{
		"bare":                  {"v1.2.3", []string{""}, "1.2.3", 0, true},
		"bare without v":        {"1.2.3", []string{""}, "1.2.3", 0, true},
		"directory":             {"service/s3/v1.2.3", []string{"service/s3"}, "1.2.3", 0, true},
		"directory not bare":    {"v1.2.3", []string{"service/s3"}, "", 0, false},
		"other directory":       {"service/sns/v1.2.3", []string{"service/s3"}, "", 0, false},
		"at":                    {"pkg@1.2.3", []string{"pkg"}, "1.2.3", 0, true},
		"at v":                  {"pkg@v1.2.3", []string{"pkg"}, "1.2.3", 0, true},
		"scoped":                {"@scope/pkg@1.2.3", []string{"@scope/pkg", "pkg", ""}, "1.2.3", 0, true},
		"dash":                  {"pkg-v1.2.3", []string{"pkg"}, "1.2.3", 0, true},
		"underscore":            {"pkg_1.2.3", []string{"pkg"}, "1.2.3", 0, true},
		"slash":                 {"pkg/1.2.3", []string{"pkg"}, "1.2.3", 0, true},
		"crate case and dashes": {"My_Crate-1.2.3", []string{"my-crate"}, "1.2.3", 0, true},
		"earliest prefix":       {"pkg@1.2.3", []string{"other", "pkg", ""}, "1.2.3", 1, true},
		"empty prefix last":     {"v1.2.3", []string{"pkg", ""}, "1.2.3", 1, true},
		"longer name":           {"pkg-extra-1.2.3", []string{"pkg"}, "", 0, false},
		"no separator":          {"pkg1.2.3", []string{"pkg"}, "", 0, false},
		"build metadata":        {"v2.0.0", []string{""}, "2.0.0", 0, true},
		"two parts":             {"v1.2", []string{""}, "", 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			version, rank, ok := matchTag(tc.tag, tc.prefixes)
			require.Equal(t, tc.ok, ok)
			require.Equal(t, tc.version, version)
			require.Equal(t, tc.rank, rank)
		})
	}
}
