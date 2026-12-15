package main

import (
	"errors"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

func TestSettings(t *testing.T) {
	env := map[string]string{"GITHUB_REPOSITORY": "shared"}
	get := func(key string) (string, bool) { v, ok := env[key]; return v, ok }
	cfg, err := settings(get)
	require.NoError(t, err)
	require.Equal(t, "https://proxy.golang.org", cfg.proxy)
	env["GOPROXY"] = "https://example.org/proxy/"
	env["GITHUB_TOKEN"] = "private"
	cfg, err = settings(get)
	require.NoError(t, err)
	require.Equal(t, "https://example.org/proxy", cfg.proxy)
	require.EqualError(t, cfg.redact(errors.New("bad private")), "bad [redacted]")
	env["GOPROXY"] = "https://example.org,direct"
	env["GO_IMAGE"] = "bad image"
	env["GITHUB_TOKEN"] = "private token"
	env["GITHUB_API_URL"] = "https://private@example.org"
	_, err = settings(get)
	require.ErrorIs(t, err, sdk.ErrInvalidConfig)
	for _, key := range []string{"GO_IMAGE", "GITHUB_API_URL", "GITHUB_TOKEN", "GOPROXY"} {
		require.ErrorContains(t, err, key)
	}
	require.NotContains(t, err.Error(), "private")
}
