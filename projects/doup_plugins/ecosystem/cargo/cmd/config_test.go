package main

import (
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSettingsDefaults(t *testing.T) {
	c, err := settings(map[string]string{"GITHUB_TOKEN": "ignored", "PATH": "/bin"})
	require.NoError(t, err)
	assert.Equal(t, defaultCratesIdx, c.cratesIndex)
	assert.Equal(t, defaultCratesAPI, c.cratesAPI)
	assert.Equal(t, defaultCargoImage, c.image)
	assert.Empty(t, c.registries)
}

func TestSettingsValid(t *testing.T) {
	c, err := settings(map[string]string{
		"CRATES_IO_INDEX":                     "https://mirror.example/index",
		"CRATES_IO_API":                       "https://mirror.example/api/v1/",
		"CARGO_IMAGE":                         "registry.example/rust:1.90",
		"CARGO_REGISTRIES_MY_REG_INDEX":       "sparse+https://corp.example/index/",
		"CARGO_REGISTRIES_MY_REG_TOKEN":       "placeholder",
		"CARGO_REGISTRIES_CRATES_IO_PROTOCOL": "sparse",
	})
	require.NoError(t, err)
	assert.Equal(t, "https://mirror.example/index/", c.cratesIndex)
	assert.Equal(t, "https://mirror.example/api/v1", c.cratesAPI)
	assert.Equal(t, "registry.example/rust:1.90", c.image)
	assert.Equal(
		t,
		map[string]registrySetting{"MY_REG": {index: "sparse+https://corp.example/index/", token: "placeholder"}},
		c.registries,
	)
	assert.Equal(t, map[string]string{
		"CARGO_REGISTRIES_MY_REG_INDEX":               "sparse+https://corp.example/index/",
		"CARGO_REGISTRIES_MY_REG_TOKEN":               "placeholder",
		"CARGO_REGISTRIES_MY_REG_CREDENTIAL_PROVIDER": "cargo:token",
	}, c.toolEnv())
	assert.Equal(t, "MY_REG", registryKey("my-reg"))
}

func TestSettingsInvalidNameSettingsWithoutValues(t *testing.T) {
	_, err := settings(map[string]string{
		"CRATES_IO_INDEX":             "sparse+https://x",
		"CARGO_REGISTRIES_CORP_TOKEN": "has space",
		"CARGO_REGISTRIES_BAD_INDEX":  "https://no-sparse.example",
		"CARGO_IMAGE":                 "rust 1.90",
		"CRATES_IO_API":               "https://user:pw@crates.io/api",
		"GITHUB_TOKEN":                "also set",
	})
	require.ErrorIs(t, err, sdk.ErrInvalidConfig)
	for _, name := range []string{"CRATES_IO_INDEX", "CARGO_REGISTRIES_CORP_TOKEN", "CARGO_REGISTRIES_BAD_INDEX", "CARGO_IMAGE", "CRATES_IO_API"} {
		assert.Contains(t, err.Error(), name)
	}
	for _, value := range []string{"has space", "pw", "no-sparse.example"} {
		assert.NotContains(t, err.Error(), value)
	}
	assert.NotContains(t, err.Error(), "GITHUB_TOKEN")

	_, err = settings(map[string]string{"CARGO_REGISTRIES_CORP_TOKEN": ""})
	assert.ErrorIs(t, err, sdk.ErrInvalidConfig)
	_, err = settings(map[string]string{"CARGO_REGISTRIES_CORP_INDEX": "https://corp.example/index/"})
	assert.ErrorIs(t, err, sdk.ErrInvalidConfig)
}
