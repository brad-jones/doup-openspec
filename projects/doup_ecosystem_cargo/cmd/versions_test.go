package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func indexBody(versions ...string) string {
	var b strings.Builder
	for _, v := range versions {
		vers, yanked, _ := strings.Cut(v, "!")
		fmt.Fprintf(&b, "{\"name\":\"x\",\"vers\":%q,\"yanked\":%t}\n", vers, yanked != "" || strings.HasSuffix(v, "!"))
	}
	return b.String()
}

// registry is a fake sparse index & crates.io API that records the Authorization header of every request.
type registry struct {
	*httptest.Server
	mu    sync.Mutex
	auth  map[string]string
	paths map[string]string
}

func newRegistry(t *testing.T, paths map[string]string) *registry {
	t.Helper()
	r := &registry{auth: map[string]string{}, paths: paths}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.auth[req.URL.Path] = req.Header.Get("Authorization")
		r.mu.Unlock()
		if !strings.Contains(req.Header.Get("User-Agent"), "doup-ecosystem-cargo/") {
			http.Error(w, "no user agent", http.StatusForbidden)
			return
		}
		body, ok := r.paths[req.URL.Path]
		switch {
		case body == "503":
			http.Error(w, "down", http.StatusServiceUnavailable)
		case strings.HasPrefix(body, "redirect:"):
			http.Redirect(w, req, strings.TrimPrefix(body, "redirect:"), http.StatusFound)
		case !ok:
			http.NotFound(w, req)
		default:
			_, _ = fmt.Fprint(w, body)
		}
	}))
	t.Cleanup(r.Close)
	return r
}

// client is a plugin as main builds it, with the registry as crates.io.
func clientFor(t *testing.T, reg *registry, extra map[string]string) (*plugin, string) {
	t.Helper()
	env := map[string]string{"CRATES_IO_INDEX": reg.URL, "CRATES_IO_API": reg.URL + "/api/v1"}
	for k, v := range extra {
		env[k] = v
	}
	p, dir := newPlugin(t, env)
	p.http = &http.Client{
		CheckRedirect: noCrossOriginWithToken,
		Transport: &limitedTransport{
			base:      http.DefaultTransport,
			slots:     make(chan struct{}, 4),
			userAgent: "doup-ecosystem-cargo/test",
		},
	}
	return p, dir
}

func lookup(t *testing.T, p *plugin, name string) (*sdk.Versions, error) {
	t.Helper()
	s, err := p.scan(context.Background())
	require.NoError(t, err)
	for _, g := range s.groups {
		if g.name == name {
			return p.lookup(context.Background(), g)
		}
	}
	t.Fatalf("no %s", name)
	return nil, nil
}

func TestIndexPaths(t *testing.T) {
	for name, want := range map[string]string{"a": "1/a", "ab": "2/ab", "syn": "3/s/syn", "Serde": "se/rd/serde"} {
		assert.Equal(t, want, indexPath(name))
	}
}

func TestLookupNextAndLatest(t *testing.T) {
	reg := newRegistry(t, map[string]string{
		"/se/rd/serde": indexBody("1.0.99", "1.0.100", "1.0.228", "2.1.0", "2.2.0-rc.1"),
		"/ra/nd/rand":  indexBody("0.8.5", "0.8.6!"),
		"/sy/n/":       "",
	})
	p, dir := clientFor(t, reg, nil)
	put(t, dir, "Cargo.toml", "[dependencies]\nserde = \"^1.0.100\"\nrand = \"0.8\"\n")
	put(
		t,
		dir,
		"Cargo.lock",
		"[[package]]\nname = \"serde\"\nversion = \"1.0.100\"\nsource = \""+crates+"\"\n\n[[package]]\nname = \"rand\"\nversion = \"0.8.5\"\nsource = \""+crates+"\"\n",
	)

	v, err := lookup(t, p, "serde")
	require.NoError(t, err)
	require.NotNil(t, v)
	assert.Equal(t, "1.0.228", v.Next)
	require.NotNil(t, v.Latest)
	assert.Equal(t, "2.1.0", *v.Latest, "yanked & prerelease versions aren't offered")

	v, err = lookup(t, p, "rand")
	require.NoError(t, err)
	assert.Nil(t, v, "the only newer version is yanked")
}

