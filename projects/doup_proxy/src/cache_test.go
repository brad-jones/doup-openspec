package src

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	MiB          = 1024 * 1024
	githubToken  = "ghp_0123456789abcdefghijklmnopqrstuvwxyz"
	otherToken   = "ghp_ZYXWVUTSRQPONMLKJIHGFEDCBA9876543210zy"
	cachedPath   = "/repos/o/r"
	cacheControl = "Cache-Control"
)

// cacheEnv is a testEnv whose sessions share a cache in dir, with one destination.
type cacheEnv struct {
	*testEnv
	dir   string
	dest  *destination
	port  uint16
	calls atomic.Int32
	logs  bytes.Buffer
}

func newCacheEnv(t *testing.T, limits CacheLimits, respond func(w http.ResponseWriter, r *http.Request)) *cacheEnv {
	t.Helper()
	env := &cacheEnv{testEnv: newTestEnv(t), dir: t.TempDir()}
	env.dest = &destination{respond: func(w http.ResponseWriter, r *http.Request) {
		env.calls.Add(1)
		respond(w, r)
	}}
	env.port = env.server(env.dest, true)
	env.openCache(limits)
	return env
}

// openCache opens the cache on dir, as a new proxy would.
func (e *cacheEnv) openCache(limits CacheLimits) {
	e.t.Helper()
	logger := slog.New(slog.NewTextHandler(&e.logs, nil))
	e.deps.cache = must(OpenResponseCache(e.dir, limits, logger))
	e.deps.salt = must(cacheSalt(e.dir))
}

var bigCache = CacheLimits{MaxSize: 64 * MiB, MaxEntrySize: 8 * MiB}

// withToken opens a session holding value as github_token, if it isn't empty.
func (e *cacheEnv) withToken(id, value string) *Session {
	config := SessionConfig{ID: id, Cache: true}
	if value != "" {
		config.Secrets = []SecretConfig{{
			Name: "github_token", Hosts: rules(e.t, "api.example.com"),
			Value: SecretValue(value),
		}}
	}
	return e.session(config)
}

func (e *cacheEnv) get(session *Session, header http.Header) (*http.Response, string) {
	e.t.Helper()
	resp, body, err := e.send(session, http.MethodGet, SchemeHTTPS, "api.example.com", e.port, cachedPath, header, "")
	require.NoError(e.t, err)
	return resp, body
}

// getAs sends a GET carrying session's token, if it has one.
func (e *cacheEnv) getAs(session *Session) string {
	e.t.Helper()
	header := http.Header{}
	if placeholder, ok := session.Placeholders()["github_token"]; ok {
		header.Set("Authorization", "Bearer "+placeholder)
	}
	_, body := e.get(session, header)
	return e.lastReport().Cache + " " + body
}

func (e *cacheEnv) stats() CacheStats {
	return e.deps.cache.Stats()
}

func respondWith(body string, header ...string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i < len(header); i += 2 {
			w.Header().Add(header[i], header[i+1])
		}
		_, _ = io.WriteString(w, body)
	}
}

// Scenario: Second request is a hit
func TestShareableResponsesAreCached(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("left-pad", cacheControl, "max-age=300"))
	assert.Equal(t, "miss left-pad", env.getAs(env.withToken("a", "")))
	assert.Equal(t, "hit left-pad", env.getAs(env.withToken("b", "")))
	assert.Equal(t, int32(1), env.calls.Load())
}

// Scenario: Not cacheable
func TestNoStoreIsNeverStored(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("x", cacheControl, "no-store"))
	env.getAs(env.withToken("a", ""))
	assert.Equal(t, "miss x", env.getAs(env.withToken("b", "")))
	assert.Zero(t, env.stats().Entries)
}

// Scenario: Same token, another session
func TestAResponseIsSharedWithTheSameSecret(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("repo", cacheControl, "private, max-age=300"))
	assert.Equal(t, "miss repo", env.getAs(env.withToken("b", githubToken)))
	assert.Equal(t, "hit repo", env.getAs(env.withToken("c", githubToken)))
}

// Scenario: Without the token
func TestAResponseIsNeverServedWithoutItsSecret(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("repo", cacheControl, "public, max-age=300"))
	env.getAs(env.withToken("b", githubToken))
	assert.Equal(t, "miss repo", env.getAs(env.withToken("a", "")))
	assert.Equal(t, int32(2), env.calls.Load())
}

// Scenario: Different token
func TestAResponseIsNeverServedWithAnotherSecret(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("repo", cacheControl, "max-age=300"))
	env.getAs(env.withToken("b", githubToken))
	assert.Equal(t, "miss repo", env.getAs(env.withToken("c", otherToken)))
}

