package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestSettings(t *testing.T) {
	c, err := settings(env(map[string]string{"NODE_IMAGE": "registry.example/node:custom", "GITHUB_TOKEN": "x y"}))
	require.NoError(t, err)
	require.Equal(t, "registry.example/node:custom", c.nodeImage)
	require.Empty(t, c.bunImage)
}

func TestSettingsInvalidNamesEnvVarsOnly(t *testing.T) {
	_, err := settings(env(map[string]string{"NODE_IMAGE": "NOT AN IMAGE", "BUN_IMAGE": ""}))
	require.Error(t, err)
	require.Contains(t, err.Error(), "NODE_IMAGE, BUN_IMAGE")
	require.NotContains(t, err.Error(), "NOT AN IMAGE")
}
