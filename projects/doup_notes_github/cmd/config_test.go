package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func env(vars map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := vars[k]; return v, ok }
}

func TestConfigDefaults(t *testing.T) {
	cfg, problems := loadConfig(env(nil))
	require.Empty(t, problems)
	require.Equal(t, "https://api.github.com", cfg.apiURL)
	require.Equal(t, "https://github.com", cfg.serverURL)
	require.Empty(t, cfg.token)
}

func TestServerURL(t *testing.T) {
	for name, tc := range map[string]struct {
		vars map[string]string
		want string
	}{
		"explicit": {
			map[string]string{"GITHUB_API_URL": "https://git.example.com:8443/internal/api", "GITHUB_SERVER_URL": "https://git.example.com/"},
			"https://git.example.com",
		},
		"api host":        {map[string]string{"GITHUB_API_URL": "https://api.ghe.example.com"}, "https://ghe.example.com"},
		"enterprise path": {map[string]string{"GITHUB_API_URL": "https://ghe.example.com/api/v3/"}, "https://ghe.example.com"},
		"not derivable":   {map[string]string{"GITHUB_API_URL": "https://git.example.com/internal/api"}, "https://github.com"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, problems := loadConfig(env(tc.vars))
			require.Empty(t, problems)
			require.Equal(t, tc.want, cfg.serverURL)
		})
	}
}

func TestInvalidConfigNamesSettingsNotValues(t *testing.T) {
	_, problems := loadConfig(env(map[string]string{
		"GITHUB_API_URL": "ftp://secret-host", "GITHUB_TOKEN": "tok en", "GITHUB_SERVER_URL": "https://u:p@x/",
	}))
	require.Len(t, problems, 3)
	joined := ""
	for _, p := range problems {
		joined += p
	}
	require.Contains(t, joined, "GITHUB_API_URL")
	require.Contains(t, joined, "GITHUB_SERVER_URL")
	require.Contains(t, joined, "GITHUB_TOKEN")
	require.NotContains(t, joined, "secret-host")
	require.NotContains(t, joined, "tok en")

	for _, bad := range []string{"", "https://", "https://x/?q=1", "https://x/#f", "/relative"} {
		_, problems := loadConfig(env(map[string]string{"GITHUB_API_URL": bad}))
		require.Len(t, problems, 1, bad)
	}
	_, problems = loadConfig(env(map[string]string{"GITHUB_TOKEN": ""}))
	require.Len(t, problems, 1)
}
