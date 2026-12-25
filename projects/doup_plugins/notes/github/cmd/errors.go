package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v94/github"
)

// masked is the text the token is replaced with wherever GitHub, or a server between, echoes it.
const masked = "***"

// failer turns failures into the plugin errors calls are answered with. It knows the token so that no error ever holds
// it.
type failer struct {
	token string
}

// fail returns an error of kind whose message is message & whose causes are causes, with the token masked.
func (f failer) fail(kind *doupjsonrpc.Error, message string, causes ...string) error {
	for i, cause := range causes {
		causes[i] = f.mask(cause)
	}
	return sdk.NewError(kind, f.mask(message), chain(causes))
}

func (f failer) mask(text string) string {
	if f.token == "" {
		return text
	}
	return strings.ReplaceAll(text, f.token, masked)
}

// notFound is whether err is GitHub answering that something doesn't exist.
func notFound(err error) bool {
	var response *github.ErrorResponse
	return errors.As(err, &response) && response.Response != nil && response.Response.StatusCode == http.StatusNotFound
}

// githubError maps err, from a request to GitHub, onto a plugin error whose message is message & whose causes say what
// GitHub answered.
func (f failer) githubError(message string, err error) error {
	var rateLimit *github.RateLimitError
	var secondary *github.AbuseRateLimitError
	var response *github.ErrorResponse
	var syntax *json.SyntaxError
	var unmarshal *json.UnmarshalTypeError
	switch {
	case errors.As(err, &rateLimit):
		reset := rateLimit.Rate.Reset.UTC().Format(time.RFC3339)
		return f.fail(sdk.ErrHTTP, message, "GitHub's rate limit is used up until "+reset, rateLimit.Message)
	case errors.As(err, &secondary):
		return f.fail(sdk.ErrHTTP, message, "GitHub rate limited the plugin with a secondary rate limit", secondary.Error())
	case errors.As(err, &response):
		status := 0
		if response.Response != nil {
			status = response.Response.StatusCode
		}
		return f.fail(sdk.ErrHTTP, message, strings.TrimSpace(fmt.Sprintf("%d %s", status, response.Message)))
	case errors.As(err, &syntax), errors.As(err, &unmarshal):
		return f.fail(sdk.ErrInvalidResponse, message, "GitHub's answer can't be understood", err.Error())
	default:
		return f.fail(sdk.ErrHTTP, message, sdk.Causes(err)...)
	}
}

// chain is an error whose unwrap chain has one error per cause, outermost first, as sdk.Causes reads them back.
func chain(causes []string) error {
	var err error
	for i := len(causes) - 1; i >= 0; i-- {
		if err == nil {
			err = errors.New(causes[i])
		} else {
			err = fmt.Errorf("%s: %w", causes[i], err)
		}
	}
	return err
}
