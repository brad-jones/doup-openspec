package src

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenario: GitHub Actions.
func TestGitHubActionsIDToken(t *testing.T) {
	var gotAudience, gotAuth, gotOther string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAudience, gotAuth, gotOther = r.URL.Query().Get("audience"), r.Header.Get("Authorization"),
			r.URL.Query().Get("api-version")
		_, _ = w.Write([]byte(`{"count":1,"value":"eyJ.id.token"}`))
	}))
	t.Cleanup(server.Close)
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", server.URL+"/token?api-version=2.0")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "request-token")

	token, err := GitHubActionsIDToken(server.Client())(t.Context(), "sts.amazonaws.com/a b&c")
	require.NoError(t, err)
	assert.Equal(t, "eyJ.id.token", token)
	assert.Equal(t, "sts.amazonaws.com/a b&c", gotAudience, "escaped & decoded intact")
	assert.Equal(t, "2.0", gotOther)
	assert.Equal(t, "bearer request-token", gotAuth)
}

// Scenario: No source.
func TestNoIDTokenSource(t *testing.T) {
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", "")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "")
	_, err := GitHubActionsIDToken(nil)(t.Context(), "aud")
	require.ErrorIs(t, err, ErrNoIDTokenSource)
	assert.Equal(t, "no ID token source is available", err.Error())
}

func TestIDTokenErrorsHoldNoToken(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"status":   func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "eyJ.id.token", http.StatusForbidden) },
		"not json": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("eyJ.id.token")) },
		"no value": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) },
		"connect":  nil,
	} {
		t.Run(name, func(t *testing.T) {
			url := "http://127.0.0.1:1/token?x=request-token"
			if handler != nil {
				server := httptest.NewServer(handler)
				t.Cleanup(server.Close)
				url = server.URL + "?x=request-token"
			}
			t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", url)
			t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "request-token")
			_, err := GitHubActionsIDToken(nil)(t.Context(), "aud")
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "eyJ")
			assert.NotContains(t, err.Error(), "request-token")
		})
	}
}