// Scenario: Vary on Authorization
func TestVaryOnAuthorizationMatchesTheSameSecret(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("repo", cacheControl, "max-age=300", "Vary", "Authorization"))
	b, c := env.withToken("b", githubToken), env.withToken("c", githubToken)
	require.NotEqual(t, b.Placeholders()["github_token"], c.Placeholders()["github_token"])
	env.getAs(b)
	assert.Equal(t, "hit repo", env.getAs(c))
}

// Scenario: Re-minted OIDC token
func TestAReMintedOIDCTokenHits(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("artifact", cacheControl, "max-age=300"))
	_, env.deps.fetch = newFakeEndpoints(
		cannedResponse{200, `{"access_token":"first-token-0123456789","expires_in":3600}`},
		cannedResponse{200, `{"access_token":"second-token-0123456789","expires_in":3600}`},
	)
	env.deps.idToken = func(context.Context, string, string) (string, error) { return "id", nil }
	session := env.session(SessionConfig{Cache: true, Secrets: []SecretConfig{{
		Name: "azure", Hosts: rules(t, "api.example.com"),
		OIDC: &OIDCCredential{Azure: &OIDCCredentialAzure{TenantID: "t", ClientID: "c"}},
	}}})
	header := headers("Authorization", "Bearer "+session.Placeholders()["azure"])
	env.get(session, header)
	assert.Equal(t, "first-token-0123456789", strings.TrimPrefix(env.dest.last().header.Get("Authorization"),
		"Bearer "))

	session.secrets[0].oidc.current.ExpiresAt = time.Now()
	_, body := env.get(session, header)
	assert.Equal(t, "artifact", body)
	assert.Equal(t, CacheHit, env.lastReport().Cache)
	// Nothing was sent upstream, so the token wasn't needed: it's minted afresh, but answered from the cache.
	assert.Equal(t, int32(1), env.calls.Load())
	assert.Equal(t, "second-token-0123456789", must(session.secrets[0].resolve(t.Context())).Reveal())
}

// Scenario: GitHub API
func TestPrivateResponsesAreRevalidatedPerCredential(t *testing.T) {
	env := newCacheEnv(t, bigCache, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set(cacheControl, "private, max-age=1")
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = io.WriteString(w, "repo")
	})
	session := env.withToken("b", githubToken)
	assert.Equal(t, "miss repo", env.getAs(session))
	assert.Equal(t, "hit repo", env.getAs(session))
	time.Sleep(1100 * time.Millisecond)
	assert.Equal(t, "revalidated repo", env.getAs(session))
	assert.Equal(t, "Bearer "+githubToken, env.dest.last().header.Get("Authorization"))
}

// Scenario: Echoed token
func TestResponsesThatEchoASecretAreNeverStored(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("hello "+githubToken, cacheControl, "max-age=300"))
	session := env.withToken("b", githubToken)
	assert.Equal(t, "miss hello "+session.Placeholders()["github_token"], env.getAs(session))
	assert.Zero(t, env.stats().Entries)
	assert.Equal(t, "miss", strings.Fields(env.getAs(session))[0])
}

// Scenario: Cache contents
func TestTheCacheNeverHoldsASecret(t *testing.T) {
	for _, value := range []string{githubToken, "short-pw"} {
		env := newCacheEnv(t, bigCache, respondWith("x", cacheControl, "max-age=300", "Vary", "Authorization"))
		session := env.withToken("b", value)
		placeholder := session.Placeholders()["github_token"]
		_, _ = env.get(session, headers("Authorization", "Basic "+base64Of("user:"+placeholder)))
		_, _, err := env.send(session, http.MethodGet, SchemeHTTPS, "api.example.com", env.port,
			"/x?token="+placeholder, nil, "")
		require.NoError(t, err)
		require.Equal(t, uint64(2), env.stats().Entries)
		require.NoError(t, filepath.WalkDir(env.dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data := must(os.ReadFile(path))
			for _, secret := range []string{value, placeholder, base64Of(value), base64Of("user:" + placeholder)} {
				assert.False(t, bytes.Contains(data, []byte(secret)), "%s holds a secret", path)
			}
			return nil
		}))
	}
}

// Scenario: GET with a body
func TestRequestsWithABodyBypassTheCache(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("x", cacheControl, "max-age=300"))
	session := env.withToken("a", "")
	_, _, err := env.send(session, http.MethodGet, SchemeHTTPS, "api.example.com", env.port, cachedPath, nil, "body")
	require.NoError(t, err)
	assert.Equal(t, CacheBypass, env.lastReport().Cache)
	assert.Zero(t, env.stats().Entries)
}

