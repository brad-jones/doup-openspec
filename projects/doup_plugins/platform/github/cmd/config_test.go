package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func env(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func TestLoadConfigMinimal(t *testing.T) {
	cfg, problems := loadConfig(env(map[string]string{"GITHUB_REPOSITORY": "acme/app", "GITHUB_TOKEN": "abc"}))
	require.Empty(t, problems)
	assert.Equal(t, "acme", cfg.owner)
	assert.Equal(t, "app", cfg.name)
	assert.Equal(t, "abc", cfg.token)
	assert.Equal(t, "https://api.github.com/", cfg.apiURL)
}

// Scenario: Valid repository.
func TestLoadConfigValidRepository(t *testing.T) {
	cfg, problems := loadConfig(env(map[string]string{
		"GITHUB_REPOSITORY": "brad-jones/doup.config_x", "GITHUB_TOKEN": "abc",
	}))
	require.Empty(t, problems)
	assert.Equal(t, "brad-jones", cfg.owner)
	assert.Equal(t, "doup.config_x", cfg.name)
}

func TestLoadConfigInvalidRepositories(t *testing.T) {
	for _, repository := range []string{"acme", "acme/app/extra", "/app", "acme/my app", "acme/"} {
		_, problems := loadConfig(env(map[string]string{"GITHUB_REPOSITORY": repository, "GITHUB_TOKEN": "abc"}))
		require.Len(t, problems, 1, repository)
		assert.Contains(t, problems[0], "github_repository", repository)
	}
}

// Scenario: Placeholder token.
func TestLoadConfigPlaceholderToken(t *testing.T) {
	placeholder := "doup_0123456789abcdefghijABCDEFGHIJ-_xyz"
	require.Len(t, placeholder, 40)
	cfg, problems := loadConfig(env(map[string]string{"GITHUB_REPOSITORY": "acme/app", "GITHUB_TOKEN": placeholder}))
	require.Empty(t, problems)
	assert.Equal(t, placeholder, cfg.token)
}

func TestLoadConfigBlankTokens(t *testing.T) {
	for _, token := range []string{" ", "abc\ndef", "abc def", "tök"} {
		_, problems := loadConfig(env(map[string]string{"GITHUB_REPOSITORY": "acme/app", "GITHUB_TOKEN": token}))
		require.Len(t, problems, 1, token)
		assert.Contains(t, problems[0], "github_token")
	}
}

func TestLoadConfigAPIURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://ghe.example.com/api/v3":  "https://ghe.example.com/api/v3/",
		"https://ghe.example.com/api/v3/": "https://ghe.example.com/api/v3/",
		"https://api.github.com":          "https://api.github.com/",
		"http://127.0.0.1:8080":           "http://127.0.0.1:8080/",
	} {
		cfg, problems := loadConfig(env(map[string]string{
			"GITHUB_REPOSITORY": "acme/app", "GITHUB_TOKEN": "abc", "GITHUB_API_URL": raw,
		}))
		require.Empty(t, problems, raw)
		assert.Equal(t, want, cfg.apiURL, raw)
	}
}

func TestLoadConfigInvalidAPIURLs(t *testing.T) {
	for _, raw := range []string{"ftp://ghe.example.com", "ghe.example.com", "https://", "://x"} {
		_, problems := loadConfig(env(map[string]string{
			"GITHUB_REPOSITORY": "acme/app", "GITHUB_TOKEN": "abc", "GITHUB_API_URL": raw,
		}))
		require.Len(t, problems, 1, raw)
		assert.Contains(t, problems[0], "github_api_url", raw)
	}
}

func TestLoadConfigReportsEveryProblem(t *testing.T) {
	_, problems := loadConfig(env(map[string]string{"GITHUB_REPOSITORY": "acme"}))
	require.Len(t, problems, 2)
	assert.Contains(t, problems[0], "github_repository")
	assert.Contains(t, problems[1], "github_token")
}

func TestLoadConfigNeverHoldsTheToken(t *testing.T) {
	token := "s3cr3t token"
	_, problems := loadConfig(env(map[string]string{"GITHUB_TOKEN": token, "GITHUB_API_URL": "nope"}))
	require.Len(t, problems, 3)
	assert.NotContains(t, strings.Join(problems, "\n"), "s3cr3t")
}
