package tests

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const secondaryLimitDocs = "https://docs.github.com/rest/overview/rate-limits-for-the-rest-api#about-secondary-rate-limits"

// Scenario: Pull request opened since the last listing.
//
// Every read asks caches to revalidate, which is all the plugin can do: that the proxy then revalidates rather than
// serves its stored copy is doup_proxy's "no-cache" scenario, see TestStaleResponsesAreRevalidated.
func TestPullRequestOpenedSinceTheLastListing(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addBranch("doup/cargo/serde", &fakeComparison{Emails: []string{"bot@doup.dev"}})
	plugin := start(t, fake.env())
	assert.Empty(t, listOpen(t, plugin, "doup/"))
	fake.addPR(fakePR{Head: "doup/cargo/serde"})
	assert.Len(t, listOpen(t, plugin, "doup/"), 1)
	_, err := plugin.ListClosedPrs(t.Context(), doupplugin.ListClosedPrsParams{HeadBranches: []string{"doup/x"}})
	require.NoError(t, err)
	_, err = plugin.InspectBranches(t.Context(), doupplugin.InspectBranchesParams{HeadBranchPrefix: "doup/"})
	require.NoError(t, err)
	_, err = plugin.ClosePr(t.Context(), doupplugin.ClosePrParams{Number: 1, Comment: ptr("closing")})
	require.NoError(t, err)

	for _, request := range fake.recorded() {
		want := ""
		if request.Method == http.MethodGet {
			want = "no-cache"
		}
		assert.Equal(t, want, request.Header.Get("Cache-Control"), "%s %s", request.Method, request.URL.Path)
	}
}

// Scenario: Many branches.
func TestManyBranches(t *testing.T) {
	fake := newFakeGitHub(t, "")
	branches := []string{}
	for i := range 50 {
		name := fmt.Sprintf("doup/cargo/dep-%02d", i)
		branches = append(branches, name)
		fake.addBranch(name, &fakeComparison{Emails: []string{"bot@doup.dev"}})
	}
	fake.update(func(f *fakeGitHub) { f.delay = 10 * time.Millisecond })
	plugin := start(t, fake.env())

	var wg sync.WaitGroup
	wg.Go(func() {
		inspected, err := plugin.InspectBranches(t.Context(), doupplugin.InspectBranchesParams{HeadBranchPrefix: "doup/"})
		assert.NoError(t, err)
		assert.Len(t, inspected.Branches, 50)
	})
	wg.Go(func() {
		_, err := plugin.ListClosedPrs(t.Context(), doupplugin.ListClosedPrsParams{HeadBranches: branches})
		assert.NoError(t, err)
	})
	wg.Wait()
	assert.Equal(t, 4, fake.peakInFlight())
	assert.Len(t, fake.recorded(), 3+50+50)
}

// secondaryLimit answers the first n requests with a secondary rate limit & retryAfter, if it isn't empty.
func secondaryLimit(f *fakeGitHub, n int, retryAfter string) {
	answered := 0
	f.intercept = func(w http.ResponseWriter, _ *http.Request) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		if answered == n {
			return false
		}
		answered++
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		f.answer(w, http.StatusForbidden, map[string]any{
			"message": "You have exceeded a secondary rate limit.", "documentation_url": secondaryLimitDocs,
		})
		return true
	}
}

// Scenario: Retried.
func TestRetried(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.update(func(f *fakeGitHub) { secondaryLimit(f, 1, "1") })
	plugin := start(t, fake.env())
	started := time.Now()
	pr, err := plugin.CreatePr(t.Context(), doupplugin.CreatePrParams{HeadBranch: "doup/cargo/serde", Content: content()})
	require.NoError(t, err)
	assert.Equal(t, int64(1), pr.Number)
	assert.GreaterOrEqual(t, time.Since(started), time.Second)
	requests := fake.recorded()
	require.Len(t, requests, 2)
	assert.Equal(t, "POST", requests[1].Method)

	warned := func(r logRecord) bool { return r.Level == doupplugin.PlatformHostLogLevelWarn }
	assert.True(t, slices.ContainsFunc(plugin.host.eventually(warned), warned), "each retry is logged at warn")
}

