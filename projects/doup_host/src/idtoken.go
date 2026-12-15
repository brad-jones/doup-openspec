package src

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// ErrNoIDTokenSource is returned by an ID token source that can't issue a token where doup runs, eg: GitHub Actions'
// outside a workflow with `id-token: write`.
var ErrNoIDTokenSource = errors.New("no ID token source is available")

// GitHubActionsIDToken returns an ID token source that asks GitHub Actions for one: a GET to
// `ACTIONS_ID_TOKEN_REQUEST_URL` with the audience, authorized by `ACTIONS_ID_TOKEN_REQUEST_TOKEN`. Without those env
// vars it fails with ErrNoIDTokenSource. Its errors never hold a token. client is http.DefaultClient when nil.
func GitHubActionsIDToken(client *http.Client) func(ctx context.Context, audience string) (string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	return func(ctx context.Context, audience string) (string, error) {
		endpoint, requestToken := os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL"), os.Getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")
		if endpoint == "" || requestToken == "" {
			return "", ErrNoIDTokenSource
		}
		sep := "&"
		if !strings.Contains(endpoint, "?") {
			sep = "?"
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			endpoint+sep+"audience="+url.QueryEscape(audience), nil)
		if err != nil {
			return "", errors.New("GitHub Actions' ID token URL is invalid")
		}
		req.Header.Set("Authorization", "bearer "+requestToken)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			// The request's URL holds no secret, but its error is rebuilt anyway so nothing else slips in.
			return "", fmt.Errorf("requesting an ID token from GitHub Actions failed: %w", unwrapURLError(err))
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("GitHub Actions' ID token endpoint answered %s", resp.Status)
		}
		var body struct {
			Value string `json:"value"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
			return "", errors.New("GitHub Actions' ID token endpoint answered with something that isn't JSON")
		}
		if body.Value == "" {
			return "", errors.New("GitHub Actions' ID token endpoint answered without a token")
		}
		return body.Value, nil
	}
}

// unwrapURLError drops the *url.Error wrapper, whose message repeats the URL.
func unwrapURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
