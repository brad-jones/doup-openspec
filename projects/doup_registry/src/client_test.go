package src

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"sync/atomic"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListTagsEveryPage(t *testing.T) {
	host := startRegistry(t, withLinkHeader)
	repository := host + "/acme/plugin"
	tags := make([]string, 2500)
	for i := range tags {
		tags[i] = fmt.Sprintf("1.0.%04d", i)
	}
	tagImages(t, repository, tags)

	got, err := testClient(nil, nil).ListTags(context.Background(), repository)
	require.NoError(t, err)
	sort.Strings(got)
	assert.Equal(t, tags, got)
}

func TestListTagsNone(t *testing.T) {
	host := startRegistry(t, nil)
	repository := host + "/acme/plugin"
	pushImage(t, repository, "1.0.0")
	// Deleting its only tag leaves a repository the registry knows, without tags.
	ref, err := name.NewTag(repository + ":1.0.0")
	require.NoError(t, err)
	require.NoError(t, remote.Delete(ref))

	got, err := testClient(nil, nil).ListTags(context.Background(), repository)
	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Empty(t, got)
}

func TestListTagsInvalidRepository(t *testing.T) {
	counter := &requests{}
	host := startRegistry(t, counter.wrap)
	repository := host + "/acme/doup-npm:1.2.3"

	_, err := testClient(nil, nil).ListTags(context.Background(), repository)
	var invalid *InvalidReferenceError
	require.ErrorAs(t, err, &invalid)
	assert.Contains(t, err.Error(), repository)
	assert.Zero(t, counter.count(), "no request is made")
}

func TestResolveMultiPlatformIndex(t *testing.T) {
	host := startRegistry(t, nil)
	repository := host + "/acme/plugin"
	want := pushIndex(t, repository, "1.0.0")

	got, err := testClient(nil, nil).Resolve(context.Background(), repository, "1.0.0")
	require.NoError(t, err)
	assert.Equal(t, want, got, "the index's digest, not one platform's")
}

func TestResolveSingleManifest(t *testing.T) {
	host := startRegistry(t, nil)
	repository := host + "/acme/plugin"
	want := pushImage(t, repository, "1.0.0")

	got, err := testClient(nil, nil).Resolve(context.Background(), repository, "1.0.0")
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestResolveWithoutDigestHeader(t *testing.T) {
	host := startRegistry(t, withoutDigestHeader)
	repository := host + "/acme/plugin"
	pushIndex(t, repository, "1.0.0")

	got, err := testClient(nil, nil).Resolve(context.Background(), repository, "1.0.0")
	require.NoError(t, err)

	// The digest is the sha256 of the manifest's exact bytes, as served.
	response, err := http.Get("http://" + host + "/v2/acme/plugin/manifests/1.0.0")
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	sum := sha256.Sum256(body)
	assert.Equal(t, "sha256:"+hex.EncodeToString(sum[:]), got)
}

func TestResolveInvalidTag(t *testing.T) {
	counter := &requests{}
	host := startRegistry(t, counter.wrap)
	_, err := testClient(nil, nil).Resolve(context.Background(), host+"/acme/plugin", "^1.2")
	var invalid *InvalidReferenceError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "^1.2", invalid.Tag)
	assert.Zero(t, counter.count(), "no request is made")
}

func TestResolveMissingTag(t *testing.T) {
	host := startRegistry(t, nil)
	repository := host + "/acme/plugin"
	pushImage(t, repository, "1.0.0")

	_, err := testClient(nil, nil).Resolve(context.Background(), repository, "9.9.9")
	var notFound *NotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Contains(t, err.Error(), repository+":9.9.9")
}

func TestUnreachableRegistry(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	host := listener.Addr().String()
	require.NoError(t, listener.Close())

	_, err = testClient(nil, nil).ListTags(context.Background(), host+"/acme/plugin")
	var request *RequestError
	require.ErrorAs(t, err, &request)
	assert.Contains(t, err.Error(), host+"/acme/plugin")
	var netErr *net.OpError
	assert.ErrorAs(t, err, &netErr, "holds the network error")
}

