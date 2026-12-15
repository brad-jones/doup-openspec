// Package doupregistry lists an OCI image repository's tags & resolves a tag to its digest, which is all `doup lock`
// needs from a registry. It authenticates with the docker config's credentials, as images are pulled. See README.md.
package doupregistry

import (
	"github.com/brad-jones/doup-openspec/projects/doup_registry/src"
)

// DefaultUserAgent is the user agent sent without Options.UserAgent.
const DefaultUserAgent = src.DefaultUserAgent

type (
	Options = src.Options
	Client  = src.Client

	InvalidReferenceError = src.InvalidReferenceError
	UnauthorizedError     = src.UnauthorizedError
	NotFoundError         = src.NotFoundError
	RequestError          = src.RequestError
	PlainHTTPRefusedError = src.PlainHTTPRefusedError
)

// New creates a Client. Create one per run & share it: it reuses connections & each repository's authentication
// across calls, & is safe for concurrent use.
func New(options Options) *Client {
	return src.New(options)
}
