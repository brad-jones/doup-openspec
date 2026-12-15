package src

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
)

// InvalidReferenceError is a repository or tag that can't be read, or a repository with a tag or digest. It is found
// before any request is made.
type InvalidReferenceError struct {
	Repository string
	Tag        string
	Err        error
}

func (e *InvalidReferenceError) Error() string {
	return fmt.Sprintf("invalid reference %q: %v", reference(e.Repository, e.Tag), e.Err)
}

func (e *InvalidReferenceError) Unwrap() error { return e.Err }

// UnauthorizedError is a registry, or its token service, refusing access (`401` or `403`). Some registries (eg:
// ghcr.io) answer a repository that doesn't exist, or isn't public, this way too.
type UnauthorizedError struct {
	Repository string
	Tag        string
	Err        error
}

func (e *UnauthorizedError) Error() string {
	return fmt.Sprintf("unauthorized to read %s: the registry refused the credentials, or the repository may not exist "+
		"or may not be public (`docker login` gives credentials): %v", reference(e.Repository, e.Tag), e.Err)
}

func (e *UnauthorizedError) Unwrap() error { return e.Err }

// NotFoundError is a repository or tag the registry doesn't have.
type NotFoundError struct {
	Repository string
	Tag        string
	Err        error
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("%s not found: %v", reference(e.Repository, e.Tag), e.Err)
}

func (e *NotFoundError) Unwrap() error { return e.Err }

// RequestError is any other failure: the network, an unexpected status or answer, or plain HTTP being refused.
type RequestError struct {
	Repository string
	Tag        string
	Err        error
}

func (e *RequestError) Error() string {
	if e.Tag == "" {
		return fmt.Sprintf("failed to list the tags of %s: %v", e.Repository, e.Err)
	}
	return fmt.Sprintf("failed to resolve %s: %v", reference(e.Repository, e.Tag), e.Err)
}

func (e *RequestError) Unwrap() error { return e.Err }

// reference is repository & tag as one reference, for messages.
func reference(repository, tag string) string {
	if tag == "" {
		return repository
	}
	return repository + ":" + tag
}

// classify maps a failed call's err onto this module's errors. A done ctx wins, so a cancelled call always fails with
// its context's error.
func classify(ctx context.Context, repository, tag string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%s: %w", reference(repository, tag), ctxErr)
	}
	var transportErr *transport.Error
	if errors.As(err, &transportErr) {
		switch {
		case transportErr.StatusCode == http.StatusUnauthorized || transportErr.StatusCode == http.StatusForbidden:
			return &UnauthorizedError{Repository: repository, Tag: tag, Err: err}
		case transportErr.StatusCode == http.StatusNotFound || hasCode(transportErr,
			transport.NameUnknownErrorCode, transport.ManifestUnknownErrorCode):
			return &NotFoundError{Repository: repository, Tag: tag, Err: err}
		}
	}
	return &RequestError{Repository: repository, Tag: tag, Err: err}
}

// hasCode reports whether err carries any of codes.
func hasCode(err *transport.Error, codes ...transport.ErrorCode) bool {
	for _, diagnostic := range err.Errors {
		for _, code := range codes {
			if diagnostic.Code == code {
				return true
			}
		}
	}
	return false
}
