package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// causesOf returns err's message & causes, failing unless it is a plugin error of kind.
func causesOf(t *testing.T, err error, kind *doupjsonrpc.Error) (string, []string) {
	t.Helper()
	require.ErrorIs(t, err, kind)
	var rpcErr *doupjsonrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	var data doupplugin.PlatformPluginErrorData
	require.NoError(t, json.Unmarshal(rpcErr.Data, &data))
	return rpcErr.Message, data.Causes
}

// answer is a handler answering every request with status, headers & body.
func answer(status int, headers map[string]string, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}

// failedGet is the error mapped from a GET of the repository, answered by handler.
func failedGet(t *testing.T, handler http.Handler) error {
	t.Helper()
	p, _ := testPlugin(t, handler, nil)
	_, _, err := p.gh.Repositories.Get(t.Context(), "acme", "app")
	require.Error(t, err)
	return p.failer.githubError("failed to get the repository", err)
}

func TestGitHubErrorNotFound(t *testing.T) {
	err := failedGet(t, answer(404, nil, `{"message":"Not Found"}`))
	message, causes := causesOf(t, err, doupplugin.ErrNotFound)
	assert.Equal(t, "failed to get the repository", message)
	assert.Equal(t, []string{"GET /repos/acme/app: 404 Not Found"}, causes)
}

func TestGitHubErrorValidation(t *testing.T) {
	err := failedGet(t, answer(422, nil, `{"message":"Validation Failed","errors":[`+
		`{"resource":"PullRequest","code":"custom","message":"A pull request already exists for acme:doup/x."},`+
		`{"resource":"PullRequest","field":"base","code":"invalid"}]}`))
	_, causes := causesOf(t, err, doupplugin.ErrInvalidInput)
	assert.Equal(t, []string{
		"GET /repos/acme/app: 422 Validation Failed",
		"A pull request already exists for acme:doup/x.",
		"PullRequest.base invalid",
	}, causes)
}

func TestGitHubErrorOtherStatuses(t *testing.T) {
	for _, status := range []int{401, 403, 500, 502} {
		err := failedGet(t, answer(status, nil, `{"message":"Bad credentials"}`))
		_, causes := causesOf(t, err, doupplugin.ErrHTTP)
		assert.Contains(t, causes[0], "Bad credentials", status)
	}
}

func TestGitHubErrorUndecodableAnswer(t *testing.T) {
	err := failedGet(t, answer(200, nil, `{"default_branch": 12}`))
	_, causes := causesOf(t, err, doupplugin.ErrInvalidResponse)
	assert.Equal(t, "GitHub's answer can't be understood", causes[0])

	err = failedGet(t, answer(200, nil, `<html>`))
	causesOf(t, err, doupplugin.ErrInvalidResponse)
}

func TestGitHubErrorNetwork(t *testing.T) {
	p, _ := testPlugin(t, answer(200, nil, `{}`), map[string]string{"GITHUB_API_URL": "http://127.0.0.1:1"})
	_, _, err := p.gh.Repositories.Get(t.Context(), "acme", "app")
	require.Error(t, err)
	causesOf(t, p.failer.githubError("failed", err), doupplugin.ErrHTTP)
}

func TestGitHubErrorPrimaryRateLimit(t *testing.T) {
	reset := time.Now().Add(20 * time.Minute).Truncate(time.Second)
	err := failedGet(t, answer(403, map[string]string{
		"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": strconv.FormatInt(reset.Unix(), 10),
	}, `{"message":"API rate limit exceeded"}`))
	_, causes := causesOf(t, err, doupplugin.ErrHTTP)
	assert.Equal(t, "GitHub's rate limit is used up until "+reset.UTC().Format(time.RFC3339), causes[0])
}

func TestGitHubErrorSecondaryRateLimit(t *testing.T) {
	err := failedGet(t, answer(403, map[string]string{"Retry-After": "600"}, `{"message":"slow down",`+
		`"documentation_url":"https://docs.github.com/rest/overview/rate-limits-for-the-rest-api#about-secondary-rate-limits"}`))
	_, causes := causesOf(t, err, doupplugin.ErrHTTP)
	assert.Equal(t, "GitHub rate limited the plugin with a secondary rate limit", causes[0])
}

func TestGitHubErrorMasksTheToken(t *testing.T) {
	err := failedGet(t, answer(500, nil, `{"message":"bad header Authorization: Bearer tok3n"}`))
	_, causes := causesOf(t, err, doupplugin.ErrHTTP)
	assert.Equal(t, []string{"GET /repos/acme/app: 500 bad header Authorization: Bearer ***"}, causes)
}

func TestInvalidConfigFailsEveryCall(t *testing.T) {
	cfg, problems := loadConfig(env(map[string]string{"GITHUB_REPOSITORY": "acme"}))
	p := newPlugin(cfg, problems, nil, http.DefaultTransport)
	_, err := p.InspectBranches(t.Context(), doupplugin.InspectBranchesParams{HeadBranchPrefix: "doup/"})
	message, causes := causesOf(t, err, doupplugin.ErrInvalidConfig)
	assert.Equal(t, "the plugin's config is invalid", message)
	assert.Equal(t, problems, causes)
	_, err = p.ListOpenPrs(t.Context(), doupplugin.ListOpenPrsParams{HeadBranchPrefix: "doup/"})
	assert.True(t, errors.Is(err, doupplugin.ErrInvalidConfig))
}