// Scenario: Secret & own cookie
func TestMixedCredentialsBypassTheCache(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("x", cacheControl, "max-age=300"))
	session := env.withToken("a", githubToken)
	_, _, err := env.send(session, http.MethodGet, SchemeHTTPS, "api.example.com", env.port,
		"/x?token="+session.Placeholders()["github_token"], headers("Cookie", "session=abc"), "")
	require.NoError(t, err)
	assert.Equal(t, CacheBypass, env.lastReport().Cache)
	assert.Zero(t, env.stats().Entries)
}

// Scenario: Plugin's own credentials
func TestOtherCredentialsFollowSharedCacheRules(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("x", cacheControl, "max-age=60"))
	env.get(env.withToken("a", ""), headers("Authorization", "Bearer abc"))
	assert.Zero(t, env.stats().Entries)

	cookies := newCacheEnv(t, bigCache, respondWith("x", "Set-Cookie", "a=b", cacheControl, "max-age=60"))
	cookies.getAs(cookies.withToken("a", ""))
	resp, _ := cookies.get(cookies.withToken("b", ""), nil)
	assert.Equal(t, CacheHit, cookies.lastReport().Cache)
	assert.Empty(t, resp.Header.Get("Set-Cookie"), "a cookie is never replayed")

	vary := newCacheEnv(t, bigCache, respondWith("x", cacheControl, "max-age=60", "Vary", "*"))
	vary.getAs(vary.withToken("a", ""))
	assert.Zero(t, vary.stats().Entries)
}

// Scenario: Different Accept
func TestResponsesVaryAsDeclared(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("x", cacheControl, "max-age=300", "Vary", "Accept"))
	env.get(env.withToken("a", ""), headers("Accept", "application/json"))
	env.get(env.withToken("b", ""), headers("Accept", "application/json"))
	assert.Equal(t, CacheHit, env.lastReport().Cache)
	env.get(env.withToken("c", ""), headers("Accept", "text/html"))
	assert.Equal(t, CacheMiss, env.lastReport().Cache)
}

// Scenario: Not modified
// Scenario: no-cache
func TestStaleResponsesAreRevalidated(t *testing.T) {
	env := newCacheEnv(t, bigCache, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set(cacheControl, "max-age=300")
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = io.WriteString(w, "body")
	})
	session := env.withToken("a", "")
	env.get(session, nil)
	resp, body := env.get(session, headers(cacheControl, "no-cache"))
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "body", body)
	assert.Equal(t, CacheRevalidated, env.lastReport().Cache)
}

// When a revalidation's answer can't be used, the plugin's own request is sent, so it never gets a 304 it didn't ask
// for.
func TestAnUnusableRevalidationSendsThePluginsRequest(t *testing.T) {
	var version atomic.Int32
	env := newCacheEnv(t, bigCache, func(w http.ResponseWriter, r *http.Request) {
		etag := fmt.Sprintf(`"v%d"`, version.Add(1))
		w.Header().Set("ETag", etag)
		w.Header().Set(cacheControl, "no-cache")
		if r.Header.Get("If-None-Match") != "" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = io.WriteString(w, "body "+etag)
	})
	session := env.withToken("a", "")
	env.get(session, nil)
	resp, body := env.get(session, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, `body "v3"`, body)
}

// Scenario: Session without cache
func TestSessionsCanOptOut(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("x", cacheControl, "max-age=300"))
	env.getAs(env.withToken("a", ""))
	off := env.session(SessionConfig{ID: "off"})
	assert.Equal(t, "bypass x", env.getAs(off))
	assert.Equal(t, int32(2), env.calls.Load())
}

// Scenario: Plugin hangs up
func TestOnlyCompleteResponsesAreStored(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith(strings.Repeat("x", MiB), cacheControl, "max-age=300"))
	req := must(http.NewRequest(http.MethodGet, "http://placeholder"+cachedPath, nil))
	resp, err := env.withToken("a", "").Send(NewTarget(SchemeHTTPS, "api.example.com", env.port), req, false)
	require.NoError(t, err)
	_, err = io.ReadFull(resp.Body, make([]byte, 1024))
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Zero(t, env.stats().Entries)
}

// Scenario: Entry too large
func TestLargeResponsesAreNotStored(t *testing.T) {
	env := newCacheEnv(t, CacheLimits{MaxSize: 64 * MiB, MaxEntrySize: MiB},
		respondWith(strings.Repeat("x", 2*MiB), cacheControl, "max-age=300"))
	env.getAs(env.withToken("a", ""))
	assert.Zero(t, env.stats().Entries)
}

