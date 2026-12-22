package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v93/github"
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
	return doupplugin.NewError(kind, message, chain(causes))
}

// mask is text with every occurrence of the token replaced, so it can be reported or logged.
func (f failer) mask(text string) string {
	if f.token == "" {
		return text
	}
	return strings.ReplaceAll(text, f.token, masked)
}

// githubError maps err, from a request to GitHub, onto a plugin error whose message is message, eg: "failed to create
// the pull request", & whose causes say what GitHub answered.
func (f failer) githubError(message string, err error) error {
	var rateLimit *github.RateLimitError
	var secondary *github.AbuseRateLimitError
	var response *github.ErrorResponse
	var syntax *json.SyntaxError
	var unmarshal *json.UnmarshalTypeError
	switch {
	case errors.As(err, &rateLimit):
		reset := rateLimit.Rate.Reset.UTC().Format(time.RFC3339)
		return f.fail(doupplugin.ErrHTTP, message,
			"GitHub's rate limit is used up until "+reset, rateLimit.Message)
	case errors.As(err, &secondary):
		return f.fail(doupplugin.ErrHTTP, message,
			"GitHub rate limited the plugin with a secondary rate limit", secondary.Error())
	case errors.As(err, &response):
		kind := doupplugin.ErrHTTP
		switch statusOf(response) {
		case http.StatusNotFound:
			kind = doupplugin.ErrNotFound
		case http.StatusUnprocessableEntity:
			kind = doupplugin.ErrInvalidInput
		}
		return f.fail(kind, message, describe(response)...)
	case errors.As(err, &syntax), errors.As(err, &unmarshal):
		return f.fail(doupplugin.ErrInvalidResponse, message, "GitHub's answer can't be understood", err.Error())
	default:
		return f.fail(doupplugin.ErrHTTP, message, doupplugin.Causes(err)...)
	}
}

// describe says what GitHub answered: the request, the status & GitHub's message, then each of its error details.
func describe(response *github.ErrorResponse) []string {
	head := fmt.Sprintf("%d %s", statusOf(response), response.Message)
	if response.Response != nil && response.Response.Request != nil {
		req := response.Response.Request
		head = fmt.Sprintf("%s %s: %s", req.Method, req.URL.Path, head)
	}
	causes := []string{strings.TrimSpace(head)}
	for _, detail := range response.Errors {
		switch {
		case detail.Message != "":
			causes = append(causes, detail.Message)
		case detail.Code != "":
			causes = append(causes, strings.Trim(detail.Resource+"."+detail.Field, ".")+" "+detail.Code)
		}
	}
	return causes
}

func statusOf(response *github.ErrorResponse) int {
	if response.Response == nil {
		return 0
	}
	return response.Response.StatusCode
}

// chain is an error whose unwrap chain has one error per cause, outermost first, as doupplugin.Causes reads them back.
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
