package src

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testURL = "https://example.com/a"

func getRequest(t *testing.T, header ...string) *http.Request {
	t.Helper()
	return &http.Request{Method: http.MethodGet, URL: must(url.Parse(testURL)), Header: headers(header...)}
}

func storedPolicy(t *testing.T, req *http.Request, header ...string) *cachePolicy {
	t.Helper()
	policy, ok := newCachePolicy(req, http.StatusOK, headers(header...), time.Now(), false)
	require.True(t, ok, "expected the response to be storable")
	return policy
}

func TestOnlySharedCacheableResponsesAreStorable(t *testing.T) {
	for _, header := range [][]string{
		{"Cache-Control", "no-store"},
		{"Cache-Control", "private, max-age=60"},
		{"Cache-Control", "max-age=60", "Vary", "*"},
	} {
		_, ok := newCachePolicy(getRequest(t), http.StatusOK, headers(header...), time.Now(), false)
		assert.False(t, ok, header)
	}
	_, ok := newCachePolicy(getRequest(t, "Cache-Control", "no-store"), http.StatusOK, headers(), time.Now(), false)
	assert.False(t, ok, "the request said no-store")

	// Requests carrying credentials are only stored when the response explicitly allows a shared cache to.
	authorized := getRequest(t, "Authorization", "Bearer x")
	_, ok = newCachePolicy(authorized, http.StatusOK, headers("Cache-Control", "max-age=60"), time.Now(), false)
	assert.False(t, ok)
	storedPolicy(t, authorized, "Cache-Control", "public, max-age=60")
	storedPolicy(t, authorized, "Cache-Control", "s-maxage=60")
}

// A partition of requests carrying secrets follows a private cache's rules, as only the same secrets read it.
func TestPrivateResponsesAreStorableInAPrivatePartition(t *testing.T) {
	authorized := getRequest(t, "Authorization", "Bearer doup-secret-0123")
	_, ok := newCachePolicy(authorized, http.StatusOK, headers("Cache-Control", "private, max-age=60"), time.Now(),
		true)
	assert.True(t, ok)
	_, ok = newCachePolicy(authorized, http.StatusOK, headers("Cache-Control", "max-age=60"), time.Now(), true)
	assert.True(t, ok)
	_, ok = newCachePolicy(authorized, http.StatusOK, headers("Cache-Control", "no-store"), time.Now(), true)
	assert.False(t, ok)
}

func TestFreshnessComesFromTheResponse(t *testing.T) {
	policy := storedPolicy(t, getRequest(t), "Cache-Control", "max-age=60", "Age", "10")
	now := policy.ResponseTime
	assert.Equal(t, 50*time.Second, policy.timeToLive(now))
	assert.True(t, policy.fresh(getRequest(t), now))
	assert.False(t, policy.fresh(getRequest(t), now.Add(51*time.Second)))
	assert.Equal(t, "40", policy.responseHeader(now.Add(30*time.Second)).Get("Age"))

	assert.Zero(t, storedPolicy(t, getRequest(t), "Cache-Control", "no-cache, max-age=60").timeToLive(now))
	assert.False(t, storedPolicy(t, getRequest(t), "Cache-Control", "no-cache, max-age=60").fresh(getRequest(t), now))
	assert.True(t, storedPolicy(t, getRequest(t), "Cache-Control", "s-maxage=60, max-age=0").fresh(getRequest(t), now))
}

func TestRequestDirectivesAreHonoured(t *testing.T) {
	policy := storedPolicy(t, getRequest(t), "Cache-Control", "max-age=60")
	now := policy.ResponseTime
	assert.False(t, policy.fresh(getRequest(t, "Cache-Control", "no-cache"), now))
	assert.False(t, policy.fresh(getRequest(t, "Pragma", "no-cache"), now))
	assert.False(t, policy.fresh(getRequest(t, "Cache-Control", "max-age=10"), now.Add(20*time.Second)))
	assert.False(t, policy.fresh(getRequest(t, "Cache-Control", "min-fresh=50"), now.Add(20*time.Second)))
	assert.True(t, policy.fresh(getRequest(t, "Cache-Control", "max-stale=30"), now.Add(70*time.Second)))
	assert.False(t, policy.fresh(getRequest(t, "Cache-Control", "max-stale=5"), now.Add(70*time.Second)))
	assert.True(t, policy.fresh(getRequest(t, "Cache-Control", "max-stale"), now.Add(time.Hour)))

	strict := storedPolicy(t, getRequest(t), "Cache-Control", "max-age=60, must-revalidate")
	assert.False(t, strict.fresh(getRequest(t, "Cache-Control", "max-stale"), now.Add(time.Hour)))
}

func TestVaryMustMatch(t *testing.T) {
	policy := storedPolicy(t, getRequest(t, "Accept", "a, b"), "Cache-Control", "max-age=60", "Vary", "accept")
	assert.True(t, policy.matches(getRequest(t, "Accept", "a,b")))
	assert.False(t, policy.matches(getRequest(t, "Accept", "c")))
	assert.False(t, policy.matches(getRequest(t)))
	other := getRequest(t, "Accept", "a, b")
	other.URL = must(url.Parse("https://example.com/b"))
	assert.False(t, policy.matches(other))
}

func TestStaleResponsesAreRevalidatedWithTheirValidators(t *testing.T) {
	policy := storedPolicy(t, getRequest(t), "Cache-Control", "no-cache", "ETag", `"v1"`,
		"Last-Modified", "Mon, 01 Jan 2024 00:00:00 GMT", "Content-Length", "6", "X-Old", "1")
	assert.True(t, policy.revalidatable())
	assert.Equal(t, headers("If-None-Match", `"v1"`, "If-Modified-Since", "Mon, 01 Jan 2024 00:00:00 GMT"),
		policy.conditional())

	updated, ok := policy.revalidated(getRequest(t), http.StatusNotModified,
		headers("ETag", `W/"v1"`, "X-Old", "2", "Content-Length", "0"), time.Now(), false)
	require.True(t, ok)
	assert.Equal(t, "2", updated.Header.Get("X-Old"))
	assert.Equal(t, "6", updated.Header.Get("Content-Length"))

	_, ok = policy.revalidated(getRequest(t), http.StatusNotModified, headers("ETag", `"v2"`), time.Now(), false)
	assert.False(t, ok, "a different ETag")
	_, ok = policy.revalidated(getRequest(t), http.StatusOK, headers("ETag", `"v1"`), time.Now(), false)
	assert.False(t, ok, "not a 304")

	byDate := storedPolicy(
		t,
		getRequest(t),
		"Cache-Control",
		"no-cache",
		"Last-Modified",
		"Mon, 01 Jan 2024 00:00:00 GMT",
	)
	_, ok = byDate.revalidated(getRequest(t), http.StatusNotModified, headers(), time.Now(), false)
	assert.False(t, ok, "a 304 that doesn't repeat Last-Modified can't be matched to the stored response")
}

func TestOnlyExplicitDirectivesCountAsExplicitlyCacheable(t *testing.T) {
	assert.True(t, explicitlyCacheable(headers("Cache-Control", "no-transform, Public")))
	assert.True(t, explicitlyCacheable(headers("Cache-Control", "max-age=60")))
	assert.False(t, explicitlyCacheable(headers("ETag", `"1"`)))
	assert.False(t, explicitlyCacheable(headers("Cache-Control", "no-cache")))
}