// Scenario: Eviction
func TestTheLeastRecentlyUsedResponsesAreEvicted(t *testing.T) {
	env := newCacheEnv(t, CacheLimits{MaxSize: 2500, MaxEntrySize: 2500},
		respondWith(strings.Repeat("x", 1000), cacheControl, "max-age=300"))
	session := env.withToken("a", "")
	for _, path := range []string{"/1", "/2", "/1", "/3"} {
		_, _, err := env.send(session, http.MethodGet, SchemeHTTPS, "api.example.com", env.port, path, nil, "")
		require.NoError(t, err)
		time.Sleep(10 * time.Millisecond) // mtimes order the entries' use
	}
	assert.Equal(t, CacheStats{Entries: 2, Size: 2000}, env.stats())
	_, _, _ = env.send(session, http.MethodGet, SchemeHTTPS, "api.example.com", env.port, "/1", nil, "")
	assert.Equal(t, CacheHit, env.lastReport().Cache, "/1 was used more recently than /2")
}

// Scenario: Between runs
func TestTheCachePersistsBetweenRuns(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("repo", cacheControl, "max-age=300"))
	env.getAs(env.withToken("a", githubToken))
	env.openCache(bigCache)
	assert.Equal(t, "hit repo", env.getAs(env.withToken("b", githubToken)))
}

// Scenario: Two proxies
func TestTwoProxiesShareTheCache(t *testing.T) {
	body := strings.Repeat("0123456789", 50_000)
	env := newCacheEnv(t, bigCache, respondWith(body, cacheControl, "max-age=300"))
	first := env.deps
	env.openCache(bigCache)
	second := env.deps
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			deps := first
			if i%2 == 1 {
				deps = second
			}
			session := newSession(SessionConfig{ID: fmt.Sprint(i), Cache: true}, deps)
			defer session.close()
			req := must(http.NewRequest(http.MethodGet, "http://placeholder"+cachedPath, nil))
			resp, err := session.Send(NewTarget(SchemeHTTPS, "api.example.com", env.port), req, false)
			if !assert.NoError(t, err) {
				return
			}
			got, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			assert.NoError(t, err)
			assert.Equal(t, len(body), len(got))
			assert.True(t, string(got) == body, "a corrupt response")
		})
	}
	wg.Wait()
}

func TestTwoProxiesAgreeOnTheSalt(t *testing.T) {
	dir := t.TempDir()
	salts := make([][]byte, 8)
	var wg sync.WaitGroup
	for i := range salts {
		wg.Go(func() { salts[i] = must(cacheSalt(dir)) })
	}
	wg.Wait()
	for _, salt := range salts {
		assert.Equal(t, salts[0], salt)
	}
	assert.Len(t, salts[0], saltSize)
	entries := must(os.ReadDir(dir))
	assert.Len(t, entries, 1, "only the salt remains")
}

func TestClearingTheCacheKeepsTheSalt(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("x", cacheControl, "max-age=300"))
	salt := env.deps.salt
	env.getAs(env.withToken("a", ""))
	require.NoError(t, env.deps.cache.Clear())
	assert.Zero(t, env.stats().Entries)
	assert.Equal(t, salt, must(cacheSalt(env.dir)))
}

// Opening a session with a dozen secrets computes their identities in about a second on a slow machine. The bound is
// loose, as a tight one flakes on busy CI runners; it only guards against the cost growing by an order of magnitude.
func TestIdentitiesAreQuickEnough(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("x"))
	var secrets []SecretConfig
	for i := range 12 {
		secrets = append(secrets, SecretConfig{
			Name: fmt.Sprint(i), Hosts: rules(t, "a.example.com"),
			Value: SecretValue(fmt.Sprint("value-", i)),
		})
	}
	started := time.Now()
	session := env.session(SessionConfig{Cache: true, Secrets: secrets})
	assert.Less(t, time.Since(started), 10*time.Second)
	assert.NotEmpty(t, session.secrets[0].identity)
	assert.NotEqual(t, session.secrets[0].identity, session.secrets[1].identity)
}

// Scenario: Cache write failure (logged at warn)
func TestCacheWriteFailuresAreLogged(t *testing.T) {
	env := newCacheEnv(t, bigCache, respondWith("x", cacheControl, "max-age=300"))
	require.NoError(t, os.RemoveAll(filepath.Join(env.dir, "bodies")))
	env.getAs(env.withToken("a", ""))
	assert.Contains(t, env.logs.String(), "level=WARN msg=\"could not store a response in the cache\"")
}