func TestSelectEveryConsumerConstrains(t *testing.T) {
	reqs := []requirement{}
	for _, s := range []string{">=1, <1.5", "^1"} {
		r, err := parseRequirement(s)
		require.NoError(t, err)
		reqs = append(reqs, r)
	}
	versions := eligible(
		[]release{{v: mustVersion(t, "1.2.0")}, {v: mustVersion(t, "1.4.9")}, {v: mustVersion(t, "1.6.0")}},
		false,
	)
	got := selectVersions(mustVersion(t, "1.2.0"), mustVersion(t, "1.2.0"), reqs, versions)
	require.NotNil(t, got)
	assert.Equal(t, "1.4.9", got.Next)
	assert.Equal(t, "1.6.0", *got.Latest)
}

func TestPrereleasesOnlyWhenInUse(t *testing.T) {
	rel := []release{{v: mustVersion(t, "2.0.0-rc.1")}, {v: mustVersion(t, "1.4.0")}}
	assert.Len(t, eligible(rel, false), 1)
	assert.Len(t, eligible(rel, true), 2)
	r, _ := parseRequirement("2.0.0-rc.0")
	assert.True(t, allowsPre(mustVersion(t, "1.0.0"), []requirement{r}))
	assert.True(t, allowsPre(mustVersion(t, "2.0.0-rc.0"), nil))
	assert.False(t, allowsPre(mustVersion(t, "1.4.0"), nil))
}

func TestLookupErrors(t *testing.T) {
	reg := newRegistry(t, map[string]string{"/se/rd/serde": "503", "/ra/nd/rand": "{not json}\n"})
	p, dir := clientFor(t, reg, nil)
	put(t, dir, "Cargo.toml", "[dependencies]\nserde = \"1\"\nrand = \"0.8\"\nmissing = \"1\"\n")
	_, err := lookup(t, p, "serde")
	assert.ErrorIs(t, err, sdk.ErrHTTP)
	_, err = lookup(t, p, "rand")
	assert.ErrorIs(t, err, sdk.ErrInvalidResponse)
	_, err = lookup(t, p, "missing")
	assert.ErrorIs(t, err, sdk.ErrNotFound)
}

func TestRegistryTokenGoesOnlyToItsRegistry(t *testing.T) {
	corp := newRegistry(t, map[string]string{"/in/te/internal": indexBody("1.0.0", "1.1.0")})
	crates := newRegistry(t, map[string]string{"/se/rd/serde": indexBody("1.0.0", "1.0.1")})
	p, dir := clientFor(t, crates, map[string]string{
		"CARGO_REGISTRIES_CORP_INDEX": "sparse+" + corp.URL,
		"CARGO_REGISTRIES_CORP_TOKEN": "secret-placeholder",
	})
	put(
		t,
		dir,
		"Cargo.toml",
		"[dependencies]\nserde = \"1.0.0\"\ninternal = { version = \"1.0.0\", registry = \"corp\" }\n",
	)
	v, err := lookup(t, p, "internal")
	require.NoError(t, err)
	assert.Equal(t, "1.1.0", v.Next)
	_, err = lookup(t, p, "serde")
	require.NoError(t, err)
	assert.Equal(t, "secret-placeholder", corp.auth["/in/te/internal"])
	assert.Empty(t, crates.auth["/se/rd/serde"])
}

