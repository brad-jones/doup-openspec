package tests

import (
	"encoding/json"
	"strings"
	"testing"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// causes returns err's message & causes, failing unless it is a plugin error of kind.
func causes(t *testing.T, err error, kind *doupjsonrpc.Error) (string, []string) {
	t.Helper()
	require.ErrorIs(t, err, kind)
	var rpcErr *doupjsonrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	var data doupplugin.PlatformPluginErrorData
	require.NoError(t, json.Unmarshal(rpcErr.Data, &data))
	return rpcErr.Message, data.Causes
}

// withEnv is fake's env with changes, where an empty value removes the var.
func withEnv(fake *fakeGitHub, changes map[string]string) map[string]string {
	env := fake.env()
	for k, v := range changes {
		if v == "" {
			delete(env, k)
		} else {
			env[k] = v
		}
	}
	return env
}

// Scenario: Missing token.
func TestConfigMissingToken(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, withEnv(fake, map[string]string{"GITHUB_TOKEN": ""}))
	_, err := plugin.ListOpenPrs(t.Context(), doupplugin.ListOpenPrsParams{HeadBranchPrefix: "doup/"})
	_, got := causes(t, err, doupplugin.ErrInvalidConfig)
	require.Len(t, got, 1)
	assert.Contains(t, got[0], "github_token")
	assert.Empty(t, fake.recorded())
}

// Scenario: Invalid repositories.
func TestConfigInvalidRepositories(t *testing.T) {
	fake := newFakeGitHub(t, "")
	for _, repository := range []string{"acme", "acme/app/extra", "/app", "acme/my app"} {
		plugin := start(t, withEnv(fake, map[string]string{"GITHUB_REPOSITORY": repository}))
		_, err := plugin.CreatePr(t.Context(), doupplugin.CreatePrParams{HeadBranch: "doup/x", Content: content()})
		_, got := causes(t, err, doupplugin.ErrInvalidConfig)
		require.Len(t, got, 1, repository)
		assert.Contains(t, got[0], "github_repository", repository)
	}
	assert.Empty(t, fake.recorded())
}

// Scenario: Blank token.
func TestConfigBlankToken(t *testing.T) {
	fake := newFakeGitHub(t, "")
	for _, token := range []string{" ", "abc\ndef"} {
		plugin := start(t, withEnv(fake, map[string]string{"GITHUB_TOKEN": token}))
		_, err := plugin.ListOpenPrs(t.Context(), doupplugin.ListOpenPrsParams{HeadBranchPrefix: "doup/"})
		message, got := causes(t, err, doupplugin.ErrInvalidConfig)
		require.Len(t, got, 1)
		assert.Contains(t, got[0], "github_token")
		assert.NotContains(t, message+strings.Join(got, ""), "abc")
	}
}

// Scenario: Invalid URL.
func TestConfigInvalidURL(t *testing.T) {
	fake := newFakeGitHub(t, "")
	for _, url := range []string{"ftp://ghe.example.com", "ghe.example.com"} {
		plugin := start(t, withEnv(fake, map[string]string{"GITHUB_API_URL": url}))
		_, err := plugin.ListOpenPrs(t.Context(), doupplugin.ListOpenPrsParams{HeadBranchPrefix: "doup/"})
		_, got := causes(t, err, doupplugin.ErrInvalidConfig)
		require.Len(t, got, 1)
		assert.Contains(t, got[0], "github_api_url", url)
	}
}

// Scenario: Two problems.
func TestConfigTwoProblems(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, withEnv(fake, map[string]string{"GITHUB_REPOSITORY": "acme", "GITHUB_TOKEN": ""}))
	for range 2 {
		_, err := plugin.InspectBranches(t.Context(), doupplugin.InspectBranchesParams{HeadBranchPrefix: "doup/"})
		_, got := causes(t, err, doupplugin.ErrInvalidConfig)
		require.Len(t, got, 2)
		assert.Contains(t, got[0], "github_repository")
		assert.Contains(t, got[1], "github_token")
	}
	assert.Empty(t, fake.recorded())
}

// content is valid pull request content.
func content() doupplugin.PullRequestContent {
	return doupplugin.PullRequestContent{
		BaseBranch:  "main",
		Title:       "chore(deps): bump serde",
		Body:        "Bumps serde from 1.2.3 to 1.4.0.",
		Version:     "1.4.0",
		Fingerprint: "abc123",
	}
}