// storeResponses stores a response of each size in the cache in dir, as a proxy would, then closes it.
func storeResponses(t *testing.T, dir string, sizes ...int) {
	t.Helper()
	cache := must(OpenResponseCache(dir, bigCache, nil))
	for i, size := range sizes {
		req := must(http.NewRequest(http.MethodGet, fmt.Sprintf("https://api.example.com/%d", i), nil))
		writer := cache.Store(req, "", http.StatusOK, headers(cacheControl, "max-age=300"))
		require.NotNil(t, writer)
		_, _ = writer.Write(bytes.Repeat([]byte("x"), size))
		writer.Finish()
	}
	_ = must(cacheSalt(dir))
}

type fileState struct {
	data    string
	modTime time.Time
}

// snapshot is every file in dir, with its contents & mtime.
func snapshot(t *testing.T, dir string) map[string]fileState {
	t.Helper()
	files := map[string]fileState{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info := must(d.Info())
		state := fileState{modTime: info.ModTime()}
		if !d.IsDir() {
			state.data = string(must(os.ReadFile(path)))
		}
		files[path] = state
		return nil
	}))
	return files
}

func skipWithoutPermissions(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs file permissions to be enforced")
	}
}

// Scenario: Read without a proxy
func TestACacheDirIsReadWithoutChangingIt(t *testing.T) {
	dir := t.TempDir()
	storeResponses(t, dir, 1000, 3000)
	corrupt := filepath.Join(dir, "entries", "corrupt.json")
	require.NoError(t, os.WriteFile(corrupt, []byte("{"), 0o644))
	before := snapshot(t, dir)

	stats, err := StatCacheDir(dir)
	require.NoError(t, err)
	assert.Equal(t, CacheStats{Entries: 2, Size: 4000}, stats)
	assert.Equal(t, before, snapshot(t, dir))
	assert.FileExists(t, corrupt)
}

// Scenario: Read a missing directory
func TestAMissingCacheDirReadsAsEmpty(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	stats, err := StatCacheDir(dir)
	require.NoError(t, err)
	assert.Zero(t, stats)
	assert.NoDirExists(t, dir)
}

// Scenario: Clear without a proxy
// Scenario: Same secret after a clear (the salt is kept)
func TestACacheDirIsClearedWithoutAProxy(t *testing.T) {
	dir := t.TempDir()
	storeResponses(t, dir, 1000, 3000)
	salt := must(os.ReadFile(filepath.Join(dir, saltFile)))

	require.NoError(t, ClearCacheDir(dir))
	stats, err := StatCacheDir(dir)
	require.NoError(t, err)
	assert.Zero(t, stats)
	assert.Empty(t, must(os.ReadDir(filepath.Join(dir, "entries"))))
	assert.Empty(t, must(os.ReadDir(filepath.Join(dir, "bodies"))))
	assert.Equal(t, salt, must(os.ReadFile(filepath.Join(dir, saltFile))))
}

// Scenario: Clear a missing directory
func TestClearingAMissingCacheDirCreatesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	require.NoError(t, ClearCacheDir(dir))
	assert.NoDirExists(t, dir)
}

// Scenario: Unreadable directory
func TestAnUnreadableCacheDirFailsToRead(t *testing.T) {
	skipWithoutPermissions(t)
	dir := t.TempDir()
	storeResponses(t, dir, 1000)
	entries := filepath.Join(dir, "entries")
	require.NoError(t, os.Chmod(entries, 0o000))
	t.Cleanup(func() { _ = os.Chmod(entries, 0o755) })

	_, err := StatCacheDir(dir)
	assert.ErrorIs(t, err, fs.ErrPermission)
}

// Scenario: Can't remove
func TestAFileThatCantBeRemovedFailsTheClear(t *testing.T) {
	skipWithoutPermissions(t)
	dir := t.TempDir()
	storeResponses(t, dir, 1000)
	bodies := filepath.Join(dir, "bodies")
	body := must(os.ReadDir(bodies))[0].Name()
	require.NoError(t, os.Chmod(bodies, 0o555))
	t.Cleanup(func() { _ = os.Chmod(bodies, 0o755) })

	err := ClearCacheDir(dir)
	require.ErrorIs(t, err, fs.ErrPermission)
	assert.Contains(t, err.Error(), filepath.Join(bodies, body))
	assert.Empty(t, must(os.ReadDir(filepath.Join(dir, "entries"))), "entries go first")
}