func TestTokenIsNotFollowedAcrossOrigins(t *testing.T) {
	elsewhere := newRegistry(t, map[string]string{"/in/te/internal": indexBody("1.1.0")})
	corp := newRegistry(t, map[string]string{"/in/te/internal": "redirect:" + elsewhere.URL + "/in/te/internal"})
	p, dir := clientFor(t, newRegistry(t, nil), map[string]string{
		"CARGO_REGISTRIES_CORP_INDEX": "sparse+" + corp.URL,
		"CARGO_REGISTRIES_CORP_TOKEN": "secret-placeholder",
	})
	put(t, dir, "Cargo.toml", "[dependencies]\ninternal = { version = \"1.0.0\", registry = \"corp\" }\n")
	_, err := lookup(t, p, "internal")
	assert.ErrorIs(t, err, sdk.ErrHTTP)
	assert.NotContains(t, err.Error(), "secret-placeholder")
	assert.Empty(t, elsewhere.auth["/in/te/internal"])
}

func TestReplacedCratesIoUsesTheMirrorsToken(t *testing.T) {
	mirror := newRegistry(t, map[string]string{"/se/rd/serde": indexBody("1.0.0", "1.0.1")})
	p, dir := clientFor(t, newRegistry(t, nil), map[string]string{
		"CARGO_REGISTRIES_MIRROR_INDEX": "sparse+" + mirror.URL,
		"CARGO_REGISTRIES_MIRROR_TOKEN": "mirror-token",
	})
	put(
		t,
		dir,
		".cargo/config.toml",
		"[source.crates-io]\nreplace-with = \"mirror\"\n[source.mirror]\nregistry = \"sparse+"+mirror.URL+"\"\n",
	)
	put(t, dir, "Cargo.toml", "[dependencies]\nserde = \"1.0.0\"\n")
	v, err := lookup(t, p, "serde")
	require.NoError(t, err)
	assert.Equal(t, "1.0.1", v.Next)
	assert.Equal(t, "mirror-token", mirror.auth["/se/rd/serde"])

	deps := discover(t, p)
	assert.Nil(t, deps[0].Registry, "the dependency is still crates.io's")
}

func TestNextIsNotLowerThanAnotherOccurrencesLockedVersion(t *testing.T) {
	reg := newRegistry(t, map[string]string{"/fo/o/": "", "/3/f/foo": indexBody("1.0.0", "1.0.9", "1.1.0", "1.2.0")})
	p, dir := clientFor(t, reg, nil)
	put(t, dir, "a/Cargo.toml", "[dependencies]\nfoo = \"~1.0\"\n")
	put(t, dir, "a/Cargo.lock", lockWith("foo@1.0.0"))
	put(t, dir, "b/Cargo.toml", "[dependencies]\nfoo = \"^1\"\n")
	put(t, dir, "b/Cargo.lock", lockWith("foo@1.1.0"))
	v, err := lookup(t, p, "foo")
	require.NoError(t, err)
	require.NotNil(t, v)
	assert.Equal(t, "1.0.0", v.Next, "1.0.9 would leave b's lock without it")
	require.NotNil(t, v.Latest)
	assert.Equal(t, "1.2.0", *v.Latest)
}

func TestNothingIsOfferedBelowAnotherOccurrencesLockedVersion(t *testing.T) {
	reg := newRegistry(t, map[string]string{"/3/f/foo": indexBody("1.0.0", "1.0.9", "1.1.0!")})
	p, dir := clientFor(t, reg, nil)
	put(t, dir, "a/Cargo.toml", "[dependencies]\nfoo = \"~1.0\"\n")
	put(t, dir, "a/Cargo.lock", lockWith("foo@1.0.0"))
	put(t, dir, "b/Cargo.toml", "[dependencies]\nfoo = \"^1\"\n")
	put(t, dir, "b/Cargo.lock", lockWith("foo@1.1.0"))
	v, err := lookup(t, p, "foo")
	require.NoError(t, err)
	assert.Nil(t, v, "1.1.0 is yanked, & 1.0.9 is below b's lock")
}
