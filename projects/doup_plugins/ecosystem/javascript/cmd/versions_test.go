package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSelectVersions(t *testing.T) {
	pack := versionsDoc("1.3.0", map[string]any{
		"1.0.0": map[string]any{}, "1.1.0": map[string]any{"deprecated": "old"}, "1.2.0": map[string]any{},
		"1.3.0": map[string]any{}, "2.0.0-beta.1": map[string]any{}, "2.0.0": map[string]any{},
	})
	pack["dist-tags"] = map[string]string{"latest": "2.0.0"}
	srv, _ := registry(t, map[string]any{"x": pack})
	root := writeTree(
		t,
		map[string]string{".npmrc": "registry=" + srv.URL + "\n", "package.json": `{"dependencies":{"x":"^1.0.0"}}`},
	)
	p := newPlugin(t, root, nil, nil)
	ix, err := p.index(true)
	require.NoError(t, err)
	deps, err := ix.dependencies()
	require.NoError(t, err)
	got, err := p.lookup(t.Context(), deps[0])
	require.NoError(t, err)
	require.Equal(t, "1.3.0", got.Next)
	require.Equal(t, "2.0.0", *got.Latest)
}

func TestSelectVersionsEdgeCases(t *testing.T) {
	d := dep("x", nil, "1.4.0", occ("package.json", "^1.4.0", nil))
	got, err := selectVersions(d, &packument{})
	require.NoError(t, err)
	require.Nil(t, got, "nothing published")

	pack := &packument{
		DistTags: map[string]string{"latest": "1.9.0"},
		Versions: map[string]packVersion{"1.4.0": {}, "1.5.0": {Deprecated: []byte(`"no"`)}},
	}
	got, err = selectVersions(d, pack)
	require.NoError(t, err)
	require.Nil(t, got, "everything newer is deprecated")

	ahead := dep("x", nil, "2.0.0-rc.1", occ("package.json", "^2.0.0-rc.1", nil))
	pack = &packument{
		DistTags: map[string]string{"latest": "1.9.0"},
		Versions: map[string]packVersion{"1.9.0": {}, "2.0.0-rc.1": {}},
	}
	got, err = selectVersions(ahead, pack)
	require.NoError(t, err)
	require.Nil(t, got, "already ahead of latest")

	noTag := &packument{Versions: map[string]packVersion{"1.4.0": {}, "1.6.0": {}}}
	got, err = selectVersions(d, noTag)
	require.NoError(t, err)
	require.Equal(t, "1.6.0", got.Next)
}

func TestSelectVersionsTwoRangesAndOnlyMajor(t *testing.T) {
	pack := &packument{
		DistTags: map[string]string{"latest": "1.3.0"},
		Versions: map[string]packVersion{"1.2.0": {}, "1.2.9": {}, "1.3.0": {}},
	}
	d := dep("x", nil, "1.2.0", occ("a", "^1.0.0", nil), occ("b", "~1.2.0", nil))
	got, err := selectVersions(d, pack)
	require.NoError(t, err)
	require.Equal(t, "1.2.9", got.Next)
	require.Equal(t, "1.3.0", *got.Latest)

	major := &packument{
		DistTags: map[string]string{"latest": "2.0.0"},
		Versions: map[string]packVersion{"1.2.5": {}, "2.0.0": {}},
	}
	got, err = selectVersions(dep("x", nil, "1.2.5", occ("a", "^1.2.3", nil)), major)
	require.NoError(t, err)
	require.Equal(t, "1.2.5", got.Next)
	require.Equal(t, "2.0.0", *got.Latest)
}

func TestLookupErrors(t *testing.T) {
	srv, _ := registry(t, map[string]any{})
	p := newPlugin(t, t.TempDir(), nil, nil)
	_, err := p.lookup(t.Context(), dep("missing", ptr(srv.URL), "1.0.0"))
	require.ErrorContains(t, err, "missing isn't in")
	srv.Close()
	_, err = p.lookup(t.Context(), dep("x", ptr(srv.URL), "1.0.0"))
	require.Error(t, err)
}

func TestLookupSendsCredentialsOnlyToItsRegistry(t *testing.T) {
	pack := versionsDoc("1.1.0", map[string]any{"1.0.0": map[string]any{}, "1.1.0": map[string]any{}})
	priv, auths := registry(t, map[string]any{"@acme/ui": pack})
	root := writeTree(t, map[string]string{
		".npmrc":       "@acme:registry=" + priv.URL + "/\n//" + priv.Listener.Addr().String() + "/:_authToken=${TOK}\n",
		"package.json": `{"dependencies":{"@acme/ui":"^1.0.0"}}`,
	})
	p := newPlugin(t, root, nil, map[string]string{"TOK": "abc"})
	ix, err := p.index(true)
	require.NoError(t, err)
	deps, err := ix.dependencies()
	require.NoError(t, err)
	_, err = p.lookup(t.Context(), deps[0])
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer abc"}, *auths)
}

func TestPackumentCacheKeepsRegistryAndNameApart(t *testing.T) {
	a, _ := registry(t, map[string]any{"foo": versionsDoc("1.0.0", map[string]any{"1.0.0": map[string]any{}})})
	b, _ := registry(t, map[string]any{"foo": versionsDoc("2.0.0", map[string]any{"2.0.0": map[string]any{}})})
	p := newPlugin(t, t.TempDir(), nil, nil)
	one, err := p.fetchPackument(t.Context(), a.URL+"/team", "", "afoo", false)
	require.Error(t, err, "afoo is not in the first registry")
	_ = one
	first, err := p.fetchPackument(t.Context(), a.URL, "", "foo", false)
	require.NoError(t, err)
	second, err := p.fetchPackument(t.Context(), b.URL, "", "foo", false)
	require.NoError(t, err)
	require.NotEqual(t, first.DistTags["latest"], second.DistTags["latest"])
	require.NotEqual(
		t,
		cacheKey("https://npm.example/team", "afoo", false),
		cacheKey("https://npm.example/teama", "foo", false),
	)
}
