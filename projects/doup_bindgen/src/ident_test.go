package src

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIdentifiers(t *testing.T) {
	for name, want := range map[string]string{
		"host.log":             "HostLog",
		"Dependency.v1_2-beta": "DependencyV12Beta",
		"repoUrl":              "RepoURL",
		"discoverDeps":         "DiscoverDeps",
		"id":                   "ID",
		"jsonData":             "JSONData",
		"rpc.discover":         "RPCDiscover",
		"lock_path":            "LockPath",
		"HTTPServer":           "HTTPServer",
		"1st":                  "X1st",
		"_":                    "X",
		"café":                 "Café",
	} {
		assert.Equal(t, want, goName(words(name)), name)
	}
}

func TestGoPackageName(t *testing.T) {
	for _, tc := range []struct{ given, out, want string }{
		{"", "gen/ecosystem_plugin", "ecosystemplugin"},
		{"", "gen/Plugin-V2", "pluginv2"},
		{"plugin", "gen/whatever", "plugin"},
		{"main", "cmd/plugin", "main"},
		{"", "cmd/main", "main"},
	} {
		got, err := packageName(tc.given, tc.out)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got)
	}
	for _, tc := range []struct{ given, out string }{
		{"not-valid", "gen/x"},
		{"func", "gen/x"},
		{"", "gen/123"},
		{"", "gen/__"},
	} {
		_, err := packageName(tc.given, tc.out)
		assert.Error(t, err, "%+v", tc)
	}
}
