package src

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testUser     = "robot"
	testPassword = "pa55w0rd-never-shown"
	testToken    = "t0ken-never-shown"
)

// privateRegistry starts a registry behind auth, pushing repository's fixtures through it with the right token first.
func privateRegistry(t *testing.T, auth *tokenAuth, push func(repository string)) (string, string) {
	t.Helper()
	var bypass atomic.Bool
	host := startRegistry(t, func(next http.Handler) http.Handler {
		guarded := auth.wrap(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if bypass.Load() {
				next.ServeHTTP(w, r)
				return
			}
			guarded.ServeHTTP(w, r)
		})
	})
	repository := host + "/acme/private"
	bypass.Store(true)
	push(repository)
	bypass.Store(false)
	return host, repository
}

func TestOneTokenPerRepository(t *testing.T) {
	auth := &tokenAuth{user: testUser, password: testPassword, token: testToken}
	var tags []string
	host, repository := privateRegistry(t, auth, func(repository string) {
		tags = []string{"1.0.0", "1.1.0", "1.2.0"}
		tagImages(t, repository, tags)
	})
	client := testClient(nil, staticKeys(nil, host, testUser, testPassword))

	listed, err := client.ListTags(context.Background(), repository)
	require.NoError(t, err)
	assert.ElementsMatch(t, tags, listed)
	for _, tag := range tags {
		_, err := client.Resolve(context.Background(), repository, tag)
		require.NoError(t, err)
	}

	assert.EqualValues(t, 1, auth.tokens.Load(), "the token service is asked once")
	assert.Equal(t, []string{"repository:acme/private:pull"}, auth.scopes, "pull access to that repository only")
}

func TestFailedAuthenticationIsRetried(t *testing.T) {
	auth := &tokenAuth{user: testUser, password: testPassword, token: testToken, failFirst: true}
	host, repository := privateRegistry(t, auth, func(repository string) { pushImage(t, repository, "1.0.0") })
	client := testClient(nil, staticKeys(nil, host, testUser, testPassword))

	_, err := client.Resolve(context.Background(), repository, "1.0.0")
	var unauthorized *UnauthorizedError
	require.ErrorAs(t, err, &unauthorized)

	_, err = client.Resolve(context.Background(), repository, "1.0.0")
	require.NoError(t, err, "the next call authenticates again")
	assert.EqualValues(t, 2, auth.tokens.Load())
}

func TestConcurrentResolves(t *testing.T) {
	auth := &tokenAuth{user: testUser, password: testPassword, token: testToken}
	tags := make([]string, 10)
	for i := range tags {
		tags[i] = fmt.Sprintf("1.%d.0", i)
	}
	want := map[string]string{}
	host, repository := privateRegistry(t, auth, func(repository string) {
		for _, tag := range tags {
			want[tag] = pushImage(t, repository, tag)
		}
	})
	client := testClient(nil, staticKeys(nil, host, testUser, testPassword))

	var wg sync.WaitGroup
	got := make([]string, len(tags))
	errs := make([]error, len(tags))
	for i, tag := range tags {
		wg.Go(func() { got[i], errs[i] = client.Resolve(context.Background(), repository, tag) })
	}
	wg.Wait()
	for i, tag := range tags {
		require.NoError(t, errs[i])
		assert.Equal(t, want[tag], got[i])
	}
	assert.EqualValues(t, 1, auth.tokens.Load(), "the authentication is shared")
}

func TestRefusedCredentialsNeverLeak(t *testing.T) {
	spans := recordSpans(t)
	logger, logs := debugLogger()
	auth := &tokenAuth{user: testUser, password: "the-right-one", token: testToken}
	host, repository := privateRegistry(t, auth, func(repository string) { pushImage(t, repository, "1.0.0") })
	client := testClient(logger, staticKeys(logger, host, testUser, testPassword))

	_, err := client.Resolve(context.Background(), repository, "1.0.0")
	var unauthorized *UnauthorizedError
	require.ErrorAs(t, err, &unauthorized)

	var chain []string
	for cause := error(err); cause != nil; cause = errors.Unwrap(cause) {
		chain = append(chain, cause.Error())
	}
	var recorded []string
	for _, span := range spans.GetSpans() {
		recorded = append(recorded, span.Status.Description)
		for _, event := range span.Events {
			for _, attr := range event.Attributes {
				recorded = append(recorded, attr.Value.String())
			}
		}
		for _, attr := range span.Attributes {
			recorded = append(recorded, attr.Value.String())
		}
	}
	everything := strings.Join(append(append(chain, recorded...), logs.String()), "\n")
	assert.NotContains(t, everything, testPassword)
	assert.NotContains(t, everything, testToken)
	assert.NotEmpty(t, logs.String(), "the failure was logged")
}
