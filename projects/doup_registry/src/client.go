package src

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
)

// DefaultUserAgent is the user agent sent without Options.UserAgent.
const DefaultUserAgent = "doup"

// Options configures a Client. Its zero value is usable.
type Options struct {
	// Logger gets the client's debug records & its warnings about credentials. Default: discarded.
	Logger *slog.Logger

	// UserAgent is sent with every request, eg: `doup/1.2.3`. Default: DefaultUserAgent.
	UserAgent string
}

// Client lists an image repository's tags & resolves a tag to its digest. Create one per run & share it: it reuses
// connections & each repository's authentication across calls, & is safe for concurrent use.
type Client struct {
	logger *slog.Logger
	puller *remote.Puller
}

// internal holds what only tests change.
type internal struct {
	base    http.RoundTripper
	backoff *remote.Backoff
	keys    *keychain
}

// New creates a Client. It reads nothing, eg: the docker config, until its first call.
func New(options Options) *Client {
	return newClient(options, internal{})
}

func newClient(options Options, in internal) *Client {
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	userAgent := options.UserAgent
	if userAgent == "" {
		userAgent = DefaultUserAgent
	}
	base := in.base
	if base == nil {
		base = remote.DefaultTransport
	}
	keys := in.keys
	if keys == nil {
		keys = newKeychain(logger)
	}
	opts := []remote.Option{
		remote.WithAuthFromKeychain(keys),
		remote.WithTransport(loopbackOnlyHTTP{next: base}),
		remote.WithUserAgent(userAgent),
	}
	if in.backoff != nil {
		opts = append(opts, remote.WithRetryBackoff(*in.backoff))
	}
	puller, err := remote.NewPuller(opts...)
	if err != nil {
		// Only conflicting auth options fail, which New never passes.
		panic(err)
	}
	return &Client{logger: logger, puller: puller}
}

// ListTags returns every tag of repository, across every page, in the registry's order. repository is an image
// reference without a tag or digest, read as docker reads it.
func (c *Client) ListTags(ctx context.Context, repository string) (tags []string, err error) {
	call := startCall(ctx, c.logger, "list_tags", attrRepository.String(repository))
	defer func() { call.end(err, attrTagCount.Int(len(tags))) }()
	ctx = call.ctx

	repo, err := parseRepository(repository)
	if err != nil {
		return nil, err
	}
	tags, err = c.puller.List(ctx, repo)
	if err != nil {
		return nil, classify(ctx, repository, "", err)
	}
	if tags == nil {
		tags = []string{}
	}
	return tags, nil
}

// Resolve returns the digest repository's tag points at, the one docker pins `image@digest` to: an image index's for
// a multi-platform image.
func (c *Client) Resolve(ctx context.Context, repository, tag string) (digest string, err error) {
	call := startCall(ctx, c.logger, "resolve", attrRepository.String(repository), attrTag.String(tag))
	defer func() { call.end(err, attrDigest.String(digest)) }()
	ctx = call.ctx

	ref, err := parseTag(repository, tag)
	if err != nil {
		return "", err
	}
	// HEAD is free against Docker Hub's pull rate limit.
	descriptor, err := c.puller.Head(ctx, ref)
	if err == nil {
		return descriptor.Digest.String(), nil
	}
	// A HEAD failing with a status would fail alike as a GET. One failing without, eg: as the registry left out
	// `Docker-Content-Digest`, is retried as a GET, whose digest is the manifest's bytes'.
	var transportErr *transport.Error
	if errors.As(err, &transportErr) || ctx.Err() != nil {
		return "", classify(ctx, repository, tag, err)
	}
	fetched, err := c.puller.Get(ctx, ref)
	if err != nil {
		return "", classify(ctx, repository, tag, err)
	}
	return fetched.Digest.String(), nil
}

// Labels returns the labels of the image repository's tag points at, from its config. For an image index it reads the
// first image's, as every platform of an image built together has the same labels. An image without labels gives an
// empty map, never nil.
func (c *Client) Labels(ctx context.Context, repository, tag string) (labels map[string]string, err error) {
	call := startCall(ctx, c.logger, "labels", attrRepository.String(repository), attrTag.String(tag))
	defer func() { call.end(err) }()
	ctx = call.ctx

	ref, err := parseTag(repository, tag)
	if err != nil {
		return nil, err
	}
	fetched, err := c.puller.Get(ctx, ref)
	if err != nil {
		return nil, classify(ctx, repository, tag, err)
	}
	image, err := firstImage(fetched)
	if err != nil {
		return nil, classify(ctx, repository, tag, err)
	}
	config, err := image.ConfigFile()
	if err != nil {
		return nil, classify(ctx, repository, tag, err)
	}
	labels = map[string]string{}
	maps.Copy(labels, config.Config.Labels)
	return labels, nil
}

// firstImage is the image a descriptor is, or an index's first.
func firstImage(descriptor *remote.Descriptor) (v1.Image, error) {
	if !descriptor.MediaType.IsIndex() {
		return descriptor.Image()
	}
	index, err := descriptor.ImageIndex()
	if err != nil {
		return nil, err
	}
	manifest, err := index.IndexManifest()
	if err != nil {
		return nil, err
	}
	for _, entry := range manifest.Manifests {
		if entry.MediaType.IsImage() {
			return index.Image(entry.Digest)
		}
	}
	return nil, errors.New("the image index has no image")
}