func TestTransientFailureIsRetried(t *testing.T) {
	failure := &failOnce{status: http.StatusServiceUnavailable}
	host := startRegistry(t, failure.wrap)
	repository := host + "/acme/plugin"
	want := pushImage(t, repository, "1.0.0")
	failure.armed.Store(true)

	got, err := testClient(nil, nil).Resolve(context.Background(), repository, "1.0.0")
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.True(t, failure.failed.Load(), "the registry did fail once")
}

func TestCancelledCall(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	counter := &requests{}
	host := startRegistry(t, func(next http.Handler) http.Handler {
		return counter.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cancel() // The call is cancelled while its first request is in flight.
			next.ServeHTTP(w, r)
		}))
	})

	_, err := testClient(nil, nil).Resolve(ctx, host+"/acme/plugin", "1.0.0")
	assert.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, counter.count(), "no further request is made")
}

func TestPrivateNetworkRegistryWithoutTLS(t *testing.T) {
	base := &recorder{}
	backoff := fastBackoff
	client := newClient(Options{}, internal{base: base, backoff: &backoff, keys: anonymousKeys(nil)})

	_, err := client.ListTags(context.Background(), "10.0.0.5:5000/acme/plugin")
	var request *RequestError
	require.ErrorAs(t, err, &request)
	for _, url := range base.sent() {
		assert.NotContains(t, url, "http://10.0.0.5", "no plain HTTP request is sent")
	}
	assert.NotEmpty(t, base.sent(), "HTTPS was tried")
}

func TestNewDefaults(t *testing.T) {
	var agent atomic.Value
	host := startRegistry(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			agent.Store(r.UserAgent())
			next.ServeHTTP(w, r)
		})
	})
	repository := host + "/acme/plugin"
	pushImage(t, repository, "1.0.0")

	t.Setenv("DOCKER_CONFIG", t.TempDir())
	_, err := New(Options{UserAgent: "doup/1.2.3"}).ListTags(context.Background(), repository)
	require.NoError(t, err)
	assert.Contains(t, agent.Load(), "doup/1.2.3")
}

func TestLabelsOfImage(t *testing.T) {
	host := startRegistry(t, nil)
	repository := host + "/acme/plugin"
	pushLabelled(
		t,
		repository,
		"1.0.0",
		map[string]string{"org.opencontainers.image.source": "https://github.com/acme/plugin"},
	)

	got, err := testClient(nil, nil).Labels(context.Background(), repository, "1.0.0")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"org.opencontainers.image.source": "https://github.com/acme/plugin"}, got)
}

func TestLabelsOfIndexAreTheFirstImages(t *testing.T) {
	host := startRegistry(t, nil)
	repository := host + "/acme/plugin"
	labels := map[string]string{"a": "b"}
	index := mutate.AppendManifests(
		empty.Index,
		mutate.IndexAddendum{
			Add:        labelled(t, labels),
			Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "amd64"}},
		},
		mutate.IndexAddendum{
			Add:        labelled(t, labels),
			Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}},
		},
	)
	require.NoError(t, remote.WriteIndex(mustTag(t, repository+":1.0.0"), index))

	got, err := testClient(nil, nil).Labels(context.Background(), repository, "1.0.0")
	require.NoError(t, err)
	assert.Equal(t, labels, got)
}

func TestLabelsWithoutLabels(t *testing.T) {
	host := startRegistry(t, nil)
	repository := host + "/acme/plugin"
	pushImage(t, repository, "1.0.0")

	got, err := testClient(nil, nil).Labels(context.Background(), repository, "1.0.0")
	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Empty(t, got)
}

func TestLabelsOfMissingTag(t *testing.T) {
	host := startRegistry(t, nil)
	pushImage(t, host+"/acme/plugin", "1.0.0")

	_, err := testClient(nil, nil).Labels(context.Background(), host+"/acme/plugin", "2.0.0")
	var notFound *NotFoundError
	require.ErrorAs(t, err, &notFound)
}