// Scenario: Wait too long.
func TestWaitTooLong(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.update(func(f *fakeGitHub) { secondaryLimit(f, 1, "600") })
	plugin := start(t, fake.env())
	started := time.Now()
	_, err := plugin.CreatePr(t.Context(), doupplugin.CreatePrParams{HeadBranch: "doup/cargo/serde", Content: content()})
	_, got := causes(t, err, doupplugin.ErrHTTP)
	assert.Contains(t, got[0], "rate limited the plugin")
	assert.Less(t, time.Since(started), 10*time.Second)
	assert.Len(t, fake.recorded(), 1)
}

// Scenario: Limit used up.
func TestLimitUsedUp(t *testing.T) {
	fake := newFakeGitHub(t, "")
	reset := time.Now().Add(20 * time.Minute).Truncate(time.Second)
	fake.update(func(f *fakeGitHub) {
		f.intercept = func(w http.ResponseWriter, _ *http.Request) bool {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
			f.answer(w, http.StatusForbidden, map[string]any{"message": "API rate limit exceeded"})
			return true
		}
	})
	plugin := start(t, fake.env())
	for range 2 {
		_, err := plugin.ListOpenPrs(t.Context(), doupplugin.ListOpenPrsParams{HeadBranchPrefix: "doup/"})
		_, got := causes(t, err, doupplugin.ErrHTTP)
		assert.Contains(t, got[0], reset.UTC().Format(time.RFC3339))
	}
	assert.Len(t, fake.recorded(), 1, "the second call never reaches GitHub")
}

// Scenario: User agent.
func TestUserAgent(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, fake.env())
	listOpen(t, plugin, "doup/")
	for _, request := range fake.recorded() {
		assert.Equal(t, "doup-platform-github/1.2.3", request.Header.Get("User-Agent"))
	}
}

// Scenario: Token echoed in an error.
func TestTokenEchoedInAnError(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.update(func(f *fakeGitHub) {
		f.intercept = func(w http.ResponseWriter, r *http.Request) bool {
			assert.NotContains(t, r.URL.String(), fakeToken)
			f.answer(w, http.StatusInternalServerError, map[string]any{
				"message": "Unexpected header Authorization: Bearer " + fakeToken,
			})
			return true
		}
	})
	plugin := start(t, fake.env())
	_, err := plugin.InspectBranches(t.Context(), doupplugin.InspectBranchesParams{HeadBranchPrefix: "doup/"})
	var rpcErr *doupjsonrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	_, got := causes(t, err, doupplugin.ErrHTTP)
	assert.Contains(t, got[0], "Unexpected header Authorization: Bearer ***")
	assert.NotContains(t, string(rpcErr.Data)+rpcErr.Message, fakeToken)
	records := plugin.host.eventually(func(logRecord) bool { return true })
	require.NotEmpty(t, records)
	for _, record := range records {
		assert.NotContains(t, fmt.Sprint(record), fakeToken)
	}
	assert.NotContains(t, plugin.stderr.String(), fakeToken)
}

// Scenario: Debug record.
func TestDebugRecord(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, fake.env())
	traceparent := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	ctx := doupjsonrpc.WithMeta(t.Context(), doupjsonrpc.Meta{Traceparent: traceparent})
	_, err := plugin.ListOpenPrs(ctx, doupplugin.ListOpenPrsParams{HeadBranchPrefix: "doup/"})
	require.NoError(t, err)

	records := plugin.host.eventually(func(logRecord) bool { return true })
	require.Len(t, records, 1)
	record := records[0]
	assert.Equal(t, doupplugin.PlatformHostLogLevelDebug, record.Level)
	assert.Equal(t, traceparent, record.Traceparent)
	assert.Equal(t, "GET", record.Attributes["method"])
	assert.Equal(t, "/repos/acme/app/pulls", record.Attributes["path"])
	assert.EqualValues(t, 200, record.Attributes["status"])
	assert.NotEmpty(t, record.Attributes["duration"])
}
